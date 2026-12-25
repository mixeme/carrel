package view

// Shell — общая часть каждой страницы внутри входа. Встраивается в каждую
// страничную вью-модель и заполняется одинаково всегда.
type Shell struct {
	Title Text   `json:"title"` // заголовок документа
	Top   TopBar `json:"top"`
	Rail  Rail   `json:"rail"`
	// Back — кнопка возврата первой в шапке содержимого (s-contacts-6,
	// s-tasks-2, s-notes-2, s-agenda-2: «← Контакты», «← Дела», «← Записи»,
	// «← Личный»); nil — возврата нет. Строки возврата в рейле больше нет:
	// рейл карточки — тот же рейл раздела, что у списка (снимок Typecase
	// ca67dc2; решение владельца 10.12.2026 «Делать сейчас»)
	Back    *Action  `json:"back"`
	Notices []Notice `json:"notices"` // над содержимым, не поверх него
	// NoticesStream — адрес потока событий полосы (M-4, s-mailbox-33; C-7.4):
	// его слушает живой слой, пока вкладка видна, и кладёт пришедший фрагмент
	// в полосу — «2 new letters · Show». Пусто — полоса не следит ни за чем
	// (у прочих страниц): без сценария она не меняется
	NoticesStream string   `json:"noticesStream,omitempty"`
	Details       *Details `json:"details"` // панель подробностей; nil — панели на экране нет
	Print         Print    `json:"print"`
	// Look — вид, который помнит этот браузер (Appearance, appearance-1;
	// записка 50): страница печатается по нему
	Look Look `json:"look"`
}

// Look — вид страниц в этом браузере: его кука, не аккаунт (решение
// владельца, записка Typecase 50, ответ на остаток задачи 89; appearance-1).
// Без куки — умолчания кадра: Auto, Comfortable, панель открыта, столбец
// источника есть, заметки — шириной чтения.
type Look struct {
	Theme   string `json:"theme"`   // auto (как система), light, dark
	Compact bool   `json:"compact"` // плотность Compact: строка списка 32 px вместо 38 (на телефоне всегда 52)
	Panel   bool   `json:"panel"`   // «Keep the details panel open»
	Source  bool   `json:"source"`  // «Show the source column» — в объединённом виде
	Wide    bool   `json:"wide"`    // «Open notes in full width»
}

type TopBar struct {
	Search SearchBox `json:"search"`
	// New — «New note», основная кнопка со значком i-quill, и её стрелка
	// (s-notes-7): Note, повторяющий кнопку, за чертой Contact, Event, Task,
	// за чертой Upload file, за чертой Letter — когда письмо можно отправить
	New    Action     `json:"new"`
	Signed SignedIn   `json:"signed"` // кто вошёл и куда — первой строкой меню учётной записи
	User   []MenuItem `json:"user"`   // меню учётной записи
	// UserHref — куда ведёт кнопка учётной записи без сценариев: страница
	// учётной записи
	UserHref string `json:"userHref"`
	Unlocked *When  `json:"unlocked"` // до какого времени открыта выдача учётных данных
	// UnlockLeft — сколько выдаче осталось на момент страницы, минуты и
	// секунды: «credentials unlocked · 4:12» (s-profile-4, Нс7); пусто —
	// выдача закрыта
	UnlockLeft Text `json:"unlockLeft,omitempty"`
	// Lock — Lock now рядом с меткой «credentials unlocked · 4:12»
	// (s-profile-4, s-plan-1, -2, -4, -5): запирает выдачу этого сеанса до
	// срока, вход остаётся (S-10.7); nil — выдача закрыта
	Lock    *Action `json:"lock"`
	Refresh Refresh `json:"refresh"`
}

// SignedIn — кто вошёл и на каком экземпляре. Экземпляров у человека
// бывает несколько — домашний, рабочий, местный, — и на экране они
// ничем больше не различаются. Это сведения, а не действие: нажать не на что.
type SignedIn struct {
	Login    Text `json:"login"`    // имя, под которым вошли
	Instance Text `json:"instance"` // имя экземпляра, S-26
	// Local — экземпляр локальный: адреса, которые он выдаёт, отвечают только
	// изнутри своей сети (значок «local» у davloom, выданных ссылок, ссылки
	// устройства и отметки «On a clock of your own» — s-davloom-1,
	// s-publish-1, s-plan-1, s-backup-2). Объявленного адреса снаружи
	// (CARREL_PUBLIC_URL) нет или он — имя либо адрес частной сети
	Local bool `json:"local"`
}

