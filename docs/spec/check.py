# -*- coding: utf-8 -*-
"""Сверка спецификации.

Запуск: python spec/check.py   (красное — ненулевой код возврата)

Проверяет то, что можно проверить машиной:
адреса кадров против карты маршрутов и разбора экранов, вью-модели против схем,
отсутствие настольного приложения в четырёх браузерных файлах, чистый лист,
ссылки на существующие разделы, разбор фикстур.
"""
import io, os, re, json, glob, sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SPEC = os.path.join(ROOT, "spec")
MOCK = os.path.join(ROOT, "visual/carrel-ui-mockups.html")

def read(p):
    return io.open(p, encoding="utf-8").read()

common = read(os.path.join(SPEC, "carrel-common.md"))
client = read(os.path.join(SPEC, "carrel-client.md"))
server = read(os.path.join(SPEC, "carrel-server.md"))
desk   = read(os.path.join(SPEC, "carrel-desktop.md"))
mock   = read(MOCK)

fails = []
def check(name, bad, note=""):
    if bad:
        fails.append((name, bad, note))
        print("КРАСНОЕ  %s: %d" % (name, len(bad)))
        for b in list(bad)[:12]:
            print("         -", b)
    else:
        print("зелёное  %s" % name)

# 1. Полнота маршрутов: каждый data-screen из кадров есть в C-5
screens = set()
for m in re.finditer(r'data-screen="([^"]+)"', mock):
    for s in m.group(1).split():
        screens.add(s)
def in_common(x):
    if x in common: return True
    g = re.sub(r'/app/(contacts|calendar|tasks|notes)/', '/app/{kind}/', x)
    return g in common
missing_routes = sorted(s for s in screens if not in_common(s))
check("1. адреса кадров есть в C-5", missing_routes)

# 1b. и упомянуты в U-6 (клиенте) — либо сами, либо через шаблон рода
def in_client(s):
    if s in client:
        return True
    g = re.sub(r'/app/(contacts|calendar|tasks|notes)/', '/app/{kind}/', s)
    return g in client
missing_screens = sorted(s for s in screens if not in_client(s))
check("1b. адреса кадров разобраны в U-6", missing_screens)

# 2. Полнота вью-моделей: имя из таблиц C-5 определено в C-6
vms = set()
for line in common.splitlines():
    if not line.startswith("|"):
        continue
    for m in re.finditer(r'`([A-Z][A-Za-z]*(?:Page|Sheet|Bar|Doc|Trace|Result|Group|Rail|Queue))`', line):
        vms.add(m.group(1))
defined = set(re.findall(r'type\s+([A-Z][A-Za-z]*)\s+struct', common))
missing_vm = sorted(v for v in vms if v not in defined)
check("2. вью-модели из C-5 определены в C-6", missing_vm)

# 5. Браузерные файлы не знают о настольном приложении
# «оболочка» здесь значит каркас страницы, «настольная библиотека» — GUI-тулкит:
# ищутся только те слова, что могут значить одно.
deskwords = [r"carrel-desktop\.md", r"sidecar", r"Wails", r"webview",
             r"настольн\w*\s+приложени", r"настольного приложения"]
leak = []
for name, text in [("common", common), ("server", server), ("client", client)]:
    for w in deskwords:
        for m in re.finditer(w, text, re.I):
            line = text[:m.start()].count(chr(10)) + 1
            row = text.split(chr(10))[line-1].strip()
            # Единственное законное упоминание: C-14.1 обязан назвать, что вне рубежа.
            # Рубеж, не говорящий, что в него не входит, — рубеж, о котором спорят.
            if name == "common" and "в рубеж **не входит**" in row:
                continue
            leak.append("%s:%d: %s" % (name, line, row[:70]))
check("5. в четырёх файлах нет настольного приложения", sorted(set(leak)))

# 5b. Чистый лист: ни статусов, ни следов другого репозитория
dirty = []
for name, text in [("common", common), ("server", server), ("client", client),
                   ("desktop", desk)]:
    for w in [r"\[готово\]", r"\[не сделано\]", r"\[частично\]", r"CHANGELOG",
              r"internal/", r"roadmap", r"§2[0-9]"]:
        for m in re.finditer(w, text, re.I):
            line = text[:m.start()].count(chr(10)) + 1
            dirty.append("%s:%d: %s" % (name, line, text.split(chr(10))[line-1].strip()[:70]))
check("5b. чистый лист: без статусов и следов другого репозитория", sorted(set(dirty)))

# 6. Ссылки на разделы указывают на существующие
nums = {}
for pref, text in [("C", common), ("S", server), ("U", client), ("D", desk)]:
    nums[pref] = set(re.findall(r'^##\s+' + pref + r'-(\d+)\.', text, re.M))
badrefs = []
for pref, text in [("C", common), ("S", server), ("U", client), ("D", desk)]:
    for m in re.finditer(r'\b([CSUD])-(\d+)(?:\.\d+)?\b', text):
        p, n = m.group(1), m.group(2)
        if p in nums and n not in nums[p]:
            line = text[:m.start()].count("\n") + 1
            badrefs.append("%s → %s-%s (стр. %d)" % (pref, p, n, line))
check("6. ссылки на существующие разделы", sorted(set(badrefs)))

# 6b. Названное правило, на которое ссылаются из разных файлов, обязано где-то
# вводиться заголовком. Ловит правило, которое все цитируют и никто не сформулировал.
FILES = [("common", common), ("server", server), ("client", client),
         ("desktop", desk)]
seen = {}
for name, text in FILES:
    for m in re.finditer(r'[Пп]равил\w*\s+([а-яё]+(?:\s+[а-яё]+)?)', text):
        phrase = m.group(1).strip()
        if len(phrase) < 6:
            continue
        seen.setdefault(phrase, set()).add(name)
headings = (chr(10)).join(l for _, t in FILES for l in t.split(chr(10))
                          if l.startswith("#"))
undefined = sorted(p for p, files in seen.items()
                   if len(files) > 1 and p.lower() not in headings.lower())
check("6b. названные правила введены заголовком", undefined)

# 7. Фикстуры разбираются и лежат по правилам имён
states = {"closed","saved","mailboxes-off","source","trash","notrash","folder-cut","book-empty","panel-one","whole","whole-empty","tasks","notebook","pdf","text-large","subfolder","folder-empty","normal","task","nowhere","pick","empty","filtered","readonly","source-error","partial","long","conflict","narrow","loss","loss-days","unavailable","outcome","refused",
          "sent","options","no-mail","wipe-sent","asked","password","link","no-photo","new",
          "tiles","copy","elsewhere","rename","delete","delete-folder","root-new","root-rename","attach","single","in-part","merged",
          "email-confirmed","email-sent","email-unsent","email-unconfirmed",
          "escrow-deposited","escrow-off","no-copy","forced","edit","edit-links","add","label-taken","feed",
          "issued","mismatch","folder","preview","report","silent",
          "addressbook","note","image","text","download",
          "unknown","deleted","write-refused","moving","broken","exercised","android","thunderbird","other","jobs","job","recovered","off","davloom","match","locked","found","shown","unset","file","too-large","server","history","file-match","filled",
          "calendar","event","link-never","gone","note-files-kept","contact","unanswered","account","none","storage","delete-refused","move-kept",
          "running","stopped","nothing","manual","role","mailboxes","noquery","noanswer","toomany","unticked","print","typed","files-gone","photo-gone","sole-admin","self","selected","struck","system","menu","cut","html","mail","board","mosaic","date","picked"}
badfix = []
for p in glob.glob(os.path.join(SPEC, "fixtures", "*", "*.json")):
    st = os.path.splitext(os.path.basename(p))[0]
    if st not in states:
        badfix.append("состояние вне списка: " + p)
    try:
        json.load(io.open(p, encoding="utf-8"))
    except Exception as e:
        badfix.append("не разбирается: %s (%s)" % (p, e))
check("7. фикстуры разбираются", badfix)

