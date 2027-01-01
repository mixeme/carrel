package view

type SearchPage struct {
	Shell
	Query Text `json:"query"`
	// Subtitle — под заголовком только найденное (записка Typecase 114,
	// решение владельца 23.10.2026): «7 records» (s-find-1), «5 records so
	// far» (идёт, s-find-4), «nothing found» (s-find-5), «14 collections
	// ticked» (без запроса, s-find-6), «0 collections ticked» (ничего не
	// отмечено, s-find-7), «not searched» (слишком много обходов, s-find-8),
	// «nothing searched» (никто не ответил, s-find-9). Об источниках —
	// полоса и рейл
	Subtitle Text      `json:"subtitle"`
	Bar      ListBar   `json:"bar"` // сегменты All / Contacts / Events / Tasks / Notes / Files
	Poll     PollBar   `json:"poll"`
	Results  []FindRow `json:"results"`
	// Empty — слова пустой выдачи, когда показывать нечего: «Nothing found
	// for «дача» in 14 collections.» (s-find-5), «No collections are
	// ticked, so there is nothing to search. …» (s-find-7), «No source
	// answered, so nothing was searched.» (s-find-9); пусто — выдача есть,
	// поиск идёт, запроса нет или обход не начат (s-find-8: сообщение)
	Empty Text `json:"empty,omitempty"`
	// Note — строка о файлах под выдачей: «Files are found by their names;
	// what is inside them is not searched.» (s-find-1, -5); пусто, когда
	// файлы не спрошены
	Note Runs `json:"note"`
}

type FindRow struct {
	Href string `json:"href"`
	// Letter — строка письма ящика (s-mailbox-14): Kind у письма пуст, оно
	// не род записей (C-2.1); When — день, Detail — «from …» или «to …»,
	// Caption — «letter», Stamp — «home · Inbox», Colour — метка ящика
	Letter bool   `json:"letter,omitempty"`
	Kind   Kind   `json:"kind"`
	Colour Colour `json:"colour"`
	Stamp  Stamp  `json:"stamp"`
	Title  Text   `json:"title"`
	// TitleBadge — метка после имени: у альбома (s-find-1; запись Typecase
	// 296); слово метки шлёт сервер; nil — метки нет
	TitleBadge *Badge `json:"titleBadge"`
	// Album — строка альбома (s-find-1): своя группа «Albums», значок
	// grid, слово рода «album», без галки и без Done/Progress; нет — поля
	// нет в JSON
	Album bool `json:"album,omitempty"`
	// Marked — Title кусками в выдаче поиска: совпавшее с запросом — strong,
	// без учёта регистра (s-find-1: «**Ковал**ёва Анна»; Пк13); пусто —
	// найдено не по названию
	Marked Runs `json:"marked,omitempty"`
	// Detail и When по роду (s-find-1, записка 114): у события When — день
	// «10 Aug», Detail — время и место «15:00 · Zoom» («all day · ‹место›»
	// у события на весь день); у задачи When — срок «12 Aug»; у заметки
	// Detail — выдержка, When — день; у контакта Detail — почта
	Detail Text `json:"detail"`
	When   Text `json:"when"`
	// Done и Progress — у задачи: знак сделанного (не кнопка: отмечают в
	// списке или карточке) и процент «40%»; у прочих пусто
	Done     bool `json:"done,omitempty"`
	Progress Text `json:"progress,omitempty"`
	// Строка по роду (s-find-1, Пк12). Контакт: Avatar — инициалы и цвет,
	// Subtitle — телефон (моноширинно), Detail — почта, Caption —
	// организация. Файл: Icon — значок по типу, Size, Changed — изменён
	// числами «2026-08-04 11:20», Access — «rw» или «ro». У прочих пусто
	Avatar   *Avatar `json:"avatar"`
	Subtitle Text    `json:"subtitle,omitempty"`
	Caption  Text    `json:"caption,omitempty"`
	Icon     string  `json:"icon,omitempty"`
	Size     Size    `json:"size,omitempty"`
	Changed  Text    `json:"changed,omitempty"`
	Access   Text    `json:"access,omitempty"`
	// On — строка выбрана (лист вложения: s-mail-5, -6, -12); Off — строка
	// погашена, её не выбирают (файлы в листе папки, s-mail-13); Goes — у
	// файла листа вложения: «as a file» или «over 2 MB · as a link»
	// (s-mail-6). У прочих пусто
	On   bool `json:"on,omitempty"`
	Off  bool `json:"off,omitempty"`
	Goes Text `json:"goes,omitempty"`
}

type SearchHistoryRow struct {
	Query Text `json:"query"`
	// Marked — Query кусками в подсказках при наборе: набранное жирным
	// (s-find-3); пусто — ничего не набрано
	Marked  Runs   `json:"marked,omitempty"`
	Outcome Text   `json:"outcome"` // «12 found» или «nothing found»
	When    When   `json:"when"`
	Href    string `json:"href"`
}

// SearchSuggest — подсказки строки поиска (записка Typecase 118, задача
// 227): ответ на render.SearchSuggestPath?q=…, меню, а не страница. Пустой
// Query (фокус в пустой строке, s-find-2) — недавние запросы; набранный
// (s-find-3) — Jump to из памяти сеанса (не больше восьми), «Timeline ·
// имя» на каждый контакт Jump to и только те недавние, где есть набранное
type SearchSuggest struct {
	Query Text `json:"query"`
	// All — куда ведёт Enter: «Show all results for «…»» — выдача по
	// набранному; ничего не набрано — страница поиска без запроса (s-find-6)
	All     string             `json:"all,omitempty"`
	History []SearchHistoryRow `json:"history"`
	Jump    []JumpRow          `json:"jump"`
	Whole   []TimelineHint     `json:"whole"`
}
type JumpRow struct {
	Href  string `json:"href"`
	Kind  Kind   `json:"kind"`
	Title Text   `json:"title"`
	// Marked — Title кусками, набранное жирным (s-find-3); пусто — набранное
	// не в названии
	Marked Runs   `json:"marked,omitempty"`
	Stamp  Stamp  `json:"stamp"`
	Colour Colour `json:"colour"` // метка коллекции записи (s-find-3)
	// Day — день события перед источником справа: «10 Aug» (s-find-3); у
	// прочих пусто
	Day Text `json:"day,omitempty"`
}

// TimelineHint — строка «Timeline · ‹имя›» подсказок поля поиска (s-find-3,
// записка 114): своя на каждый контакт Jump to, в том же порядке, имя с
// тем же жирным; ведёт на хронологию человека, которая спрашивает все
// серверы
type TimelineHint struct {
	Href   string `json:"href"`
	Name   Text   `json:"name"`
	Marked Runs   `json:"marked,omitempty"`
}

type PollBar struct {
	TaskID string `json:"taskID"`
	// Stream, Poll, Every — адреса хода задачи (C-5.3, C-7.4) с запросом
	// страницы, на которой стоит полоса: поток событий (пусто при
	// CARREL_PROGRESS_MODE=poll), запасной опрос (фрагмент poll) и его
	// интервал в миллисекундах (CARREL_PROGRESS_POLL_MILLIS); у полосы без
	// задачи пусты
	Stream  string `json:"stream"`
	Poll    string `json:"poll"`
	Every   int    `json:"every"`
	Summary Runs   `json:"summary"` // «Polled 5 of 7 · 12 records · 1 refused» кусками (s-contacts-7)
	// Short — Summary на узкой полосе (записки Typecase 118, 208): без
	// глагола и «answered» — «5 of 6 · 7 events», «9 of 14 · 5 records»,
	// «9 of 14 · 2 records · 5 stopped»; у каждой полосы опроса
	Short Text `json:"short,omitempty"`
	// Pass — полоса прохода поиска и упоминаний (s-find-1…10): стоит во
	// всех состояниях прохода, пока идёт — со Stop справа; false — опрос
	// списка или хронологии, его полоса стоит, пока идёт или кто-то не
	// ответил (C-6.4)
	Pass       bool `json:"pass,omitempty"`
	AnsweredAt When `json:"answeredAt"` // когда собрана показанная выдача
	// Aside — справа на полосе моноширинно: когда собрана выдача, «2 min ago»,
	// и «from cache · » перед этим, когда источник ответил тем, что сеанс
	// уже держал (s-agenda-1); пока опрос идёт — сколько он длится, «0.8 s»,
	// у всех разделов (states-3, -8, -13, -19, -26); у законченного поиска —
	// сколько шёл обход, «1.8 s», а AnsweredAt сегодня — одни часы (s-find-1)
	Aside Text `json:"aside"`
	// Note — под строками, когда источник не ответил: что показано и чего
	// нет — «What arrived in time is shown. Records from the unavailable
	// source are missing — …» (states-6, states-9); пусто — ответили все
	Note    Text             `json:"note"`
	Running bool             `json:"running"`
	Percent int              `json:"percent"`
	Sources []SourceProgress `json:"sources"`
	Actions []Action         `json:"actions"` // Stop · Search again
	// Failed — красная кнопка полосы над списком и хронологией, «1 failed»
	// (решение владельца 02.10.2026, states-16): закрытое меню отказов —
	// строка на каждый источник с Answer, его Retry; у поиска так же
	// (s-find-1, с v0.2.262); пусто — ответили все. Summary отказов не
	// называет
	Failed Text `json:"failed,omitempty"`
	// RetryAll — «Retry all» внизу того же меню, когда отказов больше
	// одного: каждый неответивший источник снова; nil — отказ один или нет
	RetryAll *Action `json:"retryAll"`
}

