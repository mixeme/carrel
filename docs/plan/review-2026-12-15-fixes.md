# План правок по ревью 15.12.2026

Отчёт — [review-2026-12-15.md](review-2026-12-15.md). Здесь — порядок
работ. Каждый шаг по C-16: сначала проверка, красная на текущем коде,
потом правка, потом зелёная. Шаг — коммит; `VERSION`, `CHANGELOG.md` и
ворота — по [development.md](../development.md). Код в этом коммите не
трогается.

Сервер и клиент гоняются по очереди; пока идут ворота, в их дереве
ничего не править.

Шаги 1–11 — по первым семи заходам; шаги 12–20 добавлены 17.12.2026 по
восьмому заходу (находки 21–69).

---

## Шаг 1. `linkAt`: письмо без ссылок открывается минутами (высокая)

**Где:** `carrel/server/internal/mailbox/text.go:237`.

**Что:** не переводить весь хвост текста в нижний регистр. Сравнивать
схему на месте: `strings.EqualFold(text[i:i+8], "https://")` или побайтно
с нижним регистром.

**Проверка (красная до правки):** тест в `internal/mailbox/text_test.go`
на `linkify` текста в 200 КБ без ссылок: время до правки — секунды,
после — меньше 100 мс. Второй тест: ссылка в конце текста остаётся
ссылкой, `mailto:` тоже.

**Почему первым:** дефект уже измерен, правка маленькая, а письмо
длиннее 50 КБ сейчас открывается секунды.

Закрыт 17.12.2026 (v0.6.7): `linkAt` сравнивает схему на месте через
`strings.EqualFold`; тесты `TestLinkifyOfALongTextWithoutLinks`,
`TestLinkAtKeepsTheTailLinks` в `internal/mailbox/letter_test.go` —
204 855 байт до правки 37,14 с, после 0,066 с.

## Шаг 2. Поток почты обрывается через 10 секунд (высокая)

**Где:** `internal/web/mail_letter.go:547`, `:573`, `:625`;
`internal/web/mail_delete.go:231`; `internal/mailbox/pool.go:107`.

**Что:** для потоковых команд (`Stream`, `StreamWhole`, `Original`) не
ставить на соединение дедлайн всего запроса. Варианты: сбрасывать
дедлайн на каждом прочитанном блоке (как `watchdog` у файлов DAV) или
дать `Pool.Use` флаг «считать молчание».

**Проверка:** тест в `internal/mailbox` на `Conn.Stream` с сервером,
который отдаёт тело медленнее 10 с (или с `CARREL_PROGRESS_SOURCE_TIMEOUT`
в 1 с): до правки поток обрывается, после — доходит до конца.

**Решение владельца не нужно**, но вариант с флагом в `Pool.Use`
затрагивает общий интерфейс пула — выбрать один и описать в
`architecture.md`.

Закрыт 17.12.2026 как неподтверждённый: проверка из плана —
`TestSlowStreamIsNotCutByTheRequestDeadline` (`internal/mailbox/stream_test.go`,
линия ≈130 КБ/с, часть 80 КиБ, дедлайн запроса 200 мс) — зелёная на
текущем коде (0,95 с, все байты). `imapclient` сам перезаписывает дедлайн
соединения: 30 с на ответ, 5 мин на литерал (`imapclient/client.go:44`,
`fetch.go:816`). Ничего не правится; тест остаётся характеризационным.

## Шаг 3. Закрытие устаревшего наблюдения снимает текущее (средняя)

**Где:** `internal/mailbox/watch.go:127`, `:330`.

**Что:** `endWatch` принимает наблюдение и снимает только то, которое
ещё стоит на связи; `Close` устаревшего наблюдения не трогает текущее.

**Проверка:** тест в `internal/mailbox/watch_test.go`: два наблюдения
разных папок на одной связи, закрыть первое — второе продолжает
получать приходящие письма. Сейчас такой тест красный на `Close`.

Закрыт 17.12.2026 (v0.6.8): `endWatch(w)` снимает только то наблюдение,
которое ещё стоит на связи (`c.watch.Load() != w` — выход); `Close`
передаёт своё наблюдение. Тест `TestClosingAStaleWatchLeavesTheCurrentOne`
— до правки красный (за 3 с писем нет), после — 0,01 с.

## Шаг 4. Состояние экземпляра заперто, пока закрываются почтовые соединения (средняя)

**Где:** `internal/user/admin.go:78`, `:114`, `:153`;
`internal/user/escrow.go:237`; `internal/user/invite.go:664`, `:756`.

**Что:** убрать `s.mgr.EndAccount(...)` из замыканий `s.st.Mutate`:
собрать идентификаторы сессий внутри, завершить после `Mutate`, как
сделано в `internal/user/password.go:51`.

**Проверка:** тест в `internal/user`: отключение человека, у которого
открыта сессия с подключённым ящиком, не держит замок состояния дольше
записи. Практически — тест на то, что `Mutate` вернулся до того, как
закрылись соединения ящика (ящик на стенде `mailboxtest`).