# 8. Фикстура рисуется в свой кадр.
# Проверка 1 говорит, что кадр назван в карте маршрутов, проверка 2 — что у
# маршрута есть вью-модель. Ни одна не смотрит, что данные фикстуры и данные
# кадра — про один и тот же экземпляр. Без этого фикстура и кадр расходятся
# молча, а клиент, который по U-15.2 сверяется с кадром машинным diff, не
# может отрисовать в него свою фикстуру ни при каком старании.
#
# Сравнивается оболочка — рейл и навигация: их рисует каждый кадр внутри
# входа, поэтому проверка общая, а не про списки контактов.
#   состав коллекций — во всех состояниях: состояние меняет числа и флажки,
#     но не то, какие книги подключены;
#   числа, флажки и счётчики разделов — только в normal: partial нарочно
#     показывает прочерки во время опроса, unavailable — упавший аккаунт.
FIXTURE_SCREEN = {           # каталог фикстуры -> маршрут из C-5
    "app-contacts": "/app/contacts",
    "app-contacts-one": "/app/contacts/{account}/{col}",
    # Подсказки поля участников — фрагмент, своего кадра маршрута нет: кадр
    # состояния — s-agenda-12 (STATE_FRAME), рейла у него нет.
    "app-contacts-suggest": "/app/contacts/suggest",
    # Подсказки строки поиска — меню, своего кадра маршрута нет: кадры
    # состояний s-find-2 (пустая строка) и s-find-3 (набрано) рисуют его над
    # страницей раздела; рейл кадра — той страницы, у меню его нет (SHEETS).
    "app-search-suggest": "/app/search/suggest",
    # Общий кадр называет только общий адрес (Typecase 80d1319, задачи 97,
    # 108): s-agenda-1 — /app/calendar, s-tasks-1 — /app/tasks, s-notes-1 —
    # /app/notes; адрес коллекции — у кадров одной коллекции s-agenda-17,
    # s-tasks-15, s-notes-31. У контактов оба адреса по-прежнему у
    # s-contacts-1.
    "app-agenda-all": "/app/calendar",
    "app-tasks-all": "/app/tasks",
    "app-notes-all": "/app/notes",
    "app-contact": "/app/contacts/{account}/{col}/{uid}",
    "app-agenda": "/app/calendar/{account}/{col}",
    "app-event": "/app/calendar/{account}/{col}/{uid}",
    "app-tasks": "/app/tasks/{account}/{col}",
    "app-notes": "/app/notes/{account}/{col}",
    "app-task": "/app/tasks/{account}/{col}/{uid}",
    "app-note": "/app/notes/{account}/{col}/{uid}",
    # Карточка связанной записи (записка Typecase 117 п. 5): кадры —
    # фрагменты без адреса (STATE_FRAME).
    "app-contact-linked": "/app/contacts/linked/{uid}",
    "app-event-linked": "/app/calendar/linked/{uid}",
    "app-task-linked": "/app/tasks/linked/{uid}",
    "app-note-linked": "/app/notes/linked/{uid}",
    "app-contact-edit": "/app/contacts/{account}/{col}/{uid}/edit",
    "app-event-edit": "/app/calendar/{account}/{col}/{uid}/edit",
    "app-task-edit": "/app/tasks/{account}/{col}/{uid}/edit",
    "app-note-edit": "/app/notes/{account}/{col}/{uid}/edit",
    "app-settings-account": "/app/settings/account",
    "app-settings-connections": "/app/settings/connections",
    "app-mail": "/app/mail",
    "app-mail-folder": "/app/mail/{mailbox}/{folder…}",  # имя ключа — как адрес в C-5, с многоточием
    "app-mail-letter": "/app/mail/{mailbox}/{folder}/{uid}",
    # Лист чистки папки — свой адрес (записка 251).
    "app-mail-clean": "/app/mail/clean",
    "app-settings-mailboxes-new": "/app/settings/mailboxes/new",
    "app-settings-mailboxes-folders": "/app/settings/mailboxes/{mailbox}/folders",
    "app-settings-mailboxes-edit": "/app/settings/mailboxes/{mailbox}/edit",
    "app-settings-mailboxes-disconnect": "/app/settings/mailboxes/{mailbox}/disconnect",
    "app-settings-connections-disconnect": "/app/settings/connections/disconnect",
    "app-settings-davloom-scope": "/app/settings/davloom/scope",
    "app-settings-davloom-tree": "/app/settings/davloom/tree",
    "app-settings-appearance": "/app/settings/appearance",
    "app-settings-attachments": "/app/settings/attachments",
    "app-settings-devices": "/app/settings/devices",
    "app-settings-backup": "/app/settings/backup",
    "app-settings-backup-trigger": "/app/settings/backup/trigger",
    "app-settings-backup-restore": "/app/settings/backup/restore",
    "app-settings-backup-report": "/app/settings/backup/restore/report",
    "app-settings-davloom": "/app/settings/davloom",
    "app-settings-escrow": "/app/settings/escrow",
    # Листы депонирования и отзыва — поверх Account; кадров со своим адресом
    # у них нет: account-2 (data-screen учётной записи, часть deposit) и
    # фрагмент account-11 (STATE_FRAME).
    "app-settings-escrow-deposit": "/app/settings/escrow/deposit",
    "app-settings-escrow-withdraw": "/app/settings/escrow/withdraw",
    "admin-users": "/admin/",
    "admin-invites": "/admin/invites",
    "admin-settings": "/admin/settings",
    "admin-audit": "/admin/audit",
    "admin-dav": "/admin/dav",
    "admin-escrow": "/admin/escrow",
    "password-history": "/password-history/{token}",
    "admin-install": "/admin/install",
    "login": "/login",
    "forgot": "/forgot",
    "about": "/about",
    "app-duplicates": "/app/duplicates",
    "app-duplicates-merge": "/app/duplicates/merge",
    "app-duplicates-merge-event": "/app/duplicates/merge",
    "app-mail-attach": "/app/mail/attach",
    "app-mail-compose": "/app/mail/compose",
    "app-mail-reply": "/app/mail/compose",
    # Вложение письма в календарь — свой адрес у вложения (s-mailbox-9).
    "app-mail-calendar": "/app/mail/{mailbox}/{folder}/{uid}/attachments/{n}/calendar",
    "app-mail-files": "/app/mail/{mailbox}/{folder}/{uid}/attachments/{n}/files",
    # Удаление писем навсегда и папки ящика — свой адрес (s-mailbox-30, -31, -42).
    "app-mail-delete": "/app/mail/delete",
    # Переименование папки ящика (s-mailbox-41).
    "app-mail-rename": "/app/mail/rename",
    # Перенос и копия папки ящика (s-mailbox-44, -45).
    "app-mail-move": "/app/mail/move",
    "app-mail-copy": "/app/mail/copy",
    "app-mail-link": "/app/mail/link",
    # Ответы отправки письма (записки Typecase 137, 139, 140): просмотр и
    # вопрос перед закрытием — фрагменты без адреса, итог — часть partly.
    "app-mail-preview": "/app/mail/send",
    "app-mail-close": "/app/mail/send",
    "app-mail-sent": "/app/mail/send",
    "app-search": "/app/search",
    "app-files": "/app/files",
    # Папка: data-screen кадра s-files-1 — маршрут C-5 с {path…} (Typecase
    # 7512157, задача 121).
    "app-files-folder": "/app/files/{account}/{col}/{path…}",
    "app-files-op": "/app/files/{account}/{col}/op/{path…}",
    "app-files-published": "/app/files/published",
    "app-files-picker": "/app/files/picker",
    "invite": "/invite/{token}",
    "setup": "/setup",
    "register": "/register",
    "forgot-token": "/forgot/{token}",
    # Мёртвый секрет своего адреса не имеет: один ответ на все адреса с
    # токеном. Кадр rest-1 — часть (data-part), и сверяется он с кадром
    # приглашения — оба без рейла, так что проверке 8 сравнивать нечего.
    "dead-link": "/invite/{token}",
    "offline": "/offline",
    "p-token": "/p/{token}",
    # Подтверждение адреса — свой адрес C-5, но кадра экрана у него нет: оба
    # его кадра — части (rest-1 invalid, rest-2 confirmed). Мёртвый токен —
    # фикстура dead-link; normal — подтверждённый адрес, и он сверяется с
    # rest-2 по STATE_FRAME.
    "confirm-email": "/confirm-email/{token}",
    "app-collections-rename": "/app/collections/rename",
    "app-collections-move": "/app/collections/move",
    "app-collections-delete": "/app/collections/delete",
    "app-publish": "/app/publish",
    "app-password": "/app/password",
    "app-contact-timeline": "/app/contacts/{account}/{col}/{uid}/timeline",
    "app-contact-mentions": "/app/contacts/{account}/{col}/{uid}/mentions",
    "app-photo-preview": "/app/contacts/{account}/{col}/{uid}/photo-preview",
    "app-contact-new": "/app/contacts/{account}/{col}/new",
    "app-event-new": "/app/calendar/{account}/{col}/new",
    "app-contact-import": "/app/contacts/{account}/{col}/import",
    "app-contacts-import": "/app/contacts/import",
    # Мастер импорта прочих родов (Им19): шаг 1 заметок с деревом папок,
    # предпросмотры и отчёт — каждое состояние со своим кадром (STATE_FRAME).
    "app-event-import": "/app/calendar/{account}/{col}/import",
    "app-task-import": "/app/tasks/{account}/{col}/import",
    "app-note-import": "/app/notes/{account}/{col}/import",
    "app-contact-move": "/app/contacts/{account}/{col}/{uid}/move",
    # Листы копий связанной записи: кадров со своим адресом у них нет —
    # фрагменты s-contacts-32 и s-tasks-16 (STATE_FRAME; задача Typecase 183).
    "app-record-copies": "/app/{kind}/{account}/{col}/{uid}/copies",
    "app-task-done": "/app/tasks/{account}/{col}/{uid}/done",
    # Вопрос перед сохранением серии — ответ POST правки (AskSheet): кадров со
    # своим адресом нет, только фрагменты s-agenda-22…-24 (задача Typecase 184).
    "app-event-ask": "/app/calendar/{account}/{col}/{uid}/edit",
    # Лист удаления записи — ответ POST …/delete, когда есть что терять:
    # кадров со своим адресом нет, фрагменты s-agenda-26 и s-tasks-18
    # (задача Typecase 166, записка 69).
    "app-record-delete": "/app/{kind}/{account}/{col}/{uid}/delete",
    # Лист сброса пароля из шапки Users (Ад8): кадров со своим адресом нет,
    # фрагменты s-admin-13, -14, -16, -20.
    "admin-reset": "/admin/reset",
    # Лист удаления учётной записи поверх Users (s-admin-34, записка 83).
    "admin-delete": "/admin/delete",
    "app-contact-rewrite": "/app/contacts/{account}/{col}/{uid}/rewrite",
    "app-quick": "/app/notes/quick",
    # Export из сведённого вида (s-agenda-30, записка 119): лист поверх
    # сведённого календаря.
    "app-export": "/app/calendar/export",
    "app-collections-new": "/app/collections/new",
    "app-settings-unlock": "/app/settings/unlock",
    "app-conflict": "/app/{kind}/{account}/{col}/{uid}/conflict",
    "app-conflict-event": "/app/calendar/{account}/{col}/{uid}/conflict",
    "app-conflict-task": "/app/tasks/{account}/{col}/{uid}/conflict",
    "app-conflict-note": "/app/notes/{account}/{col}/{uid}/conflict",
    "app-albums": "/app/albums",
    "app-albums-one": "/app/albums/{account}/{col}",
    "app-album": "/app/albums/{account}/{col}/{uid}",
    "app-albums-new": "/app/albums/new",
    # Листы альбома — шаг 2 плана «Альбомы».
    "app-album-edit": "/app/albums/{account}/{col}/{uid}/edit",
    "app-album-move": "/app/albums/{account}/{col}/{uid}/move",
    "app-album-copy": "/app/albums/{account}/{col}/{uid}/copy",
    "app-album-delete": "/app/albums/{account}/{col}/{uid}/delete",
    "app-album-add": "/app/albums/{account}/{col}/{uid}/add",
    "app-album-arrange": "/app/albums/{account}/{col}/{uid}/arrange",
}

