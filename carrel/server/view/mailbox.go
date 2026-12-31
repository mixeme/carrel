package view

// MailboxPage — диалог своего почтового ящика (carrel-mailbox.md M-3): его
// подключение (s-mailbox-22, -23), итог подключения, когда чтение работает,
// а отправка нет (-25), и правка (-27). Диалог стоит в главной зоне один,
// без страницы под ним.
type MailboxPage struct {
	Shell
	// Shell.Title — «Connect a mailbox» (-22, -25); у правки — подпись
	// ящика, «home» (-27)
	//
	// Subtitle — «Read it and write from it over IMAP and SMTP. Letters stay
	// on your mail server.» (-22); у итога — «office ·
	// m.yenuchenko@office.example» (-25); у правки — «‹mix@home.example› ·
	// mailbox», адрес моноширинно (-27)
	Subtitle Runs `json:"subtitle"`
	// Form — поля: Email address, Label, Colour, App password или Password,
	// узлы и порты руками (?servers=manual); у правки — Label, Colour, Name
	// in From, Signature, автосохранение черновика, Password. nil — итог
	// подключения: формы нет
	Form *Form `json:"form"`
	// Provider — что узнанный по домену провайдер требует, до поля пароля:
	// «Yandex lets mail programs in with an **app password**…» (-22); пусто
	// — провайдер не узнан. Closed — вход по паролю закрыт: Provider —
	// «**This mailbox cannot be connected.** …» тревогой после адреса,
	// пароля нет, Connect выключен (-23)
	Provider Runs `json:"provider"`
	Closed   bool `json:"closed"`
	// Servers — рубрика Servers: найденные или хранимые серверы и «Enter
	// servers by hand»; у серверов руками (второй набор формы, Legend
	// «Servers», s-mailbox-34) — Rule и «Find servers by the address»; nil —
	// их ещё не искали
	Servers *MailServers `json:"servers"`
	// Escrow — «**Key escrow is on:** the administrator can open this
	// password too — and through a mailbox, reset your other passwords.»
	// тревогой в конце формы, пока депонирование действует (S-29.2); пусто —
	// не действует
	Escrow Runs `json:"escrow"`
	// Saved — итог подключения: «**Saved. Reading works, sending does
	// not:** the server refused the password for sending.» (-25); пусто — диалог
	Saved Runs `json:"saved"`
	// Trace — «What was tried»: след подключения (-25) или Test only; nil —
	// проверки не было
	Trace *DiagnosticTrace `json:"trace"`
	// TraceNote — строка под следом: что делать (-25); пусто — нечего
	TraceNote Text `json:"traceNote"`
	// Actions — Connect · Test only · Cancel (-22); у правки Save · Test
	// only · Cancel (-27); у итога Done · Enter servers by hand · Change the
	// password (-25)
	Actions []Action `json:"actions"`
}

// MailServers — серверы ящика в рубрике Servers (s-mailbox-22, -27).
type MailServers struct {
	// Badges — «found» у найденных при подключении (-22); у хранимых пусто
	Badges []Badge          `json:"badges"`
	Lines  []MailServerLine `json:"lines"`
	// From — откуда они: «from autoconfig.yandex.ru» (-22), «found by SRV»
	// (-27), «typed by hand»
	From Text `json:"from"`
	// Manual — «Enter servers by hand»: тот же диалог с узлами и портами
	// (?servers=manual); у серверов руками — «Find servers by the address»
	// обратно (s-mailbox-34)
	Manual Action `json:"manual"`
	// Rule — строка под серверами руками: «993 and 465 use TLS from the
	// start; 143 and 587 turn to it by STARTTLS. Carrel does not connect
	// without TLS.» (s-mailbox-34); у найденных пусто
	Rule Text `json:"rule,omitempty"`
}

// MailServerLine — сервер одной строкой: «IMAP imap.yandex.ru:993 TLS».
type MailServerLine struct {
	Role     Text `json:"role"`     // IMAP · SMTP
	Address  Text `json:"address"`  // узел:порт
	Security Text `json:"security"` // TLS · STARTTLS
}

