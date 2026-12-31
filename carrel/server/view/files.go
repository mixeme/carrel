package view

type FilesRootPage struct {
	Shell
	// Subtitle — под заголовком: «2 of 3 storages on 2 servers» (s-files-6):
	// отмечено из живых хранилищ и на скольких подключениях они все
	Subtitle    Text                `json:"subtitle"`
	Collections []FileCollectionRow `json:"collections"`
	// Note — сообщение под таблицей (s-files-6): что такое корень и, когда
	// есть снятые хранилища, кто не отмечен — их имена жирным, «‹Public› is
	// not ticked, so it is not here.»; пусто — показать нечего
	Note  Runs    `json:"note"`
	Empty *Notice `json:"empty"` // ни одной папки: почему пусто и что сделать
}
type FileCollectionRow struct {
	Href     string          `json:"href"`
	Label    Text            `json:"label"`
	Stamp    Stamp           `json:"stamp"`
	Server   Text            `json:"server"` // подключение — столбец Server моноширинно, «sftpgo · vps» (s-files-6)
	Colour   Colour          `json:"colour"`
	ReadOnly bool            `json:"readOnly"`
	Purpose  Text            `json:"purpose"` // вложения, публикации
	State    CollectionState `json:"state"`
}

type FilesPage struct {
	Shell
	// Subtitle — строка под заголовком папки: подключение хранилища,
	// «sftpgo · vps» (s-files-1, s-files-15)
	Subtitle Text `json:"subtitle"`
	// Colour — метка хранилища перед строкой Subtitle, как у источника в
	// рейле (s-files-1: «▍ sftpgo · vps · 4 items»); пусто — метки нет
	Colour Colour `json:"colour,omitempty"`
	// Count — сколько в папке, «5 items», «1 item», «0 items», после метки
	// папки вложений (s-files-1, states-32): всё, что в ней лежит, а не то,
	// что оставил фильтр; пусто — папка не прочитана (states-33)
	Count Text `json:"count"`
	// ReadOnly — хранилище только для чтения: бейдж «read-only» после счёта
	// (states-34, записка Typecase 87); слово — экрана
	ReadOnly bool `json:"readOnly"`
	// Attachments — эта папка — папка вложений (S-20): метка «attachment
	// folder» в строке под заголовком (s-files-1); слово — экрана
	Attachments bool      `json:"attachments"`
	Crumbs      []Crumb   `json:"crumbs"`
	Bar         ListBar   `json:"bar"`
	View        FileView  `json:"view"` // список или плитки
	Rows        []FileRow `json:"rows"`
	// Empty — в папке ничего нет (states-32): «This folder is empty.», что с
	// ней сделать и кнопки шапки — Upload со стрелкой и New folder; у
	// хранилища только для чтения — один заголовок. Полосы и таблицы у такой
	// папки нет. nil — в папке что-то лежит (и когда всё скрыл фильтр)
	Empty *Notice `json:"empty"`
	// Unread — сервер хранилища не ответил (states-33): на экране шапка без
	// счёта и сообщение из Notices; строк, полосы и очереди нет
	Unread bool           `json:"unread"`
	Queue  *TransferQueue `json:"queue"`
	Tree   *FileTree      `json:"tree"` // дерево выбора; на странице раздела nil
	// Select — форма выделения (s-files-5; решение владельца 09.10.2026):
	// POST на адрес операций папки (…/op/…) со скрытым _csrf; Target — main,
	// а Select — адрес папки с её запросом без выделения и без details: его
	// спрашивает живой слой сменой отметки и ставит ответ в main (записка
	// Typecase 292). Отметка строки и плитки — поле этой формы SelectField
	// со значением — именем строки, отмеченное у выделенных
	// (FileRow.Selected); операции полосы выделения — Rename, Move, Copy,
	// Delete — её кнопки (Action.Submits, операция — в адресе кнопки; свои
	// цели — sheet). Без сценариев полоса выделения стоит всегда, поэтому
	// операции приходят и когда ничего не выделено. Actions — «Select all»
	// (files.select.all, Pick all, папка, где выделены все её показанные
	// строки) и «Clear selection» (files.select.clear, Pick none, папка без
	// select и item), пока выделено адресом; Href — для работы без сценария
	Select *Form `json:"select"`
	// SelectField — имя поля отметки формы Select: «item»
	SelectField string `json:"selectField"`
}
type Crumb struct {
	Label Text   `json:"label"`
	Href  string `json:"href"`
}
type FileRow struct {
	Href string `json:"href"`
	// Open — адрес имени строки (s-files-1): у папки — она сама (как Href),
	// у файла — его папка с ним выделенным; Href файла — скачивание
	Open     string `json:"open"`
	Name     Text   `json:"name"`
	IsDir    bool   `json:"isDir"`
	Type     Text   `json:"type"`
	Size     Size   `json:"size"`
	Modified When   `json:"modified"` // числами: «2026-08-10 11:07» (s-files-1)
	Thumb    string `json:"thumb"`    // адрес миниатюры; пусто — значок типа
	// Icon — значок строки по типу (s-files-1): i-file у папки, i-img у
	// картинки, i-doc у прочего
	Icon string `json:"icon"`
	// Note — почему у картинки нет миниатюры: «too large» — больше потолка
	// миниатюры (s-files-5); у прочих пусто
	Note Text `json:"note,omitempty"`
	// Items — у папки: сколько в ней, «34 items», «1 item», «0 items»
	// (s-files-1: Type «folder · 34 items»; s-files-5: плитка «12 items»).
	// Число — из того же PROPFIND папки, где сервер его называет (Nextcloud),
	// иначе — из папки, которую эта сессия уже читала; пусто — неизвестно
	// (не «0 items»). У файла пусто
	Items Text `json:"items,omitempty"`
	// Dimensions — у картинки: ширина и высота, «4032×3024» (s-files-5:
	// «2.8 MB · 4032×3024»), — у одной выбранной, из начала файла (S-17);
	// у прочих пусто
	Dimensions Text       `json:"dimensions,omitempty"`
	Selected   bool       `json:"selected"`
	Menu       []MenuItem `json:"menu"`
}
type TransferQueue struct {
	// Title — шапка очереди (s-files-2): «Uploading 2 of 3» — пока строка
	// ждёт ответа, которая она по счёту; всё решено — «Uploaded 2 of 3»,
	// сколько сделано; глагол — по роду строк (Moving, Copying, Renaming,
	// Transferring у разных)
	Title Text          `json:"title"`
	Total Size          `json:"total"` // объём файлов очереди моноширинно: «12.4 MB»
	Rows  []TransferRow `json:"rows"`
	// Note — почему: отказы строк и отказ загрузки целиком, через « · »;
	// пусто — сказать нечего
	Note Text `json:"note"`
	// Hidden — очередь свёрнута в строку шапки (s-files-3): список не
	// рисуется. Toggle — Hide или Show: адрес той же папки со свёрнутой
	// (queue=0) или развёрнутой очередью (GET); у очереди-фрагмента
	// (ответ загрузки) nil — папки и её запроса в нём нет
	Hidden bool    `json:"hidden"`
	Toggle *Action `json:"toggle"`
}
type TransferRow struct {
	Name    Text    `json:"name"`
	Size    Size    `json:"size"`
	Percent int     `json:"percent"`
	State   OpState `json:"state"` // C-8
	// Reason — у строки, которой отказано и ответить нечем (s-files-24):
	// почему, коротко, рядом с именем — «server requires the file size»; что с
	// этим делать, говорит TransferQueue.Note. У прочих строк пусто
	Reason   Text       `json:"reason"`
	Question *NameClash `json:"question"` // занятое имя — вопрос на месте, а не настройка
	Actions  []Action   `json:"actions"`
}