# FRAME_TODO — расхождения, где неверен кадр, а не фикстура. Каждое —
# записанная задача владельца в Typecase (plan/server.md). Они не красные,
# потому что кадры правятся не здесь, но печатаются каждый раз: молчаливое
# исключение — то же расхождение, только невидимое.
# Листы (C-5, ответ «лист») своего рейла не несут: они рисуются
# поверх экрана, и рейл в кадре — того экрана, что под ними. Сравнивать
# тут нечего, и молчание здесь — не исключение, а род экрана.
SHEETS = {"app-settings-mailboxes-disconnect", "app-search-suggest", "app-contact-move", "app-quick", "app-export", "app-collections-new", "app-settings-unlock",
          "app-collections-rename", "app-collections-move", "app-collections-delete",
          "app-publish", "app-files-picker", "app-files-op", "app-mail-compose", "app-mail-reply", "app-mail-calendar", "app-mail-files", "app-mail-delete", "app-mail-link", "app-mail-attach",
          "app-mail-preview", "app-mail-close", "app-mail-sent",
          "app-contact-rewrite", "app-record-copies", "app-task-done", "app-event-ask",
          "app-settings-escrow-deposit", "app-settings-escrow-withdraw", "app-record-delete",
          "admin-reset", "admin-delete", "app-settings-backup-trigger", "app-settings-connections-disconnect",
          "app-settings-davloom-scope", "app-settings-davloom-tree", "app-mail-clean", "app-mail-rename", "app-mail-move", "app-mail-copy", "app-albums-new",
          "app-album-edit", "app-album-move", "app-album-copy", "app-album-delete", "app-album-add", "app-album-arrange"}

FRAME_TODO = {
    # Альбомы, шаг 1: кадра списка одного места нет вовсе.
    "app-albums-one:": "кадр списка одного места — задача Typecase 346",
    # Первый запуск: рейл держит только «Combined album 0» (решение владельца
    # 31.12.2026), а кадр s-album-16 рисует два места с 0.
    "app-albums/empty:": "рейл первого запуска — задача Typecase 347",
}

# Расхождения, где кадр прав, а сервер ещё нет (макет первичен): каждое —
# записка в from-typecase.md или долг сервера в plan/client.md. Закрылось на
# сервере — строка уходит. Ключ — как у FRAME_TODO: «каталог: что
# расходится», без состояния; держит проверки 8 и 9.
SERVER_TODO = {
}