type SourceProgress struct {
	Stamp     Stamp       `json:"stamp"`
	Colour    Colour      `json:"colour"`
	State     SourceState `json:"state"` // C-8
	Count     *int        `json:"count"`
	FromCache bool        `json:"fromCache"`
	Message   Text        `json:"message"` // краткая причина отказа
	// Answer — не ответил: что спросили и что ответил сервер, целиком, как
	// пишет меню отказов (states-16) — «REPORT /dav/calendars/duty/ → 503
	// Service Unavailable», «PROPFIND /dav.php/calendars/mix/ → 401
	// Unauthorized: the saved password was refused. Open Connections to
	// update it.»; без ответа — где спросили и что ответа не было; у
	// ответившего и остановленного пусто
	Answer Text    `json:"answer,omitempty"`
	Retry  *Action `json:"retry"` // повтор только этого источника
}

type DuplicatesPage struct {
	Shell
	// Subtitle — под заголовком: «27 records compared · 2 to look at»
	// (s-dup-1), «0 records compared» (s-dup-6); групп ждать нечего —
	// только сравнённое
	Subtitle Text             `json:"subtitle"`
	Groups   []DuplicateGroup `json:"groups"`
	// Decided — «Decided earlier» (s-dup-6; записка Typecase 117 п. 10):
	// решения, ни одной записи которых сессия не читала; их называют и
	// отменяют, не загружая списков. Пусто — таких нет
	Decided   []DecidedCard    `json:"decided,omitempty"`
	Threshold ThresholdControl `json:"threshold"`
	Bar       ListBar          `json:"bar"`
}

type DuplicateGroup struct {
	ID   string `json:"id"`
	Kind Kind   `json:"kind"`
	// Title, Badge, Points — рубрика карточки (s-dup-1): имя группы
	// («Вера Лебедева»; пара «not duplicates» — «Анна Ковалёва»), что о ней
	// решено («candidate ×2», «linked ×3», «not duplicates») и очки с
	// причинами («80 points · same phone, same name»; пусто — не сравнено)
	Title    Text              `json:"title"`
	Badge    Badge             `json:"badge"`
	Points   Text              `json:"points,omitempty"`
	Score    int               `json:"score"`
	Reasons  []Text            `json:"reasons"` // «тот же адрес», «тот же телефон» — причина рядом со счётом
	Rows     []DuplicateMember `json:"rows"`
	Actions  []Action          `json:"actions"`  // Link · Not duplicates · Merge on the server
	Decision DuplicateDecision `json:"decision"` // C-8
	// Hint — под строками группы: что значит такая пара (s-dup-1, Дб6) —
	// у событий с разными UID «The same event in two calendars, different
	// UIDs. …», у заметок «Same title and the same date: a note copied into
	// a second notebook. …»; связанная группа, потерявшая при этом чтении
	// копию, — первой фразой, где та была, один раз (решение владельца
	// 15.11.2026); пусто — сказать нечего
	Hint Text `json:"hint,omitempty"`
	// Choices — вопросы, где копии расходятся (записка Typecase 117 п. 1):
	// ответ уходит с решением и запоминается при связанной группе
	Choices []MergeRow `json:"choices"`
	// Form — карточка группы формой (U-8, s-dup-1; записка 117 п. 8): POST
	// /app/duplicates/decide, скрытые _csrf и group; вопросы стоят в ней, а
	// решения (Actions) — её кнопки do=… (Action.Name, Value)
	Form *Form `json:"form"`
	// Out — «Take one out» у группы-кандидата из трёх записей и больше
	// (записка Typecase 209, задача 267; s-dup-9): меню — по пункту на
	// запись в порядке строк, метка её коллекции и «‹имя› · ‹коллекция›»;
	// пункт — кнопка формы группы (Submits, Name «out», Value — место
	// записи с 1). nil — у пары (её разводит Not duplicates) и у решённых
	Out *DuplicateOut `json:"out"`
}

// DuplicateOut — меню «Take one out» (s-dup-9): Label — кнопка, Items —
// записи группы. Вынутая запись получает решение «not duplicates» с каждой
// записью группы, к которой её притянуло (s-dup-10), — по паре на каждую;
// группа считается заново без неё
type DuplicateOut struct {
	Label Text       `json:"label"`
	Items []MenuItem `json:"items"`
}

// DecidedCard — решение, чьих записей сессия не читала (s-dup-6): что
// решено, где лежат записи и их UID, отмена — кнопкой формы, как у группы.
type DecidedCard struct {
	ID       string            `json:"id"`
	Kind     Kind              `json:"kind"`
	Title    Text              `json:"title"` // «Анна Ковалёва · Алексей Смирнов»
	Decision DuplicateDecision `json:"decision"`
	Badge    Badge             `json:"badge"` // «linked ×3», «not duplicates»
	Note     Text              `json:"note"`  // «Not loaded in this session»
	// Where — коллекции записей, каждая раз: «nextcloud · Контакты,
	// radicale · vps · Команда, nextcloud · Архив»; UIDs — «UID
	// 4f2b-9c31-a0e7, 9a1c-03de-77f2», каждый раз
	Where   Text     `json:"where"`
	UIDs    Text     `json:"uids"`
	Actions []Action `json:"actions"` // Unlink · Offer again
	Form    *Form    `json:"form"`
}

type DuplicateMember struct {
	Href     string `json:"href"`
	Stamp    Stamp  `json:"stamp"`
	Colour   Colour `json:"colour"`
	Title    Text   `json:"title"`
	Detail   Text   `json:"detail"`
	ReadOnly bool   `json:"readOnly"`
	// Done — у задачи: сделана ли; галка строки — знак, не кнопка
	// (s-dup-1, «Not done»; записка Typecase 117 п. 11). nil — не задача
	// или её список не прочитан
	Done *bool `json:"done"`
	// Строка по роду — строка списка своего рода (s-dup-1; записка 117):
	// контакт — Avatar, Phone (моноширинно), Email, Org; событие — Lead
	// («10:00», «all day»), Place, Repeats (бейдж «repeats weekly»); задача
	// — Done, Due, Percent; заметка — Excerpt, Date. Пусто — «—» строки
	Avatar  *Avatar `json:"avatar"`
	Phone   Text    `json:"phone,omitempty"`
	Email   Text    `json:"email,omitempty"`
	Org     Text    `json:"org,omitempty"`
	Lead    Text    `json:"lead,omitempty"`
	Place   Text    `json:"place,omitempty"`
	Repeats Text    `json:"repeats,omitempty"`
	Due     Text    `json:"due,omitempty"`
	Percent *int    `json:"percent"`
	Excerpt Text    `json:"excerpt,omitempty"`
	Date    Text    `json:"date,omitempty"`
}

type ThresholdControl struct {
	Value   int             `json:"value"`
	Default int             `json:"default"`
	Note    Text            `json:"note"`
	Weights []WeightControl `json:"weights"` // очки каждого признака; своё у человека, иначе экземпляра
	// Form — поле «Match threshold» без сценариев (U-8, s-dup-1): POST
	// /app/duplicates/decide, скрытые _csrf и do=threshold, строка value
	// (число, моноширинно); уходит по Enter, кнопки у него нет
	Form Form `json:"form"`
	// WeightForm — меню Weights формой (s-dup-3, -7): POST
	// /app/duplicates/decide?do=weights, скрытый _csrf; поля — Weights по
	// их Name. Actions — Save (отправка формы) и Back to defaults — та же
	// форма на свой адрес (Action.Submits, do=defaults): веса экземпляра
	// всем; своих весов нет — выключена с причиной
	WeightForm Form `json:"weightForm"`
}

// WeightControl — очки одного признака дубликата (S-16); 0 выключает
// признак.
type WeightControl struct {
	Signal string `json:"signal"`
	// Name — поле признака в WeightForm: weight.<Signal>; пустое значение —
	// вес экземпляра
	Name    string `json:"name"`
	Label   Text   `json:"label"`
	Value   int    `json:"value"`
	Default int    `json:"default"`
	Own     bool   `json:"own"` // значение человека, а не экземпляра: пометка «changed»
}