Закрыт 17.12.2026 (v0.6.9): `EndAccount` убран из замыканий `Mutate` в
`DeleteUser`, `EndUserSessions`, `AdminResetPassword`, `RecoverEscrow`,
`ForgotConfirmWipe`, `DisableUser` и вызывается после `Mutate`. Тест
`TestDisableUserDoesNotHoldTheStateWhileSessionsEnd` — красный до правки,
зелёный после.

## Шаг 5. Каталог и состояние читаются целиком на каждый вызов (средняя)

**Где:** `internal/store/store.go:71`, `internal/user/catalog.go:19`,
`internal/web/search.go:1473`.

**Что:** два отдельных шага.

5.1. Дешёвые чтения одного поля без клона состояния: `LoginOf`,
`TimePrefsOf`, `IsAdmin` в `store` — и перевод на них `shell.go:101`,
`timefmt.go:38`, `user/service.go:88`. Проверка: тест на `store`, что
чтение не трогает `Snapshot`; замер страницы до и после.

Закрыт 17.12.2026 (v0.6.12): `LoginOf`, `TimePrefsOf`, `IsAdmin` в
`store` читают под `RLock` без клона; `timeFor`, `signedIn`,
`user.Service.IsAdmin` переведены на них. Тест
`TestFieldReadsDoNotCloneTheState` (`internal/store/field_test.go`):
до правки методы не существовали (сборка красная), после — поля
читаются верно, а три чтения вместе дают около нуля аллокаций против
клона `Snapshot` на 64 КиБ блобе. Замер страницы
(`BenchmarkProfileBookList`) в этом коммите не снимался — до/после не
сравнено.

5.2. Каталог на запрос: `catalogOf` кэширует блоб в контексте запроса
или в `collectionCtx`. **Здесь нужно решение владельца:** кэш на запрос
безопасен, только если за один запрос блоб не меняется; запись в блоб
(`AddConnection`, `SetSelection`, `EditDuplicates`…) идёт через
`users.*` и после неё страница обычно перерисовывается. Спросить, где
кэшировать — в контексте запроса или в сессии с явным сбросом.

**Решение владельца 19.12.2026:** делаем A — кэш на запрос; кэш на
сессию с явным сбросом остаётся целью, к которой двигаемся позже (если
замер покажет, что расшифровка между запросами дорого стоит). Решение
помнят и следующие сессии.

**Проверка:** счётчик вызовов `Catalog` на одну страницу списка до и
после; функциональные тесты `internal/web` без изменений должны
остаться зелёными.

**Сделано 19.12.2026 (v0.6.32).** Каталог держится в контексте запроса
(`catalogCache` под `catalogKey{}`, ставит `serve`); `catalogOf(ctx,
sess)` отдаёт его, пока ревизия состояния (`store.Revision`, растёт в
каждом `Mutate`) не сдвинулась. Через тот же кэш читают проверки
владения (`checkOwnership` → `ownedAccount`/`ownedCollection`,
`collectionOf`) и чтения дубликатов (`readDuplicates`,
`duplicateCount` получают уже открытый блоб). Счётчик открытий —
`user.Service.CatalogOpens`. Тест `TestAPageOpensTheCatalogOnce`
(`internal/web/catalog_once_test.go`): страница контактов с тремя
карточками открывает каталог один раз до правки было пять. Второй тест,
`TestTheNextRequestSeesAWrite`, держит сброс: запись между запросами
видна следующей странице. Полный прогон `internal/web` зелёный
(422 с), `store` и `user` тоже; `go vet ./...` чист.

## Шаг 6. Раскрытие повторений без предела (средняя)

**Где:** `internal/provider/cal/expand.go:27`; вызовы —
`internal/web/record_view.go:1025`, `internal/web/records.go:1532`. Тот же
ход без предела — `internal/provider/cal/series.go:65` (`dayOf`) и
`internal/provider/cal/rewrite.go:332` (`Ended`).

**Что:** ограничить число вхождений на окно (например, тысячей) и не
раскрывать правила с шагом меньше минуты. Странице записи хватит трёх
следующих вхождений, повестке — окна. Предел должен стоять в общем месте:
`dayOf` и `Ended` обходят `set.Between` и `set.After` напрямую, и правка
только в `Expand` их не закроет.

**Проверка (красная до правки):** тест в `internal/provider/cal` на
событие с `FREQ=SECONDLY` без `COUNT` и `UNTIL`: до правки `Expand` на
год отдаёт больше 30 млн вхождений и считает их больше минуты, после —
не больше тысячи и меньше 100 мс. Второй тест: у обычного еженедельного
события первые три вхождения не изменились.

**Почему здесь:** дефект измерен, правка маленькая, а страница записи
такого события сейчас берёт память процесса.