# Состояние, которое рисует свой кадр маршрута — часть (data-part), а не
# кадр экрана целиком: отказ входа — s-auth-13, не s-auth-1. Шаги страниц
# вне оболочки названы по data-part своего кадра (C-14.3).
STATE_FRAME = {
    # Новая форма, файлов или фото которой сессия больше не держит: Save
    # ничего не записал (записка Typecase 181 п. 2, задача 256).
    "app-event-new/files-gone": "s-agenda-32",
    "app-contact-new/photo-gone": "s-contacts-38",
    # davloom (Нс52): диалог добавления и выданный пароль — фрагменты-диалоги
    # над списком.
    "app-settings-davloom/add": "s-davloom-2",
    "app-settings-davloom/issued": "s-davloom-3",
    # Пустой, выключенный, листы области и дерева (записка Typecase 96).
    "app-settings-davloom/empty": "s-davloom-6",
    "app-settings-davloom/off": "s-davloom-8",
    "app-settings-davloom-scope/normal": "s-davloom-7",
    "app-settings-davloom-tree/normal": "s-davloom-9",
    # Лист пароля — один на всякую выдачу (записка Typecase 86): поверх
    # формы добавления устройства с набранным и удаление учётной записи.
    "app-settings-unlock/davloom": "s-davloom-5",
    "app-settings-unlock/delete": "account-15",
    # Состояния экрана расхождения (записка Typecase 77): чья правка не
    # известна, удалено на сервере, комбинация не пишется, сервер отказал в
    # записи, источник недоступен, заметка ещё не перенесена — части
    # маршрута по data-part.
    "app-conflict/unknown": "s-conflict-6",
    "app-conflict/deleted": "s-conflict-7",
    "app-conflict-event/refused": "s-conflict-8",
    "app-conflict/write-refused": "s-conflict-9",
    "app-conflict/unavailable": "s-conflict-10",
    "app-conflict-note/moving": "s-conflict-11",
    # Дубликаты (Дб10, Дб21): ничего не прочитано — s-dup-6; слияние
    # события — s-dup-4; слияние, которому сервер отказал в удалении, —
    # s-dup-5 (части маршрута по data-part; событие — своим каталогом, как
    # расхождение события).
    "app-duplicates/empty": "s-dup-6",
    "app-duplicates-merge-event/normal": "s-dup-4",
    "app-duplicates-merge/in-part": "s-dup-5",
    # Слияние кончилось целиком (записка Typecase 117 п. 12): ответ —
    # карточка оставшейся записи с уведомлением и перечнем перенаправленных;
    # кадр — фрагмент без адреса.
    "app-contact/merged": "s-dup-8",
    "app-contact-linked/normal": "s-contacts-33",
    "app-event-linked/normal": "s-agenda-25",
    "app-task-linked/normal": "s-tasks-17",
    "app-note-linked/normal": "s-notes-32",
    "login/refused": "s-auth-13",
    "register/sent": "s-auth-3",
    "forgot/options": "s-auth-6",
    "forgot/no-mail": "s-auth-7",
    "forgot/wipe-sent": "s-auth-8",
    "forgot/asked": "s-auth-9",
    "forgot-token/password": "s-auth-11",
    "confirm-email/normal": "rest-2",
    # Мёртвая ссылка отвечает на четырёх маршрутах секрета; FIXTURE_SCREEN
    # ставит её к приглашению, а рисуется она своим кадром.
    "dead-link/normal": "rest-1",
    "offline/normal": "offline-1",
    # Итог листа «переписать адрес» на карточке рисует свой кадр, s-contacts-16
    # (без data-screen: у маршрута карточки кадр — s-contacts-6).
    "app-contact/outcome": "s-contacts-16",
    # Книга только для чтения (states-4, без data-screen) и правка карточки
    # без фотографии (s-contacts-4, часть no-photo): их рейлы — набор книг с
    # Typecase d5481b2 (задача 55).
    "app-contacts-one/readonly": "states-4",
    "app-contact-edit/no-photo": "s-contacts-4",
    # Состояния списка контактов и правки с потерей — свои кадры главы
    # состояний (Typecase 515beec, задача 66), части маршрутов по data-part.
    # Полоса выделения (записки 293–296): три отмеченных контакта.
    "app-contacts/selected": "s-contacts-39",
    "app-contacts/empty": "states-7",
    "app-contacts/partial": "states-8",
    "app-contacts/unavailable": "states-9",
    "app-contacts-one/empty": "states-10",
    "app-contacts-one/source-error": "states-11",
    "app-contact-edit/loss": "states-12",
    # Состояния агенды — свои кадры (Typecase 9e69804, задача 77): опрос
    # идёт (states-13), ничего не отмечено (states-14), пустая неделя одного
    # календаря — одна строка, а не семь пустых дней (states-15).
    "app-agenda-all/partial": "states-13",
    "app-agenda-all/empty": "states-14",
    "app-agenda/empty": "states-15",
    # Полоса выделения (записки 293–296): три отмеченных события.
    "app-agenda-all/selected": "s-agenda-38",
    # Календарь со словом — всё найденное по дням (Typecase 674ac19,
    # записка 122 п. 15).
    "app-agenda/filtered": "s-agenda-31",
    # Export из сведённого календаря — фрагмент без адреса (s-agenda-30).
    "app-export/normal": "s-agenda-30",
    # Быстрый лист из шапки на коллекции, где запись делали последней
    # (s-notes-5 — заметка, её маршрут): контакт, событие, задача — свои
    # кадры без адреса.
    "app-quick/contact": "s-notes-8",
    "app-quick/event": "s-notes-9",
    "app-quick/task": "s-notes-10",
    "app-quick/nowhere": "s-notes-6",
    "app-quick/pick": "s-notes-34",
    # Приглашение ссылкой и потеря свойств при записи события — свои кадры
    # (Typecase 05ea994, 002fce3; задачи 79, 93).
    "invite/link": "s-auth-14",
    # Подсказки поля участников (Typecase de3f083, задача 77): «ве» — Вера.
    "app-contacts-suggest/normal": "s-agenda-12",
    "app-search-suggest/normal": "s-find-2",
    "app-search-suggest/typed": "s-find-3",
    "app-event-edit/loss": "states-17",
    # Дни серии, которых сервер не сохранил, — словами (Typecase 14fa0c2,
    # записка 62, Р-60).
    "app-event-edit/loss-days": "states-36",
    # Папка (скан файлов, ФБ5): выделено три с очередью загрузки — s-files-2,
    # плитки — s-files-5. Листы операции и выбора — кадры-фрагменты своих
    # состояний (рейла у листа нет, SHEETS): копия s-files-11, другое
    # хранилище s-files-12, отказ New folder s-files-13 и s-files-19, From
    # Files s-files-16. Листы переименования, удаления и новой папки — свои
    # кадры s-files-21 … -23 (Typecase 7512157, задача 121); фикстуры листа
    # операции их состояний пока не называют. Состояния папки — свои кадры
    # (там же): пуста (states-32), сервер хранилища не ответил (states-33),
    # только для чтения (states-34).
    # Состояния задач и заметок — свои кадры (Typecase 80d1319, задача 97):
    # ничего не отмечено (states-18, -25), сервер одного списка не ответил
    # (states-22, -29), потеря свойств при записи задачи (states-24); полные
    # формы новой задачи и новой заметки — состояние new каталога правки, их
    # кадры — s-tasks-14 и s-notes-30 (маршрут …/new). Опрос идёт (states-19,
    # -26: держат «Работу» и «Дневник»), источник отказал (states-20, -27),
    # пустой список (states-21, -28), только для чтения — подписка
    # «Праздники РФ» и «Общие с семьёй» (states-23, -30), потеря у заметки
    # (states-31).
    # Обычные панели задачи и заметки (записка 125 п. 9) — части кадров
    # объединённых видов.
    "app-tasks-all/panel-one": "s-tasks-20",
    "app-notes-all/panel-one": "s-notes-33",
    # Полоса выделения (записки 293–296): три отмеченных задачи и заметки.
    "app-tasks-all/selected": "s-tasks-22",
    "app-notes-all/selected": "s-notes-37",
    "app-tasks-all/empty": "states-18",
    "app-tasks/source-error": "states-22",
    "app-task-edit/loss": "states-24",
    "app-task-edit/new": "s-tasks-14",
    "app-notes-all/empty": "states-25",
    "app-notes/source-error": "states-29",
    "app-tasks-all/partial": "states-19",
    "app-tasks-all/unavailable": "states-20",
    "app-tasks/empty": "states-21",
    "app-tasks/readonly": "states-23",
    "app-notes-all/partial": "states-26",
    "app-notes-all/unavailable": "states-27",
    "app-notes/empty": "states-28",
    "app-notes/readonly": "states-30",
    "app-note-edit/loss": "states-31",
    "app-note-edit/new": "s-notes-30",
    "app-files-folder/empty": "states-32",
    "app-files-folder/source-error": "states-33",
    "app-files-folder/readonly": "states-34",
    "app-files-folder/long": "s-files-2",
    # Загрузка, которой отказали, — очередь под тремя выделенными, как
    # s-files-2 (строка отказа — фрагмент s-files-24).
    "app-files-folder/refused": "s-files-2",
    "app-files-folder/tiles": "s-files-5",
    # Кадры маршрута (записка 73, 183 п. 1): над книгой и над объединённым списком.
    "app-record-copies/normal": "s-contacts-35",
    "app-task-done/normal": "s-tasks-19",
    # Кадры маршрута (записка 74, 184 п. 1): вопрос поверх правки — s-agenda-27,
    # отказ поверх карточки серии — s-agenda-28; одна встреча — фрагмент s-agenda-23.
    "app-event-ask/normal": "s-agenda-27",
    "app-event-ask/single": "s-agenda-23",
    "app-event-ask/in-part": "s-agenda-28",
    "app-files-op/copy": "s-files-11",
    "app-files-op/elsewhere": "s-files-12",
    "app-files-op/refused": "s-files-13",
    "app-files-op/rename": "s-files-21",
    "app-files-op/delete": "s-files-22",
    "app-files-op/delete-folder": "s-files-27",
    "app-files-op/new": "s-files-23",
    # Записка Typecase 244: папка в корне хранилища — листы Files. Удаление
    # (s-profile-19) ждёт задачу Typecase 306: кадр рисует задание
    # копирования, архив и набор имени, а задание копирует хранилище целиком.
    "app-files-op/root-new": "s-profile-20",
    "app-files-op/root-rename": "s-profile-18",
    "app-files/empty": "states-35",
    # Список без почты — страница целиком (записка 83 п. 15); s-publish-17 — фрагмент строк.
    "app-files-published/no-mail": "s-publish-20",
    "app-files-published/empty": "s-publish-18",  # Пб42: пустой список
    "app-files-picker/attach": "s-files-16",
    "app-files-picker/refused": "s-files-19",
    # Учётная запись (Нс9, Нс11, Нс13, Нс16): состояния блоков Email и Key
    # escrow — фрагменты account-7 … -10, -13 и s-mail-9; страница
    # депонирования без копии — account-12, со схемой выключенной —
    # account-14 (normal — копия есть, кадр маршрута account-4); листы
    # депонирования и отзыва — account-2 и account-11. Вынужденная смена
    # пароля (Нс17) — в кадре маршрута account-3 вместе с обычной.
    "app-settings-account/email-confirmed": "account-8",
    "app-settings-account/email-sent": "account-9",
    "app-settings-account/email-unsent": "account-10",
    "app-settings-account/email-unconfirmed": "s-mail-9",
    "app-settings-account/escrow-deposited": "account-7",
    "app-settings-account/escrow-off": "account-13",
    "app-settings-escrow/no-copy": "account-12",
    # Записка Typecase 224 (задача 281): единственный администратор, свой логин в Recover.
    "app-settings-account/sole-admin": "account-18",
    "app-settings-escrow/sole-admin": "account-19",
    "admin-escrow/self": "s-admin-35",
    "app-settings-escrow/escrow-off": "account-14",
    "app-settings-escrow-deposit/normal": "account-2",
    # Вынужденная смена пароля — свой кадр (записка Typecase 101).
    "app-password/forced": "account-17",
    "app-settings-escrow-withdraw/normal": "account-11",
    # Диалог правки подключения (Нс76): вопрос о ссылках ждёт скрытым —
    # s-profile-16; Save без ответа — s-profile-23 (Typecase ad18c91).
    "app-contact-import/normal": "s-io-3",  # шаг 1 — свой кадр, не s-io-5 (Им20)
    "app-contact-import/preview": "s-io-5",
    "app-contact-import/report": "s-io-9",
    # Записка Typecase 111: шаг 1 календаря и задач, пустое Into после
    # броска на сведённый вид, отказ «не тот файл», коллекция не ответила.
    "app-event-import/normal": "s-io-15",
    "app-task-import/normal": "s-io-16",
    "app-contacts-import/normal": "s-io-17",
    "app-contact-import/refused": "s-io-18",
    "app-contact-import/unanswered": "s-io-19",
    "app-event-import/preview": "s-io-6",
    # Агенда на бумаге (U-10): тот же маршрут с ?print=1.
    "app-agenda-all/print": "print-1",
    # Остальное на бумаге (записка Typecase 132).
    "app-contacts/print": "print-2",
    "app-contact/print": "print-3",
    "app-tasks-all/print": "print-4",
    "app-note/print": "print-5",
    "app-note/source": "s-notes-27",
    "app-files-folder/print": "print-6",
    "app-agenda/print": "print-7",
    "app-notes-all/print": "print-8",  # записка Typecase 159
    # Список альбомов на бумаге (записки 293–296): заголовок «Albums · …»,
    # источники и подвал «N of N shown».
    "app-albums/print": "print-9",
    # Состояния поиска (записка Typecase 114): идёт, ничего не найдено, без
    # запроса, ничего не отмечено, слишком много обходов, не ответил никто,
    # остановлен.
    "app-search/running": "s-find-4",
    "app-search/nothing": "s-find-5",
    "app-search/noquery": "s-find-6",
    "app-search/unticked": "s-find-7",
    "app-search/toomany": "s-find-8",
    "app-search/noanswer": "s-find-9",
    "app-search/stopped": "s-find-10",
    # Поиск с почтой (M-6): сегмент Mail, папки ящиков среди источников и
    # строка о том, что сервер искал по заголовкам (s-mailbox-14).
    "app-search/mail": "s-mailbox-14",
    # Хронология человека с письмами (M-6): сегмент Mail, секция Mail рейла,
    # строки писем с from/to/cc и «Write a letter» в шапке (s-mailbox-21).
    "app-contact-timeline/mail": "s-mailbox-21",
    "app-event-import/report": "s-io-14",
    "app-task-import/preview": "s-io-7",
    "app-note-import/normal": "s-io-4",
    "app-note-import/preview": "s-io-8",
    "app-record-delete/normal": "s-agenda-26",
    "admin-reset/normal": "s-admin-13",
    "app-collections-new/silent": "s-profile-21",
    "app-collections-new/refused": "s-profile-6",
    # Ничего не подключено (states-1; замечание владельца 21.11.2026).
    "app-agenda-all/nothing": "states-1",
    # Каждый раздел так же (роды равны; владелец с телефона 24.11.2026).
    "app-contacts/nothing": "states-1",
    "app-tasks-all/nothing": "states-1",
    "app-notes-all/nothing": "states-1",
    "app-files/nothing": "states-37",  # записка Typecase 223 (задача 279)
    # Записки Typecase 210, 215: адрес держит корзина сервера (SV-30).
    "app-collections-new/trash": "s-profile-38",
    # Записка Typecase 112: листы коллекций из Connections (Р-75), их отказы
    # и итоги на странице Connections.
    "app-collections-new/account": "s-profile-29",
    "app-collections-new/none": "s-profile-28",
    "app-collections-rename/refused": "s-profile-30",
    "app-collections-rename/feed": "s-profile-33",
    "app-collections-move/storage": "s-profile-35",
    "app-settings-connections/delete-refused": "s-profile-31",
    "app-settings-connections/move-kept": "s-profile-32",
    "admin-reset/issued": "s-admin-14",
    "admin-reset/refused": "s-admin-16",
    "admin-reset/mismatch": "s-admin-20",
    # Прогоны, которые кадры и рисуют (Ад31, Ад33): проверка установки и
    # след обнаружения. До прогона своего кадра нет (В7, В8).
    "admin-install/report": "s-admin-4",
    # Проверка до первого прогона и отказ адреса (записка Typecase 79).
    "admin-install/normal": "s-admin-25",
    "admin-install/refused": "s-admin-26",
    "admin-dav/report": "s-admin-5",
    # Проверка DAV: пустая, обнаружение встало, второй этап (записка Typecase 80).
    "admin-dav/normal": "s-admin-27",
    "admin-dav/broken": "s-admin-28",
    "admin-dav/exercised": "s-admin-29",
    # Новое устройство по вкладкам, выдача открыта (Нс43).
    "app-settings-devices/link": "s-plan-1",
    "app-settings-devices/android": "s-plan-2",
    "app-settings-devices/thunderbird": "s-plan-4",
    "app-settings-devices/other": "s-plan-5",
    # Копии: без заданий — s-backup-6, список с заданиями — s-backup-1 (Нс54).
    "app-settings-backup/normal": "s-backup-6",
    "app-settings-backup/jobs": "s-backup-1",
    "app-settings-backup/job": "s-backup-2",
    # Лист внешнего запуска поверх списка заданий (записка Typecase 91).
    "app-settings-backup-trigger/normal": "s-backup-12",
    "app-settings-backup-trigger/issued": "s-backup-13",
    "app-settings-backup-trigger/off": "s-backup-14",
    # Восстановление на своей странице: шаг источника и сопоставление.
    "app-settings-backup-restore/normal": "s-backup-7",
    "app-settings-backup-restore/match": "s-backup-8",
    # Шаги восстановления и отчёт (записки Typecase 97, 99).
    "app-settings-backup-restore/file": "s-backup-15",
    "app-settings-backup-restore/too-large": "s-backup-16",
    "app-settings-backup-restore/server": "s-backup-17",
    # Шаг 2 архива с этого компьютера, открытого кусками (записка Typecase 109).
    "app-settings-backup-restore/file-match": "s-backup-20",
    "app-settings-backup-report/normal": "s-backup-18",
    # Депонирование у администратора и история пароля (записка Typecase 81).
    "admin-escrow/recovered": "s-admin-30",
    "admin-escrow/off": "s-admin-31",
    "admin-delete/normal": "s-admin-34",
    # Проба почты: ушла и отказ по полю (записка Typecase 82).
    "admin-settings/sent": "s-admin-32",
    "admin-settings/refused": "s-admin-33",
    # Публичные страницы (Пс1): все кадры маршрута — части (data-part),
    # у каждого вида страницы свой.
    # Готовая ссылка (Пб13): тот же лист после Create link.
    "app-publish/link": "s-publish-13",
    # «Send this link» (записка 105): лист над Published links, кадр без
    # data-screen.
    "app-mail-link/normal": "s-mail-4",
    # После Send и около него (записки Typecase 137, 139, 140): просмотр,
    # вопрос перед закрытием, отказ релея, итог «ушло не всем». Строки
    # страницы под закрывшимся письмом (s-mail-16) фикстурой нет: рейл кадра
    # не из набора (to-typecase.md, задача 241).
    "app-mail-preview/normal": "s-mail-14",
    "app-mail-close/normal": "s-mail-15",
    "app-mail-compose/refused": "s-mail-17",
    "app-mail-sent/normal": "s-mail-18",
    # Листы вложения (пакет 4 скана publish-mail, С30): у каждого кадра
    # data-part, канонического нет; normal — лист контакта, контакт выбран.
    "app-mail-attach/normal": "s-mail-12",
    "app-mail-attach/note": "s-mail-5",
    "app-mail-attach/calendar": "s-mail-10",
    "app-mail-attach/file": "s-mail-6",
    "app-mail-attach/folder": "s-mail-13",
    # Листы публикации по родам (записка 105): контакт, событие; готовая
    # бессрочная без почты; мёртвая строка списка.
    "app-publish/normal": "s-publish-3",
    "app-publish/event": "s-publish-19",
    "app-publish/link-never": "s-publish-22",
    "app-publish/note": "s-publish-4",
    "app-publish/folder": "s-publish-5",
    "app-files-published/gone": "s-publish-21",
    "p-token/normal": "s-publish-6",
    "p-token/addressbook": "s-publish-7",
    "p-token/note": "s-publish-8",
    "p-token/note-files-kept": "s-publish-23",
    "p-token/image": "s-publish-9",
    "p-token/text": "s-publish-10",
    "p-token/download": "s-publish-11",
    "p-token/folder": "s-publish-12",
    # Гостевые виды записки 122: весь календарь, пустая неделя, фильтр;
    # одна запись — событие, контакт, задача; список задач, тетрадь; PDF,
    # текст сверх потолка, вложенная и пустая папка; источник не ответил,
    # опубликованного больше нет.
    "p-token/whole": "s-publish-24",
    "p-token/whole-empty": "s-publish-25",
    "p-token/filtered": "s-publish-39",
    "p-token/event": "s-publish-16",
    "p-token/contact": "s-publish-26",
    "p-token/task": "s-publish-27",
    "p-token/tasks": "s-publish-28",
    "p-token/notebook": "s-publish-29",
    "p-token/pdf": "s-publish-33",
    "p-token/text-large": "s-publish-34",
    "p-token/subfolder": "s-publish-30",
    "p-token/folder-empty": "s-publish-36",
    "p-token/unanswered": "s-publish-37",
    "p-token/gone": "s-publish-38",
    "p-token/folder-cut": "s-publish-31",
    "p-token/book-empty": "s-publish-35",
    "app-record-delete/single": "s-tasks-18",
    "app-settings-connections/edit": "s-profile-16",
    # Нс30: диалог Connect account (s-profile-2), занятая подпись
    # (s-profile-11), панель подписки (s-profile-10, часть subscribe).
    "app-settings-connections/add": "s-profile-2",
    # Раздел Mail (почта, шаг 2): без ящика, папка, выбор, перенос на
    # сервере без UIDPLUS — кадры главы 7.24 без data-screen.
    "app-mail/none": "s-mailbox-2",
    "app-mail-folder/normal": "s-mailbox-1",
    "app-mail-folder/selected": "s-mailbox-3",
    "app-mail-folder/struck": "s-mailbox-5",
    # Меню папки (записка 283): своя папка и системная; листы переименования
    # и удаления папки.
    "app-mail-folder/menu": "s-mailbox-40",
    "app-mail-folder/system": "s-mailbox-43",
    "app-mail-rename/normal": "s-mailbox-41",
    "app-mail-delete/folder": "s-mailbox-42",
    "app-mail-move/normal": "s-mailbox-44",
    "app-mail-copy/normal": "s-mailbox-45",
    # Открытое письмо: меню шапки, обрезка с неизвестной кодировкой и
    # переведённое в текст письмо только HTML — фрагменты главы 7.24.
    "app-mail-letter/normal": "s-mailbox-6",
    "app-mail-letter/menu": "s-mailbox-7",
    "app-mail-letter/cut": "s-mailbox-8",
    "app-mail-letter/html": "s-mailbox-11",
    # Ответ со своего ящика (шаг 4): Reply all на письме, подпись ящика и
    # цитата в тексте, черновик в Drafts, потолок размера под вложениями.
    "app-mail-reply/normal": "s-mailbox-15",
    # «Add to calendar» у вложения .ics: импорт S-19, источник — вложение.
    "app-mail-calendar/normal": "s-mailbox-9",
    # «Save to files» у вложения: папка и имя по правилу S-20.
    "app-mail-files/normal": "s-mailbox-10",
    # Удаление навсегда: в корзине и без корзины.
    "app-mail-delete/normal": "s-mailbox-30",
    "app-mail-delete/notrash": "s-mailbox-31",
    # Лист чистки папки — как «удалить навсегда» без строки выгрузки
    # (записка 251).
    "app-mail-clean/normal": "s-mailbox-31",
    "app-settings-mailboxes-new/normal": "s-mailbox-22",
    "app-settings-mailboxes-new/closed": "s-mailbox-23",
    "app-settings-mailboxes-new/saved": "s-mailbox-25",
    "app-settings-mailboxes-folders/normal": "s-mailbox-24",
    "app-settings-mailboxes-edit/normal": "s-mailbox-27",
    # Записка Typecase 245 (задача 300): серверы руками, диалог до адреса,
    # отказ IMAP, Change одной роли, лист отключения ящика, Connections с
    # ящиками целиком.
    "app-settings-mailboxes-new/manual": "s-mailbox-34",
    "app-settings-mailboxes-new/empty": "s-mailbox-35",
    "app-settings-mailboxes-new/refused": "s-mailbox-36",
    "app-settings-mailboxes-folders/role": "s-mailbox-37",
    "app-settings-mailboxes-disconnect/normal": "s-mailbox-38",
    "app-settings-connections/mailboxes": "s-mailbox-26",
    "app-settings-connections/mailboxes-off": "s-mailbox-28",
    "app-settings-connections/label-taken": "s-profile-11",
    "app-settings-connections/feed": "s-profile-10",
    "app-settings-connections/edit-links": "s-profile-23",
    # Отказ логина, ни одного подключения, лист Disconnect (записка Typecase 92).
    "app-settings-connections/refused": "s-profile-24",
    # Новое устройство при закрытой выдаче (записка Typecase 93).
    "app-settings-devices/locked": "s-plan-6",
    "app-settings-connections/empty": "s-profile-25",
    # После Update collection list (записка Typecase 103).
    "app-settings-connections/found": "s-profile-27",
    # Вложения: папка не выбрана и недоступна (записка Typecase 93).
    "app-settings-attachments/unset": "attachments-5",
    # Новое задание копии (записка Typecase 99).
    "app-settings-backup/new": "s-backup-19",
    # Депонирование после восстановления (записка Typecase 99).
    "app-settings-escrow/history": "account-16",
    "app-settings-attachments/unavailable": "attachments-6",
    "app-settings-connections/shown": "s-profile-4",
    "app-settings-connections-disconnect/normal": "s-profile-26",
    # Альбомы: три вида одного альбома, пустой альбом, бумага и лист без мест.
    # Сводный список шага 1 — s-album-15: s-album-26, первый кадр адреса
    # /app/albums, рисует ещё и папку WebDAV как место (шаг 4).
    "app-albums/normal": "s-album-15",
    "app-albums/empty": "s-album-16",
    "app-album/normal": "s-album-1",
    "app-album/mosaic": "s-album-2",
    "app-album/date": "s-album-3",
    # Выделение в списке по дате (s-album-10, фрагмент): полоса выделения и
    # отметки строк, Remove from album, Select all и Clear selection.
    "app-album/selected": "s-album-10",
    "app-album/empty": "s-album-20",
    "app-album/print": "s-album-14",
    "app-albums-new/nowhere": "s-album-22",
}
# Без строки: app-contact-new/normal и app-event-new/normal — полные формы
# создания (`/new`) — свои кадры маршрута, s-contacts-27 (Typecase 4af7ad7,
# задача 59) и s-agenda-15 (Typecase 9e69804, задача 77).