// NameClash — Keep both · Replace · Skip (s-files-2): Replace перезаписывает
// осознанно, единственная запись без предусловия (S-17.1).
type NameClash struct {
	Name    Text     `json:"name"`
	Options []Action `json:"options"`
	// Form — у загрузки: одна форма ответа (multipart, csrf; записка
	// Typecase 100). Keep both и Replace — поля выбора файла этой формы,
	// File — имя поля (keep, replace): ответ — то поле, в котором пришёл
	// файл; Skip шлёт её с answer=skip. nil — у переноса, где у каждого
	// ответа свой POST
	Form *Form `json:"form"`
}

// FileServer — сервер в выборе шапки листа с деревом (s-files-4,
// s-notes-11, s-files-16: «Server»): подключение, у которого есть
// хранилища файлов. On — выбранный: дерево листа показывает его хранилища;
// Href — тот же лист с этим сервером (GET), у выбранного пусто
// FileServer — пункт меню подключений в шапке листа (s-files-26): ссылка
// на тот же лист над этим сервером, у открытого тоже (On); не ответивший в
// этом сеансе — без ссылки, с причиной («webdav · nas did not answer.»)
type FileServer struct {
	Label  Text   `json:"label"`
	Href   string `json:"href"`
	On     bool   `json:"on"`
	Reason Text   `json:"reason,omitempty"`
}