Закрыт 17.12.2026 (v0.6.10): пределы `maxInstances = 1000` и
`maxScan = 1_000_000` в `expand.go`; `boundedBetween`/`boundedAfter`
заменили прямые `set.Between`/`set.After` в `Expand`, `dayOf`, `Ended`;
`FREQ=SECONDLY` в `series` и `NextTime` не раскрывается. Тесты
`TestExpandIsBounded` (до правки 86 401 вхождение за сутки, после одно,
0,00 с) и `TestExpandWeeklyFirstThreeStay` — в
`internal/provider/cal/expand_limit_test.go`.

## Шаг 7. Поиск дубликатов строит все пары внутри ведра (средняя)

**Где:** `internal/dupes/dupes.go:147`.

**Что:** ограничить размер ведра: если с одним ключом (почта, телефон)
записей больше предела, пары не строить, а говорить человеку «слишком
много карточек с этим адресом». Либо считать пары потоком, без карты
`pairs`.

**Проверка:** тест в `internal/dupes` на 5000 записей с общим адресом:
до правки — 16 с и 485 МиБ (замер в отчёте), после — меньше секунды и
меньше 50 МиБ. Функциональные тесты `internal/web` на дубликаты без
изменений должны остаться зелёными.

**Заодно:** `internal/web/duplicates.go:288` (`duplicateCount`) считает
дайджест индексов на каждой странице и при его изменении запускает
полный `Find`. Стоит ли кэшировать сам дайджест — вопрос к шагу 5.2.

Закрыт 17.12.2026 (v0.6.13): `dupes.MaxBucket = 1000` — ведро больше
лимита не образует пар; `Find` возвращает `([]Group, []Bucket)` с
пропущенными ключами; `duplicatesPage` показывает уведомление, вызов в
`mail_import_look.go` пропуск игнорирует. Тест `TestFindBoundsABucket`:
до правки 7,77 с на 5000 карточках, после 13 мс и 0 групп.
`TestFindComparesASmallBucket` — малое ведро сравнивается как прежде.
Память не замерялась.

## Шаг 8. Приложение: строка состояния и адрес (низкая)

**Где:** `carrel/desktop/main.go:45`, `proxy.go:211`, `check.go:46`.

**Что:** присвоить внешней `data`; нормализовать адрес сервера при
старте (косая черта в конце), чтобы `serverVersion` и `checkInstance`
склеивали верно.

**Проверка:** тест в `carrel/desktop` на `statusLine` с локальным
режимом и каталогом; тест на `serverVersion` с адресом без косой черты
(сейчас оба красные).

**Версия приложения:** своя (`carrel/desktop/VERSION`), шаг — патч.

## Шаг 9. Мелочи сервера (низкая)

По одной на коммит или вместе, если правки небольшие:

- `internal/session/cache.go:187` — добавить `fthumb` в префиксы
  `InvalidateConnection`. Проверка: тест на `PutFileThumb` + правка
  подключения.
- `internal/conf/conf.go:373` — границы `CARREL_DUPLICATES_THRESHOLD`.
  Проверка: `Load` с отрицательным и огромным значением.
- `internal/web/ratelimit.go:78` — предел числа ключей в карте вёдер.
  Проверка: тест на миллион разных ключей за секунду.
- `internal/web/record_edit.go:1984` — сопоставлять напоминания по
  значениям, а не по позиции. Проверка: удалить первое напоминание и
  добавить новое — описание удалённого не должно перейти к новому.
  Сделано 19.12.2026 (v0.6.28): `alarmAt`; тест
  `internal/web/reminders_by_value_test.go`.
- `internal/web/photo.go:202`, `:220`, `:486` — контекст запроса вместо
  `context.Background()`.
  Сделано 19.12.2026 (v0.6.31): `listAvatars` получает `ctx`, `cardPhoto`
  и `photoBlock` читают под `collectionCtx.ctx` (ставит `openCollection`).
- `internal/web/backup_api.go:53` — записывать отказ только когда секрет
  совпал с секретом этого задания. Проверка: чужой `?job=` с любым
  секретом не оставляет записи в истории.
  Сделано 19.12.2026 (v0.6.27): `NoteRefusedTrigger` сверяет хеш секрета с
  `TriggerHash` задания; тест `internal/web/backup_trigger_history_test.go`.
- `internal/web/restore.go` (`restoreFiles`) — файл, для которого все
  девять имён заняты, считать отказом и идти дальше. Проверка: тест на
  хранилище, где заняты все девять имён одного файла.
  Сделано 19.12.2026 (v0.6.30): отказ считается как `done.Refused++`;
  тест `internal/web/restore_refused_file_test.go`.
- `internal/web/files_count.go:209` — предел числа папок и общий срок
  обхода. Проверка: тест на обход с `CARREL_FILES_MAX_ENTRIES` папок и
  на срок.
  Сделано 19.12.2026 (v0.6.33): обход хранилища идёт под
  `context.WithTimeout(ProgressTotalTimeout)` и считает папки до
  `FilesMaxEntries`; сверх предела или срока строка получает «Counting
  stopped…» с причиной. Тест `TestTheFileWalkHasALimitAndADeadline`
  (`internal/web/files_count_limits_test.go`) — до правки красный по обоим
  случаям.