def frame_by_id(fid):
    # Кадр шире обычного несёт второй класс (`frame cap900`, публичные
    # страницы s-publish-6, -12).
    m = re.search(r'<div class="frame(?: [^"]*)?" data-frame="%s"[^>]*>' % re.escape(fid), mock)
    if not m:
        return None
    nxt = re.compile(r'<div class="frame[ "]').search(mock, m.end())
    return mock[m.end():nxt.start() if nxt else len(mock)]

def as_kind(x):
    """Кадр рода пишет свой маршрут, карта — шаблон: сводим к шаблону."""
    return re.sub(r'/app/(contacts|calendar|tasks|notes)/', '/app/{kind}/', x)

def canon_frame(route):
    """Кадр маршрута: тот, что рисует экран целиком, а не его кусок.

    Сначала точное совпадение, и только потом по шаблону рода:
    `/app/calendar/{account}/{col}` и `/app/contacts/{account}/{col}` сводятся
    к одному шаблону, и без этого агенда сверялась с кадром контактов.
    """
    for exact in (True, False):
        for m in re.finditer(r'<div class="frame"([^>]*)>', mock):
            attrs = m.group(1)
            if 'data-part=' in attrs:
                continue
            ds = re.search(r'data-screen="([^"]+)"', attrs)
            if not ds:
                continue
            names = ds.group(1).split()
            hit = route in names if exact else as_kind(route) in [as_kind(s) for s in names]
            if hit:
                nxt = mock.find('<div class="frame"', m.end())
                return mock[m.end():nxt if nxt > 0 else len(mock)]
    return None