// MailboxFoldersPage — вопрос о специальных папках, которых сервер не
// назвал (s-mailbox-24): спрашивается один раз после подключения, как папка
// вложений; потом меняется кнопкой Change в таблице карточки ящика.
type MailboxFoldersPage struct {
	Shell
	// Shell.Title — «Which folders are these?»; у Change одной роли —
	// «Which folder is the archive?» (s-mailbox-37)
	// Subtitle — «home did not say where it keeps its archive and spam.»; у
	// Change одной роли — что сейчас и откуда: «home: now Архив, you chose
	// it.», «… announced by the server.», «home: no folder now.»
	Subtitle Text `json:"subtitle"`
	// Form — выбор папки на роль (archive, spam…; «None» среди вариантов),
	// под каждым «Suggested by the name.», если вариант предложен по имени;
	// отметка «The server puts a copy of sent letters into Sent itself»
	// (sentCopy); Save · Skip, у Change одной роли — Save · Cancel
	Form Form `json:"form"`
}

// MailboxCard — свой ящик на экране подключений, рубрикой Mailboxes между
// DAV-серверами и подписками (s-mailbox-26); с выключенной на экземпляре
// почтой — только Remove (-28).
type MailboxCard struct {
	ID     string `json:"id"` // «home» — {mailbox} его адресов
	Label  Text   `json:"label"`
	Colour Colour `json:"colour"`
	// Address · IMAP · SMTP · Limit — строка адреса: «mix@home.example ·
	// IMAP mail.home.example:993 · SMTP mail.home.example:465 · up to 25
	// MB»; Limit пусто — сервер SIZE не назвал
	Address Text `json:"address"`
	IMAP    Text `json:"imap"`
	SMTP    Text `json:"smtp"`
	Limit   Text `json:"limit"`
	// Answered — когда ящик ответил сеансу последним, после слов экрана
	// «last answer»; пусто — сеанс его ещё не спрашивал
	Answered When `json:"answered"`
	// SendRefused — отправка с ящика не работает: бейдж «sending does not
	// work», карточка тревожная, «reading works» в строке адреса, Test again
	// (-26, office)
	SendRefused bool `json:"sendRefused"`
	// Trace — ответ SMTP при последней проверке у отказавшей отправки; nil у
	// прочих
	Trace *DiagnosticTrace `json:"trace"`
	// Note — следствие отказа для листа письма: «In «From» it stays off
	// until Test passes.»; у прочих пусто
	Note Text `json:"note"`
	// Off — почта ящиков выключена на экземпляре: «not used while mail is
	// off» в строке адреса (-28); пусто — включена
	Off      Text         `json:"off"`
	Password *SecretField `json:"password"` // Show password; nil, пока почта выключена
	// Folders — роли специальных папок: Sent, Drafts, Archive, Spam, Trash;
	// пусто, пока почта выключена
	Folders []MailFolderRow `json:"folders"`
	// KeepsSent — стоит отметка в подвале карточки «The server puts a copy
	// of sent letters into Sent itself»; SentToggle — её нажатие (POST
	// …/{mailbox}/sentcopy), подпись — слова отметки; nil, пока почта
	// выключена
	KeepsSent  bool    `json:"keepsSent"`
	SentToggle *Action `json:"sentToggle"`
	// Actions — Test · Test again · Edit · Disconnect; с выключенной почтой
	// — Remove
	Actions []Action `json:"actions"`
}

// MailFolderRow — роль специальной папки ящика строкой таблицы (-26).
type MailFolderRow struct {
	Role   MailRole `json:"role"`
	Label  Text     `json:"label"`  // «Sent», «Spam»
	Folder Text     `json:"folder"` // папка на сервере, «Архив»; пусто — нет
	How    Text     `json:"how"`    // «announced by the server», «you chose it», «suggested by the name»
	Change Action   `json:"change"`
}

// MailRole — роль специальной папки (RFC 6154).
type MailRole string

const (
	MailSent    MailRole = "sent"
	MailDrafts  MailRole = "drafts"
	MailArchive MailRole = "archive"
	MailJunk    MailRole = "junk"
	MailTrash   MailRole = "trash"
)

