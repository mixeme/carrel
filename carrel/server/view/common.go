package view

// Готовые к показу значения. Собираются сервером по C-10;
// клиент выводит их как есть и никогда не разбирает обратно.
type (
	Text   string // строка интерфейса или данных пользователя
	When   string // дата и время: «10 August, 10:00», «весь день», «2 min ago»
	Size   string // объём: «1.4 MB»
	Colour string // цвет метки коллекции: готовое значение, C-10
	Stamp  string // откуда запись: подпись подключения и имя коллекции, «nextcloud · Личный»
)

// Runs — фраза сервера, в которой кадр выделяет куски: адрес, куда ушло
// письмо, логин учётной записи (s-auth-3, s-auth-6, s-auth-10, s-auth-11).
// Клиент выводит куски подряд, каждый в своём выделении, и не режет и не
// склеивает их сам. Фраза без выделений — один кусок; пустая — ни одного.
type Runs []Run
type Run struct {
	Text Text    `json:"text"`
	Mark RunMark `json:"mark,omitempty"` // C-8; пусто — обычный текст
	// Hint — подсказка куска (title): «verified» подвала рейла — «The archive
	// was read back from the destination and the checksum matched»
	// (account-*, Нс5); пусто — подсказки нет
	Hint Text `json:"hint,omitempty"`
	// Colour — метка коллекции перед куском, его слова — её имя: «Your edit
	// also moves this note to ▍nextcloud · Дневник.» (s-conflict-11);
	// пусто — метки нет
	Colour Colour `json:"colour,omitempty"`
}

// Neighbours — соседи записи в её списке для строки метки шапки карточки
// (s-contacts-6, s-tasks-2, s-notes-2, s-agenda-2: счётчик места «N of M» —
// Drop соседей, вариант В2; списка Neighbours в рейле нет). nil — список
// этой сессии не загружен или запись в нём одна.
type Neighbours struct {
	At    int      `json:"at"`    // место открытой записи в списке, с 1
	Of    int      `json:"of"`    // сколько записей в списке
	Items []Action `json:"items"` // записи списка в его порядке, открытая On
}

// Action — кнопка, пункт меню и строка панели — одно и то же.
type Action struct {
	ID     string `json:"id"` // устойчивое имя действия, C-7
	Label  Text   `json:"label"`
	Icon   string `json:"icon,omitempty"`   // имя из набора U-4; пусто — без значка
	Href   string `json:"href,omitempty"`   // пусто, если действие отправляет форму
	Method string `json:"method"`           // "GET" | "POST"
	Danger bool   `json:"danger,omitempty"` // разрушающее: удаление, сброс, объединение
	// Primary — основное действие, как его рисует кадр (is-primary): кнопка
	// формы, подтверждение листа, «New contact» в шапке списка
	Primary bool `json:"primary,omitempty"`
	Enabled bool `json:"enabled"`
	On      bool `json:"on,omitempty"`     // включённый переключатель: флажок ленты, сегмент «сейчас показано»
	Reason  Text `json:"reason,omitempty"` // почему выключено; пусто, если включено
	// Waits — кнопка формы ждёт её обязательных полей (задача Typecase 198):
	// включена, но бледная, пока в форме пусто обязательное поле, и
	// браузер её не отправит; Reason — чего она ждёт (подсказка). «Write
	// this combination», пока у карточки не выбрана сторона (s-conflict-6,
	// -7)
	Waits bool `json:"waits,omitempty"`
	// Unfit — кнопка полосы выделения не для этой выборки (s-files-2:
	// Rename при трёх отмеченных): включена — без сценариев отправит, и
	// ответ скажет, почему ничего не сделано, — но бледная; Reason пуст
	Unfit bool `json:"unfit,omitempty"`
	// Hint — подсказка у включённого действия (title кнопки): чем оно
	// обернётся — у New password внешнего запуска «The old password stops
	// working; …» (s-backup-2, -3, -10, -11); пусто — подсказки нет
	Hint Text `json:"hint,omitempty"`
	// Tally — счёт сегмента отдельно от подписи: «All» и «24» (SegOption.Count;
	// сложенный сегмент пишет их врозь, s-contacts-7); пусто — кадр счёта не
	// пишет. Не Count: у строк рейла (NavRow, Shortcut) свой Count числом
	Tally Text `json:"tally,omitempty"`
	// Arrow — стрелка кнопки (.m-split): пункты её меню; сама кнопка — то,
	// что делается без стрелки. Пусто — кнопка без стрелки
	Arrow []MenuItem `json:"arrow,omitempty"`
	// CSRF — токен сеанса у POST (C-11): без сценариев клиент шлёт действие
	// своей формой со скрытым _csrf этого значения; у GET и у страниц вне
	// входа пусто
	CSRF string `json:"csrf,omitempty"`
	// File — имя поля файла у POST, который несёт файл: без сценариев
	// клиент шлёт действие формой multipart/form-data с этим полем выбора
	// файла и _csrf — «file» у Attach и «From this computer», «photo» у Add
	// и Replace фотографии; пусто — действие без файла
	File string `json:"file,omitempty"`
	// Submits — кнопка отправляет форму, в которой стоит, на свой Href
	// (formaction); с File — multipart с этим полем файла, набранное едет
	// вместе с файлом: Add, Replace, Crop и Remove фотографии новой
	// карточки (s-contacts-27), Attach новой записи (s-agenda-15); без File
	// — сама форма: Save правки заметки (NoteDoc.Form, s-notes-20), From
	// Files и Remove вложений новой записи; false — действие уходит своей
	// формой
	Submits bool `json:"submits,omitempty"`
	// Name и Value — пара, которую кнопка добавляет к отправке формы:
	// решение карточки группы — кнопка её формы do=link, do=choose
	// (s-dup-1); Unlink в «⋯» связанной записи — group=<ID> к форме
	// /app/duplicates/decide?do=unlink (s-contacts-36). Пусто — пары нет
	Name  string `json:"name,omitempty"`
	Value string `json:"value,omitempty"`
	// Target — зона C-7.2, которую меняет ответ-фрагмент на это действие
	// (C-7.1): sheet у адреса, отвечающего листом, rail у формы рейла, poll
	// у полосы хода, queue у загрузки, main у новой папки — по C-5; пусто —
	// переход. У кнопки формы (Href пуст) — пусто: цель у формы
	Target string `json:"target,omitempty"`
	// Pick — кнопка полосы выделения отмечает («all») или снимает («none»)
	// все флажки формы Form и спрашивает адрес её выделения заново; форму
	// такая кнопка не отправляет (записка Typecase 292); пусто — не Pick
	Pick string `json:"pick,omitempty"`
	// Plain — своей зоны у действия нет: ссылка уходит браузеру, отправка
	// идёт обычным способом, что бы ни называли её форма и предок (записка
	// Typecase 291); пусто — как без поля
	Plain bool `json:"plain,omitempty"`
}