def frame_mailboxes(frame):
    """Ящики раздела Mail (s-mailbox-1): подпись и её папки, как фикстура."""
    at = frame.find('<div class="tc-main')
    rail = frame[:at] if at >= 0 else frame
    boxes = []
    for sec in re.finditer(r'<div class="tc-railsec">(.*?)(?=<div class="tc-railsec">|<div class="tc-railfoot">|\Z)', rail, re.S):
        block = sec.group(1)
        lab = re.search(r'<div class="tc-rubric">.*?<span class="tc-mark[^"]*"[^>]*></span>([^<]*)</span>', block, re.S)
        if not lab:
            continue
        closed = 'class="tc-dim--danger"' in block
        rows = []
        for m in re.finditer(r'<div class="((?:[^" ]+ )*tc-tree__row[^"]*)">(.*?)</div>', block, re.S):
            name = re.search(r'</svg>([^<]*)', m.group(2))
            num = re.search(r'<span class="tc-num">([^<]*)</span>', m.group(2))
            rows.append((name.group(1) if name else "",
                         "—" if num is None else num.group(1),
                         "on" if "is-on" in m.group(1).split() else "off"))
        boxes.append((lab.group(1), rows, closed))
    return boxes


def fixture_mailboxes(data):
    """То же из фикстуры: у не ответившего ящика папок нет — прочерк (не отвечал)."""
    rail = data.get("rail") or {}
    boxes = []
    for b in rail.get("mailboxes") or []:
        closed = bool(b.get("failed"))
        rows = [] if closed else [
            (f.get("label"), "—" if f.get("unread") is None else str(f.get("unread")),
             "on" if f.get("on") else "off")
            for f in b.get("folders") or []]
        boxes.append((b.get("label"), rows, closed))
    return boxes