type DuplicatesMergePage struct {
	Shell
	// Subtitle — под заголовком: кто и сколько записей — «Вера Лебедева ·
	// 2 records» (s-dup-2, -4); пусто, когда оставляемой записи нет
	Subtitle Text            `json:"subtitle"`
	GroupID  string          `json:"groupID"`
	Target   DuplicateMember `json:"target"`
	Rows     []MergeRow      `json:"rows"`
	Warning  Notice          `json:"warning"` // что будет записано, что удалено
	// План слияния полями (s-dup-2, -4; Дб14, Дб15) — рубрики экрана:
	// Stays — «Where the merged record stays»: источник каждой записи
	// группы, оставляемая — On; другая — этот же экран с ней оставляемой
	// (GET); только для чтения — выключена с причиной
	Stays []Action `json:"stays"`
	// StaysNote — под ним: «Вера Лебедева there is rewritten with the
	// values you chose.»
	StaysNote Text `json:"staysNote"`
	// Deleted — «Deleted afterwards»: название и приглушённо источник
	Deleted []DuplicateMember `json:"deleted"`
	// Gains — «The record that stays gains»: «EMAIL;TYPE=work:
	// v.lebedeva@example.org», «PHOTO (from nextcloud · Контакты)», «2
	// reminders from the others»
	Gains []Text `json:"gains"`
	// NotCarried — «Not carried over» (s-dup-4): переписанные экземпляры
	// удаляемых, время, от которого оставляемая отказывается
	NotCarried []Text `json:"notCarried"`
	// Happened — «What happened» у слияния, не кончившегося одной записью
	// (s-dup-5): «Kept and rewritten: …», «Deleted: …», «Still there: …»;
	// что ответил сервер — Warning.Details
	Happened []Text   `json:"happened"`
	Actions  []Action `json:"actions"`
}

// MergeRow — свойство, о котором спрашивают (s-dup-1: поле с радио или
// отметками), или объединяемое множеством (Union). Однозначное — радио:
// имя, организация, фото, «When» (время целиком: начало, конец,
// повторение), «Where», срок и приоритет задачи, текст заметки; многозначное
// (Many) — отметки «что оставить»: телефоны по типу («Phone · work»), почта,
// теги; отмечено всё, что не снято (записка Typecase 117 п. 1, S-16).
type MergeRow struct {
	// Property — подпись поля по-человечески: «Display name», «Phone ·
	// work», «When», «Where», «Due», «Tags»
	Property Text `json:"property"`
	// Name — поле формы вопроса, choice.<свойство>: «choice.FN», у всех
	// телефонов «choice.TEL». У Union пусто
	Name string `json:"name"`
	// Options — подписи вариантов: значение и коллекции, где оно лежит
	// («+7 495 120-45-77 · Команда», «— · Дела»); у фото и текста заметки —
	// источник целиком («nextcloud · Записи»)
	Options []Text `json:"options"`
	// Values — что уходит у каждого варианта (value радио или отметки):
	// номер с 1, сквозной у вопросов одного свойства
	Values []string `json:"values,omitempty"`
	// Chosen — выбранный вариант радио (индекс в Options)
	Chosen int `json:"chosen"`
	// Many — отметки (checkbox), а не радио; Kept — отмеченные (индексы в
	// Options)
	Many  bool  `json:"many,omitempty"`
	Kept  []int `json:"kept,omitempty"`
	Union bool  `json:"union"`
}

// TargetPicker — «куда» в шапке листа.
type TargetPicker struct {
	Options []TargetOption `json:"options"`
	Chosen  string         `json:"chosen"`
	// Field — поле формы листа, под которым уходит выбранный вариант (его
	// Value): «to» у листа переноса (s-contacts-2); пусто — выбор ссылками
	Field string  `json:"field,omitempty"`
	New   *Action `json:"new"` // строка под чертой: новая коллекция прямо отсюда (s-io-10…13)
}
type TargetOption struct {
	ID string `json:"id"`
	// Href — пункт меню «куда» ссылкой (U-8, s-io-10…13, s-profile-8): тот
	// же экран с этим вариантом выбранным (GET); пусто, когда вариант —
	// значение поля формы (сервер листа новой коллекции) или недоступен
	Href     string `json:"href,omitempty"`
	Label    Text   `json:"label"`
	Stamp    Stamp  `json:"stamp"`
	Colour   Colour `json:"colour"`
	ReadOnly bool   `json:"readOnly"` // показывается и недоступна
	Reason   Text   `json:"reason"`   // почему недоступна: «уже здесь», «пароль · 401», «только файлы»
	Last     bool   `json:"last"`     // последний использованный
	// On — вариант отмечен по умолчанию: лист экспорта отмечает коллекции,
	// выбранные в рейле (s-agenda-30); у листов с одним выбором — пусто
	On bool `json:"on,omitempty"`
	// Value — значение варианта под Field формы листа: «подключение/
	// коллекция» сегментами адреса у листа переноса; пусто, где выбор —
	// ссылкой (Href)
	Value string `json:"value,omitempty"`
	// Here — вариант недоступен потому, что запись уже там («already
	// there»), а не потому, что коллекция только для чтения (s-contacts-2:
	// одно — словами, другое — плашкой)
	Here bool `json:"here,omitempty"`
}

type NewSheet struct {
	Kind   Kind         `json:"kind"`
	Title  Text         `json:"title"` // «New note», «New contact», «New event», «New task» (s-notes-5, -8, -9, -10)
	Icon   string       `json:"icon"`  // значок шапки: «i-quill» у заметки, как у New note шапки, у прочих — значок рода
	Target TargetPicker `json:"target"`
	// Form holds the few fields without which the record does not exist
	// (U-6.16). Empty when the sheet only asks where the record goes.
	Form Form `json:"form"`
	// Строка под полями: что лист не спрашивает и почему — «No time means
	// the whole day…» у задачи (s-notes-10), у контакта и события —
	// s-notes-8, s-notes-9; пусто, когда полей нет
	Note    Text     `json:"note,omitempty"`
	Actions []Action `json:"actions"`
	// Under — экран, над которым открыт лист, пришедший страницей: откуда
	// нажали New (back, иначе Referer), иначе список рода или коллекции
	// (s-notes-5, -8, -9, -10); nil у фрагмента
	Under *Under `json:"under"`
}

// CopiesSheet — лист «какую копию» у записи связанной группы (записка 57,
// Р-58 Typecase): Edit записи из коллекции — «Which copy to edit?»
// (s-contacts-32, один лист у всех родов) — и галка связанной задачи в
// списке — «Which copy to mark done?» (s-tasks-16). Лист — форма Form с
// одной строкой copy: у правки InputRadio (одна копия; GET на адрес правки
// открытой, сервер ведёт на правку выбранной), у галки InputCheck (сколько
// угодно; POST на …/{uid}/done). Варианты — копии: метка коллекции
// (Colour), «nextcloud · Архив» (Label), чем копия разнится (Meta: «the
// copy you opened», «Priority differ»); копия только для чтения — Disabled
// с Reason. Отмечена открытая копия.
type CopiesSheet struct {
	Kind    Kind `json:"kind"`
	Title   Text `json:"title"`   // «Which copy to edit?», «Which copy to mark done?»
	Subject Text `json:"subject"` // что и сколько копий: «Вера Лебедева · 3 copies»
	// Note — строка под шапкой: «This person stands in three books. Saving
	// changes one copy only; the others stay as they are.» (s-contacts-32),
	// «This task stands in two lists. Tick the copy that is done; a copy that
	// is not ticked stays as it is.» (s-tasks-16)
	Note    Text     `json:"note"`
	Form    Form     `json:"form"`
	Actions []Action `json:"actions"` // главная — кнопка формы (Submits): «Edit this copy», «Mark done»; Cancel — назад
	// Under — экран под листом, открытым переходом (Under); nil у фрагмента
	Under *Under `json:"under"`
}

// AskSheet — вопрос перед записью (записка Typecase 56, s-agenda-22…-24;
// решение владельца 11.10.2026, А1): там, где из правки не видно, чего
// человек хотел, а неверная догадка теряет данные, Save сначала спрашивает
// — одним листом на всё сохранение, поверх правки. Первый случай — серия,
// у которой встречи, изменённые вручную, остались без своего дня. Лист —
// форма: POST на адрес правки со всем, что прислала правка, скрытым;
// ответы — кнопки этой формы (Submits) со своими адресами (?left=keep,
// remove, cancel). Отказ после ответа — тот же лист: что записано, что нет
// и почему (s-agenda-24), ответы — «Try again» и «Leave it in the series».
type AskSheet struct {
	Kind Kind `json:"kind"`
	// Icon — значок шапки, «i-refresh» (s-agenda-22, и у листа отказа,
	// s-agenda-24); пусто — без значка
	Icon    string `json:"icon"`
	Title   Text   `json:"title"`   // вопрос: «Keep the meetings that were moved by hand?»
	Subject Text   `json:"subject"` // что и в каком состоянии: «Дежурство: первая линия · not saved yet» («· saved in part»)
	// Blocks — блоки листа: рубрика и строки — «What you changed», «Left
	// without their day · 3» (s-agenda-22); «Written», «Not written · 1»
	// (s-agenda-24)
	Blocks []AskBlock `json:"blocks"`
	Alert  Text       `json:"alert"` // сообщение тревоги под блоками (s-agenda-24); пусто — нет
	Note   Text       `json:"note"`  // строка под блоками: что сделает каждый ответ
	Form   Form       `json:"form"`
	// Actions — ответы: главный первым (по умолчанию), последним — отказ
	// (Cancel, «Leave it in the series»)
	Actions []Action `json:"actions"`
	// Under — правка под листом (Under.EventEdit, .TaskEdit) с тем, что
	// набрано; nil у фрагмента
	Under *Under `json:"under"`
}

