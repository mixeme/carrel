package view

// Альбомы (C-5.10, C-6.10): раздел «Albums» — личная тема, где собраны
// материалы разных родов из разных коллекций. Альбом — задача со своим полем
// Carrel X-CARREL-ALBUM-COLOR (метка темы); ссылки альбома ведут вниз, к
// материалам, и ничего в материалах не меняют (решения владельца 27.12 и
// 28.12.2026).

// AlbumsPage — список альбомов (C-5.10): сводный `/app/albums` — альбомы
// отмеченных мест, `/app/albums/{account}/{col}` — альбомы одного места
// (s-album-15, -16, -26).
type AlbumsPage struct {
	Shell
	// Subtitle — «2 accounts · 2 collections · 12 albums»; с папками —
	// «3 accounts · 2 collections · 1 folder · 13 albums» (s-album-26)
	Subtitle Text `json:"subtitle"`
	// Actions — New album (основная) и Print; у списка одного места Print
	// есть (s-album-28, записка 302), у сводного — тоже (s-album-15); при
	// первом запуске шапка без них, а кнопка стоит в Empty (s-album-16)
	Actions []Action `json:"actions"`
	// Menu — «⋯» коллекции у списка одного места (s-album-28): операции её
	// самой — Rename and colour, Move и Copy to another server, Delete on the
	// server… (s-agenda-34); у сводного списка и при первом запуске пусто
	Menu []MenuItem `json:"menu"`
	// Groups — альбомы по местам, где они лежат: рубрика «подключение ·
	// коллекция», счёт и строки
	Groups []AlbumGroup `json:"groups"`
	// Empty — первый запуск: «No albums yet. …» с New album; nil — есть что
	// показать
	Empty *Notice `json:"empty"`
}

// AlbumGroup — альбомы одного места.
type AlbumGroup struct {
	Rubric Text       `json:"rubric"`
	Count  int        `json:"count"`
	Rows   []AlbumRow `json:"rows"`
}

// AlbumRow — альбом в списке: метка темы, имя со значком рода, сколько в нём
// материалов, когда обновлён и где лежит (s-album-15).
type AlbumRow struct {
	Href      string `json:"href"`
	UID       string `json:"uid"`
	Colour    Colour `json:"colour"`
	Title     Text   `json:"title"`
	Materials Text   `json:"materials"`
	Changed   Text   `json:"changed"`
	Stamp     Stamp  `json:"stamp"`
	// Menu — меню «⋯» строки списка (s-album-17): то же, что у альбома
	// (AlbumPage.Menu); у строки с меню ссылкой становится имя
	Menu []MenuItem `json:"menu"`
	// PaperLine — строка под именем на бумаге списка (print-9): «album ·
	// дом» — род и метка темы словами (C-10); пусто — второй строки нет
	PaperLine Text `json:"paperLine,omitempty"`
}

// AlbumPage — альбом (s-album-1, -2, -3, -20): три вида одного материала,
// полоса хода веерного опроса и печать по виду By date.
type AlbumPage struct {
	Shell
	// Subtitle — «album · 15 materials»
	Subtitle Text `json:"subtitle"`
	// Place и Colour — третья строка шапки: метка коллекции и «nextcloud ·
	// Альбомы»
	Place  Stamp  `json:"place"`
	Colour Colour `json:"colour"`
	// Actions — Add (основная, со стрелкой «More to add»), Edit, Print; в
	// пустом альбоме без Add (s-album-20)
	Actions []Action `json:"actions"`
	// Menu — «⋯» альбома: Arrange, Move, Copy, Export .ics, Publish a link,
	// черта, Delete album (s-album-6)
	Menu []MenuItem `json:"menu"`
	// View — Board · Mosaic · By date, ссылки на `?view=`; открытый вид On
	View []Action `json:"view"`
	// Board, Mosaic, Date — материал в трёх раскладках; не nil у своего вида
	Board  *AlbumBoard  `json:"board"`
	Mosaic *AlbumMosaic `json:"mosaic"`
	Date   *AlbumDate   `json:"date"`
	// Poll — полоса хода: «Polled · 8 of 8 answered · 15 records»
	Poll *PollBar `json:"poll"`
	// Empty — «No materials in this album yet.» с Add; nil — есть материалы
	Empty *Notice `json:"empty"`
}

// AlbumBoard — доска: карточка рода с его лицом (s-album-1).
type AlbumBoard struct {
	Cards []AlbumBoardCard `json:"cards"`
}

// AlbumBoardCard — карточка рода: значок, название, полное число материалов,
// «Show all» там, где лицо показывает только последние, и само лицо.
type AlbumBoardCard struct {
	Icon  string          `json:"icon"`
	Title Text            `json:"title"`
	Count int             `json:"count"`
	More  *Action         `json:"more"`
	Items []AlbumMaterial `json:"items"`
}