// MailFolderPage — папка своего ящика (carrel-mailbox.md M-5;
// s-mailbox-1…5), /app/mail/{mailbox}/{folder…}; без единого ящика — раздел
// Mail, /app/mail (s-mailbox-2). Рейл — Rail.Mailboxes. Список плоский, без
// цепочек; страница — CARREL_MAILBOX_PAGE писем новыми сверху, «Show 50
// more» раскрывает дальше адресом (?shown=). Поля Filter у папки нет: найти
// письмо — общий поиск.
type MailFolderPage struct {
	Shell
	// Shell.Title — имя папки: у специальной — роль словами экрана, «Inbox»,
	// «Drafts», «Sent», «Archive», «Spam», «Trash»; у прочей — имя с
	// сервера, «Стройка». Без ящика — «Mail» (s-mailbox-2)
	//
	// Subtitle — строка под именем: «home · ‹mix@home.example› · 1 284
	// letters · 12 unread · newest first», адрес моноширинно; без ящика —
	// «No mailbox connected yet»
	Subtitle Runs `json:"subtitle"`
	// Write — «Write» в шапке; nil — без ящика (s-mailbox-2)
	Write *Action `json:"write"`
	// Menu — «⋯» папки в шапке (s-mailbox-40, -43): New folder внутри этой,
	// Download as .zip, Rename folder, Delete folder последним; у системной
	// папки Rename, Move и Delete выключены с причиной. Add to album кадры
	// рисуют тоже, но сервер его не присылает, пока нет продукта альбомов.
	// nil — не папка: без ящика (s-mailbox-2) или папка не прочитана
	Menu []MenuItem `json:"menu"`
	// Rows — письма страницы, новыми сверху
	Rows []MailRow `json:"rows"`
	// More — «Show 50 more» под списком: та же папка на страницу длиннее
	// (GET ?shown=100), адрес помнит, докуда она раскрыта; nil — показано всё
	More *Action `json:"more"`
	// Empty — без ящика (s-mailbox-2): что такое почта ящика и Connect a
	// mailbox; у пустой папки — что в ней нет писем; nil — письма есть
	Empty *Notice `json:"empty"`
	// NotRead — ящик не ответил: строк и полосы нет, почему — в Notices и
	// у ящика в рейле
	NotRead bool `json:"notRead"`
	// Select — форма выбора (s-mailbox-3): POST на адрес папки со скрытым
	// _csrf; Target — main, а Select — адрес папки с «shown» и без letter:
	// его спрашивает живой слой сменой отметки и ставит ответ в main
	// (записка Typecase 292). Галка строки — поле SelectField со значением
	// MailRow.UID; кнопки полосы выбора — её кнопки (Action.Submits,
	// операция — в адресе; Plain: их ответ — редирект 303, не фрагмент).
	// Без сценариев полоса стоит всегда. Actions — «Select all» (только со
	// сценарием, Pick all) и «Clear selection» (Pick none), пока выбрано
	// адресом; Href — для работы без сценария
	Select      *Form  `json:"select"`
	SelectField string `json:"selectField"`
	// Selected и SelectedSize — сколько писем выбрано и их объём, «3
	// selected», «6.8 MB»
	Selected     int  `json:"selected"`
	SelectedSize Size `json:"selectedSize"`
	// Actions — действия над выбором в порядке кадра: Read, Unread,
	// Important, Move to, Archive, Spam, Trash (mail.read, mail.unread,
	// mail.flag, mail.move, mail.archive, mail.spam, mail.trash). Нет
	// специальной папки у ящика — нет и её кнопки (M-3). Move to — меню
	// Arrow: папки этого ящика, кроме открытой и тех, у которых своя кнопка
	// (s-mailbox-4), каждая — кнопка формы выбора с полем to
	Actions []Action `json:"actions"`
	// MoveNote — последняя строка меню Move to: «Folders are made and
	// renamed where the mailbox lives» (s-mailbox-4)
	MoveNote Text `json:"moveNote"`
}

// MailRow — письмо строкой папки (s-mailbox-1): отправитель, тема с началом
// текста, скрепка, размер, дата прихода.
type MailRow struct {
	// UID — номер письма в папке (IMAP UID): значение галки в форме выбора
	UID string `json:"uid"`
	// Href — письмо; пусто, пока письма не открываются
	Href  string `json:"href"`
	From  Text   `json:"from"`  // имя отправителя, без имени — адрес
	Topic Text   `json:"topic"` // тема как есть
	// Start — начало текста: без цитат и подписи, пробелы одним, «…», где
	// текст идёт дальше
	Start    Text `json:"start"`
	Attached int  `json:"attached"` // вложений: скрепка и её подсказка
	Size     Size `json:"size"`
	Date     When `json:"date"` // приход числами: «2026-09-24 10:12»
	// Unread — непрочитанное, выделено начертанием; Important — флажок
	// «важное» (\Flagged)
	Unread    bool `json:"unread"`
	Important bool `json:"important"`
	// Flag — нажатие флажка строки: «Mark as important» или «Important» —
	// POST op=flag или op=unflag с этим письмом, сразу, без выбора
	Flag     Action `json:"flag"`
	Selected bool   `json:"selected"`
	// Done — письмо скопировано в другую папку и помечено к удалению на
	// сервере, который не умеет удалить только его (без UIDPLUS):
	// зачёркнуто, пока ящик не вычистит почтовая программа (s-mailbox-5)
	Done bool `json:"done"`
}