// AskBlock — блок листа вопроса: рубрика со счётом, где он есть, и строки.
type AskBlock struct {
	Title Text      `json:"title"` // «Left without their day · 3»
	Lines []AskLine `json:"lines"`
}

// AskLine — строка блока: жирное и, приглушённо после тире, пояснение.
type AskLine struct {
	Text  Text `json:"text"`  // «26 January, 12:00 — Duty moved»
	Aside Text `json:"aside"` // «— it was the meeting of 26 January, 09:00»
}

// Under — экран, над которым открыт лист, пришедший страницей: переходом
// без сценариев (решение владельца 15.10.2026; Overlay Typecase — «под
// затемнением то же тело оболочки», кадр s-contacts-2). Это страница, откуда
// лист открыли (back листа; без него — страница записи или списка, к которой
// лист относится), как её отдаёт свой адрес; ровно одно поле не nil. Лист,
// пришедший фрагментом (C-7.2), экрана под собой не несёт — он остаётся у
// клиента: Under nil, как и у страницы, которую сервер построить не смог.
type Under struct {
	Contacts *ContactsListPage `json:"contacts"`
	Contact  *ContactPage      `json:"contact"`
	Agenda   *AgendaPage       `json:"agenda"`
	Event    *EventPage        `json:"event"`
	Tasks    *TasksPage        `json:"tasks"`
	Task     *TaskPage         `json:"task"`
	Notes    *NotesPage        `json:"notes"`
	Note     *NotePage         `json:"note"`
	// правка под листом вопроса перед записью (AskSheet) — с набранным;
	// правка контакта — под листом «переписать адрес» после записи
	// (RewriteSheet, s-contacts-15)
	EventEdit   *EventEditPage   `json:"eventEdit"`
	TaskEdit    *TaskEditPage    `json:"taskEdit"`
	ContactEdit *ContactEditPage `json:"contactEdit"`
	// страница подключений под листами коллекций (Кл1; s-profile-7…-9),
	// пароля (s-profile-3) и отключения
	Connections *ConnectionsPage `json:"connections"`
	// страницы настроек и администрирования под листами U-6.17 (Лс29):
	// Account — депонирование и отзыв (account-2, -11), Devices — пароль
	// у «Set up a new device» (s-plan-3), AdminUsers — сброс пароля
	// (s-admin-13)
	Account    *AccountPage    `json:"account"`
	Devices    *DevicesPage    `json:"devices"`
	AdminUsers *AdminUsersPage `json:"adminUsers"`
	// Davloom — Add device с набранным под листом пароля (s-davloom-5),
	// Backup — страница задания под ним же: внешний запуск (193 п. 3)
	Davloom *DavloomPage `json:"davloom"`
	Backup  *BackupPage  `json:"backup"`
	// Published — список ссылок под «Send this link» (s-mail-4)
	Published *PublishedLinksPage `json:"published"`
	// Files — папка под листом публикации файла и папки (s-publish-5)
	Files *FilesPage `json:"files"`
	// Mail — папка ящика под листом чистки (s-mailbox-31: лист поверх Trash),
	// MailLetter — открытое письмо под листом Reply или Forward.
	Mail       *MailFolderPage `json:"mail"`
	MailLetter *MailLetterPage `json:"mailLetter"`
	// Albums — список альбомов под листом создания (s-album-4), Album — альбом
	// под его листами (s-album-5, -7, -8, -9, -18, -19)
	Albums *AlbumsPage `json:"albums"`
	Album  *AlbumPage  `json:"album"`
}

type MoveSheet struct {
	Kind    Kind         `json:"kind"`
	Copy    bool         `json:"copy"`
	Title   Text         `json:"title"`   // «Move contact», «Copy event» (s-contacts-2)
	Subject Text         `json:"subject"` // что и откуда: «Анна Ковалёва · from nextcloud · Контакты»
	Target  TargetPicker `json:"target"`
	// Cancels — строка листа о людях записи (решение владельца 12.10.2026):
	// перенос уносит событие с участниками с сервера, который планирует
	// (RFC 6638), и тот может сообщить им об отмене — «nextcloud may tell
	// its attendees that the event is cancelled.»; пусто — сказать нечего:
	// копия, участников нет, сервер не планирует или неизвестно, перенос
	// внутри подключения. О приглашениях лист не говорит
	Cancels Text `json:"cancels"`
	Warning Runs `json:"warning"` // что сделает перенос: на одном сервере MOVE (моноширинно, s-contacts-2), на другой аккаунт — копия и удаление исходника
	// Form — лист как форма (s-contacts-2): POST на адрес переноса, скрытые
	// _csrf, copy у копии, warned — о каком переносе сказал Warning;
	// выбранная коллекция уходит под Target.Field. Основная кнопка —
	// Actions[0] (Submits)
	Form    Form     `json:"form"`
	Actions []Action `json:"actions"`
	// Under — экран под листом, открытым переходом (Under; s-contacts-2 —
	// объединённая книга); nil у фрагмента
	Under *Under `json:"under"`
}

// Четыре листа коллекции (C-5.6). Родов записей они не различают: заголовок
// берётся из Kind, а состав полей у всех четырёх один и тот же.
type CollectionNewSheet struct {
	Kind Kind `json:"kind"`
	// Title — заголовок листа по роду: «New calendar», «New address book»,
	// «New task list», «New notebook», «New folder» (s-profile-5, -20, -21)
	Title   Text         `json:"title"`
	Target  TargetPicker `json:"target"`  // «на каком сервере»; неотвечающий виден с причиной
	Note    Text         `json:"note"`    // почему в списке не все подключения
	Form    Form         `json:"form"`    // имя, цвет, набор компонентов, адрес с подсказкой
	Failure *Notice      `json:"failure"` // отказ сервера: одна строка и блок C-9.1 — шаг, метод, адрес, код, тело, что код значит (S-12.2, s-profile-6); nil — отказа не было
	// Stamp — сервер в шапке листа, когда отказ занял его место (s-profile-6,
	// Кл6): форма тогда скрыта и едет с кнопками; пусто — без отказа
	Stamp Stamp `json:"stamp"`
	// Explain — что отказ значит для человека, строкой под блоком
	// (s-profile-6): «This account may sign in and read, but not create. …»;
	// пусто — сказать нечего
	Explain Text     `json:"explain"`
	Actions []Action `json:"actions"`
	// Under — экран под листом, пришедшим страницей (Кл1): откуда открыт
	// (back, иначе Referer), иначе Connections (s-profile-5…-9); nil у
	// фрагмента
	Under *Under `json:"under"`
}

type CollectionRenameSheet struct {
	Kind Kind `json:"kind"`
	// Title — «Rename and colour» у календаря (s-profile-7), «Rename» у
	// книги, подписки без цвета и папки (s-profile-18)
	Title   Text  `json:"title"`
	Stamp   Stamp `json:"stamp"`   // имя сервера; у папки хранилища — сервер и папка, «sftpgo · vps · Documents» (s-profile-18); пусто у подписки — у неё имя местное
	Form    Form  `json:"form"`    // имя и цвет одним листом: оба уходят одним запросом
	Address Text  `json:"address"` // показан и не правится (S-12.2); пусто у папки хранилища: её имя и есть адрес
	// Feed — лист подписки (s-profile-33): имя и цвет местные, Address —
	// адрес ленты, поле «Feed» первым; Stamp — «feed»
	Feed    bool     `json:"feed,omitempty"`
	Note    Text     `json:"note"`    // «переименование — не перенос»: адрес остаётся прежним
	Failure *Notice  `json:"failure"` // отказ сервера; форма хранит введённое
	Actions []Action `json:"actions"`
	// Under — экран под листом, пришедшим страницей (Кл1): откуда открыт
	// (back, иначе Referer), иначе Connections (s-profile-5…-9); nil у
	// фрагмента
	Under *Under `json:"under"`
}