// AlbumMosaic — мозаика: плитка на материал (s-album-2).
type AlbumMosaic struct {
	Tiles []AlbumMosaicTile `json:"tiles"`
}

// AlbumMosaicTile — плитка: значок рода в углу и лицо материала; Half — у
// файла без крупного превью (не картинки) плитка встаёт вполшины.
type AlbumMosaicTile struct {
	Icon string        `json:"icon"`
	Half bool          `json:"half"`
	Item AlbumMaterial `json:"item"`
}

// AlbumDate — вид By date (s-album-3): та же полоса, что у хронологии
// человека, и строки по месяцам.
type AlbumDate struct {
	Bar    ListBar          `json:"bar"`
	Range  Range            `json:"range"`
	Groups []AlbumDateGroup `json:"groups"`
	// Select — форма выделения списка (s-album-10): POST на адрес удаления
	// ссылок альбома со скрытым _csrf; Target — main, а Select — адрес
	// страницы с её запросом и без выделения (им спрашивает живой слой смены
	// отметки, записка Typecase 292). selectField — имя поля отметки, «item»;
	// Selected — сколько строк отмечено; nil — выделения в адресе нет и вид
	// как s-album-3 (в JSON — null). Операции полосы выделения — Bar.Actions
	Select      *Form  `json:"select"`
	SelectField string `json:"selectField,omitempty"`
	Selected    int    `json:"selected,omitempty"`
}

// AlbumDateGroup — месяц и его материалы.
type AlbumDateGroup struct {
	Rubric Text        `json:"rubric"`
	Count  int         `json:"count"`
	Rows   []AlbumItem `json:"rows"`
}

// AlbumItem — материал строкой (By date, Add, Arrange): метка коллекции,
// дата, имя со значком рода, чем занят, род словом и источник.
type AlbumItem struct {
	Href   string `json:"href"`
	Letter bool   `json:"letter"`
	Kind   Kind   `json:"kind"`
	Colour Colour `json:"colour"`
	When   Text   `json:"when"`
	Title  Text   `json:"title"`
	Detail Text   `json:"detail"`
	Stamp  Stamp  `json:"stamp"`
	Done   bool   `json:"done"`
	// Selected — строка отмечена в выделении вида By date (s-album-10);
	// пусто вне выделенного состояния
	Selected bool `json:"selected,omitempty"`
	// Value — значение ссылки материала, что уходит полем отметки формы
	// выделения (record:<uid>, card:<uid>, letter:<mid>, file:<адрес>), как у
	// листа добавления; пусто — вне выделенного состояния
	Value string `json:"value,omitempty"`
}

// AlbumMaterial — материал в лице своего рода (Board, Mosaic): у карточки
// аватар и «телефон · организация», у события день и месяц, у задачи срок и
// коллекция, у заметки начало текста, у файла миниатюра, размер и папка, у
// письма отправитель, дата, тема и начало текста.
type AlbumMaterial struct {
	Letter bool    `json:"letter"`
	Kind   Kind    `json:"kind"`
	Href   string  `json:"href"`
	Colour Colour  `json:"colour"`
	Title  Text    `json:"title"`
	Detail Text    `json:"detail"`
	Day    Text    `json:"day"`
	Month  Text    `json:"month"`
	Text   Text    `json:"text"`
	Avatar *Avatar `json:"avatar"`
	Thumb  *Thumb  `json:"thumb"`
	Fill   bool    `json:"fill"`
	From   Text    `json:"from"`
	Date   Text    `json:"date"`
	Topic  Text    `json:"topic"`
}

// AlbumNewSheet — лист «New album» (s-album-4, -22, -24, -25, -27).
type AlbumNewSheet struct {
	Title Text `json:"title"`
	// ID — «new-album-sheet»: что выбор сервера, места и папки меняет на месте
	ID string `json:"id"`
	// Servers — подключения в шапке: Href — тот же лист над этим подключением
	Servers []FileServer `json:"servers"`
	// Where — «Where to keep it»: In a CalDAV collection · In a folder on
	// WebDAV (ссылки на `?in=`)
	Where []Action `json:"where"`
	// Rubric — «In which collection» / «In which folder»; пусто, когда
	// хранить негде
	Rubric Text `json:"rubric"`
	// Into — коллекции задач выбранного подключения (поле `into`); Folders —
	// папки его хранилища, когда выбрана папка на WebDAV
	Into    *TargetPicker `json:"into"`
	Folders *FileTree     `json:"folders"`
	// Form — имя, цвет метки и скрытые поля; Actions — Create · Cancel
	Form Form `json:"form"`
	// Empty — хранить негде: «There is nowhere to keep albums…» (s-album-22)
	Empty *Notice `json:"empty"`
	// Failure — отказ под полем имени: файл с таким именем уже лежит
	// (s-album-27); FolderFailure — отказ New folder под строкой имени
	// (s-album-25); nil — отказа не было
	Failure       *Notice  `json:"failure"`
	FolderFailure *Notice  `json:"folderFailure"`
	Actions       []Action `json:"actions"`
	Under         *Under   `json:"under"`
}