// MailRailBox — ящик в рейле раздела Mail (s-mailbox-1): подпись с меткой
// цвета, под ней папки. Не ответивший — без папок: Failed коротко у
// подписи, Why — подсказкой, Retry под ней (S-21: состояние источника, а не
// ошибка экрана).
type MailRailBox struct {
	ID      string           `json:"id"`
	Label   Text             `json:"label"`
	Colour  Colour           `json:"colour"`
	Folders []MailRailFolder `json:"folders"`
	// Failed — «no reply · 8 s»; пусто — ответил
	Failed Text `json:"failed,omitempty"`
	// Why — «mail.office.example:993 did not answer in 8 s. Other
	// mailboxes and the rest of Carrel work.»
	Why   Text    `json:"why,omitempty"`
	Retry *Action `json:"retry"`
}

// MailRailFolder — папка в рейле: специальные — значком роли и первыми, в
// постоянном порядке Inbox, Drafts, Sent, Archive, Spam, Trash; остальные —
// i-file, по имени с сервера. Action.On — открытая.
type MailRailFolder struct {
	Action
	Unread *int `json:"unread"` // непрочитанных; nil — счёт не прочитан или ноль
}

// MailLetterPage — письмо своего ящика (carrel-mailbox.md M-5; s-mailbox-6…8),
// /app/mail/{mailbox}/{folder}/{uid}. Читается как заметка (C-6.9): строки
// From, To, Cc, Date над документом, текст блоками, справа — отправитель,
// «Shown as» с оригиналом и источник. Шапка — «← Inbox» первым и соседи ↑↓
// (решение владельца 30.09.2026); Reply и Forward открывают существующий лист
// отправки, выбор From своего ящика и копия в Sent — шаг 4.
type MailLetterPage struct {
	Shell
	// Shell.Title — тема письма; без темы — «(no topic)»
	//
	// Subtitle — «home · Inbox · 2026-09-24 10:12», адрес моноширинно, дата
	// прихода
	Subtitle Runs `json:"subtitle"`
	// Shell.Back — «← Inbox» первым в шапке: к списку папки на том же месте
	//
	// Prev и Next — соседи письма в папке (письма помоложе и постарше), в
	// конце шапки, выключены, когда соседа нет
	// Neighbours — соседи письма в папке для строки метки шапки
	// (s-mailbox-6: Drop «N of M», как у карточек, записка Typecase 258);
	// nil — папка не прочитана или в ней одно письмо
	Neighbours *Neighbours `json:"neighbours"`
	// Prev и Next — стрелки «новее/старше» в конце шапки (s-mailbox-6);
	// вариант В2 карточки их не рисует, кадр письма рисует
	Prev *Action `json:"prev"`
	Next *Action `json:"next"`
	// Reply, ReplyAll и Forward открывают существующий лист отправки с
	// получателями и темой; Archive и Trash переносят это письмо своей формой.
	Reply    *Action `json:"reply"`
	ReplyAll *Action `json:"replyAll"`
	Forward  *Action `json:"forward"`
	Archive  *Action `json:"archive"`
	Trash    *Action `json:"trash"`
	// Download — «Download .eml», письмо целиком как оно лежит на сервере:
	// в меню «⋯» (s-mailbox-7) и у пометки обрезанного текста (-8)
	Download *Action `json:"download"`
	// Fields — From, To, Cc, Date письма: имя и адрес, адрес моноширинно
	Fields []MailLetterField `json:"fields"`
	// Doc — текст письма блоками, как у заметки (C-6.9): абзацы, список,
	// цитата, подпись; ссылка несёт свой адрес рядом со словами (Block.Address)
	Doc MailLetterDoc `json:"doc"`
	// BadCharset — текст показан как есть, кодировку Carrel не знает
	// (s-mailbox-8): пометка над текстом, «Carrel does not know the charset
	// x-mac-ukrainian: some characters may be wrong.», имя кодировки
	// моноширинно; пусто — знает
	BadCharset Runs `json:"badCharset"`
	// HTMLOnly — письмо пришло только HTML: ShownAs и Original повторяются
	// строкой над текстом, почему оформления и картинок нет (s-mailbox-11)
	HTMLOnly bool `json:"htmlOnly"`
	// Cut — текст обрезан на CARREL_MAILBOX_MAX_TEXT_BYTES (s-mailbox-8):
	// пометка в конце, «The text is cut at 1 MB: the rest of the letter is
	// still on the server.»; Rest — эти слова, Cut их несёт
	Cut  bool `json:"cut"`
	Rest Runs `json:"rest,omitempty"`
	// Attachments — вложения списком (s-mailbox-6): имя, тип, размер, и что
	// с ними можно сделать; nil — вложений нет
	Attachments *MailLetterFiles `json:"attachments"`
	// Sender — отправитель в правой колонке: карточка книги, если адрес
	// нашёлся, иначе «Add to address book» с именем и адресом из заголовка
	Sender MailLetterSender `json:"sender"`
	// ShownAs — что перед человеком: «The letter's text part · it also has
	// HTML» или «Shown as text: the letter came only as HTML…» (s-mailbox-6,
	// -11); Original — «Show original», открыть /original (s-mailbox-12)
	ShownAs  Runs    `json:"shownAs"`
	Original *Action `json:"original"`
	// Source — источник письма: UID, папка, размер, прочитано
	Source MailLetterSource `json:"source"`
}