type CollectionMoveSheet struct {
	Kind    Kind         `json:"kind"`
	Copy    bool         `json:"copy"`    // тот же лист с другой кнопкой; исходная остаётся
	Title   Text         `json:"title"`   // «Move calendar», «Copy address book», «Move folder» (s-profile-8)
	Subject Text         `json:"subject"` // что переносят: «Дни рождения · nextcloud»
	Target  TargetPicker `json:"target"`  // цель — подключение, а не коллекция (S-12.3)
	Warning Runs         `json:"warning"` // завести там, перенести записи, удалить здесь — до начала; число записей жирным (s-profile-8); у календаря с сервера, что планирует, последней фразой — что участникам могут сообщить об отмене (А12)
	// Stays — вторая строка переноса хранилища целиком (s-profile-35): что
	// сервер не даст удалить, то скопируется и останется; пусто у прочих
	Stays Text `json:"stays,omitempty"`
	// Form — лист как форма (s-profile-8, Кл11): POST на адрес переноса
	// (a, c, back в адресе), скрытые _csrf и copy у копии; выбранный сервер
	// уходит под Target.Field («to», TargetOption.Value — подключение).
	// Основная кнопка — Actions[0] (Submits)
	Form    Form     `json:"form"`
	Actions []Action `json:"actions"`
	// Under — экран под листом, пришедшим страницей (Кл1): откуда открыт
	// (back, иначе Referer), иначе Connections (s-profile-5…-9); nil у
	// фрагмента
	Under *Under `json:"under"`
}

// Reference — то, что ссылается на коллекцию, и что с ним станет
// (s-profile-9: «1 published link» жирным, «— answers “not found” from that
// moment» приглушённо; тире — экрана)
type Reference struct {
	What Text `json:"what"`
	Then Text `json:"then"`
}

// RecordDeleteSheet — лист удаления записи (s-agenda-26, s-tasks-18;
// решения владельца А8, А3, А12; задача Typecase 166): ответ POST
// …/{uid}/delete, когда есть что терять; простая запись удаляется сразу.
// Каждая часть — только когда ей есть что назвать.
type RecordDeleteSheet struct {
	Kind    Kind `json:"kind"`
	Title   Text `json:"title"`   // «Delete event», «Delete task»
	Subject Text `json:"subject"` // название записи
	// Warning — что копии у Carrel нет: «Carrel keeps no copy: this cannot
	// be undone.» (s-agenda-26, записка 135)
	Warning Text `json:"warning"`
	// References — «What is pointing at it now»: опубликованные ссылки и
	// записи, связанные с ней, среди загруженных; What жирным, Then — что с
	// ними станет
	References []Reference `json:"references"`
	// Cancels — участникам сервер может сообщить об отмене: «nextcloud may
	// send its attendees a cancellation.»; пусто — сказать нечего
	Cancels Text `json:"cancels"`
	// Attachments — имя жирным; записанное в запись уходит с ней, ссылка в
	// папку вложений остаётся (её файл можно удалить отметкой формы)
	Attachments []Reference `json:"attachments"`
	// Form — CSRF, etag, sheet=1; отметки attachment (удалить файл ссылки
	// тоже, сняты) и copy (копии связанной записи, открытая отмечена)
	Form    Form     `json:"form"`
	Actions []Action `json:"actions"` // Delete (тревожная, кнопка формы) · Cancel
	// Under — экран под листом, пришедшим страницей: карточка; nil у
	// фрагмента
	Under *Under `json:"under"`
}

type CollectionDeleteSheet struct {
	Kind    Kind `json:"kind"`
	Title   Text `json:"title"` // «Delete on the server» (s-profile-9, -19)
	Subject Text `json:"subject"`
	Warning Runs `json:"warning"` // что копии у Carrel нет; у папки — что всё в ней уходит тоже; у планирующего сервера — что участники могут получить отмену (s-profile-9, -19)
	// References — что на неё ссылается и что с ним станет (s-profile-9,
	// -19; Кл16): ссылки и устройства счётом, задания по имени
	References []Reference `json:"references"`
	Archive    Runs        `json:"archive"` // «Last archived ‹день›; a restore makes a **new** … at a new address.» (s-profile-9, -19); без архива и не целиком — прежние слова
	Export     *Action     `json:"export"`  // «сначала скачать»; nil — экспортировать нечем
	ExportNote Text        `json:"exportNote"`
	Form       Form        `json:"form"` // подтверждение набором имени
	Actions    []Action    `json:"actions"`
	// Under — экран под листом, пришедшим страницей (Кл1): откуда открыт
	// (back, иначе Referer), иначе Connections (s-profile-5…-9); nil у
	// фрагмента
	Under *Under `json:"under"`
}

// ConnectionRemoveSheet — лист «Disconnect»: подключение уходит из Carrel, на
// сервере не трогается ничего. Брат CollectionDeleteSheet, без экспорта и
// архива — удалять нечего.
type ConnectionRemoveSheet struct {
	Subject    Text     `json:"subject"`    // подпись подключения и его адрес
	Warning    Text     `json:"warning"`    // что уходит вместе с ним и что на сервере всё остаётся
	References []Text   `json:"references"` // коллекции, ссылки, задания копии, устройства davloom
	Form       Form     `json:"form"`       // подтверждение: скрытое подключение и CSRF
	Actions    []Action `json:"actions"`    // Disconnect · Cancel
	// Under — экран под листом, пришедшим страницей (Лс29): Connections; nil у фрагмента
	Under *Under `json:"under"`
}

// RewriteSheet — «переписать адрес в записях?» после сохранения карточки, где
// адрес заменён (s-contacts-15, S-15.4). Вопрос называет последствия до
// нажатия: рубрики «The address», «What rewriting can set off» и «What will
// not change» — постоянные подписи клиента, строки под ними — данные.
type RewriteSheet struct {
	Title   Text          `json:"title"`   // «Rewrite the address in their records?», у нескольких замен — «… addresses …» (s-contacts-29)
	Subject Text          `json:"subject"` // «Анна Ковалёва · saved»
	Pairs   []RewritePair `json:"pairs"`   // какой адрес на какой и сколько записей называют старый
	// Groups — те же группы отметками, как s-contacts-29 (решения владельца
	// 12.10.2026, А5): снятая исключает группу; форма шлёт отметки всегда
	Groups []RewriteGroup `json:"groups"`
	// Both — строка о записи, что стоит в двух группах: переписывается, только
	// когда отмечены обе, — с её названием (s-contacts-29); пусто — таких нет
	Both Text `json:"both"`
	// KeptNote — то же предложениями, как строка над Note в кадре маршрута
	// (s-contacts-15): «2 records in Shared are read-only and keep the old
	// address.»; пусто — такого нет
	KeptNote Text `json:"keptNote"`
	Note     Text `json:"note"` // строка под блоками: «Collections that are not ticked were not looked in.» (s-contacts-19)
	Form     Form `json:"form"` // план в адресе, CSRF и groups=1 — форма несёт отметки групп
	// Tally — по строке на запись, которую можно переписать: условия, при
	// которых она переписывается, через пробел (записка 65): «to.1» — выбор
	// адреса не пуст, «to.1|to.2» — любой из двух, «group=others» — группа
	// отмечена; клиент считает выполненные при каждом изменении формы
	Tally []string `json:"tally"`
	// Count, CountOne — слова основной кнопки по счёту: «Rewrite {n}
	// records», «Rewrite 1 record»; без сценария — Label кнопки, счёт сервера
	Count    Text     `json:"count"`
	CountOne Text     `json:"countOne"`
	Actions  []Action `json:"actions"` // Rewrite N records · Leave as is
	// Under — экран под листом, пришедшим страницей: правка карточки, только
	// что записанной (s-contacts-15); nil у фрагмента
	Under *Under `json:"under"`
}
type RewritePair struct {
	From Text `json:"from"`
	To   Text `json:"to"`   // выбранный по умолчанию; пусто — «Do not rewrite»
	Note Text `json:"note"` // «22 records name it», «3 records name it; they keep it»
	// Choice — выбор, на какой адрес переписать (s-contacts-29): поле
	// «to.N», варианты — нынешние адреса карточки и «Do not rewrite»
	// (пустое значение); по умолчанию — адрес, набранный в той же строке
	// формы, иначе «Do not rewrite» (решение владельца 12.10.2026, А4);
	// пустой Name — переписывать нечего, выбора нет (s-contacts-20)
	Choice FormRow `json:"choice"`
}

// RewriteGroup — группа риска листа «переписать адрес» (s-contacts-29):
// отметка «group» со своим значением, снятая исключает записи группы.
type RewriteGroup struct {
	Name  string `json:"name"`  // «group»
	Value string `json:"value"` // scheduling, unknown.N (сервер не сказал), others, past
	Label Text   `json:"label"` // «On servers that schedule», «On baikal», «Meetings organised by others», «Past meetings»
	On    bool   `json:"on"`    // отмечена
	Count Text   `json:"count"` // «9 records» — кнопка со списком записей
	// Records — записи группы: Label — название, Value — день (моноширинно),
	// Colour — метка коллекции, Href — запись
	Records []Field `json:"records"`
	Note    Text    `json:"note"` // что это может вызвать
}