type Refresh struct {
	Action   Action `json:"action"`
	Answered When   `json:"answered"` // когда закончился последний веерный опрос этого раздела
	Running  bool   `json:"running"`  // опрос идёт: подпись говорит это, кнопка не повторяет его
}

type SearchBox struct {
	Query   Text               `json:"query"`
	Action  string             `json:"action"`
	Name    string             `json:"name"`    // имя поля запроса формы GET на Action: «q»
	History []SearchHistoryRow `json:"history"` // C-6.6
	// Jump — подсказки из памяти сеанса, ни одного запроса: не больше
	// восьми, по родам в порядке выдачи (записка 114); больше — через «Show
	// all results»
	Jump []JumpRow `json:"jump"`
	// Whole — «Timeline · имя» на каждый контакт Jump (s-find-3); пусто —
	// контакт не совпал
	Whole []TimelineHint `json:"whole"`
}

type Rail struct {
	Nav      []NavRow      `json:"nav"` // разделы со значками; первым списком, над коллекциями
	Sections []RailSection `json:"sections"`
	Tags     []Tag         `json:"tags"` // фильтр по категориям — теги раздела, не открытого списка (C-6.3); у файлов пуст
	// Shortcuts — рубрика «Shortcuts» рейла файлов (s-files-1, s-files-6):
	// Attachments и Published на каждом экране файлов; у прочих разделов пусто
	Shortcuts []Shortcut `json:"shortcuts"`
	// Mailboxes — ящики раздела Mail с их папками (s-mailbox-1); у прочих
	// разделов пусто. Без ящика — секция «Mailboxes» с Note «No mailbox
	// connected yet» в Sections (s-mailbox-2)
	Mailboxes []MailRailBox `json:"mailboxes,omitempty"`
	Foot      []Action      `json:"foot"` // New collection, Connect account, Subscribe to a feed
	// Ticks — форма отметок (U-8): POST /app/sources/{kind}, скрытые _csrf и
	// back — экран, куда вернуться. Галка строки — кнопка отправки этой
	// формы: поле toggle, значение — SourceRow.Href. Сервер переключает одну
	// эту коллекцию; строка единого вида отмечает все, а все отмеченные —
	// снимает. nil — отметки рейла ничего не шлют: рейл возврата, настройки
	Ticks *Form     `json:"ticks"`
	About RailAbout `json:"about"` // название и сборка — последней строкой (C-13)
	// Davloom — подпись знака davloom в подвале (components-36): «davloom ·
	// running · 3 devices»; пусто — режим выключен
	Davloom Text `json:"davloom"`
	Note    Text `json:"note"` // строка состояния под списком
	// Status — блок состояния в подвале рейла (components-35): у рейла
	// настроек — davloom и копии, у администрирования — почта и проверка
	// установки; у прочих рейлов пусто и в ответе нет
	Status []RailStatus `json:"status,omitempty"`
}

// RailStatus — одна строка блока состояния: точка тоном, заголовок и строка
// под ним — «davloom · running · 3 devices» / «Last response
// ‹2026-08-16 09:41›», «Backups are running» / «Last backup ‹…› ·
// verified», «Mail is going out» / «Last sent ‹…›», «Checks passed» /
// «Last check ‹…›»; время — моноширинно
type RailStatus struct {
	Tone  StatusTone `json:"tone"` // C-8
	Title Text       `json:"title"`
	Line  Runs       `json:"line"`
}

// RailAbout — последняя строка рейла: название и сборка порознь, сборка
// моноширинно (s-contacts-1). Ведёт на /about.
type RailAbout struct {
	Action      // Label — название, «Carrel»
	Build  Text `json:"build"` // «0.0.1 · 786949a»; пусто у сборки из исходников
}

type NavRow struct {
	Action      // On — открытый раздел; на выдаче поиска не отмечен ни один
	Count  *int `json:"count"` // nil — счёт этому разделу не считается: прочерк, не ноль; у Tasks — просроченные задачи отмеченных списков
}

// Shortcut — строка рубрики Shortcuts: место и справа то, что о нём сказано
// в кадре — где лежит папка вложений или сколько выдано ссылок.
type Shortcut struct {
	Action      // On — это место открыто
	Place  Text `json:"place"` // где лежит: «Documents / carrel», без папки вложений «not set» (s-files-18); у Published пусто
	Count  *int `json:"count"` // у Published — выданные ссылки; nil — счёта у строки нет
}