// MailLetterField — одна строка заголовков письма: From, To, Cc, Date.
type MailLetterField struct {
	Label Text `json:"label"` // «From», «To», «Cc», «Date»
	Name  Text `json:"name"`  // «Анна Ковалёва»; у Date пусто
	// Address — адрес моноширинно; у Date само время; у From, Cc и To по
	// одному адресу, несколько — Name несёт их все, Address пуст
	Address Text   `json:"address"`
	Href    string `json:"href"` // почта — mailto:; пусто — не ссылка
}

// MailLetterDoc — текст письма: заголовок (тема), строки-поля, блоки.
type MailLetterDoc struct {
	Title    Text    `json:"title"`
	Rendered []Block `json:"rendered"`
	// Muted — сколько последних блоков пришли из <footer> HTML-письма и
	// рисуются приглушённо (s-mailbox-11); ноль — footer нет
	Muted int `json:"muted"`
}

// MailLetterFiles — вложения письма (s-mailbox-6): сколько и какие.
type MailLetterFiles struct {
	Count int                 `json:"count"` // «Attachments · 3»
	Rows  []MailAttachmentRow `json:"rows"`
}

// MailAttachmentRow — одно вложение: значок по роду, имя, «.ics · 2 KB»,
// скачать и что стол делает с ним.
type MailAttachmentRow struct {
	Name   Text   `json:"name"`
	Kind   Text   `json:"kind"`   // «.ics · 2 KB», «2.4 MB»
	Icon   string `json:"icon"`   // «i-cal», «i-con», «i-doc»
	Href   string `json:"href"`   // скачать: /app/mail/{mailbox}/{folder}/{uid}/part/{n}
	Inline bool   `json:"inline"` // картинка самого письма, а не вложенный файл
	// Actions — что стол делает с вложением, кроме скачивания: «Add to
	// calendar» у .ics, «Add to address book» у .vcf, «Save to files» у
	// любого (s-mailbox-6; M-8); каждое открывает свой лист. Пусто — только
	// скачать
	Actions []Action `json:"actions"`
}