def frame_rail(frame):
    cols = []
    # Только рейл: он в разметке раньше главной области (tc-main), а строки-отметки
    # бывают и в формах главной («What to copy» задания копии, s-backup-2).
    at = frame.find('<div class="tc-main')
    rail = frame[:at] if at >= 0 else frame
    # Модификаторы стоят в классе с любой стороны: "tc-tickrow is-all is-on".
    # Шаблон — сразу строка рейла: общий <div class="..."> съел бы внешнюю
    # секцию до первого </div> вместе с первой строкой.
    for m in re.finditer(r'<div class="((?:[^" ]+ )*tc-tickrow(?: [^"]*)?)">(.*?)</div>', rail, re.S):
        classes = m.group(1).split()
        # Название — ссылка на коллекцию, где её страница есть (задача
        # Typecase 292), и простая надпись, где нет.
        lab = re.search(r'<(?:span|a) class="tc-tickrow__label"[^>]*>([^<]*)</(?:span|a)>', m.group(2))
        meta = re.search(r'<span class="tc-tickrow__meta">([^<]*)</span>', m.group(2))
        if lab:
            # Число — только цифры. «ro» у ленты и причина у не ответившей
            # коллекции («password · 401») стоят на месте числа, но числом не
            # являются: счёта у такой строки нет, как и прочерка у фикстуры.
            # Строка без места под число — тоже строка: снятая коллекция
            # только для чтения («Public» в s-files-6) рисуется без него, и
            # пропуск её делал состав рейла короче, чем он есть.
            num = meta.group(1).strip() if meta else "—"
            cols.append((lab.group(1), num if num.isdigit() else "—",
                         "off" if "is-off" in classes else "on"))
    # Строки навигации собираются по самим строкам, а не по обёртке: рейл
    # настроек делит их на два `tc-nav`, и поиск по первому видел одну строку
    # из девяти — и считал полный рейл расхождением.
    # Двойники пунктов под «⋯» (Nav.Fold, записка Typecase 290) — не строки
    # навигатора: их не считаем.
    frame = re.sub(r'<details class="tc-nav__more">.*?</details>', '', frame, flags=re.S)
    nav = []
    for a in re.finditer(r'<a[^>]*class="[^"]*tc-nav__item[^"]*"[^>]*>(.*?)</a>', frame, re.S):
        num = re.search(r'<span class="tc-num">([^<]*)</span>', a.group(1))
        # У возврата две подписи: полная — рейла, короткая — нижней панели
        # телефона (NavItem.Short); сервер шлёт полную, сверяется она.
        body = re.sub(r'<span class="tc-nav__short">.*?</span>', '', a.group(1))
        lab = re.sub(r'<[^>]+>', '', re.sub(r'<span class="tc-num">.*?</span>', '', body)).strip()
        # Строка без подписи — не строка: в кадрах так стоит пустой
        # якорь того же класса, и считать его значило бы требовать от сервера
        # безымянного действия.
        if lab == "":
            continue
        nav.append((lab, num.group(1) if num else None))
    return cols, nav

def fixture_rail(data):
    rail = data.get("rail") or {}
    cols = [(r.get("label"),
             "—" if r.get("count") is None else str(r.get("count")),
             "off" if r.get("tick") == "off" else "on")
            for s in rail.get("sections") or [] for r in s.get("rows") or []]
    nav = [(n.get("label"), None if n.get("count") is None else str(n.get("count")))
           for n in rail.get("nav") or []]
    return cols, nav

drift = []
for p in sorted(glob.glob(os.path.join(SPEC, "fixtures", "*", "*.json"))):
    d = os.path.basename(os.path.dirname(p))
    state = os.path.splitext(os.path.basename(p))[0]
    if d not in FIXTURE_SCREEN:
        drift.append("%s: каталог не назван в FIXTURE_SCREEN — неизвестно, какой кадр сверять" % d)
        continue
    key = "%s/%s" % (d, state)
    frame = frame_by_id(STATE_FRAME[key]) if key in STATE_FRAME else canon_frame(FIXTURE_SCREEN[d])
    if frame is None:
        drift.append("%s: нет кадра для %s" % (key, STATE_FRAME.get(key, FIXTURE_SCREEN[d])))
        continue
    try:
        data = json.load(io.open(p, encoding="utf-8"))
    except Exception:
        continue                      # об этом уже сказала проверка 7
    # Лист рисуется поверх экрана: рейл в кадре — того экрана, что под ним,
    # а у фикстуры листа рейла нет вовсе (SHEETS).
    if d in SHEETS:
        continue
    fc, fn = frame_rail(frame)
    xc, xn = fixture_rail(data)
    where = "%s/%s" % (d, state)
    # Кадр и фикстура обязаны сойтись в том, что экран показывает, и только
    # в этом.
    #
    # Не в порядке коллекций: его задаёт DAV-сервер, Carrel его сохраняет
    # (кадры так и рисуют — «Личный, Работа, Дни рождения»), а в наборе
    # порядок даёт davtest, который сортирует по пути. Требовать совпадения
    # значило бы требовать от тестового сервера порядка боевого.
    #
    # Не в числах: README набора говорит, что 248, 51 и 13 в макете —
    # иллюстрация, а фикстура несёт числа набора (решение 20.09.2026).
    # Сверяется прочерк: «—» в кадре — это «не отвечала», и в фикстуре ему
    # обязан отвечать null, а не ноль.
    # Кадр-фрагмент, нарисованный без оболочки (колонка выдачи поиска,
    # s-find-5…-10) или оболочкой без рейла (карточка связанной записи,
    # s-contacts-33, записка Typecase 117), и страница на бумаге (print-1,
    # U-10): рейла они не рисуют, и сверять его не с чем.
    if ('class="frag"' in frame or 'tc-root--print' in frame) and 'tc-shell' not in frame:
        continue
    if 'class="frag"' in frame and 'tc-shell__body--no-rail' in frame:
        continue
    # Ящики почты — своя рубрика рейла со своими папками (s-mailbox-1): рейл
    # раздела Mail сверяется по ним, счёт папки — как счёт строки: прочерк
    # значит «не было счёта» (у не ответившего ящика папок нет вовсе).
    if fixture_mailboxes(data) or frame_mailboxes(frame):
        fm, xm = frame_mailboxes(frame), fixture_mailboxes(data)
        if [b[0] for b in fm] != [b[0] for b in xm]:
            drift.append("%s: ящики рейла: кадр %s, фикстура %s"
                         % (where, [b[0] for b in fm], [b[0] for b in xm]))
        else:
            for (lab, fr, fc), (_, xr, xc) in zip(fm, xm):
                if fc != xc:
                    drift.append("%s: ящик «%s»: кадр %s, фикстура %s"
                                 % (where, lab, "не отвечал" if fc else "папки", "не отвечал" if xc else "папки"))
                    continue
                if [r[0] for r in fr] != [r[0] for r in xr]:
                    drift.append("%s: папки «%s»: кадр %s, фикстура %s"
                                 % (where, lab, [r[0] for r in fr], [r[0] for r in xr]))
                    continue
                if state == "normal":
                    for (name, num, on), (_, xnum, xon) in zip(fr, xr):
                        if (num == "—") != (xnum == "—") or on != xon:
                            drift.append("%s: папка «%s»: кадр %s, фикстура %s"
                                         % (where, name, ("—" if num == "—" else "число", on),
                                            ("—" if xnum == "—" else "число", xon)))
        if [n[0] for n in fn] != [n[0] for n in xn]:
            drift.append("%s: навигация: кадр %s, фикстура %s"
                         % (where, [n[0] for n in fn], [n[0] for n in xn]))
        continue
    if sorted(c[0] for c in fc) != sorted(c[0] for c in xc):
        drift.append("%s: коллекции рейла: кадр %s, фикстура %s"
                     % (where, sorted(c[0] for c in fc), sorted(c[0] for c in xc)))
    elif state == "normal":
        marks = dict((c[0], (c[1] == "—", c[2])) for c in fc)
        for lab, num, tick in xc:
            dash, on = marks[lab]
            if (num == "—") != dash or tick != on:
                drift.append("%s: коллекция «%s»: кадр %s, фикстура %s"
                             % (where, lab, ("—" if dash else "число", on), (num, tick)))
        if [n[0] for n in fn] != [n[0] for n in xn]:
            drift.append("%s: навигация: кадр %s, фикстура %s"
                         % (where, [n[0] for n in fn], [n[0] for n in xn]))