type MenuItem struct {
	Action
	Separator bool `json:"separator,omitempty"` // черта перед пунктом
	// Пункт «куда» стрелки New в едином виде (s-contacts-9): метка
	// коллекции, приглушённое справа («last used») и «только для чтения» —
	// такой пункт выключен с причиной, клиент ставит у него «ro»
	Colour   Colour `json:"colour,omitempty"`
	Aside    Text   `json:"aside,omitempty"`
	ReadOnly bool   `json:"readOnly,omitempty"`
}

type Badge struct {
	Label Text      `json:"label"`
	Role  BadgeRole `json:"role"`
}

type Notice struct {
	Role  NoticeRole `json:"role"`
	Title Text       `json:"title"`
	Body  Text       `json:"body"`
	// Icon — значок в строку с текстом (U-4): сообщение о переносе несёт
	// значок переноса (s-mailbox-5); пусто — сообщение без значка
	Icon string `json:"icon,omitempty"`
	// BodyNoScript — Body на странице без сценария, когда Body обещает то,
	// что делает сценарий: «Upload files into it. Without scripts there is
	// no drop.» у пустой папки (states-32, записка Typecase 223); пусто —
	// Body один на оба случая
	BodyNoScript Text `json:"bodyNoScript,omitempty"`
	// Runs — Body кусками, когда кадр выделяет часть: адреса моноширинно в
	// сообщении Email (account-9, -10; Нс10); Body тогда пуст
	Runs    Runs        `json:"runs,omitempty"`
	Details *Diagnostic `json:"details"` // технический блок; nil — его нет, C-9
	// Actions — кнопки уведомления: «New calendar» у календаря, в который
	// сервер взял не всё (s-agenda-11, SV-52)
	Actions []Action `json:"actions"`
}

type Avatar struct {
	Href     string `json:"href"` // адрес миниатюры; пусто — рисуются инициалы
	Initials Text   `json:"initials"`
	Colour   Colour `json:"colour"` // фон заглушки, выведен из UID
}

type Tag struct {
	Label Text   `json:"label"`
	Href  string `json:"href"`
	On    bool   `json:"on"`
	// Target — зона, которую спрашивает этот тег, что бы ни называл его
	// контейнер; Plain — тег уходит браузеру (записка Typecase 291); пусто —
	// как без поля
	Target string `json:"target,omitempty"`
	Plain  bool   `json:"plain,omitempty"`
}

// SourceBlock — «откуда запись и что с ней на сервере».
type SourceBlock struct {
	UID  Text `json:"uid"`  // идентификатор записи: строка UID источника в панели (s-contacts-1, -7)
	Path Text `json:"path"` // путь записи на её сервере: строка Path источника карточки (s-contacts-6)
	// Compared — после Read: «not changed on server» (версия на сервере та
	// же, что в прочитанном списке) или «changed on server since»; пусто —
	// списка не читали
	Compared Text   `json:"compared"`
	Stamp    Stamp  `json:"stamp"`
	Colour   Colour `json:"colour"`
	ReadOnly bool   `json:"readOnly"`
	LastRead When   `json:"lastRead"`
	Changed  When   `json:"changed"`
	Objects  *int   `json:"objects"`
}
