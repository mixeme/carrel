package web_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/internal/davtest"
	"carrel.dev/carrel/server/internal/mailbox/mailboxtest"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
)

// frameLetter is a letter of s-mailbox-1: who sent it, its topic and the
// beginning of its text, how many attachments, how large it is, when it came,
// whether it is read and important.
type frameLetter struct {
	from, addr, topic, start string
	attached                 int
	size                     int64
	at                       string
	unread, important        bool
}

// The eight letters of s-mailbox-1, newest first.
var inboxLetters = []frameLetter{
	{"Анна Ковалёва", "anna@example.org", "Вёрстка сборника: правки и встреча в четверг", "Михаил, добрый день! Прислала правки к третьей вёрстке, они в PDF и отмечены жёлтым, а встречу предлагаю перенести на четверг, к обеду.", 3, 2726297, "2026-09-24 10:12", true, true},
	{"Пётр Смирнов", "petr@example.org", "Смета по второму этапу", "Во вложении смета, кровлю пересчитал по новым ценам, фасад без изменений, а по окнам жду ответа от поставщика до пятницы.", 1, 1153433, "2026-09-24 08:47", true, false},
	{"Книжная ярмарка", "news@fair.example", "Сентябрьская рассылка: сорок новинок осени", "Не видите картинки? Откройте письмо в браузере, там все сорок обложек и расписание встреч с авторами на ярмарке.", 0, 86016, "2026-09-23 19:30", true, false},
	{"Виктор Гончаров", "viktor@example.org", "Re: Миграция на копии базы", "Прогнал на копии, всё сошлось, кроме вложений старше 2019 года, там другая кодировка имён, разберу завтра утром.", 0, 12288, "2026-09-23 16:05", false, false},
	{"Nextcloud", "noreply@cloud.example.org", "Your storage is almost full", "You are using 91% of your storage quota on cloud.example.org. Remove files or ask your administrator for more space.", 0, 9216, "2026-09-23 03:00", false, false},
	{"Артём Белов", "artem@example.org", "Скриншоты к релизу", "Лови, шесть штук, как договаривались. Тёмная тема — отдельно, в следующем письме, они не влезли по размеру вложений.", 6, 6081741, "2026-09-22 14:21", false, true},
	{"Вера Лебедева", "vera@example.org", "Дача: ключи и счётчики", "Ключи оставила у соседки, показания сфотографировала и положила в общий альбом, счёт за свет придёт в октябре.", 0, 6144, "2026-09-21 11:40", false, false},
	{"Банк «Пример»", "statements@bank.example", "Выписка за август", "Выписка по счёту во вложении, пароль к файлу — последние четыре цифры номера телефона, указанного в договоре.", 1, 245760, "2026-09-20 09:00", false, false},
}