// AlbumEditSheet — лист правки альбома: имя и цвет метки (s-album-5).
type AlbumEditSheet struct {
	Title   Text     `json:"title"`
	Subject Text     `json:"subject"`
	Form    Form     `json:"form"`
	Actions []Action `json:"actions"`
	Under   *Under   `json:"under"`
}

// AlbumPlaceSheet — лист переноса и копии альбома (s-album-18, -8): «Write
// into» — коллекции альбома, поле `to`; копия — тот же лист с Copy.
type AlbumPlaceSheet struct {
	Copy    bool         `json:"copy"`
	Title   Text         `json:"title"`
	Subject Text         `json:"subject"`
	Rubric  Text         `json:"rubric"`
	Target  TargetPicker `json:"target"`
	Form    Form         `json:"form"`
	Actions []Action     `json:"actions"`
	Under   *Under       `json:"under"`
}

// AlbumDeleteSheet — лист удаления альбома (s-album-7): что уходит и что
// остаётся.
type AlbumDeleteSheet struct {
	Title   Text     `json:"title"`
	Subject Text     `json:"subject"`
	Warning Text     `json:"warning"`
	Note    Text     `json:"note"`
	Form    Form     `json:"form"`
	Actions []Action `json:"actions"`
	Under   *Under   `json:"under"`
}

// AlbumAddSheet — лист «Add to album» (s-album-9): материалы всех родов с
// отметкой `add`; отмеченные входят в альбом, оставаясь в своих коллекциях.
type AlbumAddSheet struct {
	Title Text `json:"title"`
	// Filter — форма GET на адрес листа: слово `q` и скрытые поля
	Filter Form `json:"filter"`
	// Rail — источники слева: All, подключения, коллекции, ящики, папки; Href —
	// тот же лист с этим источником (`?c=`)
	Rail []AlbumSourceRow `json:"rail"`
	// Groups — найденное: рубрика, счёт и строки с отметкой
	Groups  []AlbumAddGroup `json:"groups"`
	Form    Form            `json:"form"`
	Actions []Action        `json:"actions"`
	Under   *Under          `json:"under"`
}

// AlbumSourceRow — строка дерева источников листа добавления.
type AlbumSourceRow struct {
	Label  Text   `json:"label"`
	Href   string `json:"href"`
	On     bool   `json:"on"`
	Head   bool   `json:"head"`
	Icon   string `json:"icon"`
	Colour Colour `json:"colour"`
	Depth  int    `json:"depth"`
}

// AlbumAddGroup — рубрика найденного и его строки.
type AlbumAddGroup struct {
	Rubric Text          `json:"rubric"`
	Count  int           `json:"count"`
	Rows   []AlbumAddRow `json:"rows"`
}

// AlbumAddRow — материал с отметкой: Value — что уходит под `add`.
type AlbumAddRow struct {
	Item   AlbumItem `json:"item"`
	Value  string    `json:"value"`
	Ticked bool      `json:"ticked"`
}

// AlbumArrangeSheet — лист порядка материалов (s-album-19): строки в порядке
// альбома, форма несёт `m` в порядке строк.
type AlbumArrangeSheet struct {
	Title   Text              `json:"title"`
	Subject Text              `json:"subject"`
	Rubric  Text              `json:"rubric"`
	Rows    []AlbumArrangeRow `json:"rows"`
	Form    Form              `json:"form"`
	Actions []Action          `json:"actions"`
	Under   *Under            `json:"under"`
}

// AlbumArrangeRow — материал в порядке альбома: Value — что уходит под `m`.
type AlbumArrangeRow struct {
	Item  AlbumItem `json:"item"`
	Value string    `json:"value"`
}

// RecordAlbumsSheet — «Add to albums» с карточки материала (s-album-11):
// альбомы метками и счётом, отметка `albums`.
type RecordAlbumsSheet struct {
	Title   Text           `json:"title"`
	Subject Text           `json:"subject"`
	Rubric  Text           `json:"rubric"`
	Albums  []AlbumTickRow `json:"albums"`
	Form    Form           `json:"form"`
	Actions []Action       `json:"actions"`
	Under   *Under         `json:"under"`
}

// AlbumTickRow — альбом в списке листа: метка темы, имя, сколько в нём
// материалов, отмечен ли он.
type AlbumTickRow struct {
	Value  string `json:"value"`
	Label  Text   `json:"label"`
	Colour Colour `json:"colour"`
	Count  int    `json:"count"`
	Ticked bool   `json:"ticked"`
}