known, red = [], []
held = set()  # строки FRAME_TODO и SERVER_TODO, которым нашлось расхождение
for d in drift:
    # Ключ — «каталог: что расходится», без состояния: кадр неверен для
    # экрана, а не для одного из его состояний. Строка может назвать и одно
    # состояние — «каталог/состояние:» — когда кадр неверен только в нём.
    flat = re.sub(r'^([^/]+)/[^:]+:', lambda m: m.group(1) + ':', d)
    exact = re.sub(r'^([^/]+/[^:]+):', lambda m: m.group(1) + ':', d)
    for who, todo in (("Typecase", FRAME_TODO), ("сервер", SERVER_TODO)):
        hit = [k for k in todo if flat.startswith(k) or exact.startswith(k)]
        if hit:
            known.append("ждёт %s: %s — %s" % (who, hit[0], todo[hit[0]]))
            held.add(hit[0])
            break
    else:
        red.append(d)
check("8. фикстура рисуется в свой кадр", red)
for k in sorted(set(known)):
    print("         " + k)

# 9. Основная кнопка и моноширинное поле — как в кадре.
# Кадр рисует основное действие классом is-primary у tc-btn, поле, куда
# набирают логин, адрес, код или UID, — is-mono у tc-in. Модель говорит то
# же: Action.Primary и FormRow.Mono (C-6). Сверяется по подписи: действие
# фикстуры, чью подпись кадр рисует кнопкой, основное ровно тогда, когда
# кадр рисует её is-primary; строка формы, чью подпись кадр рисует полем, —
# моноширинная ровно тогда, когда поле is-mono. Подпись, которую кадр рисует
# и так и так, не сверяется: по ней не понять, о какой кнопке речь.
def tag_text(s):
    s = re.sub(r'<svg.*?</svg>', '', s, flags=re.S)
    s = re.sub(r'<[^>]+>', ' ', s)
    return " ".join(html_unescape(s).split())

def html_unescape(s):
    import html
    return html.unescape(s)

def frame_buttons(frame):
    """Подпись кнопки -> множество «основная ли» по всем её местам в кадре."""
    out = {}
    # Apply отметки полосы (tc-checkform__apply, Typecase 5b9d0a9, задача 67)
    # отправляет форму без сценариев — кнопка библиотеки, не действие модели:
    # у формы «Compact rows» действий нет. Сверять с ней Apply меню столбцов
    # (columns.apply, основная в своём кадре s-contacts-25) значило бы сверять
    # чужую кнопку.
    frame = re.sub(r'<span class="tc-checkform__apply">.*?</span>', '', frame, flags=re.S)
    for m in re.finditer(r'<(button|a) class="(tc-btn(?: [^"]*)?)"[^>]*>(.*?)</\1>', frame, re.S):
        lab = tag_text(m.group(3))
        if lab:
            out.setdefault(lab, set()).add("is-primary" in m.group(2).split())
    return out

def frame_inputs(frame):
    """Подпись поля -> множество «моноширинное ли»."""
    out = {}
    for m in re.finditer(r'<(input|textarea)\s[^>]*>', frame):
        tag = m.group(0)
        c = re.search(r'class="([^"]*)"', tag)
        if not c or "tc-in" not in c.group(1).split():
            continue
        lab = None
        before = frame[:m.start()]
        i = before.rfind('<div class="tc-field')
        if i >= 0:
            seg = before[i:]
            if seg.count("<div") > seg.count("</div>"):
                l = re.search(r'<label>(.*?)</label>', seg, re.S)
                if l:
                    lab = tag_text(re.sub(r'<span class="tc-dim">.*?</span>', '', l.group(1), flags=re.S))
        if not lab:
            a = re.search(r'aria-label="([^"]*)"', tag)
            lab = html_unescape(a.group(1)) if a else None
        if lab:
            out.setdefault(lab, set()).add("is-mono" in c.group(1).split())
    return out

def walk(x, acts, rows):
    if isinstance(x, dict):
        # A row of the rail's nav (nav.*) is a link of the rail, not a
        # button: the frame draws it tc-nav__item, and a screen whose button
        # has the same words («Back to list» of the import's report) is not
        # its double.
        if "label" in x and "method" in x and "id" in x and "enabled" in x and not str(x.get("id", "")).startswith("nav."):
            acts.append(x)
        if "name" in x and "kind" in x and "label" in x and x.get("kind") != "hidden":
            rows.append(x)
        for k, v in x.items():
            if k == "under":
                continue              # экран под листом держат его фикстуры (C-6 Under)
            if k == "foot":
                continue              # подвал рейла — кнопки-значки без подписи (Rail.Foot): «Connect account» в нём не двойник основной кнопки пустого экрана (states-1)
            walk(v, acts, rows)
    elif isinstance(x, list):
        for v in x:
            walk(v, acts, rows)

marks, known9 = [], []
for p in sorted(glob.glob(os.path.join(SPEC, "fixtures", "*", "*.json"))):
    d = os.path.basename(os.path.dirname(p))
    state = os.path.splitext(os.path.basename(p))[0]
    key = "%s/%s" % (d, state)
    if d not in FIXTURE_SCREEN:
        continue                      # об этом уже сказала проверка 8
    frame = frame_by_id(STATE_FRAME[key]) if key in STATE_FRAME else canon_frame(FIXTURE_SCREEN[d])
    if frame is None:
        continue
    frame = frame.split("<figcaption")[0]
    try:
        data = json.load(io.open(p, encoding="utf-8"))
    except Exception:
        continue
    acts, rows = [], []
    walk(data, acts, rows)
    fb, fi = frame_buttons(frame), frame_inputs(frame)
    for a in acts:
        lab = " ".join(str(a.get("label") or "").split())
        drawn = fb.get(lab)
        if drawn is None or len(drawn) != 1:
            continue
        want = next(iter(drawn))
        if bool(a.get("primary")) != want:
            marks.append("%s: «%s» (%s) — кадр рисует %s" % (key, lab, a.get("id"),
                         "основной" if want else "не основной"))
            flat = "%s: «%s» (%s)" % (d, lab, a.get("id"))
            if flat in SERVER_TODO:
                known9.append("ждёт сервер: %s — %s" % (flat, SERVER_TODO[flat]))
                held.add(flat)
                marks.pop()
    for r in rows:
        lab = " ".join(str(r.get("label") or "").split())
        drawn = fi.get(lab)
        if drawn is None or len(drawn) != 1:
            continue
        want = next(iter(drawn))
        if bool(r.get("mono")) != want:
            marks.append("%s: поле «%s» (%s) — кадр рисует %s" % (key, lab, r.get("name"),
                         "моноширинным" if want else "обычным"))
check("9. основная кнопка и моноширинное поле — как в кадре", sorted(set(marks)))
for k in sorted(set(known9)):
    print("         " + k)

# 9b. Исключение проверок 8 и 9, которому расхождения не нашлось, уходит:
# закрылось — строка уходит, а не лежит разрешением, которое никто не видит.
check("9b. строки FRAME_TODO и SERVER_TODO держат расхождение",
      sorted("%s: %s" % (name, k)
             for name, todo in (("FRAME_TODO", FRAME_TODO), ("SERVER_TODO", SERVER_TODO))
             for k in todo if k not in held))

print()
print("ИТОГ: %d красных проверок" % len(fails))
sys.exit(1 if fails else 0)