type FileTree struct {
	Nodes  []FileTreeNode `json:"nodes"`
	Chosen string         `json:"chosen"`
	// Field — у дерева листа переноса и копии (s-files-4): имя поля формы
	// листа, которым узел отмечают, — «to», значение — ID узла; у узла
	// только для чтения отметка выключена. Пусто — дерево выбирает адресом
	// узла (Href): листы выбора
	Field string `json:"field"`
	// New — «New folder» в рубрике дерева (s-files-4, s-notes-11): папка
	// заводится в выбранной и сразу выбирается; nil — дерево без неё
	New *Action `json:"new"`
	// Name — строка имени над деревом, которую открывает New (s-files-13):
	// поле name «Name of the new folder», Create и Cancel; Action — New.Href.
	// После отказа строка приходит с набранным, отказ — под ней. nil — у
	// дерева нет New или она выключена
	Name *Form `json:"name"`
}
type FileTreeNode struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// Stamp — пусто: сервер называет шапка листа (FileServer), корень
	// хранилища его не повторяет
	Stamp    Stamp          `json:"stamp"`
	ReadOnly bool           `json:"readOnly"`
	Children []FileTreeNode `json:"children"`
	Expanded bool           `json:"expanded"`
	// File — узел-файл дерева, из которого выбирают файл (From Files у
	// Attach); у дерева папок таких узлов нет
	File bool `json:"file,omitempty"`
	// Size и Lands — у узла-файла дерева From Files (s-files-16): размер и
	// «inside» — ляжет в запись — или «link» — запись сошлётся на него, по
	// правилу вложения (S-20); у прочих узлов пусто
	Size  Size `json:"size,omitempty"`
	Lands Text `json:"lands,omitempty"`
	// Attachments — это папка вложений (бейдж «attachment folder», s-notes-11);
	// Fresh — папка только что заведена New folder этого листа («just
	// created»); слова — экрана
	Attachments bool `json:"attachments,omitempty"`
	Fresh       bool `json:"fresh,omitempty"`
	// Here — в этой папке лежит то, что переносят или копируют (лист
	// операции, s-files-4, -11, -13, -25: «the items are here»), выбран
	// узел или нет (решение владельца 31.10.2026, записка Typecase 152);
	// слова — экрана
	Here bool `json:"here,omitempty"`
	// Href — тот же лист, где выбран этот узел (GET; у листа операции —
	// адрес op без go, с to=ID): без сценариев узел выбирает ссылкой;
	// недоступный узел — пусто
	Href string `json:"href,omitempty"`
}

type FilePickerSheet struct {
	Title   Text `json:"title"`   // «Upload files» (s-notes-11), «Attach from Files» (s-files-16)
	Subject Text `json:"subject"` // для чего: «to «Собрать чемодан»»; пусто — строки нет
	Purpose Text `json:"purpose"` // зачем выбирают: папка вложений, назначение копии, файл для вложения; остаётся и при отказе
	// Where — выбранная папка путём, «Documents / carrel / 2026-08» (выбор в
	// шапке листа загрузки, s-notes-11, s-files-19); пусто — не выбрана или
	// у листа шапки выбора нет
	Where Text `json:"where"`
	// Servers — выбор сервера в шапке листа; Tree — хранилища выбранного
	Servers []FileServer `json:"servers"`
	Tree    FileTree     `json:"tree"`
	// Failure — отказ: New folder не завёл папку (под строкой имени, как
	// FileOpSheet.Failure, s-files-19) или папку нельзя выбрать; nil — отказа
	// не было
	Failure *Notice  `json:"failure"`
	Actions []Action `json:"actions"`
}

type FileOpSheet struct {
	Op    FileOp `json:"op"`    // C-8
	Title Text   `json:"title"` // «Move 3 items» (s-files-4)
	// Subject — где: у переноса и копии «from Documents / carrel /
	// attachments» (s-files-4), у переименования и удаления — путь без
	// «from» (s-files-21, -22)
	Subject Text   `json:"subject"`
	Items   []Text `json:"items"`
	// Servers — выбор сервера в шапке листа переноса и копии; Target —
	// хранилища выбранного. У прочих операций пусто
	Servers []FileServer `json:"servers"`
	Target  *FileTree    `json:"target"`
	// Alert — у удаления, тревогой перед Warning (s-files-22): что копии нет
	// — «Carrel keeps no copy: this cannot be undone.»; у одной папки
	// (s-files-27) и у выбора с папками — сперва что уходит всё, что в них.
	// У прочих операций пусто
	Alert Runs `json:"alert"`
	// References — у удаления: что указывает на удаляемое сейчас
	// (опубликованные ссылки, папка вложений), блоком «What is pointing at
	// it now», как у коллекции (подпись s-files-22). Пусто — не на что
	References []Reference `json:"references,omitempty"`
	// Warning — что сделает операция: перенос на одном сервере — MOVE
	// (моноширинно, s-files-4), между хранилищами — скачивание и загрузка;
	// переименование — кого заденет новый адрес (s-files-21); удаление —
	// что вложений в записях никто не искал (s-files-22, -27)
	Warning Runs    `json:"warning"`
	Failure *Notice `json:"failure"` // New folder не завёл папку; nil — отказа не было
	// У листа New folder (Op new, s-files-23): Title «New folder», Subject «in
	// Documents / carrel / attachments», Form — POST на адрес mkcol с полем
	// name «Name», Failure — отказ под полем (имя занято: та же фраза, что в
	// листе переноса), Actions — Create (кнопка формы) и Cancel
	//
	// Form — форма листа. У переименования: POST на адрес подтверждения
	// (go=1), скрытый _csrf и поле name — новое имя, сначала нынешнее,
	// курсор в нём; Rename листа отправляет её. У переноса и копии
	// (s-files-4): POST на адрес подтверждения со скрытым _csrf, цель — поле
	// Target.Field, отметка узла дерева; «Move» и «Copy» — кнопка этой
	// формы (Submits). Пока выбранная папка целью быть не может, кнопка
	// выключена с причиной, а форма стоит: адрес узла (Href) — лист с ним
	// выбранным и кнопкой, какая она для него. У удаления nil
	Form    *Form    `json:"form"`
	Actions []Action `json:"actions"`
}

