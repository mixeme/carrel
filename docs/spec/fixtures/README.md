# Фикстуры

Заполненные вью-модели: по одной на экран и **каждое его состояние**. Правила —
[C-3.2](../carrel-common.md) и [C-14.3](../carrel-common.md); здесь только то,
что нужно, чтобы завести файл.

Фикстуры принадлежат обеим сторонам. Клиент рисует из них, ни разу не запустив
сервер; сервер сверяет с ними то, что собрал, ни разу не отрисовав экран.

## Имя файла

```
spec/fixtures/<screen>/<state>.json
```

`<screen>` — адрес из C-5, у которого сняты параметры и слэши заменены дефисами:

| Адрес | `<screen>` |
|---|---|
| `/app/contacts` | `app-contacts` |
| `/app/contacts/{account}/{col}` | `app-contacts-collection` |
| `/app/contacts/{account}/{col}/{uid}` | `app-contacts-record` |
| `/app/contacts/{account}/{col}/{uid}/edit` | `app-contacts-edit` |
| `/app/{kind}/{account}/{col}/{uid}/conflict` | `app-conflict` |
| `/app/settings/connections` | `app-settings-connections` |
| `/p/{token}` | `p-token` |
| `/confirm-email/{token}` | `confirm-email` |
| `/app/contacts/suggest` (фрагмент, `SuggestList`) | `app-contacts-suggest` |
| `/app/albums` | `app-albums` |
| `/app/albums/{account}/{col}` | `app-albums-one` |
| `/app/albums/{account}/{col}/{uid}` | `app-album` |
| `/app/albums/new` (лист, `AlbumNewSheet`) | `app-albums-new` |
| `/app/files/{account}/{col}/{path…}` | `app-files-folder` |
| `/app/files/{account}/{col}/op/{path…}` (лист, `FileOpSheet`) | `app-files-op` |
| мёртвый секрет любого адреса с токеном (rest-1, C-5.2) | `dead-link` |

`<state>` — из таблицы C-14.3: `normal`, `empty`, `readonly`, `source-error`,
`partial`, `long`, `conflict`, `narrow`, `loss`, `loss-days` (дни серии,
которых сервер не сохранил, states-36), `unavailable`, `outcome`,
`refused`, и шаги страниц вне оболочки по `data-part` их кадров — `sent`,
`options`, `no-mail`, `wipe-sent`, `asked`, `password`; `link` — приглашение
ссылкой, поле адреса пустое (s-auth-14; у `invite/normal` — приглашение
письмом, s-auth-12);
`new` — полная форма новой задачи и заметки (`/new`) в каталоге правки;
у файлов — `tiles` (папка плитками), `copy`, `elsewhere`, `rename`, `delete`
(лист операции) и `attach` (From Files листа выбора). Очередь загрузки
(`TransferQueue`, ответ `…/upload/…`) своего каталога не имеет: это та же
модель, что `FilesPage.Queue`, и она — в `app-files-folder/long`.

## Имена полей

Поля называются как в структуре из C-6, со строчной первой буквы. Встроенная
`Shell` **разворачивается на верхний уровень**: `title`, `top`, `rail`,
`notices`, `details`, `print` лежат рядом с полями самого экрана. Имена полей
экрана с ними не совпадают — это правило C-6.1, а не совпадение: под одним
именем одно поле вытеснило бы другое.

Отсутствие выражается отсутствием: `null` там, где в C-6 стоит указатель, и
пропущенное поле там, где значения нет. Ноль вместо неизвестного числа — ошибка.

## Что обязана содержать фикстура

Не минимальный пример. Три коротких строки проверяют только то, что экран не
падает. Фикстура обязана нести то, на чём вёрстка ломается:

- длинные значения — имя, которому не хватает колонки; путь, не влезающий в
  строку; подпись, упирающуюся в стрелку;
- отсутствующие поля — контакт без фотографии, без организации, без телефона;
- несколько источников сразу, с разными цветами и разными состояниями;
- кириллицу и латиницу рядом;
- значения на границе потолков.

## Как менять

Фикстура меняется **тем же коммитом**, что и схема в C-6. Схема без фикстуры не
принимается; фикстура, которой не соответствует ни одно состояние экрана,
удаляется вместе с полем, которое её породило.