// MailImportSheet — «Add to calendar» / «Add to address book» у вложения
// письма (s-mailbox-9): импорт S-19 со всеми его проверками, источник —
// вложение, а не файл с диска. Ответ организатору не уходит (C-1: не iTIP),
// и лист говорит это до нажатия.
type MailImportSheet struct {
	Title Text   `json:"title"` // «Add to calendar», «Add to address book»
	Icon  string `json:"icon"`  // «i-cal», «i-con»
	// Aside — что вложено: «from the letter · .ics · 1 event»
	Aside Text `json:"aside"`
	// Fields — что файл несёт: Event, When, Where, Organiser; у карточки —
	// Name, Address. Когда записей несколько, поля первой, а Aside считает
	// все
	Fields []Field `json:"fields"`
	// Into — коллекции рода деревом с отмеченной строкой: сервер, под ним
	// коллекции; поле формы — into, значение — «подключение/коллекция»
	Into TargetPicker `json:"into"`
	// Note — «Анна gets no answer from Carrel…» у события с организатором;
	// пусто — говорить нечего
	Note Runs `json:"note"`
	// Look — строка о похожей карточке, которая уже лежит в книге (S-16,
	// макет s-mailbox-9: «похожая карточка уже есть в Контакты — связать или
	// завести новую»). Сравнение идёт по прочитанному в этой сессии (S-16:
	// ни одного лишнего запроса), поэтому строка стоит, только когда книга
	// выбрана и её список читали. nil — похожей нет, книгу не читали или род
	// не контакты
	Look *MailImportLook `json:"look"`
	// Form — POST на тот же адрес: «Add to <коллекция>» (основная) и Cancel
	// (ссылка на письмо)
	Form Form `json:"form"`
	// Back — куда ведёт крестик: письмо
	Back string `json:"back"`
	// Under — письмо под листом, пришедшим страницей; nil у фрагмента
	Under *Under `json:"under"`
}

// MailImportLook — похожая карточка уже в книге (S-16): что за карточка, по
// какому признаку совпала и галка «связать её с новой», которая уходит тем же
// POST, что и импорт. Связывание ничего не пишет на серверы и разрывается в
// любой момент (S-16).
type MailImportLook struct {
	// Note — что сказать до нажатия: «Анна Ковалёва is already here — same
	// email. Linking keeps both cards on their servers as one record.»
	Note Runs `json:"note"`
	// Link — галка формы (поле link): связать новую карточку с этой
	Link FormRow `json:"link"`
}

// MailFilesSheet — «Save to files» у вложения письма (s-mailbox-10): папка
// хранилища, куда ляжет файл, и имя, под которым он ляжет.
type MailFilesSheet struct {
	Title Text   `json:"title"` // «Save to files»
	Icon  string `json:"icon"`  // «i-file»
	// Server — хранилища в шапке: выбранное открывает лист на нём (?to=)
	Server TargetPicker `json:"server"`
	// Aside — что сохраняется: «правки-сборник-v3.pdf · 2.4 MB»
	Aside Text `json:"aside"`
	// Tree — хранилище и его папки с отмеченной строкой; поле формы — to
	Tree FileTree `json:"tree"`
	// Form — POST на тот же адрес: строка name («Saved as», моноширинно,
	// только для чтения, с подсказкой о занятом имени), «Save to ‹папка›»
	// (основная) и Cancel (ссылка на письмо)
	Form Form `json:"form"`
	// Back — куда ведёт крестик: письмо
	Back string `json:"back"`
	// Under — письмо под листом, пришедшим страницей; nil у фрагмента
	Under *Under `json:"under"`
}

// MailDeleteSheet — «Delete forever» / «Delete» писем ящика (s-mailbox-30,
// -31; M-5): в корзине и спаме — навсегда, с рядом лежащим путём унести
// копию; без корзины — то же действие, и лист говорит прямыми словами, что
// письмо пропадёт сразу.
type MailDeleteSheet struct {
	Title   Text `json:"title"`   // «Delete forever» в корзине и спаме, «Delete» без корзины
	Subject Text `json:"subject"` // «home · Trash · 3 letters»
	// Warning — «Carrel keeps no copy: this cannot be undone.»; без корзины —
	// «**office has no Trash folder:** the letter is deleted at once…»
	Warning Runs `json:"warning"`
	// Download — «Download .eml first» (s-mailbox-30): унести копию с собой;
	// DownloadNote — «3 files, straight to you». Без корзины строки нет
	Download     *Action `json:"download"`
	DownloadNote Text    `json:"downloadNote"`
	// Form — POST на /app/mail/delete с mailbox, folder и letter (UID писем)
	Form Form `json:"form"`
	// Actions — «Delete forever» (тревожная, отправляет форму) и Cancel
	// (ссылка на папку)
	Actions []Action `json:"actions"`
	// Under — папка ящика под листом, пришедшим страницей; nil у фрагмента
	Under *Under `json:"under"`
}