- `internal/web/collection_move.go:488` (`takeBack`) — при ошибке
  удаления новой коллекции дописывать в уведомление, что она осталась и
  по какому адресу. Проверка: тест на назначение, которое отвечает 403
  на DELETE.
  Сделано 19.12.2026 (v0.6.29): `takeBack` возвращает отказ, уведомление
  и `catalogFailure` называют адрес; тест
  `internal/web/collection_takeback_test.go`.
- `internal/conf/conf.go:153` — предел `CARREL_PHOTO_MAX_PIXELS` (100 Мп
  по умолчанию) означает до 400 МиБ на одно декодирование, а
  `internal/photo/photo.go:85` декодирует дважды. Снизить предел или
  декодировать один раз. Проверка: замер памяти на загрузке фото в
  100 Мп.
  Сделано 21.12.2026 (v0.6.38): предел по умолчанию 25 Мп (переменная
  та же); тест `TestThePhotoCapIsTwentyFiveMegapixels` в `internal/conf`.
  Второе декодирование в `Load` оставлено: оно проверяет, что файл
  читается целиком, а `Render` вслед за ним декодирует ещё раз; замер
  памяти на 100 Мп не снимался.
- `internal/web/import_zip.go:56` — ограничить распакованный размер
  элемента архива (`CARREL_IMPORT_MAX_BYTES`) и число элементов.
  Проверка: тест на архив, чей элемент распаковывается больше предела:
  импорт отвечает отказом, память не растёт.
  **Не делается без владельца:** S-19 и решение Р-73 говорят, что у
  импорта нет потолка ни на размер, ни на число записей, а S-29.4 делает
  для файла импорта исключение из потолков «до разбора». Предел здесь
  менял бы контракт — вопрос владельцу.
  **Решение владельца 20.12.2026: B** — сам файл импорта без потолка
  (Р-73 стоит), а распаковка элемента и число элементов ограничены
  потолками импорта.
  **Сделано 20.12.2026 (v0.6.37).** `readZipNotes`: каждый элемент
  читается не длиннее `CARREL_IMPORT_MAX_BYTES` (`LimitReader`), больше
  Markdown-файлов, чем `CARREL_IMPORT_MAX_RECORDS`, отклоняет архив; оба
  отказа называют предел. Тест `TestImportNotesFromAZip`
  (`internal/web/import_zip_test.go`) — до правки красный по обоим
  случаям; часть «потолка нет» переписана. Полный прогон `internal/web`
  зелёный.

19.12.2026 (v0.6.25): из шага 9 сделано: `fthumb` в
`InvalidateConnection` (`internal/session/cache.go`, тест
`internal/session/invalidate_test.go`), границы
`CARREL_DUPLICATES_THRESHOLD` тем же `weight`/`MaxDuplicatesPoints`, что и
у веса на экране (`internal/conf/threshold_test.go`), жёсткий предел
карты вёдер ограничителя `maxBuckets` (`internal/web/ratelimit_ceiling_test.go`).
Остальные пункты шага 9 — по желанию владельца.

## Шаг 10. Замечания без правки

Список — в отчёте. Из них стоит поправить опечатку
`internal/mailbox/text.go:119` (`"\nr\n"`), мёртвый цикл
`internal/mailbox/letter.go:317` и `strconv.Atoi` без проверки в
`internal/web/backup.go:741`; остальные — по желанию владельца.

19.12.2026 (v0.6.26): все три сделаны.
- `plainBlocks` больше не заменяет `"\nr\n"` (это была мёртвая строка:
  `unflow` уже сводит CRLF) — одиночный `\r` читается как перенос строки.
  Тест `TestALoneCarriageReturnIsALineBreak` (`internal/mailbox/plain_cr_test.go`):
  до правки CR оставался в тексте блока.
- `letter.go`: мёртвый цикл по флагам удалён, `Unread` считает
  `slices.Contains`.
- `backup.go`: `signin` без числа отвергается на своей строке («Days are a
  whole number.»), а не читается как «никогда».

## Шаг 11. Дочитать непрочитанное

Закрыт 17.12.2026: восьмой заход прочитал оставшийся код; находки 21–69
в отчёте, шаги по ним — ниже.

## Шаг 12. Адреса строк панели теряют префикс `CARREL_BASE_PATH` (находка 28, высокая)

**Где:** `internal/web/panel_links.go:44`, `:78`; `internal/web/server.go:370`.

**Что:** `panelRows` ставит в `Href` путь из `r.URL.EscapedPath()` — он уже
без префикса, потому что `Handler()` оборачивает mux в
`http.StripPrefix`. Строить адрес через `s.route(path)`.

**Проверка (красная до правки):** тест с `BasePath="/carrel"`: `GET
/carrel/app/contacts/{acc}/{col}` — `Href` первой строки начинается с
`/carrel/app/`.

**Почему первым из новых:** на установке в подкаталоге 404 на каждый клик
по строке любого из четырёх списков.