// ExportSheet — «какие коллекции отдать»: вход в экспорт из сведённого
// вида, где коллекция не одна (s-agenda-30). Лист — форма GET: коллекции —
// отметки «c» (Target.Field, Value «подключение/коллекция»), отмеченные по
// умолчанию как в рейле (TargetOption.On); у календаря — «What goes in»
// (span: whole выключает даты | dates) и даты from, to; Download отдаёт
// файл — одной коллекции её собственный, нескольких — архив с файлом на
// коллекцию, — ничего не пишется.
type ExportSheet struct {
	Kind    Kind         `json:"kind"`
	Title   Text         `json:"title"`   // «Export»
	Subject Text         `json:"subject"` // откуда: «Combined calendar» (s-agenda-30)
	Rubric  Text         `json:"rubric"`  // над коллекциями: «Which collections»
	Target  TargetPicker `json:"target"`  // коллекции рода, которые отвечают; сервер, который не отвечает, в лист не попадает
	Form    Form         `json:"form"`    // GET /app/{kind}/export: span, from, to у календаря
	Actions []Action     `json:"actions"` // Download .ics (.vcf, .zip) · Cancel
	// Under — экран под листом, пришедшим страницей (Лс29): откуда открыт (back, иначе Referer), иначе сведённый список рода; nil у фрагмента
	Under *Under `json:"under"`
}

type ImportPage struct {
	Shell
	Kind Kind       `json:"kind"`
	Step ImportStep `json:"step"` // C-8
	// Steps — строка шагов мастера (s-io-3…9): «1 · Source», «2 · Preview»,
	// «3 · Report»; текущий — по Step, в этом же порядке
	Steps []Text `json:"steps"`
	// Subtitle — строка под заголовком: на предпросмотре файл моноширинно,
	// размер и формат — «‹Разное (mix).vcf› · 84 KB · vCard 3.0»
	// (s-io-5…8), у папки — её имя, размер и число файлов; в отчёте — куда
	// легло, «nextcloud · Контакты» (s-io-9); на первом шаге пусто
	Subtitle Runs         `json:"subtitle"`
	Source   ImportSource `json:"source"`
	Into     TargetPicker `json:"into"`
	// Counts — счёт над таблицей предпросмотра (s-io-5…8): ready всегда,
	// with errors (Error), already here, skipped — когда не ноль
	Counts []ImportCount `json:"counts"`
	// Existing — вопрос предпросмотра о записях файла, которые коллекция уже
	// держит под тем же UID (решение владельца 12.10.2026): сколько их и что
	// с ними сделать; nil — таких нет или коллекция не выбрана
	Existing *ImportExisting `json:"existing"`
	Preview  []ImportTable   `json:"preview"`
	Report   *ImportReport   `json:"report"`
	Actions  []Action        `json:"actions"`
}

// ImportExisting — что сделать с записями файла, которые уже есть в
// коллекции (записка 52, s-io-5…8): вопрос стоит у поля Into. Note — подпись
// поля, сам вопрос: «5 records of this file are already in Контакты» («1
// note of this file is already in Записи»); Options — три ссылки на этот же
// предпросмотр (GET, existing=): «Skip them» — без ответа выбрана она,
// «Replace them», «Import as copies» («Skip it», «Replace it», «Import as a
// copy»); выбранная — On. Hint — подсказка о выбранном под ссылками.
// Строки предпросмотра и кнопка импорта говорят, что сделает нажатие
type ImportExisting struct {
	Note    Text     `json:"note"`
	Options []Action `json:"options"`
	Hint    Text     `json:"hint"` // «They stay as they are here; the file's version is not written.»
}
type ImportSource struct {
	Kinds []Text `json:"kinds"`
	// Hint — строка под полем файла: что берётся, расширение другого рода
	// моноширинно (s-io-3, s-io-4)
	Hint Runs `json:"hint"`
	// From — сервер в рубрике папки (задача 309, записка 249, s-io-4):
	// выбранный назван в рубрике «From a WebDAV folder» с его меткой,
	// пункты — все файловые подключения учётной записи, недоступное — с
	// причиной («did not answer.»); выбор — ссылкой на этот же шаг. nil,
	// когда папок нет
	From *TargetPicker `json:"from"`
	// Folder — второй источник заметок, дерево папок WebDAV (s-io-4):
	// папки выбранного хранилища, открытые вглубь до выбранной (задача 309:
	// строка сервера ушла в меню рубрики), узел — GET, приходит с ним
	// выбранным (Chosen); берёт её Preview
	Folder *FileTree `json:"folder"`
	// Preview — «Preview folder» под деревом (s-io-4): выключена с причиной,
	// пока папка не выбрана; nil — папок нет
	Preview *Action `json:"preview"`
	// FolderHint — строка под деревом папок (s-io-4): берутся ‹.md› прямо в
	// папке, вглубь не идут, на сервере ничего не трогается
	FolderHint Runs `json:"folderHint"`
	// Taken — файл, уже взятый броском на сведённый список (подпись s-io-1,
	// Им4; s-io-17): его имя моноширинно — значение поля файла; выбор Into
	// ведёт в его предпросмотр. Пусто — файла нет
	Taken Runs `json:"taken"`
	// Many — поле берёт несколько файлов разом (multiple): у заметок
	// (записка Typecase 111 п. 3)
	Many bool `json:"many,omitempty"`
	// Drop — бросок файла на окно первого шага (записка Typecase 209,
	// задача 265): файл встаёт в поле файла, как выбранный там; слова листа
	// и отказы — как у броска на список (s-io-1), без коллекции: её выбирают
	// в Into. nil — на прочих шагах
	Drop *ImportDrop `json:"drop"`
	// Note — сообщение шага (tc-msg): на первом — что ничего не пишется до
	// предпросмотра (s-io-3), у заметок — front matter и ‹X-›свойства
	// (s-io-4); на предпросмотре — что импорт делает с записями этого рода
	// (s-io-5…8)
	Note Runs `json:"note"`
}

// ImportCount — один счёт предпросмотра: «‹122› ready» (s-io-5…8)
type ImportCount struct {
	Count int  `json:"count"`
	Label Text `json:"label"` // «ready», «with errors», «already here», «skipped»
	Error bool `json:"error,omitempty"`
}
type ImportTable struct {
	Rubric  Text         `json:"rubric"`
	Columns []Text       `json:"columns"`
	Lines   []ImportLine `json:"lines"`
	Count   int          `json:"count"`
}

// ImportLine — строка таблицы импорта (s-io-5…8, Им8): ячейки по Columns
// и то, как кадр их метит. Result — что будет с записью: ready — ляжет,
// failed — не прочтена (итог тревогой), skipped — пропущена (итог
// приглушённо); Untitled — у записи нет названия, во второй ячейке заглушка
// «— (no FN)», «— (no SUMMARY)», «—» (блёкло); Component — чужой род
// записи бейджем у названия, «VTODO»; пустая ячейка — «—» приглушённо.
// В таблицах отчёта — только Cells
type ImportLine struct {
	Cells     []Text       `json:"cells"`
	Result    ImportResult `json:"result,omitempty"`
	Untitled  bool         `json:"untitled,omitempty"`
	Component Text         `json:"component,omitempty"`
}
type ImportReport struct {
	Created int `json:"created"`
	// Here — записи, что уже были в коллекции и пропущены по ответу «Skip»
	// (записка 52, s-io-9: «Already here, skipped»); Heres — какие: «Артём
	// Белов · 1a77-40de-bb02». В Skipped не входят
	Here    int    `json:"here"`
	Heres   []Text `json:"heres"`
	Skipped int    `json:"skipped"`
	// Skips — какие пропущены и почему, строка на запись (s-io-14): «Купить
	// билеты · VTODO: a calendar takes events — import it into a list of
	// tasks»
	Skips   []Text `json:"skips"`
	Renamed int    `json:"renamed"`
	// Replaced — записи коллекции, заменённые версией файла (выбор
	// ImportExisting «Replace them…»); в Created не входят
	Replaced int `json:"replaced"`
	// Replaces — какие заменены: «Анна Ковалёва · 4f2b-9c31-a0e7»
	Replaces []Text `json:"replaces"`
	// Failed — не записано: запись файла не прочлась или сервер отказал
	// (s-io-9, «Failed»); Failures — почему, строка на запись
	Failed   int    `json:"failed"`
	Failures []Text `json:"failures"`
	// NewUIDs — карточка «With a new UID» (s-io-9; записки Typecase 111
	// п. 7, 113 пп. 2–3): у кого UID здесь не тот, что в файле, не по
	// ответу, — «Вера Дорошенко · 2b7e-11aa → 9d04-77c1 · the file holds
	// this UID twice», «… · the server gave its own», «… · the account holds
	// this UID in another collection»; Renamed — сколько всех новых UID
	NewUIDs []Text `json:"newUIDs"`
	// Renames — карточка «Imported as copies» (записка Typecase 113 п. 2):
	// записи, получившие новый UID по ответу «Import as copies», —
	// «Вера Дорошенко · 2b7e-11aa → 9d04-77c1»; в NewUIDs их нет
	Renames []Text `json:"renames"`
	// Lost, Losts — карточка «Not kept by the server» (п. 8): что импорт,
	// перечитав записанное, не нашёл — «Галина Мещерякова · PHOTO»
	Lost  int    `json:"lost"`
	Losts []Text `json:"losts"`
	// LinkFailed — галка «связать» с листа письма (S-16), которую хранилище
	// не приняло: записи импорт записал, связь — нет. Пусто — сказать нечего
	LinkFailed Text `json:"linkFailed,omitempty"`
}