type RailSection struct {
	Account Text `json:"account"`
	// Tally — счёт рубрики отдельно, моноширинно: «Sources» и «12 / 12»
	// (s-dup-1, s-find-1; Дб2, Пк2); пусто — счёта нет
	Tally     Text            `json:"tally,omitempty"`
	AccountID string          `json:"accountID"`
	State     CollectionState `json:"state"` // недоступен — помечается здесь, C-8
	// Feeds — секция подписок: ленты, прочитанные снаружи; кадр ставит у
	// рубрики бейдж «external» (s-agenda-1, s-contacts-7)
	Feeds bool        `json:"feeds,omitempty"`
	Rows  []SourceRow `json:"rows"`
	// Apart — секция отбита от предыдущей широким отступом
	// (tc-railsec--above-wide): у хронологии так стоит секция Mail рядом с
	// «Where to look» (s-mailbox-21)
	Apart bool `json:"apart,omitempty"`
	// Note — что говорит секция, в которой ничего нет: «Nothing connected
	// yet» под «Sources» у экземпляра без подключений (states-1); у прочих
	// пусто и в ответе нет
	Note Text `json:"note,omitempty"`
}

type SourceRow struct {
	Href     string    `json:"href"`
	Label    Text      `json:"label"`
	Colour   Colour    `json:"colour"`
	Count    *int      `json:"count"` // nil — коллекция снята или ещё не отвечала: прочерк, не ноль
	Tick     TickState `json:"tick"`  // C-8
	ReadOnly bool      `json:"readOnly"`
	On       bool      `json:"on"` // открытая: её список на экране или запись из неё (is-on)
	// Meta — приглушённое справа у строки корня файлов: «2 of 3» — сколько
	// хранилищ отмечено из живых (s-files-6); у прочих пусто
	Meta  Text            `json:"meta,omitempty"`
	Feed  bool            `json:"feed"` // подписка — лента, прочитанная снаружи (is-ext); её счёт — в Count, «ro» рядом — слово экрана
	State CollectionState `json:"state"`
	// Detail — не ответила: почему, полностью — подсказка значка ошибки
	// строки, «401 Unauthorized — the saved password was refused. Open
	// Connections to update it.»; ни слов рядом с именем, ни Retry в рейле
	// нет (решение владельца 02.10.2026: отказ целиком и его Retry — в меню
	// «N failed» полосы хода, PollBar.Failed, states-16)
	Detail Text `json:"detail"`
	// NoLinks — сервер источника не хранит связи между карточками (отдаёт
	// vCard 3.0): плашка «no links» в строке рейла, почему — в подсказке
	// (mentions-2); у прочих пусто
	NoLinks bool `json:"noLinks,omitempty"`
	// NoLinksWhy — подсказка плашки: «This server does not keep links
	// between cards. @ mentions in its records are still searched.»
	NoLinksWhy Text `json:"noLinksWhy,omitempty"`
}

// Details — панель у списка: запись для чтения, как её рисуют кадры панелей
// (s-contacts-1, s-agenda-1, s-tasks-1, s-notes-1). Типы блоков — те же, что
// у страницы записи.
type Details struct {
	Title    Text `json:"title"`
	Subtitle Text `json:"subtitle"` // под заголовком: откуда запись, у заметки — и когда
	// Date — у заметки день и время, когда они у неё есть, моноширинно после
	// Subtitle (s-notes-1), как NoteMeta.Date страницы; у прочих пусто
	Date Text `json:"date"`
	// Late — у задачи: насколько просрочена, «overdue by 3 days», бейджем
	// тревоги после Subtitle, как на карточке (s-tasks-20, записка Typecase
	// 130 п. 2); у прочих пусто
	Late Text `json:"late"`
	// TextFrom — у панели связанной заметки: коллекция её текста после
	// Subtitle «in 2 notebooks · text from» (s-notes-1, записка Typecase 123
	// п. 10); nil — выбора не было
	TextFrom *FieldFrom `json:"textFrom"`
	Avatar   *Avatar    `json:"avatar"` // контакт: фото или инициалы; у других родов nil
	// Preview — место превью выбранного файла (s-files-1): миниатюра или
	// значок типа; у записей nil
	Preview   *Thumb        `json:"preview"`
	Fields    []Field       `json:"fields"`    // категории — строкой «Tags» с Field.Tags
	Body      Text          `json:"body"`      // описание события и задачи, как есть
	Rendered  []Block       `json:"rendered"`  // текст заметки, разобранный (C-6.9)
	Attendees []AttendeeRow `json:"attendees"` // люди события, задачи, заметки (Р3), только чтение
	Attach    []AttachRow   `json:"attach"`
	Related   []TimelineRow `json:"related"`
	Foreign   []Field       `json:"foreign"` // контакт: чужие свойства, как их прислал сервер
	// ForeignShow — «Show 3», кнопка, раскрывающая Foreign: без сценариев —
	// ссылка на тот же список с этой панелью и ?foreign=1; nil — их нет или
	// они раскрыты
	ForeignShow *Action `json:"foreignShow"`
	Books       []Field `json:"books"` // контакт: тот же человек в других книгах (s-contacts-7)
	// LinkedRecord — панель связанной строки единой книги: связанная
	// запись, не первая копия (записка Typecase 117 п. 5, s-contacts-1); её
	// места — Books, источника у неё нет
	LinkedRecord bool        `json:"linkedRecord,omitempty"`
	Source       SourceBlock `json:"source"`
	Actions      []Action    `json:"actions"`    // кнопки на виду; удаление — Danger, внизу панели
	Menu         []MenuItem  `json:"menu"`       // «⋯» панели, в порядке кадра
	DeleteNote   Text        `json:"deleteNote"` // строка у удаления: у серии «Series is edited and deleted whole.»
	// Close — крестик без сценариев: тот же список без панели; пусто —
	// панель пришла фрагментом (C-7.2)
	Close string `json:"close"`
}