Закрыт 17.12.2026 (v0.6.11): `stampPanel` получает `base` (из
`stampingRenderer.base` и `s.basePath` в `search.go`) и кладёт в `panelRows`
`base + r.URL.EscapedPath()` — путь с префиксом, как у `open` и `Page`.
Тест `TestPanelRowsKeepTheBasePath` (`internal/web/panel_links_test.go`):
до правки `Href` строки был `/app/contacts/…` без `/carrel`, после —
`/carrel/app/contacts/…` и панель открывается.

## Шаг 13. Дубликаты и удаление (находки 21, 22; средние)

- 22 — `internal/web/record_delete.go:187`, `:200`: удалять саму запись до
  побочных удалений либо при 412 перечислять уже удалённое. Проверка:
  `DELETE` записи отвечает 412 после отмеченного файла; файл исчез, а
  текст утверждает обратное.

Закрыт 17.12.2026 (v0.6.14) наполовину:
- 22 исправлена: `postKindDelete` удаляет саму запись первой; файлы и
  копии (`deleteBeside`, бывший `deleteChosen`) идут после неё — при 412
  или ошибке ничего не тронуто. Тест
  `TestARefusedRecordDeleteTouchesNothing`
  (`internal/web/delete_step13_test.go`) — до правки красный (файл
  удалён), после зелёный; прежде тест на связанную группу проверен и
  откатан (см. 21).
- 21 откачена и ждёт решения владельца: находка предлагает забывать группу
  сразу при удалении копии, а спека Б16 (`carrel-server.md:1895`) требует
  другое — распад говорится там, где он нашёлся (карточка при открытии,
  экран дубликатов при чтении), и `readMembers` зовёт `forgetMembers` при
  открытии. Забывание при удалении убрало бы уведомление «Link removed.»
  и сломало `TestALinkedGroupThatCameApartSaysSo` и
  `TestTheDuplicatesScreenSaysGroupsCameApart`; перечитано и проверено на
  обоих. Нужен ответ владельца: оставить Б16 (тогда 21 — не дефект, а
  известное поведение до первого чтения) или менять спеку и уведомление.

**Решение владельца 20.12.2026: B** — забывать группу сразу при удалении
копии, уведомление «Link removed.» показать в момент удаления (на
следующей странице), спеку Б16 и тесты, державшие вариант A, поменять.

**Сделано 20.12.2026 (v0.6.35).** `deleteBeside` получил `ownGone`:
удалённые копии и сама запись (если удалена) идут в `forgetMembers` сразу,
а `forgetBrokenGroup` кладёт уведомление в `sayOnNextPage`, когда в группе
осталось меньше двух. Группа из трёх, потерявшая одну, не распалась и
ничего не говорит. Спека Б16 переписана. Тесты: новые
`TestDeletingACopyForgetsItsGroupAtOnce` и
`TestTheCardAfterTheDeleteHasNoSecondNotice` (до правки красные);
`TestALinkedGroupThatCameApartSaysSo`, `TestTheDuplicatesScreenSaysGroupsCameApart`
и `TestATimelineSaysItsGroupCameApart` переписаны под B — они держали A.

## Шаг 14. Почтовое вложение в файлы (находка 34; средняя)

**Где:** `internal/web/mail_attach_files.go:119`, `:167`, `:229`, `:279`,
`:284`, `:300`.

**Что:** не ставить общий срок `ProgressSourceTimeout` на поток; не читать
вложение целиком ради размера; не отвечать 404 на любую ошибку.

**Проверка:** тест с медленным чтением (15 МБ по 1 МБ/с): до правки 404,
после — успех; счётчик вызовов `Stream` на POST — один.

Закрыт 18.12.2026 (v0.6.15) наполовину: двойное чтение на POST
исправлено (`attachmentSize` + кэш сессии `PutPartSize/GetPartSize`;
`TestSavingAnAttachmentReadsItOnce` красный до, зелёный после); при ошибке
чтения GET/POST редиректят с причиной, а не 404 — отдельного красного
теста нет; срок 10 с на поток не подтверждён (медленная линия с
`ProgressSourceTimeout` 200 мс была зелёной и до правки — `imapclient`
ставит свои дедлайны), тест `TestASlowAttachmentOpensTheSheet` —
характеризационный.

21.12.2026: срок проверен замером и не обрывает поток — при
`ProgressSourceTimeout` 1 с вложение 240 КиБ шло около 2,4 с и сохранилось
(303, файл в хранилище). `imapclient` ставит на литерал свои 5 мин и
перекрывает срок соединения. Правки нет: дефекта нет, тест зелёный и на
старом коде. Пробный тест после замера откачен.

## Шаг 15. Папка-коллекция и фид (находки 42, 43, 44; средние)

- 42 — `internal/web/collection_files.go:121`: отличать отказ первого
  `MKCOL` от отказа после создания; удалять только то, что создала эта
  операция. Проверка: хук между `childSegments` и `CopyTree`, на назначении
  папка с тремя файлами — после переноса файлы на месте.