type PublishSheet struct {
	Kind Kind `json:"kind"`
	// Title — заголовок шапки: «Publish a calendar», «Publish an event»,
	// «Publish a folder» (s-publish-2…5, -19)
	Title Text `json:"title"`
	// Target — что именно, в конце шапки, не переспрашивается: у коллекции —
	// где она («nextcloud · Личный»), у записи и файла — название, у папки —
	// и сколько в ней: «Материалы к релизу · 12 files»
	Target  Text `json:"target"`
	Local   bool `json:"local"` // значок «local» в шапке (s-publish-2): SignedIn.Local, у листа оболочки нет
	Form    Form `json:"form"`  // сколько показывать, разрешить ли .ics, показывать ли описания
	Expires Text `json:"expires"`
	// Note — сообщение, которое стоит на листе всегда, до ссылки и после: у
	// папки — что получает гость («The visitor gets the folder with
	// everything inside it, read-only, and the same address mounts as a
	// drive in Windows, macOS and Linux.», s-publish-5); у прочих пусто
	Note    Text     `json:"note"`
	Link    Text     `json:"link"` // готовая ссылка после создания
	Actions []Action `json:"actions"`
	// Under — страница, откуда лист открыт (решение 15.10.2026, записка
	// Typecase 105): у календаря, книги, списка задач и тетради —
	// Connections (s-publish-2, -13, -22), у записи — её страница (-3, -4,
	// -19), у файла и папки — папка (-5); nil у фрагмента
	Under *Under `json:"under"`
}

// MailCleanSheet — лист подтверждения чистки папки ящика (записка Typecase
// 251, владелец 02.12.2026): плашка переноса на сервере без UIDPLUS зовёт
// «Clean up Inbox now» адресом `/app/mail/clean` (GET), кнопка листа делает
// `EXPUNGE` папки (POST того же адреса). Лист — как «удалить навсегда»
// (s-mailbox-31): без строки выгрузки — копии уже сделаны переносом.
type MailCleanSheet struct {
	// Title — что нажато: «Clean up Inbox now» (s-mailbox-31: «Delete»)
	Title Text `json:"title"`
	// Subject — ящик и папка, прижато к концу шапки: «home · Inbox»
	// (s-mailbox-31: «office · Inbox · 1 letter»)
	Subject Text `json:"subject"`
	// Warning — тревога: «**Carrel keeps no copy:** this cannot be undone.
	// The clean-up also removes letters you deleted in other mail programs.»
	Warning Runs `json:"warning"`
	// Form — POST на `/app/mail/clean` с теми же `?mailbox=`, `?folder=`,
	// `?shown=`: тот же адрес листа, его кнопка и есть подтверждение
	Form Form `json:"form"`
	// Actions — «Clean up Inbox now» (тревожная заливка, кнопка формы) ·
	// Cancel (s-mailbox-31)
	Actions []Action `json:"actions"`
	// Under — экран под листом, пришедшим страницей: папка ящика (s-mailbox-31:
	// лист поверх Trash); nil у фрагмента
	Under *Under `json:"under"`
}

type MailSheet struct {
	// Title — как лист называет письмо: «Letter» у своего письма, «Reply»,
	// «Reply all» или «Forward» у ответа и пересылки письма ящика
	// (s-mailbox-15)
	Title Text `json:"title"`
	// Form — письмо одной формой (s-mail-1, записка Typecase 105, пакет 3
	// скана publish-mail): POST /app/mail/send; строки — From (from: ящики и
	// relay, M-7), To (to), Cc (cc) и Bcc (bcc): выбранные метками,
	// InputSelect с Multiple, значение — адрес, Label — имя, Meta — адрес
	// после имени, Colour — метка книги, Typed — набранное рукой; Add —
	// строка to.add (у копий cc.add, bcc.add) «Name or address» с подсказками
	// Suggest. Копии — у письма со своего ящика (M-7): спрятаны, пока пусты,
	// и открываются кнопками Extras у строки To (?op=cc, ?op=bcc;
	// s-mailbox-16); поле, в котором кто-то есть, стоит всегда. Через релей
	// письмо идёт одним To (S-26.2): кнопок нет, а с заполненными копиями
	// Send выключен. Hint — «Up to 10 recipients. Each sees the others'
	// addresses.» (у своего ящика потолков Carrel нет, и строки нет), что
	// сделало последнее нажатие — первой фразой там же; письмо не ушло —
	// HintRuns: причина словами сервера тревогой первой фразой, за ней
	// обычная строка, s-mail-17), Subject (subject), текст (text) с подписью
	// ящика и цитатой ответа, под ним HintRuns «Signature of **home**: it
	// follows the mailbox in From.» (s-mailbox-15); кнопки — Send (основная,
	// без op), Preview (?op=preview), Cancel — отправка формы ?op=close:
	// без текста лист закрывается, с текстом — MailCloseSheet (s-mail-15)
	Form Form `json:"form"`
	// Back — куда ведёт крестик: страница, откуда письмо открыто
	Back string `json:"back"`
	// Suggest, NotAsked — без сценариев: что нашлось по набранному в to.add,
	// которое не адрес (op=add), строка на адрес; книги, которые не
	// ответили, названы прямо
	Suggest []Recipient `json:"suggest"`
	// From — с какого адреса уйдёт, видно до отправки: в шапке «from
	// mix@carrel.example» (s-mail-1); FromName — имя, каким его увидит
	// получатель («Михаил Енученко», через общий релей — «… (via Carrel)»)
	From     Text `json:"from"`
	FromName Text `json:"fromName"`
	ReplyTo  Text `json:"replyTo"` // пусто — в письме будет строка «отвечать не нужно»
	// ReplyNote — строка подвала: чем подписано и куда придёт ответ, имя
	// жирным — «Signed **Михаил Енученко** · replies go to mix@example.org»
	// (s-mail-1); без подтверждённого адреса — что ответа не будет
	ReplyNote Runs            `json:"replyNote"`
	Attach    []MailAttachRow `json:"attach"`
	NotAsked  []Stamp         `json:"notAsked"`
	// Links — строка под вложениями, когда что-то уходит ссылкой: сколько и
	// почему, и где их отозвать, «Published links» жирным (s-mail-1); пусто
	// — ссылок нет
	Links Runs `json:"links,omitempty"`
	// Actions — меню Attach: Contact · Address book · Event · Calendar ·
	// Task · Note · File · Folder link, каждый — отправка формы письма на
	// свой адрес (?op=attach&what=…, Submits)
	Actions []Action `json:"actions"`
	// SizeNote — строка под списком вложений, когда у ящика есть потолок
	// размера: «3.2 MB of the 25 MB home takes.» (s-mailbox-15); пусто —
	// потолка нет или вложений нет
	SizeNote Text `json:"sizeNote,omitempty"`
	// DraftNote — строка подвала, когда черновик лежит в Drafts ящика:
	// «Draft saved in home · Drafts at 10:41», время моноширинно
	// (s-mailbox-15); пусто — ещё не сохранён или сохранять некуда
	DraftNote Runs `json:"draftNote,omitempty"`
	// Under — страница, откуда письмо открыто (back; s-mail-1 — над книгой
	// «Контакты»); nil у фрагмента
	Under *Under `json:"under"`
}

// MailPreviewSheet — «Preview · as the recipients get it» (s-mail-14): ответ
// Preview листа письма (POST /app/mail/send?op=preview), письмо, каким его
// получат. Черновик у сервера: форма несёт только csrf.
type MailPreviewSheet struct {
	// From, ReplyTo, To, Cc — заголовки кусками: имя (у From жирным) и адрес
	// в угловых скобках моноширинно, адресаты через запятую; набранный рукой
	// адресат — один адрес. ReplyTo пуст — заголовка нет, и письмо скажет
	// это строкой NoReply. Cc пуст — копий нет; Bcc в просмотре нет: тот,
	// кто получает письмо, его не видит
	From    Runs `json:"from"`
	ReplyTo Runs `json:"replyTo"`
	To      Runs `json:"to"`
	Cc      Runs `json:"cc"`
	Subject Text `json:"subject"`
	// Text — текст с подписью после строки «-- », как он уйдёт
	Text  Text              `json:"text"`
	Files []MailPreviewFile `json:"files"`
	// Links — что уйдёт ссылкой, строка на ссылку; адреса ещё нет —
	// ссылки делаются, когда письмо уходит, — и Address говорит, где она
	// будет: «carrel.example/p/…»
	Links   []MailPreviewLink `json:"links"`
	NoReply Text              `json:"noReply,omitempty"`
	// Form — POST /app/mail/send: Send (основная), Edit — ссылка на лист
	// письма с набранным, Cancel — отправка формы ?op=close, как у листа
	// письма
	Form  Form   `json:"form"`
	Under *Under `json:"under"`
}