// Thumb — превью файла: Href — адрес миниатюры, которую делает сервер
// (…/download/{path…}?thumb=1, S-17.1; картинка не больше потолка
// миниатюры), пусто — значок Icon по типу (i-img, i-doc, i-file).
type Thumb struct {
	Href string `json:"href"`
	Icon string `json:"icon"`
}

type Field struct {
	Label Text `json:"label"`
	Value Text `json:"value"`
	// Href — значение ведёт (FieldsItem.Href, s-contacts-6): телефон — tel:
	// из цифр и плюса, почта — mailto:, другая книга — карточка там
	Href string `json:"href"`
	Mono bool   `json:"mono"` // путь, идентификатор, диагностика; у контакта — телефоны, день рождения и годовщина
	// Aside — приглушённо после значения: «in 7 months» у дня рождения
	Aside Text `json:"aside,omitempty"`
	// Tags — строка категорий метками; Value пуст
	Tags []Tag `json:"tags,omitempty"`
	// Colour — метка коллекции у строки другой книги или календаря (Books, Linked)
	Colour Colour `json:"colour,omitempty"`
	// Runs — значение кусками, когда кадр выделяет часть (s-agenda-2: When —
	// «‹10:00 – 11:00›, Monday 10 August»); Value тогда пуст
	Runs Runs `json:"runs,omitempty"`
	// Badge — бейдж после значения: «created 12:00 Asia/Yekaterinburg» у When
	// события из другого пояса (подсказка «Created in another time zone» —
	// слово экрана), «until 2026-12-28» у Repeats (s-agenda-1, -2)
	Badge Badge `json:"badge,omitzero"`
	// From — у значения связанной записи, где был выбор, — коллекция, откуда
	// оно взято: метка и имя после значения («Команда», s-contacts-33;
	// записка Typecase 117 п. 5). nil — выбирать было не из чего
	From *FieldFrom `json:"from"`
}

// FieldFrom — коллекция, откуда взято значение связанной записи.
type FieldFrom struct {
	Name   Text   `json:"name"`
	Colour Colour `json:"colour"`
}

// Print — колонтитул распечатки, C-10.
type Print struct {
	Title Text `json:"title"`
	Range Text `json:"range"`
	Taken When `json:"taken"`
	// Paper — страница спрошена на бумаге (?print=1, U-10): клиент рисует
	// её страницей на бумаге, а не экраном; тот же маршрут, та же модель
	Paper bool `json:"paper,omitempty"`
	// Heading, Sources, Foot — слова страницы на бумаге (print-1): заголовок
	// «Agenda · 10 – 16 August 2026»; что ответило, по подключениям —
	// «nextcloud · Личный, Работа · radicale · vps · Проекты, Дежурства»;
	// подвал — что, за какие дни, когда снято и сколько источников попало в
	// снимок: «Carrel · agenda · 2026-08-10 – 2026-08-16 · captured
	// 2026-08-15 09:41 · 5 of 7 sources». Пусто — у вида нет кадра бумаги
	Heading Text `json:"heading,omitempty"`
	Sources Text `json:"sources,omitempty"`
	Foot    Text `json:"foot,omitempty"`
	// Lead — поля бумаги перед полями карточки, которых экран не держит
	// полями: у контакта Organisation и Title — на экране это строка под
	// именем (print-3, записка Typecase 132); пусто — у прочих
	Lead []Field `json:"lead,omitempty"`
}