- 43 — `internal/web/collection_files.go:149`, `:259`: после успешного
  переноса и после переименования звать `FollowPublished` со старым `Col`
  на новый. Проверка: опубликовать файл внутри папки-коллекции, перенести
  её, открыть `/p/{token}` — 200 по новому месту.
- 44 — `internal/web/feeds.go:49`, `internal/web/feeds_settings.go:434`,
  `:515`: при успешном чтении фида выставлять `At` или сбрасывать
  `Refused`. Проверка: отказ, исправленный пароль, успешная проверка —
  карточка без «The feed asks for a password…».

Закрыт 18.12.2026 (v0.6.16): все три.
- 42: `file.CopyTree` возвращает `(n, made, err)`; `runFiles` и `place`
  удаляют созданное только при `made`; чужая папка остаётся, уведомление
  «Something already lives at …». Тест
  `TestAFolderMadeMeanwhileOnTheDestinationIsNotDeleted`.
- 43: `FollowPublished` в `runFiles` (после удаления оригинала) и в
  `renameFileCollection` (после `PlaceMovedCollection`). Тест
  `TestPublishedLinksFollowAFolderCollection`.
- 44: `Session.NoteReading` не переносит прежний `Refused`, когда чтение
  фида успешно (`Fetched`). Тест
  `TestARefusedFeedIsClearAfterASuccessfulCheck`.

## Шаг 16. `carrel-wipe` при работающем сервере (находка 49; средняя)

**Где:** `cmd/carrel-wipe/main.go:33`; `internal/store/store.go:36`, `:95`;
`internal/user/invite.go:715`.

**Что:** по рекомендации отчёта — либо lock-файл рядом с `state.enc`,
который сервер держит всё время работы, а команда при его наличии
отказывает с понятным сообщением; либо команда просит ссылку у
работающего сервера, а не открывает хранилище вторым процессом.
**Решение владельца 19.12.2026:** делаем A (lock-файл); B (ссылка у
живого сервера) остаётся целью в плане на случай, если окажется, что
ссылку часто просят при работающем сервере. Lock надёжнее проверки
«запущен ли сервер»: его держит ядро и снимает само при конце процесса.

**Проверка:** открыть `store.Open` («сервер»), запустить `carrel-wipe` на
том же каталоге — по первому варианту отказ без записи в файл.

**Сделано 19.12.2026 (v0.6.34).** `store.Open` держит advisory-lock на
`carrel.lock` (unix `flock`, Windows `LockFileEx`; `golang.org/x/sys` уже
в графе модуля) до `Close`; второй открывающий получает
`store.ErrInUse`. `carrel-wipe` печатает ошибку и ничего не пишет. Тест
`TestTheCommandRefusesWhileTheServerHoldsTheState`
(`cmd/carrel-wipe/main_test.go`): хранилище открыто, команда отказала,
файл состояния байт в байт прежний. Тесты пакетов, открывавшие хранилище,
закрывают его (`store.openStore`, `t.Cleanup`) — на Windows открытый
lock-файл мешает уборке временного каталога.

## Шаг 17. Вход: куки и «запомненный» вход (находки 54, 55; средние)

- 54 — `internal/web/install.go:141`, `:143`; `internal/web/server.go:390`:
  не менять `cfg.PublicURL` на лету; имя куки на время жизни процесса
  зафиксировать или перевыставить куку под новым именем. Проверка:
  `PublicURL=""`, вход, POST `/admin/install` с `https://…`: строка SSE в
  порядке, следующий GET с прежней кукой пускает в админку; `go test
  -race` с параллельным GET.
- 55 — `internal/web/signin.go:103`; `internal/user/signin.go:106`, `:168`,
  `:211`: открытие ключа и поворот секрета — одной записью. Проверка: два
  параллельных `reviveRemember` с одной кукой «запомнить» — оба получают
  рабочую куку, в журнале нет записи о краже.

Закрыт 18.12.2026 (v0.6.17) наполовину:
- 54 исправлена: `cfg.PublicURL` не пишется — сохранённый адрес лежит в
  `Server.publicSaved` под `RWMutex` (`s.publicAddr()`, `s.setPublicAddr()`),
  все чтения адреса в `web` переведены на `s.publicAddr()`, а
  `s.hostCookies()` запоминает ответ при первом запросе
  (`atomic.Pointer[bool]`). Тест
  `TestSavingThePublicAddressKeepsEveryCookieName` — до правки красный
  (админ выброшен на `/login`), после зелёный; запрос шлёт одну куку.
- 55 не применена и ждёт решения владельца: S-27.2 говорит «пришёл старый
  — он украден: обёртка отзывается», и гонка двух вкладок отличима от кражи
  только окном по времени; черновик `UnlockRotateSignIn` откачен. Подробности
  в отчёте, блок 55.