type PublishedLinksPage struct {
	Shell
	// Subtitle — под заголовком (s-publish-1): «Read-only, one object or one
	// collection per link»; у локального экземпляра — и «this instance is
	// local: the link opens only from your network» тревогой
	Subtitle Runs           `json:"subtitle"`
	Rows     []PublishedRow `json:"rows"`
	// Empty — ни одной выданной ссылки (s-publish-18): «No links are
	// published.» и где ссылку делают; nil — ссылки есть
	Empty *Notice `json:"empty"`
}
type PublishedRow struct {
	Title Text `json:"title"`
	// Href — где опубликованное в Carrel: название ведёт туда (s-publish-1:
	// «смета-подрядчик.pdf» — к файлу, «Личный · 10–31 August» — к агенде с
	// первого дня ссылки); у мёртвой и у того, чего Carrel не нашёл, пусто
	Href string `json:"href"`
	// Kind — что за ссылка словом (s-publish-1): у коллекции — её род,
	// «calendar», «address book», «task list», «notebook»; у записи — род
	// записи, «event», «contact», «task», «note»; «file», «folder»
	Kind  Text  `json:"kind"`
	Stamp Stamp `json:"stamp"`
	// Colour — метка коллекции у ссылки на коллекцию и запись; Icon — значок
	// у файла (i-doc) и папки (i-file); у прочих пусто
	Colour Colour `json:"colour,omitempty"`
	Icon   string `json:"icon,omitempty"`
	Link   Text   `json:"link"`
	// Address — ссылка целиком, со схемой и узлом: её берёт Copy
	// (s-publish-1: «https://carrel.example/p/9c1f4e»); Link — путь
	Address Text `json:"address"`
	// Created, Expires, LastSeen — числами, моноширинно в таблице
	// (s-publish-1; слово владельца 09.10.2026 — пока как в кадре):
	// «2026-08-10», «2026-09-08» или «No expiry», «2026-08-10 08:41» или
	// «never opened»
	Created  When `json:"created"`
	Expires  Text `json:"expires"`
	LastSeen When `json:"lastSeen"`
	// Unopened — ссылку ни разу не открывали: LastSeen приглушён
	Unopened bool `json:"unopened"`
	// Gone — то, что ссылка открывала, ушло, и Carrel не смог за ним
	// последовать (Б41): запись удалена, перенесена под неизвестным UID,
	// коллекция удалена; строка — подсказка плашки «no longer there»
	// (s-publish-21), Expires — «—», Copy и Send выключены с причиной;
	// пусто — ссылка жива
	Gone Text `json:"gone,omitempty"`
	// Missing — сколько записей коллекции не вошло в ссылку при последнем
	// чтении гостем: Carrel их не разобрал, и гостю они не отдаются (решение
	// владельца 04.11.2026, Б3) — бейдж рядом с именем, «1 record not in the
	// link»; MissingHint — его подсказка, «Carrel could not read it: invalid
	// vCard. Unchanged on the server.» (s-publish-40, задача Typecase 255);
	// пусто — вошли все или ссылку ещё не открывали
	Missing     Text `json:"missing,omitempty"`
	MissingHint Text `json:"missingHint,omitempty"`
	Opens       int  `json:"opens"`
	// ID — номер ссылки (не её секрет): значение `id` кнопки Revoke, которая
	// отправляет общую форму списка `POST /app/publish?op=revoke`
	// (s-publish-1, записка Typecase 110)
	ID      string   `json:"id"`
	Actions []Action `json:"actions"` // Copy · Send (с почтой) · Revoke (s-publish-1)
}