// MailPreviewFile — вложение письма в просмотре: имя файла, каким оно
// уйдёт, и вид — по нему значок.
type MailPreviewFile struct {
	Name Text `json:"name"`
	Kind Kind `json:"kind"`
}

// MailPreviewLink — то, что уйдёт ссылкой: название, как в письме, и адрес.
type MailPreviewLink struct {
	Title   Text `json:"title"`
	Address Text `json:"address"`
}

// MailCloseSheet — «Close the letter?» (s-mail-15): ответ Cancel письма с
// набранным текстом. Черновиков Carrel не держит: закрыть — потерять текст.
type MailCloseSheet struct {
	From    Text `json:"from"`    // с какого адреса письмо, в шапке
	Warning Runs `json:"warning"` // «Carrel keeps no drafts: **closing loses the text**.»
	// Form — POST /app/mail/send?op=discard: «Close and lose the text»
	// (тревожная, отправляет форму) и «Keep writing» (основная, ссылка на
	// лист письма, Esc)
	Form  Form   `json:"form"`
	Under *Under `json:"under"`
}

// MailSentSheet — итог письма, которое ушло не всем (s-mail-18): релей
// отверг часть адресов на RCPT TO.
type MailSentSheet struct {
	From   Text          `json:"from"`
	Notice Text          `json:"notice"` // плашка тревоги: ушло не всем, и что сделает повтор
	Rows   []MailSentRow `json:"rows"`
	// Actions — «Send again to the refused» (основная, ссылка на письмо с
	// теми же текстом и вложениями и отвергнутыми в To) и Close — ссылка
	// туда, откуда письмо открыто
	Actions []Action `json:"actions"`
	Under   *Under   `json:"under"`
}

// MailSentRow — адресат в итоге: имя, если книга его знает, адрес, метка
// книги и что с ним стало — «sent» или «refused: ‹слова релея›» (Refused).
type MailSentRow struct {
	Name    Text   `json:"name"`
	Address Text   `json:"address"`
	Colour  Colour `json:"colour,omitempty"`
	Said    Text   `json:"said"`
	Refused bool   `json:"refused"`
}

type Recipient struct {
	Address Text   `json:"address"`
	Label   Text   `json:"label"`
	Name    Text   `json:"name"`
	Colour  Colour `json:"colour"` // метка книги, откуда человек (s-mail-1, -3); набранный рукой — без неё
}
type MailAttachRow struct {
	Kind   Kind `json:"kind"`
	Title  Text `json:"title"`
	Format Text `json:"format"`
	Size   Size `json:"size"`
	AsLink bool `json:"asLink"` // уйдёт ссылкой, а не вложением — видно до отправки
	// Terms — условия ссылки словами, как их говорит список ссылок: «30
	// days», «No expiry»; Change — «Change…», лист публикации поверх письма
	// с ними, главная кнопка «Apply» (s-mail-1, записка Typecase 70). У
	// вложения пусто и nil
	Terms  Text    `json:"terms,omitempty"`
	Change *Action `json:"change"`
	Remove Action  `json:"remove"`
}

// MailLinkSheet — «Send this link» (s-mail-4): письмо одной выданной
// ссылки, отдельно от письма, которое пишется (решение владельца 21.10.2026:
// готовая ссылка в письмо не вкладывается). Его открывают Send строки
// Published links и «Send by letter» готовой ссылки; начатое письмо ждёт
// черновиком и его лист не трогает.
type MailLinkSheet struct {
	// Subject — что за ссылка, в конце шапки, как её называет список ссылок:
	// «Личный · 10–31 August»; Colour — метка коллекции, Icon — значок файла
	// и папки, как у строки списка
	Subject Text   `json:"subject"`
	Colour  Colour `json:"colour,omitempty"`
	Icon    string `json:"icon,omitempty"`
	// From, FromName, ReplyTo — «Sent as»: имя жирным, адрес моноширинно, и
	// куда придут ответы, со ссылкой «change in Account»; ReplyTo пусто —
	// ответа не будет, и письмо это скажет
	From     Text `json:"from"`
	FromName Text `json:"fromName"`
	ReplyTo  Text `json:"replyTo"`
	// Sender — первая строка «Sent as» кусками: имя жирным и адрес в
	// угловых скобках моноширинно, «**Михаил Енученко** ‹<mix@carrel.example>›»
	// (s-mail-4)
	Sender Runs `json:"sender"`
	// Account — «change in Account»: ссылка на страницу учётной записи, где
	// меняют адрес ответов (s-mail-4; решение владельца 21.10.2026, В4)
	Account *Action `json:"account"`
	// Carries — «The letter carries», три строки: в письме только ссылка и
	// строка человека, отзыв закрывает её и этому получателю, до какого дня
	// она живёт
	Carries []Text `json:"carries"`
	// Form — POST /app/mail/send?id=: To (`to`), «A line from you»
	// (`line`); Send, «Copy link instead» (formaction ?op=link), Cancel
	Form    Form     `json:"form"`
	Actions []Action `json:"actions"`
	// Under — Published links под листом, пришедшим страницей (s-mail-4);
	// nil у фрагмента
	Under *Under `json:"under"`
}
type MailAttachSheet struct {
	// What — что вкладывают: note, contact, event, task, calendar, book,
	// file, folder; Title — заголовок по нему: «Attach a note», «Attach a
	// contact», «Attach a calendar», «Attach a file», «Attach a folder»
	// (s-mail-5, -12, -10, -6, -13; С24)
	What  string `json:"what"`
	Title Text   `json:"title"`
	// Search — поиск листа своей GET-формой (записка Typecase 110 п. 1;
	// s-mail-5, -12): GET /app/mail/attach, скрытые what и выбранная
	// коллекция (a, c), строка q — набранное; Enter в нём уходит GET, Attach
	// не нажимается. У календаря, книги, файла и папки nil
	Search *Form `json:"search"`
	// All — первая строка дерева коллекций: «All notebooks», «All address
	// books», «All calendars», «All task lists» — ищет во всех своих
	// коллекциях рода; On — выбрана она (С26). nil у календаря и книги
	// (выбирают одну) и у файла и папки
	All *Action `json:"all"`
	// Rail — дерево «сервер → коллекции рода», выбранная коллекция отмечена;
	// у файла и папки пусто
	Rail Rail `json:"rail"`
	// Rows — что нашлось («Found N»): записи — строки раздела, выбранная On
	// (s-mail-5, -12); у файла — файлы открытой папки, Size, Changed и Goes
	// — «as a file» или «over 2 MB · as a link» (s-mail-6); у папки — что в
	// ней: папка — ссылка, выбирает её, файлы Off (s-mail-13)
	Rows []FindRow `json:"rows"`
	// Servers — сервер в меню шапки листа файла и папки (задача 309,
	// s-mail-6, -13): выбранный назван в шапке, пункты — все файловые
	// подключения учётной записи, недоступное — с причиной («did not
	// answer.»); выбор — ссылкой на лист с этим сервером. У заметки,
	// контакта, события, календаря и книги nil
	Servers *TargetPicker `json:"servers"`
	// Tree, Crumbs — у файла и папки: дерево папок выбранного хранилища
	// (задача 309: строка сервера ушла в меню шапки), открытая отмечена,
	// узел — ссылка на лист с ним (Href); крошки до открытой (s-mail-6,
	// -13). У прочих nil
	Tree   *FileTree `json:"tree"`
	Crumbs []Crumb   `json:"crumbs"`
	// In — у папки: что в ней, «In it · 1 folder · 6 files» (s-mail-13)
	In Text `json:"in,omitempty"`
	// Preview — строка у Attach: что окажется в списке вложений, файлом или
	// ссылкой, до нажатия; пусто — ничего не выбрано
	Preview []MailAttachRow `json:"preview"`
	// Note — сообщение над Attach, когда выбранное уйдёт ссылкой: файл сверх
	// предела, папка всегда (s-mail-6, -13), «Published links» жирным; иначе
	// пусто
	Note Runs `json:"note,omitempty"`
	// Form — форма листа: POST /app/mail/attach, выбранное — в адресе
	// (what, a, c, uid; у файла path, у папки dir); у заметки — «Send it
	// as» format (md | ics, s-mail-5); у календаря — span (whole | dates, у
	// whole Disables «from to»), from, to — дни стоят всегда (s-mail-10)
	Form Form `json:"form"`
	// Actions — Attach (основная, отправляет Form; ничего не выбрано или не
	// вышло — выключена с причиной, С25) и Cancel — к письму
	Actions []Action `json:"actions"`
	// Under — страница под письмом (MailSheet.Under): лист встаёт вместо
	// письма, письмо ждёт черновиком; nil у фрагмента
	Under *Under `json:"under"`
}