**Решение владельца 20.12.2026: E** (вариант D обсуждался и отклонён: он
отдаёт новую куку любому со старым секретом; C отклонён: окно для
взломщика). E: старый браузерный секрет в окне 10 с после поворота
(`signInRaceWindow`) считается второй вкладкой — сеанс не открывается и
ничего не выдаётся, запись стоит, журнал молчит; после окна — кража, как
прежде (отзыв, `signin.stale`).

**Сделано 20.12.2026 (v0.6.36).** `UnlockSignIn`: `revokeStale` только при
`now.Sub(rec.LastUsed) >= signInRaceWindow` и `from == browser`. Спека
S-27.2 поправлена. Тесты: новый
`TestAStaleSecretRightAfterARotationIsARace` (`internal/user`, до правки не
собирался — константы нет); переписаны `TestSignInSecretExpiresAndRotates`
(сдвиг часов перед проверкой кражи) и `TestAStaleRememberedSecretIsRevoked`
(`internal/web`: в окне запись стоит и журнал молчит, после окна отзыв).

## Шаг 18. Клиент: находки 62, 65, 66, 67, 68

- 62 — `client/screens/agenda/agenda.go:547`: искать `w.Badge` в
  `it.Value` с конца, как в `event.go:339`. Проверка: `view.Details` с
  полем `When`, у которого `Runs`, `Badge` и `From` — отрисовка `agenda`
  не паникует.
- 65 — `client/screens/settings/mailbox.go:251`,
  `client/screens/settings/connections.go:384`: рисовать значение
  показанного пароля с Copy, как в `serverCard` (`:286`). Проверка:
  рендер-тест с `MailboxCard{Password: &view.SecretField{Shown: true,
  Value: "s3cret"}}` — в HTML есть `s3cret` и кнопка Copy.
- 66 — `client/screens/timeline/timeline.go:122`: строить строку по
  выбранным столбцам, как в `search`. Проверка: рендер-тест хроники с меню
  без `source` — в HTML нет ячейки источника.
- 67 — `client/screens/note/paper.go:77`: разделитель между текстом блока
  и его детьми; таблицу и цитату печатать построчно. Проверка: `Paper` на
  заметке с вложенным списком, цитатой из двух абзацев и таблицей.
- 68 — `client/screens/settings/connections.go:254`, `:456`: печатать
  `conn-picks`, когда у карточки есть `rediscover`, даже без строк.
  Проверка: рендер-тест страницы с `ConnectionCard` без `Collections` — в
  HTML есть `<form id="conn-picks">`.

Закрыт 18.12.2026 (v0.6.18): все пять. Тесты:
- 62 — `client/screens/agenda/agenda_test.go` (до правки паника);
- 65 — `client/screens/settings/password_and_picks_test.go` (до правки
  пароля нет в HTML);
- 66 — `client/screens/timeline/timeline_test.go` (до правки все
  столбцы, `Why` следует за названием всегда);
- 67 — `client/screens/note/paper_test.go` (до правки склейка
  `ParentChild`/`OneTwo`/`NameAgeBob42`);
- 68 — `password_and_picks_test.go` (до правки формы `conn-picks` нет).

## Шаг 19. Низкие находки восьмого захода (по одной на коммит или вместе)

Места — в отчёте, по номеру находки:

- дубликаты: 23 (`valuesOf`, ключ BDAY из нормализованной даты), 24
  (`readDuplicates`, не показывать «removed» при ошибке записи), 25
  (`textFrom`, `nil` при `o.none`), 26 (`buildLinked`, не глотать ошибку
  слияния), 27 (`relink`, общий дедлайн);
- `internal/web`: 29 (`linkPatch`, `SetGroup`), 30 (`formatSize`, предел
  `exp`), 31 (`deletionRefs`, ссылки один раз до цикла), 32 (`afterPlaced`,
  ошибки переноса), 33 (`restore_source.go`, замок и ETag);
- почта: 35–41;
- коллекции и публикация: 45–48;
- `view`, `render`, `cmd`: 50–52;
- каркас клиента: 53 (`bind.Form` и `bind.PostForm`, цель формы);
- настройки и учётная запись: 56–61;
- экраны клиента: 63 (`contacts.go:396`, столбец Source в общем списке),
  64 (`admin/users.go:110`, `admin/audit.go:148`, порядок столбцов), 69
  (`tasks.go:149`, `tasks/paper.go:26`, пустая рубрика).

Закрыты 18.12.2026 (v0.6.19): 23, 25, 30, 53, 63, 64, 69. Тесты:
- 69 — `screens/tasks/group_rubric_test.go` (до правки пустые
  `<span class="tc-rubric"></span>` и `<div class="tc-print__rub"></div>`);
- 63 — `screens/contacts/columns_test.go`
  (`TestTurningSourceOffInTheCombinedListDropsTheStamp`: до правки
  `chosen` без Source в общем списке возвращал `nil`);
- 64 — `screens/admin/columns_test.go` (до правки `Login Role Created`,
  после — `Login Created Role`; у журнала — `When Detail Action`);
- 53 — `client/bind/form_target_test.go` (до правки `Target` пуст у
  `Form`, `PostForm` и формы ответа очереди; после — `sheet`/`queue`);