// raw is the letter as it arrives: its text, then its attachments, padded
// to its size.
func (l frameLetter) raw() string {
	var b strings.Builder
	b.WriteString("From: " + mimeWord(l.from) + " <" + l.addr + ">\r\nTo: mix@home.example\r\n")
	b.WriteString("Subject: " + mimeWord(l.topic) + "\r\nMIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: multipart/mixed; boundary=part\r\n\r\n--part\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + l.start + "\r\n")
	if l.attached == 0 {
		// The rest of its size is its HTML twin, shown inline: no clip.
		b.WriteString("--part\r\nContent-Type: text/html; charset=utf-8\r\nContent-Disposition: inline\r\nContent-Transfer-Encoding: base64\r\n\r\n")
		pad(&b, l.size-int64(len("--part--\r\n")), "")
	}
	for i := 0; i < l.attached; i++ {
		b.WriteString(fmt.Sprintf("--part\r\nContent-Type: application/octet-stream\r\nContent-Disposition: attachment; filename=file-%d.bin\r\nContent-Transfer-Encoding: base64\r\n\r\n", i+1))
		if i < l.attached-1 {
			b.WriteString("AAAA\r\n")
			continue
		}
		pad(&b, l.size-int64(len("--part--\r\n")), "")
	}
	b.WriteString("--part--\r\n")
	return b.String()
}

// pad fills b with lines of base64 to n bytes exactly.
func pad(b *strings.Builder, n int64, end string) {
	line := strings.Repeat("A", 74) + "\r\n"
	for int64(b.Len()+len(line)+len(end)) <= n {
		b.WriteString(line)
	}
	if rest := n - int64(b.Len()+len(end)) - 2; rest > 0 {
		b.WriteString(strings.Repeat("A", int(rest)) + "\r\n")
	}
	b.WriteString(end)
}

func mimeWord(s string) string {
	for _, r := range s {
		if r > 127 {
			return "=?utf-8?B?" + base64.StdEncoding.EncodeToString([]byte(s)) + "?="
		}
	}
	return s
}

// htmlLetter is a letter with no plain part: the page translates its HTML
// into blocks (s-mailbox-11), or names a charset it does not know (-8).
func htmlLetter(name, addr, subject, charset, body string) string {
	return "From: " + mimeWord(name) + " <" + addr + ">\r\nTo: mix@home.example\r\n" +
		"Subject: " + mimeWord(subject) + "\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: text/html; charset=" + charset + "\r\n\r\n" + body + "\r\n"
}

// homeServer is home's IMAP server as the frames draw it (s-mailbox-1): 1 284
// letters in Inbox, 12 of them unread, the newest eight those of the frame;
// one unread draft, three letters of spam, two unread in «Стройка».
func homeServer(t *testing.T, caps imap.CapSet) *mailboxtest.Servers {
	t.Helper()
	folders := map[string][]imap.MailboxAttr{}
	for _, f := range []string{"Sent", "Drafts", "Trash", "Архив", "Junk", "Стройка", "Рассылки"} {
		folders[f] = nil
	}
	s := mailboxtest.StartCaps(t, "mix@home.example", "secret", folders, caps)
	old := mockupDayAt(t, "2026-01-05 09:00")
	for i := 0; i < 1284-len(inboxLetters); i++ {
		flags := []imap.Flag{imap.FlagSeen}
		if i >= 1284-len(inboxLetters)-9 {
			flags = nil // nine older ones unread: twelve with the frame's three
		}
		s.Append(t, "INBOX", fmt.Sprintf("From: Рассылка <list@example.org>\r\nSubject: Выпуск %d\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nВыпуск номер %d.\r\n", i+1, i+1), old.Add(time.Duration(i)*time.Hour), flags...)
	}
	for i := len(inboxLetters) - 1; i >= 0; i-- {
		l := inboxLetters[i]
		var flags []imap.Flag
		if !l.unread {
			flags = append(flags, imap.FlagSeen)
		}
		if l.important {
			flags = append(flags, imap.FlagFlagged)
		}
		s.Append(t, "INBOX", l.raw(), mockupDayAt(t, l.at), flags...)
	}
	day := mockupDayAt(t, "2026-09-20 12:00")
	s.Append(t, "Drafts", "From: mix@home.example\r\nSubject: Черновик\r\n\r\nПишу.\r\n", day)
	for i := 0; i < 3; i++ {
		s.Append(t, "Junk", fmt.Sprintf("From: win@spam.example\r\nSubject: Приз %d\r\n\r\nВы выиграли.\r\n", i), day)
	}
	for i := 0; i < 2; i++ {
		s.Append(t, "Стройка", fmt.Sprintf("From: petr@example.org\r\nSubject: Этап %d\r\n\r\nСмета.\r\n", i), day)
	}
	s.Append(t, "Рассылки", "From: news@fair.example\r\nSubject: Август\r\n\r\nНовинки.\r\n", day, imap.FlagSeen)
	return s
}

// mailSection is the frames' world of Mail: home and office connected as
// s-mailbox-26 has them, home's server holding the letters of the frames,
// office's not answering in 8 s until answer is called.
func mailSection(t *testing.T, app *mockupApp, caps imap.CapSet) (letters *mailboxtest.Servers, answer func()) {
	t.Helper()
	home, _ := mailboxWorld(t, app)
	// The frames' letters are home's before it is connected: the asking of
	// the folders happens on this server, not on the announcement.
	letters = homeServer(t, caps)
	home.IMAP = letters.IMAP
	for _, f := range []url.Values{
		{"address": {"mix@home.example"}, "label": {"home"}, "colour": {"#a05a2c"}, "password": {"secret"}},
		{"address": {"m.yenuchenko@office.example"}, "label": {"office"}, "colour": {"#3f6e8c"}, "password": {"secret"}},
	} {
		// home answers with its folders' question, office with «reading
		// works, sending does not» (s-mailbox-25): both are saved.
		if rec := app.h.do(postForm("/app/settings/mailboxes/new", app.sess, f)); rec.Code != 303 && rec.Code != 200 {
			t.Fatalf("connect %s: %d %s", f.Get("label"), rec.Code, rec.Body)
		}
	}
	mailboxID(t, app, "office") // its ID in the answer is «m-office»
	// The memory IMAP server does not retain SPECIAL-USE attributes, so the
	// set chooses the roles through the same form as a person would.
	if rec := app.h.do(postForm("/app/settings/mailboxes/"+mailboxID(t, app, "home")+"/folders", app.sess,
		url.Values{"sent": {"Sent"}, "drafts": {"Drafts"}, "trash": {"Trash"}, "archive": {"Архив"}, "spam": {"Junk"}})); rec.Code != 303 {
		t.Fatalf("folders: %d", rec.Code)
	}
	app.h.cfg.ProgressSourceTimeout = 8 * time.Second
	p := app.h.srv.MailProber()
	dial := p.Dial
	var answers atomic.Bool
	p.Dial = func(ctx context.Context, host string, port int, implicitTLS bool, pin string) (net.Conn, error) {
		if !answers.Load() && strings.HasSuffix(host, "office.example") && (port == 993 || port == 143) {
			return nil, fmt.Errorf("dial tcp %s:%d: %w", host, port, os.ErrDeadlineExceeded)
		}
		return dial(ctx, host, port, implicitTLS, pin)
	}
	return letters, func() { answers.Store(true) }
}

// frame6FixtureLetter has the block structure of s-mailbox-6: an opening
// paragraph, three bullets, a paragraph with a link, and the quotation. The
// smaller frame6Letter stays the input of the letter's own protocol tests.
var frame6FixtureLetter = strings.Replace(frame6Letter,
	"Михаил, добрый день!\r\nПрислала правки — они в PDF.\r\nСхема проезда — на сайте: https://slovo.example/contacts.\r\n> Анна, третья вёрстка у вас.\r\n--\r\nАнна Ковалёва\r\n",
	"Михаил, добрый день!\r\n\r\nПрислала правки к третьей вёрстке — они в PDF, отмечены жёлтым. Главное:\r\n\r\n"+
		"- на с. 14 и 37 съехали подписи к иллюстрациям;\r\n- в оглавлении не тот номер у главы «Переплёт»;\r\n- обложку оставляем, как на прошлой неделе.\r\n\r\n"+
		"В четверг в 11:00 жду вас в издательстве. Схема проезда — на сайте: https://slovo.example/contacts.\r\n\r\n"+
		"> 2026-09-22 18:40, Михаил Енученко: Анна, третья вёрстка у вас.\r\n", 1)

// The section Mail (s-mailbox-1…5) on the set of the frames.
func TestFixtureMail(t *testing.T) {
	app := newMockupApp(t)
	seedMockupWhole(t, app)
	openSections(t, app)
	ownMailboxes(t, app, true)
	// No mailbox yet (s-mailbox-2): what the mail of a mailbox is, and
	// Connect a mailbox.
	app.compare(t, "app-mail/none.json", app.h.do(get("/app/mail", app.sess)))

	letters, _ := mailSection(t, app, imap.CapSet{imap.CapIMAP4rev2: {}})
	// The section leads to the first mailbox's inbox.
	if rec := app.h.do(get("/app/mail", app.sess)); rec.Code != 303 || !strings.HasSuffix(rec.Header().Get("Location"), "/app/mail/home/inbox") {
		t.Fatalf("/app/mail: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	// Inbox (s-mailbox-1): home's folders and counts, office not answering.
	app.compare(t, "app-mail-folder/normal.json", app.h.do(get("/app/mail/home/inbox", app.sess)))
	page := decode[view.MailFolderPage](t, app.h.do(get("/app/mail/home/inbox", app.sess)))
	// Three chosen (s-mailbox-3): Анна's, Пётр's and Артём's letters.
	q := url.Values{}
	for _, i := range []int{0, 1, 5} {
		q.Add("letter", page.Rows[i].UID)
	}
	app.compare(t, "app-mail-folder/selected.json", app.h.do(get("/app/mail/home/inbox?"+q.Encode(), app.sess)))
	// The Inbox's «⋯» (s-mailbox-43): Rename folder and Delete folder off with
	// the reason, the system folder's.
	app.compare(t, "app-mail-folder/system.json", app.h.do(get("/app/mail/home/inbox", app.sess)))
	// A folder of the person's own (s-mailbox-40): its «⋯», and the sheets it
	// opens — the rename (s-mailbox-41) and the deletion (s-mailbox-42).
	app.compare(t, "app-mail-folder/menu.json", app.h.do(get("/app/mail/home/"+url.PathEscape("Стройка"), app.sess)))
	folder := url.Values{"mailbox": {"home"}, "folder": {"Стройка"}}
	app.compare(t, "app-mail-rename/normal.json", app.h.do(get("/app/mail/rename?"+folder.Encode(), app.sess)))
	app.compare(t, "app-mail-delete/folder.json", app.h.do(get("/app/mail/delete?"+folder.Encode(), app.sess)))
	// The sheets of where a folder goes (s-mailbox-44, -45): the folder's own
	// page under the sheet of its move, and the copy's sheet over the same.
	place := url.Values{"mailbox": {"home"}, "folder": {"Стройка"}, "to": {"home/Рассылки"}}
	app.compare(t, "app-mail-move/normal.json", app.h.do(get("/app/mail/move?"+place.Encode(), app.sess)))
	app.compare(t, "app-mail-copy/normal.json", app.h.do(get("/app/mail/copy?"+place.Encode(), app.sess)))

	// The letter (s-mailbox-6), and the menu of its head (-7): the frame's
	// plain part with an HTML twin and attachments, already read so the three
	// openings below do not change the rail's unread count.
	letters.Append(t, "INBOX", frame6FixtureLetter, mockupDayAt(t, "2026-09-25 10:00"), imap.FlagSeen)
	page = decode[view.MailFolderPage](t, app.h.do(get("/app/mail/home/inbox", app.sess)))
	letter := page.Rows[0].Href
	app.compare(t, "app-mail-letter/normal.json", app.h.do(get(letter, app.sess)))
	app.compare(t, "app-mail-letter/menu.json", app.h.do(get(letter, app.sess)))

	// A letter that came only as HTML (s-mailbox-11): the text stands beside
	// the notice and the way to the original.
	letters.Append(t, "INBOX", htmlLetter("Книжная ярмарка", "news@bookfair.example", "Сентябрьская рассылка: сорок новинок осени", "utf-8",
		"<html><body><p>Сорок новинок осени</p><ul><li><a href=\"https://bookfair.example/b/1182\">«Переплётчик»</a> — роман, 2026</li><li><a href=\"https://bookfair.example/b/1190\">«Как устроена типография»</a> — нон-фикшн</li></ul><p><a href=\"https://click.mailer.example/c/8f3a/all\">Смотреть все новинки</a></p><footer><p>Вы получили это письмо, потому что подписались на рассылку. <a href=\"https://click.mailer.example/u/8f3a\">Отписаться</a></p></footer></body></html>"),
		mockupDayAt(t, "2026-09-25 11:00"), imap.FlagSeen)
	page = decode[view.MailFolderPage](t, app.h.do(get("/app/mail/home/inbox", app.sess)))
	app.compare(t, "app-mail-letter/html.json", app.h.do(get(page.Rows[0].Href, app.sess)))

	// An unknown charset and a text cut by the ceiling (s-mailbox-8): both
	// are marks, with the original and the whole .eml still available. The
	// text part is what is shown — the HTML twin only makes «Show original»
	// stand (M-5) without the «shown as text» notice the frame does not
	// draw.
	letters.Append(t, "INBOX", "From: "+mimeWord("Відділ звітів")+" <reports@example.org>\r\nTo: mix@home.example\r\n"+
		"Subject: "+mimeWord("Звіт за тиждень")+"\r\nMIME-Version: 1.0\r\n"+
		"Content-Type: multipart/alternative; boundary=alt\r\n\r\n"+
		"--alt\r\nContent-Type: text/plain; charset=x-carrel-nowhere\r\n\r\n"+
		"Добрий день! Надсилаю звіт за тиждень — таблиця у вкладенні, підсумки в кінці листа. Текст іде далі, щоб сторінка показала обрізку.\r\n"+
		"--alt\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<html><body><p>Добрий день! Надсилаю звіт за тиждень.</p></body></html>\r\n--alt--\r\n",
		mockupDayAt(t, "2026-09-25 12:00"), imap.FlagSeen)
	page = decode[view.MailFolderPage](t, app.h.do(get("/app/mail/home/inbox", app.sess)))
	letter = page.Rows[0].Href
	app.h.cfg.MailboxMaxTextBytes = 96
	app.compare(t, "app-mail-letter/cut.json", app.h.do(get(letter, app.sess)))

	// The reply from the mailbox (s-mailbox-15), on a set of its own: Reply
	// all on a letter whose sender and copy are people of the books — the
	// tags carry their names and marks —, the mailbox's signature and the
	// quotation in the text, a file attached, a draft saved in Drafts, and
	// the size the mail server takes under the list.
	t.Run("reply", func(t *testing.T) {
		app := newMockupApp(t)
		seedMockupWhole(t, app)
		openSections(t, app)
		ownMailboxes(t, app, true)
		letters, _ := mailSection(t, app, imap.CapSet{imap.CapIMAP4rev2: {}})
		if rec := app.h.do(postForm("/app/settings/mailboxes/"+mailboxID(t, app, "home")+"/edit", app.sess, url.Values{
			"address": {"mix@home.example"}, "label": {"home"}, "colour": {"#a05a2c"},
			"signature": {"Михаил Енученко\nвёрстка и допечатная подготовка"},
		})); rec.Code != 303 {
			t.Fatalf("signature: %d %s", rec.Code, rec.Body)
		}
		letters.Append(t, "INBOX", "From: Анна Ковалёва <a.kovaleva@example.org>\r\nTo: mix@home.example\r\n"+
			"Cc: Артём Белов <a.belov@example.org>\r\nSubject: Вёрстка сборника: правки и встреча в четверг\r\n"+
			"Date: Fri, 25 Sep 2026 10:00:00 +0300\r\n\r\n"+
			"Михаил, добрый день!\r\n\r\nПрислала правки к третьей вёрстке — они в PDF, отмечены жёлтым. Главное:\r\n\r\n"+
			"- на с. 14 и 37 съехали подписи к иллюстрациям;\r\n- в оглавлении не тот номер у главы «Переплёт»;\r\n"+
			"- обложку оставляем, как на прошлой неделе.\r\n\r\n"+
			"В четверг в 11:00 жду вас в издательстве. Схема проезда — на сайте: https://slovo.example/contacts.\r\n",
			mockupDayAt(t, "2026-09-25 10:00"), imap.FlagSeen)
		// The books read: the people of the letter are named and marked by them.
		combined(t, app.h, app.sess, "/app/contacts", contactsPoll)
		page := decode[view.MailFolderPage](t, app.h.do(get("/app/mail/home/inbox", app.sess)))
		letterPage := decode[view.MailLetterPage](t, app.h.do(get(page.Rows[0].Href, app.sess)))
		reply := decode[view.MailSheet](t, app.h.do(get(letterPage.ReplyAll.Href, app.sess)))
		docs := url.Values{"a": {app.realAccount(t, "Documents")}, "c": {app.realPath(t, "Documents")}}
		attach := decode[view.MailAttachSheet](t, app.h.do(get("/app/mail/attach?"+url.Values{"what": {"file"}, "a": docs["a"], "c": docs["c"],
			"dir": {"Documents/carrel/attachments/2026-08"}, "path": {"Documents/carrel/attachments/2026-08/смета-подрядчик.pdf"}}.Encode(), app.sess)))
		if rec := app.h.do(postForm(actionHref(t, attach.Actions, "mail.attach.add"), app.sess, formFields(attach.Form))); rec.Code != 303 {
			t.Fatalf("attach: %d %s", rec.Code, rec.Body)
		}
		// Typed above the signature and the quotation, then saved as a draft.
		form := url.Values{"from": {string(formRow(reply.Form, "from").Value)}, "to": letterToValues(reply),
			"subject": {letterValue(reply, "subject")},
			"text":    {"Анна, спасибо! Подписи поправлю к пятнице, исправленная вёрстка во вложении. В четверг буду.\n\n" + letterValue(reply, "text")}}
		if cc := formRow(reply.Form, "cc"); cc != nil {
			for _, o := range cc.Options {
				form.Add("cc", o.Value)
			}
		}
		if rec := app.h.do(postForm("/app/mail/send?op=draft", app.sess, form)); rec.Code != 200 {
			t.Fatalf("draft: %d %s", rec.Code, rec.Body)
		}
		app.compare(t, "app-mail-reply/normal.json", app.h.do(get("/app/mail/compose", app.sess)))
	})

	// «Add to calendar» у вложения .ics (s-mailbox-9): что файл несёт,
	// календари на выбор и то, что ответа организатору не будет.
	t.Run("calendar", func(t *testing.T) {
		app := newMockupApp(t)
		seedMockupWhole(t, app)
		openSections(t, app)
		ownMailboxes(t, app, true)
		letters, _ := mailSection(t, app, imap.CapSet{imap.CapIMAP4rev2: {}})
		letters.Append(t, "INBOX", letterWithInvite(), mockupDayAt(t, "2026-09-25 10:00"), imap.FlagSeen)
		page := decode[view.MailFolderPage](t, app.h.do(get("/app/mail/home/inbox", app.sess)))
		letterPage := decode[view.MailLetterPage](t, app.h.do(get(page.Rows[0].Href, app.sess)))
		href := ""
		for _, row := range letterPage.Attachments.Rows {
			if h := attachmentAction(row, "mail.attach.calendar"); h != "" {
				href = h
			}
		}
		if href == "" {
			t.Fatal("the .ics has no «Add to calendar»")
		}
		app.compare(t, "app-mail-calendar/normal.json", app.h.do(get(href, app.sess)))
	})

	// «Save to files» у вложения (s-mailbox-10): хранилища и папки, имя по
	// правилу S-20 и подсказка о занятом имени.
	t.Run("files", func(t *testing.T) {
		app := newMockupApp(t)
		seedMockupWhole(t, app)
		openSections(t, app)
		ownMailboxes(t, app, true)
		letters, _ := mailSection(t, app, imap.CapSet{imap.CapIMAP4rev2: {}})
		letters.Append(t, "INBOX", letterWithFile(), mockupDayAt(t, "2026-09-24 10:00"), imap.FlagSeen)
		page := decode[view.MailFolderPage](t, app.h.do(get("/app/mail/home/inbox", app.sess)))
		letterPage := decode[view.MailLetterPage](t, app.h.do(get(page.Rows[0].Href, app.sess)))
		href := attachmentAction(letterPage.Attachments.Rows[0], "mail.attach.files")
		if href == "" {
			t.Fatal("the file has no «Save to files»")
		}
		// Into the file server's storage, under the folders the frame draws
		// in its order: two folders, and «Сборник» in the second. The name
		// the rule gives the file is taken there: the sheet numbers it and
		// says why.
		sftp := app.servers["sftpgo · vps"]
		root := app.realPath(t, "files")
		sftp.RemoveFolder(root + "Documents/")
		sftp.RemoveFolder(root + "Public/")
		sftp.SeedFolder(root + "Стройка/")
		sftp.SeedFolder(root + "Шрифты/Сборник/")
		var find func(nodes []view.FileTreeNode, label string) string
		find = func(nodes []view.FileTreeNode, label string) string {
			for _, n := range nodes {
				if n.Label == label {
					return n.ID
				}
				if id := find(n.Children, label); id != "" {
					return id
				}
			}
			return ""
		}
		// The file server's storage by its own address: the folder of
		// attachments the set uses is gone with the folders above.
		key, _ := app.sess.DataKey()
		blob, _ := app.h.users.Catalog(app.sess.AccountID(), key)
		storage := ""
		for _, c := range blob.Connections {
			if connLabelOf(c) == "sftpgo · vps" {
				storage = c.ID + "/" + url.PathEscape(root)
			}
		}
		if storage == "" {
			t.Fatalf("no file server among the connections: %+v", blob.Connections)
		}
		// Down the tree: the storage, then «Издательство», then «Сборник».
		at := storage
		for _, label := range []string{"Шрифты", "Сборник"} {
			asked := decode[view.MailFilesSheet](t, app.h.do(get(href+"?to="+url.QueryEscape(at), app.sess)))
			if at = find(asked.Tree.Nodes, label); at == "" {
				t.Fatalf("no %s under %s: %+v", label, at, asked.Tree.Nodes)
			}
		}
		here := href + "?to=" + url.QueryEscape(at)
		chosen := decode[view.MailFilesSheet](t, app.h.do(get(here, app.sess)))
		sftp.SeedFile(root+"Шрифты/Сборник/"+string(formRow(chosen.Form, "name").Value), "%PDF-1.4")
		app.compare(t, "app-mail-files/normal.json", app.h.do(get(here, app.sess)))
	})

	// «Delete forever» в корзине (s-mailbox-30): цена и путь унести копию.
	t.Run("delete", func(t *testing.T) {
		app := newMockupApp(t)
		seedMockupWhole(t, app)
		openSections(t, app)
		ownMailboxes(t, app, true)
		letters, _ := mailSection(t, app, imap.CapSet{imap.CapIMAP4rev2: {}})
		for i, who := range []string{"Пётр Смирнов", "Артём Белов", "Вера Лебедева"} {
			letters.Append(t, "Trash", "From: "+who+" <who"+string(rune('a'+i))+"@example.org>\r\nSubject: Удалённое "+string(rune('1'+i))+"\r\n"+
				"Content-Type: text/plain; charset=utf-8\r\n\r\nТекст.\r\n", mockupDayAt(t, "2026-09-2"+string(rune('0'+i))+" 10:00"))
		}
		page := decode[view.MailFolderPage](t, app.h.do(get("/app/mail/home/Trash", app.sess)))
		if len(page.Rows) != 3 {
			t.Fatalf("Trash rows = %+v", page.Rows)
		}
		q := url.Values{"mailbox": {"home"}, "folder": {"Trash"}}
		for _, r := range page.Rows {
			q.Add("letter", strings.TrimPrefix(r.Href, "/app/mail/home/Trash/"))
		}
		app.compare(t, "app-mail-delete/normal.json", app.h.do(get("/app/mail/delete?"+q.Encode(), app.sess)))
	})

	// «Delete» без корзины (s-mailbox-31): прямые слова, что письмо пропадёт.
	t.Run("notrash", func(t *testing.T) {
		app := newMockupApp(t)
		seedMockupWhole(t, app)
		openSections(t, app)
		ownMailboxes(t, app, true)
		_, _ = mailSection(t, app, imap.CapSet{imap.CapIMAP4rev2: {}})
		editBlob(t, app.h, app.sess, func(b *sealed.Blob) {
			for i := range b.Mailboxes {
				if b.Mailboxes[i].Label == "home" {
					b.Mailboxes[i].Folders.Trash = ""
				}
			}
		})
		page := decode[view.MailFolderPage](t, app.h.do(get("/app/mail/home/inbox", app.sess)))
		q := url.Values{"mailbox": {"home"}, "folder": {"inbox"}, "letter": {strings.TrimPrefix(page.Rows[0].Href, "/app/mail/home/inbox/")}}
		app.compare(t, "app-mail-delete/notrash.json", app.h.do(get("/app/mail/delete?"+q.Encode(), app.sess)))
	})

	// A server without MOVE and UIDPLUS (s-mailbox-5): the two moved to
	// «Стройка» stay struck through.
	t.Run("struck", func(t *testing.T) {
		app := newMockupApp(t)
		seedMockupWhole(t, app)
		openSections(t, app)
		ownMailboxes(t, app, true)
		_, _ = mailSection(t, app, imap.CapSet{imap.CapIMAP4rev1: {}})
		page := decode[view.MailFolderPage](t, app.h.do(get("/app/mail/home/inbox", app.sess)))
		form := url.Values{"letter": {page.Rows[0].UID, page.Rows[1].UID}, "to": {"Стройка"}}
		app.compare(t, "app-mail-folder/struck.json", app.h.do(postForm("/app/mail/home/inbox?op=move", app.sess, form)))

		// «Clean up Inbox now» opens the sheet of confirmation
		// (записка Typecase 251; s-mailbox-31), and the sheet's button
		// expunges the folder.
		app.compare(t, "app-mail-clean/normal.json", app.h.do(get("/app/mail/clean?mailbox=home&folder=inbox", app.sess)))
		if rec := app.h.do(postForm("/app/mail/clean?mailbox=home&folder=inbox", app.sess, url.Values{})); rec.Code != 303 {
			t.Fatalf("clean up: %d %s", rec.Code, rec.Body)
		}
		page = decode[view.MailFolderPage](t, app.h.do(get("/app/mail/home/inbox", app.sess)))
		for _, row := range page.Rows {
			if row.Done {
				t.Errorf("letter %s is still struck through after the clean-up", row.UID)
			}
		}
	})

	// Поиск с почтой (M-6; s-mailbox-14): сегмент Mail со счётом, папки
	// ящиков среди источников — home · Inbox, Sent, Archive и office · Inbox,
	// Archive не ответил, а Sent у office нет, — и строка о том, что сервер
	// office ищет только заголовки. Набор — пяти коллекций кадра: контакты,
	// «Личный», «Дела», «Записи» и файлы, письма в двух ящиках.
	t.Run("search", func(t *testing.T) {
		app := newMockupApp(t)
		seedMockupWhole(t, app)
		openSections(t, app)
		ownMailboxes(t, app, true)
		// The set's lists hold no «смета», and the frame s-mailbox-14 draws
		// one record of every kind found by it: the contact of the frame's
		// «Смета-Проект», its event, its task and its note are put in place
		// for the search and no longer, as s-find-1's records are (note 114;
		// the owner's decision of 11.12.2026).
		defer seedSearchSmeta(t, app)()
		app.h.cfg.ProgressSourceTimeout = 8 * time.Second

		// Both mailboxes on their own servers in memory: home's with the two
		// letters of its inbox and the one of its Sent, office's with one in
		// its inbox and an archive that stops answering.
		home := mailboxtest.Start(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{
			"Sent": nil, "Drafts": nil, "Trash": nil, "Архив": nil, "Junk": nil,
		}, false)
		office := mailboxtest.Start(t, "m.yenuchenko@office.example", "secret", map[string][]imap.MailboxAttr{
			"Архив": nil, "Drafts": nil, "Trash": nil,
		}, false)
		office.RefuseSMTP(true) // reading works, sending does not (s-mailbox-25)
		p := app.h.srv.MailProber()
		p.Dial = func(ctx context.Context, host string, port int, implicitTLS bool, pin string) (net.Conn, error) {
			switch {
			case strings.HasSuffix(host, "home.example"):
				return home.Dial(ctx, host, port, implicitTLS, pin)
			case strings.HasSuffix(host, "office.example"):
				return office.Dial(ctx, host, port, implicitTLS, pin)
			}
			return nil, fmt.Errorf("no mail server %s", host)
		}
		p.SRV = func(_ context.Context, service, domain string) ([]*net.SRV, error) {
			port := map[string]int{"imaps": 993, "submissions": 465}[service]
			if port == 0 || domain != "home.example" && domain != "office.example" {
				return nil, fmt.Errorf("no such host")
			}
			return []*net.SRV{{Target: "mail." + domain + ".", Port: uint16(port)}}, nil
		}
		p.Fetch = func(context.Context, string) ([]byte, error) { return nil, fmt.Errorf("404 Not Found") }
		for _, f := range []url.Values{
			{"address": {"mix@home.example"}, "label": {"home"}, "colour": {"#a05a2c"}, "password": {"secret"}},
			{"address": {"m.yenuchenko@office.example"}, "label": {"office"}, "colour": {"#3f6e8c"}, "password": {"secret"}},
		} {
			if rec := app.h.do(postForm("/app/settings/mailboxes/new", app.sess, f)); rec.Code != 303 && rec.Code != 200 {
				t.Fatalf("connect %s: %d %s", f.Get("label"), rec.Code, rec.Body)
			}
		}
		// The memory server keeps no SPECIAL-USE attributes: the roles are
		// chosen as a person would. office has no Sent — the frame draws its
		// row switched off.
		if rec := app.h.do(postForm("/app/settings/mailboxes/"+mailboxID(t, app, "home")+"/folders", app.sess,
			url.Values{"sent": {"Sent"}, "archive": {"Архив"}})); rec.Code != 303 {
			t.Fatalf("home's folders: %d", rec.Code)
		}
		if rec := app.h.do(postForm("/app/settings/mailboxes/"+mailboxID(t, app, "office")+"/folders", app.sess,
			url.Values{"archive": {"Архив"}})); rec.Code != 303 {
			t.Fatalf("office's folders: %d", rec.Code)
		}

		// The letters of the frame: home's inbox twice, its Sent once, office's
		// inbox once. The one from Анна holds the word in its text, and office's
		// searches its headers only: the line under the results says so.
		home.Append(t, "INBOX", "From: Анна Ковалёва <a.kovaleva@example.org>\r\nTo: mix@home.example\r\n"+
			"Subject: Вёрстка сборника: правки и встреча в четверг\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n"+
			"Прислала правки к третьей вёрстке. Смета по печати — во вложении, обсудим в четверг.\r\n",
			mockupDayAt(t, "2026-09-24 10:12"), imap.FlagSeen)
		home.Append(t, "INBOX", "From: Пётр Смирнов <petr@example.org>\r\nTo: mix@home.example\r\n"+
			"Subject: Смета по второму этапу\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n"+
			"Во вложении смета, кровлю пересчитал по новым ценам.\r\n",
			mockupDayAt(t, "2026-09-24 08:47"), imap.FlagSeen)
		home.Append(t, "Sent", "From: mix@home.example\r\nTo: Пётр Смирнов <petr@example.org>\r\n"+
			"Subject: Re: Смета подрядчика\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nОтправил.\r\n",
			mockupDayAt(t, "2026-08-12 10:40"), imap.FlagSeen)
		office.Append(t, "INBOX", "From: Бухгалтерия <buh@example.org>\r\nTo: m.yenuchenko@office.example\r\n"+
			"Subject: Смета на ремонт офиса — сводная\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nСводная.\r\n",
			mockupDayAt(t, "2026-07-03 12:00"), imap.FlagSeen)
		editBlob(t, app.h, app.sess, func(b *sealed.Blob) {
			for i := range b.Mailboxes {
				if b.Mailboxes[i].Label == "office" {
					b.Mailboxes[i].HeadersOnly = true
				}
			}
		})
		// office's archive stops answering: its source is the one that failed
		// (the frame: «office · Archive» with the mark of an error).
		office.RemoveFolder(t, "Архив")

		// The task and the two files of the frame, and only the five
		// collections its rail lists.
		app.servers["nextcloud"].Seed(app.realPath(t, "dela")+"fixture-smeta.ics",
			"BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Carrel set//EN\r\nBEGIN:VTODO\r\nUID:fixture-smeta\r\n"+
				"DTSTAMP:20260801T000000Z\r\nSUMMARY:Смета на второй этап — согласовать\r\nDUE;VALUE=DATE:20260930\r\n"+
				"PERCENT-COMPLETE:0\r\nEND:VTODO\r\nEND:VCALENDAR\r\n")
		files := app.servers["sftpgo · vps"]
		for _, f := range []struct {
			name string
			size int64
			at   string
		}{
			{"смета-подрядчик.pdf", 4404019, "2026-08-12 10:40"},
			{"2026-09-24 Смета по второму этапу — смета-2.xlsx", 1153434, "2026-09-24 09:02"},
		} {
			path := davtest.FileRoot + "Documents/" + f.name
			files.SeedFile(path, "%PDF-1.4")
			files.Grow(path, f.size)
			files.SetModified(path, mockupDayAt(t, f.at))
		}
		key, _ := app.sess.DataKey()
		blob, _ := app.h.users.Catalog(app.sess.AccountID(), key)
		var sftpID string
		for _, c := range blob.Collections {
			if conn, ok := blob.Connection(c.AccountID); ok && connLabelOf(conn) == "sftpgo · vps" {
				sftpID = c.AccountID
			}
		}
		if sftpID == "" {
			t.Fatal("no file server among the connections")
		}
		wanted := map[view.Kind]string{
			view.KindContact: app.realPath(t, "kontakty"),
			view.KindEvent:   app.realPath(t, "lichnyj"),
			view.KindTask:    app.realPath(t, "dela"),
			view.KindNote:    app.realPath(t, "zapisi"),
			view.KindFile:    davtest.FileRoot,
		}
		editBlob(t, app.h, app.sess, func(b *sealed.Blob) {
			var picks []sealed.Selection
			for _, p := range b.Selected {
				path, ok := wanted[p.Kind]
				if !ok || p.Path != path {
					continue
				}
				if p.Kind == view.KindFile && p.AccountID != sftpID {
					continue
				}
				picks = append(picks, p)
			}
			b.Selected = picks
		})

		// The mailboxes read once, as a person would have them before
		// searching: the nav's Mail count is the unread letters of the inboxes
		// this session has read (M-4), and the frame draws it.
		for _, box := range []string{"home", "office"} {
			if rec := app.h.do(get("/app/mail/"+box+"/inbox", app.sess)); rec.Code != 200 {
				t.Fatalf("%s's inbox: %d %s", box, rec.Code, rec.Body)
			}
		}

		page := decode[view.SearchPage](t, app.h.do(get("/app/search?q="+url.QueryEscape("смета")+"&again=1", app.sess)))
		if page.Poll.TaskID == "" {
			t.Fatalf("the search asked nobody: %+v", page.Poll)
		}
		waitPoll(t, app.h, app.sess, page.Poll.TaskID, nil)
		app.compare(t, "app-search/mail.json", app.h.do(get("/app/search?q="+url.QueryEscape("смета"), app.sess)))
	})

	// Хронология человека с письмами (M-6; s-mailbox-21): письма home, где
	// стоят адреса Анны Ковалёвой, — во входящих, отправленных и архиве; у
	// office папки не прочитаны и он не отвечает — в рейле одна его строка,
	// в отказе. Сегмент Mail считает письма, «Write a letter» в шапке.
	t.Run("timeline", func(t *testing.T) {
		app := newMockupApp(t)
		seedMockupWhole(t, app)
		openSections(t, app)
		ownMailboxes(t, app, true)
		letters, _ := mailSection(t, app, imap.CapSet{imap.CapIMAP4rev2: {}})
		// office is slow to answer: its dial waits out the source's timeout,
		// so it is a source that did not answer in 8 s, as the frame draws
		// (s-mailbox-21), not one that refused.
		p := app.h.srv.MailProber()
		dial := p.Dial
		p.Dial = func(ctx context.Context, host string, port int, implicitTLS bool, pin string) (net.Conn, error) {
			if strings.HasSuffix(host, "office.example") {
				<-ctx.Done()
				return nil, ctx.Err()
			}
			return dial(ctx, host, port, implicitTLS, pin)
		}
		// office has no Sent: the rail draws one row for it, and the mailbox
		// never read its folders — it does not answer.
		editBlob(t, app.h, app.sess, func(b *sealed.Blob) {
			for i := range b.Mailboxes {
				if b.Mailboxes[i].Label == "office" {
					b.Mailboxes[i].Folders.Sent = ""
				}
			}
		})
		// The letters that name Анна — by an address of her card, in FROM,
		// TO or CC.
		letters.Append(t, "INBOX", "From: Анна Ковалёва <a.kovaleva@example.org>\r\nTo: mix@home.example\r\n"+
			"Subject: Вёрстка сборника: правки и встреча в четверг\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n"+
			"Прислала правки к третьей вёрстке.\r\n", mockupDayAt(t, "2026-09-24 10:12"), imap.FlagSeen)
		letters.Append(t, "INBOX", "From: Типография <print@example.org>\r\nTo: mix@home.example\r\n"+
			"Cc: Анна Ковалёва <a.kovaleva@example.org>\r\nSubject: Тираж: сроки печати\r\n"+
			"Content-Type: text/plain; charset=utf-8\r\n\r\nТираж выйдет к пятнице.\r\n", mockupDayAt(t, "2026-09-18 09:00"), imap.FlagSeen)
		letters.Append(t, "Sent", "From: mix@home.example\r\nTo: Анна Ковалёва <a.kovaleva@example.org>\r\n"+
			"Subject: Re: Вёрстка сборника\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nСогласовано.\r\n",
			mockupDayAt(t, "2026-09-22 11:00"), imap.FlagSeen)
		letters.Append(t, "Sent", "From: mix@home.example\r\nTo: anna.kovaleva@slovo.example\r\n"+
			"Subject: Re: Обложка: два варианта\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nБерём второй.\r\n",
			mockupDayAt(t, "2026-08-01 10:00"), imap.FlagSeen)
		letters.Append(t, "Архив", "From: Анна Ковалёва <a.kovaleva@example.org>\r\nTo: mix@home.example\r\n"+
			"Subject: Обложка: два варианта\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nДва варианта во вложении.\r\n",
			mockupDayAt(t, "2026-08-03 12:00"), imap.FlagSeen)

		card := app.listPath(t, "contacts", "kontakty") + "/4f2b-9c31-a0e7"
		first := decode[view.ContactTimelinePage](t, app.h.do(get(card+"/timeline?again=1", app.sess)))
		if first.Poll.TaskID == "" {
			t.Fatal("the timeline gathered nothing")
		}
		waitPoll(t, app.h, app.sess, first.Poll.TaskID, nil)
		app.compare(t, "app-contact-timeline/mail.json", app.h.do(get(card+"/timeline", app.sess)))
	})
}

// seedSearchSmeta puts in place the records s-mailbox-14 draws found by
// «смета» besides the set's task and files (note 114: the frame's records
// of the search alone, so the lists of the other frames do not draw them):
// the contact of «Смета-Проект», the event of the discussion and the note
// on the estimate. It returns what takes them away.
func seedSearchSmeta(t *testing.T, app *mockupApp) func() {
	t.Helper()
	recs := []struct {
		account, slug, uid, ext, body string
	}{
		{"nextcloud", "kontakty", "s14-smeta", ".vcf", "BEGIN:VCARD\nVERSION:3.0\nUID:s14-smeta\nFN:Пётр Смирнов\nN:Смирнов;Пётр;;;\nEMAIL;TYPE=work:p.smirnov@example.org\nTEL;TYPE=cell:+79163304127\nORG:Смета-Проект\nEND:VCARD\n"},
		{"nextcloud", "lichnyj", "s14-event", ".ics", "BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:-//Carrel set//EN\nBEGIN:VEVENT\nUID:s14-event\nDTSTAMP:20260801T000000Z\nSUMMARY:Смета подрядчика: обсуждение\nDTSTART;TZID=Europe/Moscow:20260812T150000\nDTEND;TZID=Europe/Moscow:20260812T160000\nLOCATION:Zoom\nEND:VEVENT\nEND:VCALENDAR\n"},
		{"nextcloud", "zapisi", "s14-note", ".ics", "BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:-//Carrel set//EN\nBEGIN:VJOURNAL\nUID:s14-note\nDTSTAMP:20260810T100000Z\nDTSTART;VALUE=DATE:20260810\nSUMMARY:Смета на ремонт офиса\nDESCRIPTION:Договорились пересчитать смету к пятнице; нужны новые цены на кровлю. Смета старая — считаем заново.\nEND:VJOURNAL\nEND:VCALENDAR\n"},
	}
	var undo []func()
	for _, r := range recs {
		srv := app.servers[r.account]
		p := app.realPath(t, r.slug) + r.uid + r.ext
		srv.Seed(p, r.body)
		undo = append(undo, func() { srv.Unseed(p) })
	}
	return func() {
		for _, u := range undo {
			u()
		}
	}
}