// MailFolderMoveSheet — лист переноса и копии папки ящика (s-mailbox-44,
// -45; M-5): куда её поставить — дерево ящиков и их папок, — что уйдёт
// вместе с ней, и кнопки. Перенос и копия — один лист с разным словом на
// кнопке и своим сообщением.
type MailFolderMoveSheet struct {
	// Title — «Move folder» / «Copy folder»; Icon — «i-move» / «i-dup»
	Title Text   `json:"title"`
	Icon  string `json:"icon"`
	// ID — «mail-move-sheet» / «mail-copy-sheet»: что узел дерева меняет на
	// месте, когда его выбирают
	ID string `json:"id"`
	// Subject — откуда: «from home / Стройка»
	Subject Text `json:"subject"`
	// Rubric — «Where to put it»
	Rubric Text `json:"rubric"`
	// Tree — ящики и их папки; поле формы — to
	Tree MailFolderTree `json:"tree"`
	// Note — что будет с письмами и вложенными папками
	Note Text `json:"note"`
	// Failure — отказ ящика; nil — отказа не было
	Failure *Notice `json:"failure"`
	// Form — POST на адрес листа: _csrf; to — поле дерева; open=1 — «Open the
	// folder»
	Form Form `json:"form"`
	// Actions — «Move» / «Copy» (основная, отправляет форму; выключена с
	// причиной, пока строка не выбрана), «Open the folder» (кнопка формы без
	// сценария) и Cancel (ссылка на папку)
	Actions []Action `json:"actions"`
	// Under — папка ящика под листом, пришедшим страницей; nil у фрагмента
	Under *Under `json:"under"`
}

// MailFolderTree — дерево «куда» листа переноса и копии папки: строки
// ящиков и их папок.
type MailFolderTree struct {
	Rows []MailFolderTreeRow `json:"rows"`
	// Chosen — ID выбранной строки; пусто — не выбрано
	Chosen string `json:"chosen"`
	// Field — имя поля формы, которым отмечают строку, — «to»
	Field string `json:"field"`
}

// MailFolderTreeRow — строка дерева «куда»: ящик (Depth 0) или его папка
// (Depth 1 — папка, 2 — папка в папке…).
type MailFolderTreeRow struct {
	// ID — «home», «home/inbox», «home/Стройка/Этап 1»: значение поля to
	ID    string `json:"id"`
	Label Text   `json:"label"`
	// Icon — «i-mail» у ящика, значок роли у специальной папки, «i-file» у
	// прочей
	Icon string `json:"icon"`
	// Depth — уровень строки: 0 — ящик, 1 — папка, 2 — папка в папке…
	Depth int `json:"depth"`
	// Note — «top level» у ящика; пусто — нет
	Note Text `json:"note"`
	// Off — выбрать нельзя; Badge — почему: «this folder», «no reply · 8 s»
	Off   bool `json:"off"`
	Badge Text `json:"badge"`
	// Href — тот же лист с этой строкой выбранной; пусто у выключенной
	Href string `json:"href"`
}

// MailLetterSender — отправитель в правой колонке (s-mailbox-6).
type MailLetterSender struct {
	// Name — имя отправителя; Href — карточка книги, если адрес нашёлся;
	// What — «· nextcloud · Контакты» моноширинно (метка книги и её имя)
	Name   Text   `json:"name"`
	Href   string `json:"href"`
	Colour Colour `json:"colour"` // метка книги
	What   Text   `json:"what"`
	// Timeline — «Timeline»: хронология человека, когда он в книге; nil —
	// адрес не в книге
	Timeline *Action `json:"timeline"`
	// Add — «Add to address book» с именем и адресом из заголовка, когда
	// адреса в книгах нет; nil — он есть
	Add   *Action `json:"add"`
	Email Text    `json:"email"` // адрес отправителя приглушённо
}

// MailLetterSource — источник письма в правой колонке (s-mailbox-6):
// UID, папка, размер, когда прочитано.
type MailLetterSource struct {
	UID    Text `json:"uid"`
	Folder Text `json:"folder"`
	Size   Text `json:"size"`
	Read   Text `json:"read"` // «2 min ago»; пусто — не прочитано
}