- 30 — `internal/web/format_size_test.go` (до правки паника на `1<<50`);
- 23 — `internal/web/duplicates_bday_test.go` (до правки ключи
  `19900102` и `1990-01-02`);
- 25 — `internal/web/duplicates_textfrom_test.go` (до правки имя
  коллекции пустой копии, после — `nil`).

Закрыты 18.12.2026 (v0.6.20): 24, 29, 40, 46, 47, 48, 50, 52. Тесты:
- 24 — `internal/web/duplicates_removed_write_test.go` (до правки «1
  linked group removed» при ошибке записи);
- 29 — `internal/web/import_links_group_test.go` (до правки группы
  RELATED пусты, после — `item1`);
- 40 — `internal/web/mail_search_direction_test.go` (до правки
  `notme@example.com` — «to Пётр»);
- 46 — `internal/web/rename_path_test.go` (до правки путь `//Docs2/`);
- 47 — `internal/web/publish_folder_file_dir_test.go` (до правки 200 с
  «· 0 B», после — 404);
- 48 — `internal/web/feeds_recheck_write_test.go` (до правки 200 при
  ошибке `EditFeed`, после — 500);
- 50 — `render/event_empty_lists_test.go` (до правки `sources:null`);
- 52 — `internal/web/fragment_target_test.go` (до правки 200 и эхо
  цели, после — 400).

Закрыты 18.12.2026 (v0.6.21): 31, 32, 41, 56, 57, 58, 59, 60, 61. Тесты:
- 31 — `internal/web/deletion_refs_snapshot_test.go` (до правки 104
  клона состояния на лист из 100 элементов);
- 32 — `internal/web/files_follow_errors_test.go` (до правки строка
  очереди «done» с пустой заметкой при ошибке настройки);
- 41 — `internal/web/mail_link_back_test.go` (до правки паника после
  отправки письма на `back=/app/%zz`);
- 56 — `internal/web/unlock_reveal_fragment_test.go` (до правки 200 с
  тем же листом на фрагменте);
- 57 — `internal/web/davloom_scope_kinds_test.go` (до правки
  `[contact file]`, после — `[contact]`);
- 58 — `internal/web/account_cancel_pending_test.go` (до правки
  `PendingEmail` и токен живы);
- 59 — `internal/web/escrow_errors_test.go` (до правки уведомлений нет);
- 60 — `internal/web/escrow_errors_test.go` (до правки ошибка у `temp`);
- 61 — `internal/web/account_sessions_revoke_test.go` (до правки сеанс
  завершён без предупреждения).

Закрыты 18.12.2026 (v0.6.22): 35, 37, 39, 45. Тесты:
- 35 — `internal/web/mail_attach_stream_test.go` (паника в потоке
  вложения становится ошибкой, а не падением процесса);
- 37 — `internal/web/mail_attach_import_limit_test.go` (до правки часть
  580 B прочитана при потолке 200 B);
- 39 — `internal/web/mail_attach_folder_test.go` (до правки лист уходил
  на письмо с «The folder did not answer»);
- 45 — `internal/web/publish_note_once_test.go` (со вторым чтением
  заметки 3 REPORT против 2).

Закрыты 19.12.2026 (v0.6.23): 26, 27, 33, 36, 38, 51. Тесты:
- 26 — `internal/web/duplicates_merge_fail_test.go` (отказ слияния
  хранится и выводится, а не подменяется первой копией);
- 27 — `internal/web/relink_deadline_test.go` (до правки запрос шёл
  3 минуты при сроке 200 мс);
- 33 — `internal/web/restore_block_test.go` (до правки свободный блок
  ждал 355 мс удерживаемого);
- 36 — `internal/web/mail_arrivals_end_test.go` (до правки поток жил
  после конца сеанса);
- 38 — `mail_attach_files.go` выбирает имя в обороте соединения
  (перезаписи нет; тесты `TestAnAttachmentGoesIntoTheFiles`,
  `TestSavingAnAttachmentCreatesTheMissingFolder`);
- 51 — `internal/web/server_stop_test.go` (до правки поток жил после
  остановки сервера).

## Шаг 20. Замечания без правки восьмого захода

Список — в отчёте, блоки «Восьмой заход». Из них стоит поправить
`internal/web/admin_settings.go:70` (`strconv.Atoi` без проверки) и
`internal/web/install.go:289` (строка «Cookie» проверки установки не
проверяет, что кука вернулась); остальные — по желанию владельца.

19.12.2026 (v0.6.24): `install.go:289` закрыт — пробный запрос несёт куку
сеанса, строка «Cookie» читает `seen.Cookie` и говорит об отказе, если её
нет (тест `internal/web/install_cookie_row_test.go`). `admin_settings.go:70`
проверен и не подтвердился: нечисловой порт отвергает `CheckSMTP`,
нечисловой срок — `inRange`; тест по замечанию был зелёным на старом коде
и удалён. Остальные замечания ждут владельца.
