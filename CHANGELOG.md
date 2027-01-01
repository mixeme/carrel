# Changelog

All notable changes to Carrel are documented here. Carrel is one product with
one version: the number in [`VERSION`](VERSION) at the root of this
repository, and the highest `## v` entry below. The server and the client are
built together into one binary and deployed together, so they no longer carry
versions of their own.

Entries are told apart by what they touch:

- **server** — the running instance: addresses, view models, storage, DAV;
- **client** — the screens drawn in the browser;
- **both** — the usual case, where a step spans the contract and the screens.

Numbers like `v0.0.N` in [`carrel/server/CHANGELOG.md`](carrel/server/CHANGELOG.md)
and [`carrel/client/CHANGELOG.md`](carrel/client/CHANGELOG.md) named steps of
those two modules up to `v0.4.56` and `v0.11.85`; both files are closed and
kept as an archive. This file tells consumers what to do, not what the authors
did.

## v0.6.71 — 2027-01-01

**both** — Nothing changes in what the product does. The line that tells a deployment which Typecase to build with (`docs/plan/client.md`, read by `scripts/linux-ship.sh`) stayed at `1b3445d` since 0.6.56 while the gates ran on later pins; it names `ad117d4` again, the pin of 0.6.70. The test of a long letter without links keeps its guard against the quadratic `linkify` with a budget of a second instead of 100 ms: under a full run the linear one took 0.20 s.

## v0.6.70 — 2027-01-01

**both** — The mockup moves to Typecase `ad117d4` (note 304): the navigator's «⋯» is drawn in the three frames that lacked it — `s-contacts-16`, `states-31`, `s-notes-30` — as the screens print it. The product's own screens did not change.

## v0.6.69 — 2027-01-01

**both** — The mockup moves to Typecase `1e8e9e6` (note 303): the first run of Albums — one row «Combined album 0» in the rail and the caption «2 accounts · 4 collections · 0 albums» — is drawn as the product sends it. The product's own screens did not change.

## v0.6.68 — 2027-01-01

**both** — The mockup moves to Typecase `8840784` (note 302): the list of one place's albums has its own frame (`s-album-28`) — the head of the place carries New album, Print and the collection's «⋯» (Rename and colour, Move and Copy to another server, Delete on the server…), and the place prints on the same paper as the combined list, with its own albums alone.

## v0.6.67 — 2027-01-01

**client** — The tiles of a folder carry the selection tick, as the rows of its table do (frame `s-files-5`): a ticked tile goes with the bulk actions of the selection bar.

## v0.6.66 — 2027-01-01

**both** — The mockup moves to Typecase `40c656f` (note 301): `davloom` is gone from the menu of connections in the «New album» sheet — it is a proxy mode, not a place to keep an album —, and a disabled item of a menu is dimmed, as a disabled button is. The product's own screens did not change.

## v0.6.65 — 2027-01-01

**both** — «Remove from album»: materials ticked on an album's page leave the album with one action (frame `s-album-10`); the materials stay in their collections and the order of the links that remain does not change.

- The selection bar comes with the first tick: the count, «Remove from album», Select all and Clear selection; without a script the page is as before.

## v0.6.64 — 2027-01-01

**server** — An album shows in the agenda and in the combined agenda, as the frame draws it (note 296): its own row, all day, with the mark «album», read from the collections that hold tasks — on a fresh session too. A ticked album in the agenda's selection bar can be exported as `.ics` and deleted; «Mark as done» does not touch it.

## v0.6.63 — 2027-01-01

**both** — The mockup moves to Typecase `ba96eb2` (note 300): the tree of sources in «Add to album» shows every collection and every mailbox folder whatever the search finds — the frame now draws what the server sends —, and the sheet's fixtures live in the sheet's own world: the album of the frame with its fifteen materials and exactly five finds outside it.

- A ticked row of the sheet stands out, as the frame draws it.
- Without a word the file sources are walked folder by folder, so a file in a subfolder is found too.

## v0.6.62 — 2027-01-01

**server** — The link to a device profile opens without signing in: a phone that scans the code downloads the profile at once (S-23, the owner's decision of 30.12.2026). The link is used once and lives only while the session that issued it does; every refusal — unknown, used, revoked, expired, the session ended — is the same dead-link page.

## v0.6.61 — 2027-01-01

**both** — The mockup moves to Typecase `7153a12` (notes 297–299): an album's row tells its kind by its icon and the word «album», not by a badge at the name; the link card on the Apple tab of «New device» shows the same QR code as Android, with the caption and the picture the server sends; the live layer marks a changed screen itself.

- The profile link's card carries `Caption` and `QR`; on Android the password field stands under «Open in DAVx5» in the code's column.
- Not yet: the profile link still asks for a sign-in when a phone opens it — the one-time link of S-23 is the next step.

## v0.6.60 — 2027-01-01

**both** — The mockup moves to Typecase `4241b91` (notes 293–296): several records can be ticked in the lists of contacts, events, tasks and notes and acted on at once; an album's row has its own «⋯», the list of albums prints on paper, and an album shows its mark in the timeline, in search and in «Related to».

- The selection bar comes with the first tick, as in files and mail: it counts the records and its buttons take their states from the server. Tasks get Done with an arrow (Mark as done, Mark as not done); Export downloads `.vcf`, `.ics` or `.md`; Delete removes the ticked records.
- Move, Copy, Add to album and Publish a link stand off with their reason for now — they come in the next step.
- The guard's kinship check now honours the same holds as its frame check.

## v0.6.59 — 2026-12-31

**both** — With a script the selection bar comes with the first tick and goes with the last one: a tick asks the server for the selection address, and the answer brings the bar with its count, its size and the states of its buttons (Typecase's notes 291 and 292, pin `1b3445d`). Files and mail.

- A button's own zone now wins over its form's and its container's: a tick in a list that opens records in the panel changes the list, and a tag in such a row leaves for the filtered list.
- Without a script nothing changes: the bar stands, the ticks are form fields, Select all and Clear selection are links.
- The contract gains `Form.Select`, `Action.Pick`, `Action.Plain`, `Tag.Target` and `Tag.Plain`.

## v0.6.58 — 2026-12-31

**both** — An album's own sheets: Edit, Arrange, Move, Copy, Delete and Add to album (frames `s-album-5`, `-19`, `-18`, `-8`, `-7`, `-9`). On an album's page Add, Edit and the menu's Arrange, Move, Copy and Delete album open their sheets.

- Edit writes the name and the colour mark; Arrange takes the order of the materials; Move and Copy put the album into another collection that holds tasks; Delete removes the album with its links and says that the materials stay in their collections.
- Add to album lists the materials of all kinds that are not in the album yet — by word or by source — and puts the ticked ones in as links; the materials stay where they lie.
- Not yet: «Remove from album», «Add to albums» from a material's card, Export .ics, Publish a link and the arrow «More to add» — those stand off with their reason; a folder on WebDAV as a place comes with its own step.

## v0.6.57 — 2026-12-31

**both** — New album opens where albums already lie: the sheet picks the collection of the chosen connection that holds albums, else the first one that can be written to (frame `s-album-4`). In an album's mosaic only a file without a picture stands at half width; people, letters, events, notes and tasks take a whole tile (frame `s-album-2`).

- The album's fixtures now hold the fifteen materials of the frames, so the album's page, its paper and the sheet are checked against their frames in full.

## v0.6.56 — 2026-12-31

**both** — The Albums section: the list of your albums, the New album sheet and an album's page in three views with its paper (the owner's decision of 30.12.2026, «Сначала «Альбомы»»; Typecase `1b3445d`).

- Albums stands in the navigation between Mail and Duplicates. An album is a task with Carrel's own field: the Tasks section shows neither its row nor its number, and the list it lies in stays.
- The rail holds the collections where albums lie; while there is no album anywhere it holds the single row «Combined album 0» (the owner's decision of 31.12.2026). Ticks choose the places whose albums the combined list shows.
- New album makes a task with the name and the colour mark in the chosen collection and opens its page.
- An album's page gathers the materials of all six kinds — people, events, tasks, notes, files and letters — and shows them as Board, Mosaic or By date; on paper as By date. The materials stay in their collections.
- Not yet: the album's own sheets (edit, arrange, move, copy, delete, add), «Add to album» and a folder on WebDAV as a place — those buttons stand off with their reason.

## v0.6.55 — 2026-12-28

**server** — An album is a task that carries Carrel's own field, `X-CARREL-ALBUM-COLOR`, the colour of its theme mark (the owner's decision of 28.12.2026). A task that only has the standard's links is not an album: another client writes `RELATED-TO;RELTYPE=CHILD` on a parent task with subtasks, and that task stays a task.

## v0.6.54 — 2026-12-28

**server** — The mark that made a list of tasks a list of albums is gone (Typecase's note 288, the owner's decision of 27.12.2026): an album is a task with links, wherever it lies, and no list leaves the Tasks section.

- A list of tasks stays a task list: its tasks stand in the combined list, the rail has a row of it, and it opens under `/app/tasks`.
- Albums are read from every collection that holds tasks. A blob written with the mark opens as an ordinary list and does not carry it any more.
- The mockup's copy moves to Typecase `7b4d003` (note 288): the frames of the Albums entry — `s-album-4` with the fork «In a CalDAV collection» / «In a folder on WebDAV», `s-album-22`, `s-album-24`…`-27`.

## v0.6.53 — 2026-12-28

**both** — The empty mentions screen says what the frame says (`mentions-5`): «No mentions. Type @ in a note, an event, a task or a card's note to name them.» How many sources answered and who did not stay in the poll's bar (the owner's decision of 16.12.2026).

- The words appear when the search is over, not while it runs: «No mentions» is what a finished search found.
- The words stand in their 580 px column, as the mailbox's empty words.

## v0.6.52 — 2026-12-28

**both** — A mention in a text is read as what it names (`mentions-4`): `@[Анна Ковалёва](urn:uuid:…)` in a note is a link to the card when the card is in an address book the session has ticked and loaded, and the name of the text, not a link, when it is not — deleted, or in a book nobody looks in («This card is not in the books you look in»).

- The reader of a text keeps a `urn:uuid:` link as a mention: its words with `@` in front, the UID it names and no address of its own — never the destination as written (C-6.9).
- The page settles it from the lists the session already holds: no server is asked. A mention nobody settled (a published page, a file preview) stays the name.
- The form of a value that names a record by UID is decided in one place for a text's links, a card's properties and the mentions screen (`cal.SplitUIDRef`).

## v0.6.51 — 2026-12-28

**server** — Deleting a folder of a mailbox on a server that does not refuse by itself (SoGo): a folder with folders inside it is not deleted, and deleting the folder the connection has open no longer leaves the connection dead.

- `Conn.DeleteFolder` asks `LIST` about the folders inside before `DELETE` and refuses with `ErrHasChildren`; the page says «not deleted» with the reason. SoGo took the folder and left the one inside with a parent that was gone.
- After the folder the connection had selected is deleted, the connection is closed and the next request opens another (SoGo closes it with the folder). When a folder tree is removed after a move to another mailbox, the connection is moved to the Inbox before the open folder goes.
- The live set on the SoGo test box deletes a folder with a folder inside (the refusal, both folders still there) and the folder open on the connection.

## v0.6.50 — 2026-12-26

**both** — Move and Copy of a mailbox's folder: the menu's items and their sheets
(`/app/mail/move`, `/app/mail/copy`), by the candidate frames `s-mailbox-44` and
`s-mailbox-45` of Typecase `d2272f6` (note 287). The frames themselves wait for
their `data-screen` (Typecase's task 333).

- The folder's «⋯» carries Move and Copy; a system folder has Move off with the
  reason, as Rename and Delete.
- The sheet: «Move folder» / «Copy folder», where from, «Where to put it» with
  the tree of mailboxes and their folders (the folder itself off with «this
  folder», a mailbox that did not answer off with «no reply · 8 s»), what goes
  with the folder, Move or Copy (Enter), «Open the folder» without a script,
  Cancel (Esc).
- A folder goes with its letters and the folders inside it: in the same mailbox
  `RENAME` (a server that leaves the folders inside behind gets them moved one
  by one) and `COPY`; into another mailbox every letter arrives there whole,
  with its flags and the time it came, and only then the folder leaves. A folder
  cannot go into itself.
- Fixtures: `app-mail-move/normal`, `app-mail-copy/normal`; the folder's
  fixtures carry the two menu items.

## v0.6.49 — 2026-12-26

**both** — the folders of a person's own mailbox: a folder's «⋯», its rename
and delete sheets, a folder made inside another, the folder whole as a zip,
and New folder off with its reason while no mailbox is connected. The mockup's
copy is Typecase `d2272f6` (note 287): `s-mailbox-1` and `s-mailbox-3` draw the
folder's «⋯» as `s-mailbox-40` and `s-mailbox-43` do, and the client's guard is
green.

- A folder's «⋯» in the head of its list (s-mailbox-40, -43): New folder
  inside this one, Download as .zip, Rename folder, Delete folder. A system
  folder has Rename and Delete off with the reason. The frames draw Move, Copy
  and Add to album too; the server sends none of the three until the server
  part of their sheets (`s-mailbox-44`, `s-mailbox-45`) and the album product
  exist.
- `/app/mail/rename` renames a folder (`RENAME`): the letters stay, a taken
  name is the sheet again with what was typed. `/app/mail/delete` without
  `?letter=` deletes the folder with its letters: a server that will not
  delete a folder with letters gets them removed first, and a folder with
  folders inside it stays.
- New folder of the menu makes a folder inside the open one; without a
  mailbox New folder stands off with «Connect a mailbox first: a folder is
  made in one.» (s-mailbox-2).
- `/app/mail/eml` without `?uids=` gives the folder whole as a zip.
- Fixtures: `app-mail-folder/menu`, `app-mail-folder/system`,
  `app-mail-rename/normal`, `app-mail-delete/folder`.

## v0.6.48 — 2026-12-25

**server** — the live set runs the person's own mailboxes and sends from them;
albums, step 1: a task list can be marked as a list of albums, and a marked
list leaves Tasks. The album section itself waits for its frame (task 331), so
nothing in the product marks a list yet.

- The live integration set reads the mail credentials of the personal
  mailboxes (Yandex, Mail.ru, Google, iCloud) from the credentials file and
  runs them by default. `TestOwnMailboxConnectsLive` connects;
  `TestOwnMailboxSendsLive` sends through the mailbox's own SMTP to the test
  mailbox, finds the letter there and removes the copies from Sent, All and
  Trash. iCloud refuses the login and password the file holds, so that
  mailbox is red until the file holds the right ones.
- A collection of the sealed blob carries the album mark
  (`sealed.Collection.Album`); `user.SetCollectionAlbum` puts it on a live
  list that holds tasks alone and takes it off. The mark is Carrel's own:
  nothing of it is on the server, it survives re-discovery and a move, a copy
  does not get it, and it is not journaled.
- A marked list is not a task list (`Collection.Holds`): it is not in the
  combined list, takes no new task, has no row in the rail, is not offered by
  the sheets of import, export, New or attach, and opens under `/app/tasks`
  as a collection that holds no tasks — 404. Its tick stays as it was when
  the rail's form is sent whole.
- An album is a task of a marked list, read with its links: a record by
  `RELATED-TO;RELTYPE=CHILD`, a card by `urn:uuid:`, a letter by `mid:`, a
  folder or a file by its address; `X-CARREL-ALBUM-COLOR` is its colour.
  Links that are not material — a RELATED-TO that is not a child, a LINK
  whose relation is not «related» — are not read.
- `docs/plan/server.md`: «Projects» are «Albums», with the owner's decisions
  of 25.12.2026 and the order of work; `docs/plan/to-typecase.md`: task 331.

## v0.6.47 — 2026-12-25

**both** — the mockup's copy is Typecase `9ca7448` and the screens follow it
(note 330): 22 frames are new and 82 changed, the client draws what they
draw, and the server gives what they ask for.

- Sign-in carries «Remember this browser» under Password (task 327). A
  session a sign-in secret opened says, once that secret is gone, what it
  lost: «this browser no longer enters without the password», or «this
  device …» for the app's own session. `SessionRow.Note`,
  `session.Info.FromApp`.
- The export sheet asks which collections by ticks under «Which
  collections», ticked as the rail ticks them. One ticked is that
  collection's own export (a notebook goes out whole, as a .zip of its
  notes); several are one archive with a file a collection, named after it,
  a name taken twice numbered. A server that does not answer is not
  offered — the rail says why it is missing — and records that would be
  left out still stop the export while a page can say so.
  `TargetOption.On`, `TestExportOfSeveralCollectionsIsOneArchive`.
- Edit in a record's panel carries its pencil, as on the record's page; the
  contact panel's Timeline has its `i-all`, the timeline card's Open the
  card its `i-expand`; a linked note's panel Edit stays bare, as the frame
  draws it.
- The rail of the mentions names a book whose server keeps no links
  between cards (it hands over vCard 3.0) with a count of 0 and a «no
  links» plate: its @-links were searched, there is nowhere else to look.
  `SourceRow.NoLinks`, `SourceRow.NoLinksWhy`.
- The person's timeline has the list's foot under its rail — New address
  book, Connect, Subscribe to a feed; with mailboxes the frame draws none
  (s-mailbox-21). The hints of the timeline panel and of «The same person
  in other books» stand over their records, not under them (s-contacts-6,
  s-contacts-7).
- The sheets of a collection (rename, move, delete) stand on frames
  `s-agenda-35`…`-37`.
- The frame tests of the server hold «Add to album» in the menus of
  records: the pin's frames draw it after Copy and the server does not
  send it until the album product exists (the owner postponed it,
  25.12.2026; the debt is in `docs/plan/server.md`, «Открыто»). The
  difference is printed, not red, and the tests go red when there is
  nothing left to hold.
## v0.6.46 — 2026-12-23

**both** — the mentions screen as the frame draws it (mockup 7.23,
mentions-2): a search for one person over the ticked sources, as the timeline
is, instead of a reading of the session's index. The fanout asks every
collection, the bar of the poll says what it asked and who did not answer,
and the rows stand in the frame's two groups — «In other cards» (cards that
relate to the person or list them as a member) and «Named with @» (records
whose text links the card). «Where to look» names only the sources the search
found something in, plus the ones that did not answer; «All sources» counts
what was found. The @-line's excerpt comes in pieces, the name in the accent
(`RunAccent` → `tc-dim--accent`), and «Columns» stands on the strip with its
own choice. No panel: the frame draws none. `TestTheMentionsScreenSaysWhoNamesThePerson`,
`TestTheMentionsScreenSaysWhatWasNotRead`, the fixture
`app-contact-mentions/normal.json`.

## v0.6.45 — 2026-12-23

**server** — the screen of the mentions, `GET /app/contacts/{account}/{col}/{uid}/mentions`
(mockup 7.23, mentions-2): where the person is named, not where they take
part. It is built out of what the session has already read — the index each
list leaves behind — so it asks no server: two groups, «In other cards» (cards
that relate to this one or list it as a member) and «Named with @» (records
whose text links the card), with the strip counting the kinds, the card in the
panel, and an empty screen that tells «nobody names them» from «nothing was
read yet» (mentions-5). `TestTheMentionsScreenSaysWhoNamesThePerson`,
`TestTheMentionsScreenSaysWhatWasNotRead`.

## v0.6.44 — 2026-12-22

**server** — the session's index carries the mentions of every record it has
read (mockup 7.23): the @-links of its text and, for a card, its `RELATED`,
`MEMBER` and Apple's group property. The screen of the mentions will read
them without asking a server. `TestMentionsAreKeptWithTheList`.

## v0.6.43 — 2026-12-22

**server** — Mentions reads a card's own link properties (mockup 7.23).
`cardRefs` returns the UIDs of `RELATED`, `MEMBER` and Apple's
`X-ADDRESSBOOKSERVER-MEMBER`, in the order of the properties, each once: a
bare UID and `urn:uuid:` are one thing there (`splitUIDRef`), and a value that
names nothing is no mention. `TestCardRefsReadTheCardsLinkProperties`.

## v0.6.42 — 2026-12-22

**server** — the core of Mentions reads @-links (mockup 7.23). A mention is an
explicit link to a person, never a coincidence of a name: `cal.LinkRefs` returns
a text's links as written, including `urn:uuid:` ones, which open nowhere and
so are not in the drawn blocks; `mentionRefs` keeps the UIDs they name, each
once, and `namesPerson` says whether one is a card's. The screen of the
mentions is not built yet. `TestLinkRefsReadsWhatRenderMarkdownDrops`,
`TestMentionRefsReadLinksOfUIDs`.

## v0.6.41 — 2026-12-22

**server** — `GET /api/today` for the tray's «Today» (D-5.2). The app has no
data of its own, so the instance says what is today in the ticked calendars,
as JSON `[{at, title, allDay}]`, soonest first: the instance's own day,
midnight to midnight in its zone, a repeating event expanded as the agenda
expands it, an all-day event at the start of the day and first. The query
window is a day wider on each side, because a server's time-range filter
dropped an all-day event starting exactly at midnight. A session is needed;
without one the answer is a plain 401. `TestTheInstanceSaysWhatIsToday`,
`TestTodayNeedsASession`.

## v0.6.40 — 2026-12-22

**server** — the account menu carries «Application settings» in the app's
window (D-1.2). The session remembers what opened it: a sign-in from Carrel's
own application (its User-Agent, also when a remembered secret revived the
session) gets the line to `/app-settings`, the page only the app's proxy
serves. A browser's session has no such line. `TestTheAppSettingsLineIsOnlyInTheAppsMenu`.

## v0.6.39 — 2026-12-21

**server** — `GET /api/reminders` for the desktop app's reminders (D-5.4).

The app has no data of its own, so the instance says what is coming due in
the collections the person ticked, as JSON `[{at, title, body}]`, soonest
first: an event's reminder (its VALARM, from the start or the end), a task's
due time. A week ahead. A session is needed; without one the answer is a
plain 401. Tasks are read whole and sifted here, because go-webdav's window
filter knows only events. `TestTheInstanceSaysWhatIsComingDue`.

## v0.6.38 — 2026-12-21

**server** — the photo cap is 25 megapixels, not 100. Finding 19 of the
review plan of 15.12.2026 (`review-2026-12-15-fixes.md`).

A photo is decoded whole, and a list of cards decodes four at once
(`listAvatars`, `FanoutParallelism`); at 100 Mpx that was more than a
gigabyte of RGBA. `CARREL_PHOTO_MAX_PIXELS` still sets it, and the default is
25 Mpx now. A photo over it is refused with the number on the page, as
before. `TestThePhotoCapIsTwentyFiveMegapixels` holds the default.

## v0.6.37 — 2026-12-20

**server** — a zip of notes is read within the import's ceilings. Finding 20
of the review plan of 15.12.2026 (`review-2026-12-15-fixes.md`; owner's
decision of 20.12.2026, B).

The file itself has no ceiling (Р-73, S-19), but what the archive unpacks did
not either: a few kilobytes of zip with a member that unpacks to gigabytes was
read whole into memory. Each member is now read at most
`CARREL_IMPORT_MAX_BYTES` long, and more Markdown files than
`CARREL_IMPORT_MAX_RECORDS` refuses the archive, both with a notice naming the
limit. The same ceilings the restore of an archive already uses.

## v0.6.36 — 2026-12-20

**server** — two tabs of one browser no longer revoke «Remember this
browser». Finding 55 of the review plan of 15.12.2026
(`review-2026-12-15-fixes.md`; owner's decision of 20.12.2026, E).

After a server restart two tabs arrive with the same remember cookie; both
opened a session and both rotated the secret, the second overwriting the
first. The next request of the losing tab looked like a stolen secret, so
the record was revoked and the journal said there had been a theft. Now a
rotated-out browser secret that comes back within 10 seconds of a rotation
(`signInRaceWindow`) is taken for the other tab: it opens no session and is
handed nothing, but the record stands and the journal stays quiet. Past the
window the old rule returns: revoked, with the line. S-27.2 says so too.
`TestAStaleSecretRightAfterARotationIsARace` holds it, and the two tests
that held the old rule are rewritten.

## v0.6.35 — 2026-12-20

**server** — a copy deleted through the Delete sheet forgets its linked group
at once, and the next page says so. Finding 21 of the review plan of
15.12.2026 (`review-2026-12-15-fixes.md`; owner's decision of 20.12.2026,
B: change the spec and the notice rather than leave the stale row).

Before, the row of the copy left kept «linked ×2» with the stamp of a book
that no longer had the record, until the card or the duplicates screen was
first opened. Now `deleteBeside` forgets the deleted members (and the record
itself, when it went) right away, and when fewer than two are left it puts
the card's own words on the next page: «Link removed. The linked copy in
‹where› is no longer at its address (deleted or moved). This record is
unchanged.» A group of three that lost one is still a group of two and says
nothing. Б16 of the spec is rewritten to match.

## v0.6.34 — 2026-12-19

**server** — `carrel-wipe` refuses while the server runs. Step 16 of the
review plan of 15.12.2026 (`review-2026-12-15-fixes.md`, finding 49; owner's
decision of 19.12.2026: the lock now, the "ask the running server" way kept
as a goal in the plan).

The console command opened the state as a second process: with the server
running it printed a `/forgot/…` link the server never saw, and its write of
an old copy could drop what the server had saved meanwhile (a person, a
password, a connection, a journal line). The server now holds an advisory
lock on `carrel.lock` in the data directory for its whole life
(`store.Open`, dropped by the system when the process ends), and a second
opener gets `store.ErrInUse` with a message saying the server may be
running. The command then exits with an error and writes nothing.
`TestTheCommandRefusesWhileTheServerHoldsTheState` holds it, and the state
file is checked unchanged.

## v0.6.33 — 2026-12-19

**server** — the walk that counts a file storage is bounded. Step 9 of the
review plan of 15.12.2026 (`review-2026-12-15-fixes.md`, finding 15).

The count of a storage walks its whole tree in the background, and nothing
stopped it: a storage of a hundred thousand folders meant a hundred
thousand PROPFINDs to someone else's server. Now the walk stops at
`CARREL_FILES_MAX_ENTRIES` folders and at `CARREL_PROGRESS_TOTAL_TIMEOUT`
for the whole walk, and the row says «Counting stopped» with which limit it
hit instead of a number. `TestTheFileWalkHasALimitAndADeadline`
(`internal/web/files_count_limits_test.go`) holds both, red before the fix.

## v0.6.32 — 2026-12-19

**server** — the catalog is opened once per request. Step 5.2 of the review
plan of 15.12.2026 (`review-2026-12-15-fixes.md`, finding 5; owner's
decision of 19.12.2026: the cache for a request now, a session's with an
explicit reset later).

A page opened the person's sealed catalog once per item: a contact list of
a book with three hundred cards decrypted and parsed the same blob hundreds
of times, and each opening cloned the whole instance state first. Now the
request holds the opened catalog in its context (`catalogOf(ctx, sess)`,
set in `serve`), and the ownership checks of a page (`checkOwnership`,
`collectionOf`) and the duplicates reads share it. The held blob is dropped
as soon as the state's revision moves (`store.Revision`, grown by every
`Mutate`), so a page sees its own writes and never a stale catalog. The
count of openings is `user.Service.CatalogOpens`, and
`TestAPageOpensTheCatalogOnce` holds it at one per page.

The goal for later, written in the plan: one cache per session with an
explicit reset, if a measurement shows opening between requests is dear.

## v0.6.31 — 2026-12-19

**server** — photos of a list are read under the request's context. Step 9
of the review plan of 15.12.2026 (`review-2026-12-15-fixes.md`, finding
12).

`photoFrom(context.Background(), …)` kept reading a card's photo after the
person left the page: each read is bounded by `CARREL_DAV_REQUEST_TIMEOUT`,
but a list of a thousand cards against a server that answers REPORT and
stays silent on GET could go on for 250 × 30 s. `listAvatars` takes the
`ctx` of `contactGroups` (its callers pass `r.Context()`), and `cardPhoto`
and `photoBlock` read under the request's context, which `openCollection`
puts into `collectionCtx`. No separate red test: a context is cancelled only
on a connection, and the test stand answers at once; the build and the
contacts, photo and combined tests are green.

## v0.6.30 — 2026-12-19

**server** — one refused file no longer ends a collection's restore. Step 9
of the review plan of 15.12.2026 (`review-2026-12-15-fixes.md`, finding 14).

In `restoreFiles`, a file whose name and nine «(restored …)» copies were all
taken returned an error, and the rest of the collection was not written. It
is counted as refused now (`done.Refused`, the reason in `done.Why`) and the
next file goes, as for a file the server would not take.
`TestOneFileWithEveryNameTakenDoesNotEndTheRest`
(`internal/web/restore_refused_file_test.go`): two files of one collection,
every name of the first taken — the second was not restored before, and is
after, with the first named in the report.

## v0.6.29 — 2026-12-19

**server** — a move or copy whose half-made collection could not be taken
back says so. Step 9 of the review plan of 15.12.2026
(`review-2026-12-15-fixes.md`, finding 18).

`takeBack` deleted the new collection on the destination after a failure
and dropped the error of the DELETE. When the server refused that too, an
empty or half-filled collection stayed there while the person read «the new
calendar there was taken back» and «Nothing was moved». It now answers the
server's words on a refusal (404 is nothing to say), keeps them in
`collectionMove.left`, and the notice names the address that stayed, with
«Open it there»; `catalogFailure` says the same when the catalog could not
be saved. `TestATakeBackThatCouldNotDeleteSaysWhatStayed`
(`internal/web/collection_takeback_test.go`): with PUT and DELETE both
refused, the notice said «taken back» before and names the new collection
after.

## v0.6.28 — 2026-12-19

**server** — a reminder takes its own alarm, not the one of the row above.
Step 9 of the review plan of 15.12.2026 (`review-2026-12-15-fixes.md`,
finding 11).

The rows of the reminders field were matched to the record's alarms by their
position in the form. Deleting the first reminder shifted every row up, and
`cur[i].At(v)` carried the deleted alarm's description (and its
`RELATED=END`) onto the reminder that moved into its place. `alarmAt` now
matches a row to the first alarm, not yet taken by a row above, with the
same trigger; only a row whose trigger no alarm has falls back to the row at
its place, edited in place with `At` as before (S-11).
`TestAReminderTakesItsOwnAlarmNotTheRowsBefore`
(`internal/web/reminders_by_value_test.go`): with the first row removed and
a new one added at the end, `-PT1H` took `first-one` before and keeps
`second-one` after.

## v0.6.27 — 2026-12-19

**server** — a refused trigger no longer writes into another job's history.
Step 9 of the review plan of 15.12.2026 (`review-2026-12-15-fixes.md`,
finding 13).

`NoteRefusedTrigger` took the job from `?job=` and appended a refused run to
that job's history, whatever secret came with it: anybody could fill
another job's history by naming it. It now hashes the presented secret and
writes only when it matches that job's `TriggerHash`. A secret that is
wrong for its own job writes nothing either; the refusal is worth a line
only when the job's own secret was presented and the start was refused for
another reason (the account disabled, the job gone).
`TestAForeignJobIsNotWrittenInTheHistoryOfARefusal`
(`internal/web/backup_trigger_history_test.go`): the second job's history
grew from 0 to 1 before, and stays after. The backup fixture now writes its
refused row itself, since it has no real secret to present.

## v0.6.26 — 2026-12-19

**server** — three small fixes from step 10 of the review plan of
15.12.2026 (`review-2026-12-15-fixes.md`).

- **A lone CR in a letter's plain text is a line break**: `plainBlocks`
  replaced `"\nr\n"`, a leftover (unflow already turns CRLF into LF), and
  left a bare CR of an old-Mac letter in the text. It now reads CRLF and
  CR as line breaks. `TestALoneCarriageReturnIsALineBreak`
  (`internal/mailbox/plain_cr_test.go`).
- **The dead flag loop in `letter.go` is gone**: `Unread` is set once from
  `slices.Contains`.
- **A sign-in backup's day count is checked**: `signin` that is not a
  number is refused at its row («Days are a whole number.») instead of
  being read as zero and shown as «never».

## v0.6.25 — 2026-12-19

**server** — three small fixes from step 9 of the review plan of
15.12.2026 (`review-2026-12-15-fixes.md`).

- **A file's thumbnail goes when its connection is edited**:
  `InvalidateConnection` dropped `body`, `etag` and `thumb` keys but not
  `fthumb`, so a file thumbnail outlived a connection that moved or was
  taken out. `TestInvalidateConnectionDropsFileThumbs`
  (`internal/session/invalidate_test.go`).
- **`CARREL_DUPLICATES_THRESHOLD` is bounded**: it was read with a bare
  `Atoi` while a weight typed on the screen is refused outside
  0…`MaxDuplicatesPoints`; it now goes through the same `weight`.
  `TestDuplicatesThresholdIsBounded` (`internal/conf/threshold_test.go`).
- **The rate limiter's map has a hard ceiling**: the sweep ran at most once
  a second and only above 4096 entries, so a flood of distinct keys within
  one second grew it without limit. `maxBuckets` (65536) caps each family;
  at the ceiling a new key is limited by a bucket that is not stored.
  `TestLimiterMapHasAHardCeiling` (`internal/web/ratelimit_ceiling_test.go`).

One point of step 9 is left for the owner: a size ceiling on a zip member of
an import would go against S-19 and Р-73 (an import has no ceiling), so it
was not changed.

## v0.6.24 — 2026-12-19

**server** — the Cookie row of the installation check now checks the
cookie. Step 20 of the review plan of 15.12.2026
(`review-2026-12-15-fixes.md`, the remark on `install.go:289`).

The row said «came back» without looking: `probeSeen.Cookie` was never
read, and the probe request carried no cookie at all, so a proxy that
drops `Cookie` was called fine. The probe now sends the session's cookie,
and the row reads whether it came back — «the session cookie did not come
back», with the proxy as its advice. `TestTheCookieRowChecksThatTheCookieCameBack`
(`internal/web/install_cookie_row_test.go`): a proxy that strips the
cookie was «ok · came back» before, and is refused after.

The other remark of that pair, `admin_settings.go:70` (`strconv.Atoi`
without a check), was looked at and is not a defect: a non-numeric port is
refused by `CheckSMTP` at its row and a non-numeric lifetime by
`inRange`. A test written for it was green on the old code and was
dropped; the report notes why.

## v0.6.23 — 2026-12-19

**server** — the last six low findings of step 19 of the review plan of
15.12.2026 (`review-2026-12-15-fixes.md`, findings 26, 27, 33, 36, 38, 51).

- **26 — a merge that failed is said, not passed off as the choice**:
  `buildLinked` keeps the error in `linkedRecord.mergeErr` and
  `mergeNotice` shows it over the card and in the panel; the first copy
  that answered is no longer shown as the chosen values without a word.
- **27 — relink works under a deadline and a cap**: `relink` runs under
  `CARREL_PROGRESS_TOTAL_TIMEOUT` (30 s unset) and reads at most 5000
  records; what it did not reach is in the report. A book of thousands of
  records no longer holds one request for minutes.
- **33 — the archive's blocks are fetched in parallel and bounded**: the
  lock is per block, a block is read under a timeout, and a server that
  gives no ETag is refused (`errArchiveUnverified`) rather than gluing
  blocks of two files.
- **36 — the folder's stream ends with its session or mailbox**:
  `Watch.Ended` is the watch's end, and the stream reads it; before, an
  ended session left it pinging until the tab closed.
- **38 — no race on a free name when saving an attachment**: the name is
  chosen inside the mailbox connection's turn, so two saves at once run
  one after the other and a server that ignores `If-None-Match` cannot
  overwrite.
- **51 — a shutdown no longer waits the whole timeout for a stream**:
  `web.Server.Stop` closes a signal the arrivals and search streams read,
  and `serve` calls it before `http.Server.Shutdown`.

Each has a test red before the change and green after:
`duplicates_merge_fail_test.go`, `relink_deadline_test.go`,
`restore_block_test.go`, `mail_arrivals_end_test.go`,
`server_stop_test.go`; 38's is the existing save tests.

## v0.6.22 — 2026-12-18

**server** — four more low findings from step 19 of the review plan of
15.12.2026 (`review-2026-12-15-fixes.md`, findings 35, 37, 39, 45).

- **35 — a panic while streaming an attachment is an error, not the end of
  the process**: the goroutine reading the IMAP server's answer goes
  through `streamInto`, which recovers and closes the pipe with the error;
  the upload fails and the letter says the file was not saved (S-21).
- **37 — an attachment is not read into memory without a limit**: the
  import checks `part.Size` against the letter ceiling before reading and
  streams through a `limitWriter`, so a part larger than a letter can be is
  refused with `errAttachmentTooLarge` and nothing of it is held (S-29.4).
- **39 — Save to files makes the attachment folder when it is missing**:
  `letterFreeName` runs `Stat` and creates the segments with `MKCOL` before
  `List`, as a record's attachment does; a folder named in settings but
  never used no longer answers «The folder did not answer».
- **45 — a published note is read once**: `postPublish` reads the record
  for its title and hands the same copy to `attachmentChildrenOf`, so a
  failed second read can no longer make a link without the attachments the
  sheet ticked.

Each has a test red before the change and green after:
`mail_attach_stream_test.go`, `mail_attach_import_limit_test.go`,
`mail_attach_folder_test.go`, `publish_note_once_test.go`.

## v0.6.21 — 2026-12-18

**server** — nine more low findings from step 19 of the review plan of
15.12.2026 (`review-2026-12-15-fixes.md`, findings 31, 32, 41, 56, 57, 58,
59, 60, 61).

- **31 — the delete sheet reads the published links once for all its
  items**: `deletionRefs` called `PublishedLinks` inside the loop, and each
  call clones the instance state; a hundred files took 104 clones. They are
  read once before the loop. `store.Store` gains `Snapshots()`, the counter
  the test reads.
- **32 — a move or a rename whose follow-up failed says so**: `afterPlaced`
  checks `live` and appends the errors of `FollowPublishedFiles` and
  `SetAttachmentFolder` to the queue row's note instead of throwing them
  away.
- **41 — a letter sent with a broken `back` still redirects**:
  `postMailSend` checks the error of `url.Parse` and falls back to
  `/app/files/published`; `sheetBack` no longer accepts a path the browser
  cannot give back (`/app/%zz`).
- **56 — «Show password» through the live layer leaves the sheet**: after
  the right password for a connection, a feed or a mailbox,
  `postSettingsUnlock` redirects to `back` as it does for davloom, profile
  and trigger, so the page draws the shown password.
- **57 — a davloom device's kinds come from the ticked collections**:
  unticking every calendar no longer leaves «events» in `ScopeKinds`.
- **58 — typing the address in use cancels a pending one**: `changeAddress`
  no longer returns early on it, and `RequestEmail` clears `PendingEmail`
  and burns the link.
- **59 — a failed withdraw of the deposited key is said**: the escrow page
  puts the refusal into its notices when no deposit sheet carries it.
- **60 — a failed recovery stands at its own field**: `recoverErr` goes to
  `master` (`login` for a self recovery), `masterErr` to `current` — not to
  the temporary password or «Repeat».
- **61 — an End whose sign-in secret could not be revoked is refused**:
  `postAccountSessions` revokes before ending, keeps the session when the
  write fails, and warns on the next page.

Each has a test red before the change and green after.

## v0.6.20 — 2026-12-18

**both** — eight more low findings from step 19 of the review plan of
15.12.2026 (`review-2026-12-15-fixes.md`, findings 24, 29, 40, 46, 47, 48,
50, 52).

- **24 — duplicates do not say «removed» when the write failed**:
  `readDuplicates` computes `apart` and `lost` only after `EditDuplicates`
  wrote, and checks `live`; a full disk no longer shows «1 linked group
  removed» while the store keeps the group.
- **29 — a renamed link keeps its Apple group**: `linkPatch` adds
  `model.SetGroup` for a changed value with a group, so `item1.RELATED`
  and its `item1.X-ABLABEL` stay together after an import moves the UID.
- **40 — the direction of a letter compares its whole address**:
  `letterRow` asks `fromOwnAddresses`, so `notme@example.com` is not
  «to» for a mailbox `me@example.com`, and an addressless mailbox never
  says «to».
- **46 — a renamed top-level folder has no `//` in its path**:
  `renamedFolderPath` trims the parent's slash before joining; `/Docs/`
  becomes `/Docs2/`, not `//Docs2/`.
- **47 — a published folder's `?file=` refuses a folder**:
  `publicFile` reports `e.Dir` and the page answers not found, instead of
  a file page of 0 B with a Download that cannot work.
- **48 — a feed recheck whose kinds were not saved is an error**:
  `recheckFeed` checks `live`, answers 500 when `EditFeed` fails, and
  builds the connections page once.
- **50 — an event carries empty lists as `[]`**: `JSONRenderer.Event`
  marshals through `withEmptyLists`, as `Page`, `Fragment` and `JSON` do
  (C-6.1).
- **52 — an unknown `Carrel-Target` is refused**: `render.ValidTarget`
  checks the closed list of C-7.2 and `serve` answers 400 «unknown
  target» instead of 200 echoing the name.

Each has a test red before the change and green after:
`duplicates_removed_write_test.go`, `import_links_group_test.go`,
`mail_search_direction_test.go`, `rename_path_test.go`,
`publish_folder_file_dir_test.go`, `feeds_recheck_write_test.go`,
`event_empty_lists_test.go`, `fragment_target_test.go`.

## v0.6.19 — 2026-12-18

**both** — seven low findings from step 19 of the review plan of 15.12.2026
(`review-2026-12-15-fixes.md`, findings 23, 25, 30, 53, 63, 64, 69).

- **69 — a task group without a rubric prints no empty header**: `tasks.go`
  and `tasks/paper.go` add the group's `ListGroup`/`PrintRubric` only when
  `g.Rubric != ""`, as `notes` already did; sorted by priority the screen
  drew an empty header with its count and the paper an empty line.
- **63 — `chosen` in contacts follows `single`**: the set without Source is
  the frame's own row only for one collection; in the combined list turning
  Source off fell back to that row, which still drew the source stamp.
- **64 — the admin tables follow the chosen column order**: `userCols` and
  `auditCols` became `map[string]colMeta`; `usersTable` and `auditTable`
  walk `Bar.Columns.Items` with `it.On`, not the canonical list.
- **53 — `bind.Form` and `bind.PostForm` keep the form's target**:
  `Target: Live(f.Target)` on both, and on the queue's answer form in
  `QueueForms`; the folder's selection form now carries
  `data-tc-target="sheet"`.
- **30 — `formatSize` no longer panics on 1 PiB or more**: suffixes go to
  `EB`, `exp` is capped at the last index; the value comes from a foreign
  server's `Content-Length`.
- **23 — a birthday compares by its normalised day**: `valuesOf` builds the
  BDAY key through `dupes.NormBirthday`, so `19900102` and `1990-01-02` are
  one value and no question is asked.
- **25 — `textFrom` is nil for an empty choice**: a note linked with «—»
  chosen no longer names the collection that holds no text.

Each has a test red before the change and green after:
`group_rubric_test.go`, `columns_test.go` (contacts), `columns_test.go`
(admin), `form_target_test.go`, `format_size_test.go`,
`duplicates_bday_test.go`, `duplicates_textfrom_test.go`.

## v0.6.18 — 2026-12-18

**client** — five screen fixes from step 18 of the review plan of
15.12.2026 (`review-2026-12-15-fixes.md`, findings 62, 65, 66, 67, 68).

- **62 — the agenda panel no longer panics** on a `When` field with both a
  zone badge and `From` (a linked event made in another time zone):
  `fields` searches `it.Value` from the end for `w.Badge`, as `event.go`
  already did.
- **65 — a shown mailbox or feed password is drawn** under the address
  with Copy, on the accent edge, as on the server card: one `shownPassword`
  helper in `connections.go`; `mailboxCard` and `feedCard` use it.
- **66 — the timeline's Columns menu changes the rows**: `timeline.go`
  reads `Bar.Columns` (`chosen`) and builds a `w.ColumnRow` by the chosen
  columns; why the record is here follows the title always, as in frame
  s-contacts-26.
- **67 — the printed note no longer glues blocks**: `plain` joins a block's
  own text and its children with a space, and `paperBlocks` prints a
  quotation's paragraphs and each table row as lines of their own (was
  `ParentChild`, `OneTwo`, `NameAgeBob42`).
- **68 — «Update collection list» works on a connection without
  collections**: `ConnectionsForms` prints the `conn-picks` form when a card
  offers `connection.rediscover`, even with no collection rows.

Each has a render test red before the change: `agenda_test.go`,
`password_and_picks_test.go`, `timeline_test.go`, `paper_test.go`.

## v0.6.17 — 2026-12-18

**server** — saving the public address in the installation check no longer
changes the cookie names and throws everyone signed in to `/login`. Step 17
of the plan of the review of 15.12.2026 (`review-2026-12-15-fixes.md`,
finding 54, medium; finding 55 waits for the owner's decision).

`postAdminInstall` wrote `cfg.PublicURL = origin` in the middle of a request,
and the cookie names come from that field: an instance started without
`CARREL_PUBLIC_URL`, whose administrator entered `https://…`, read the next
request's cookies under `__Host-` names the browser does not have — the
admin was thrown to `/login` along with every signed-in person. And
`cfg.PublicURL` was an unsynchronised write the handlers read on every
request. Now the saved address lives in `Server.publicSaved` under an
`RWMutex` (`s.publicAddr()`, `s.setPublicAddr()`), `cfg.PublicURL` is never
written, and `s.hostCookies()` keeps its answer from the first request
(`atomic.Pointer[bool]`), so cookie names stay as they were issued.
`TestSavingThePublicAddressKeepsEveryCookieName`
(`internal/web/install_cookies_test.go`): red before (admin redirected to
`/login`), green after; the test sends one cookie, as a browser does — the
harness's `h.do` adds the `__Host-` twin and masked the defect.

Finding 55 is not applied: it conflicts with S-27.2
(`carrel-server.md:2847`), which says a rotated-out secret coming back is
theft and revokes the record; telling the two tabs of one browser apart from
a thief needs a time window, which is a contract change. A draft
`UnlockRotateSignIn` was tried and reverted; the question waits for the
owner.

## v0.6.16 — 2026-12-18

**server** — a folder-collection's move no longer deletes a folder another
client made meanwhile; its published links follow a move and a rename; a
feed's refusal clears after a successful read. Step 15 of the plan of the
review of 15.12.2026 (`review-2026-12-15-fixes.md`, findings 42–44, medium).

- **42 — a foreign folder stays.** `file.CopyTree` now returns `(n, made,
  err)`: `made` is false when the first `MKCOL` was refused, so what stands
  at the destination is not this copy's. `runFiles` and `place`
  (`files_ops.go`) delete only what they made; when the folder was made by
  another client between the `PROPFIND` and the `MKCOL`, the move answers
  «Something already lives at …» and leaves it whole.
  `TestAFolderMadeMeanwhileOnTheDestinationIsNotDeleted` (red before, green
  after).
- **43 — links follow.** `runFiles` after deleting the original and
  `renameFileCollection` after `PlaceMovedCollection` call
  `FollowPublished`, as `collectionMove.run` already did for collections of
  records: a published file inside the folder opens at the new place after
  a move and after a rename. `TestPublishedLinksFollowAFolderCollection`
  (red before: 404 after both).
- **44 — a feed that answers is no longer refused.** `Session.NoteReading`
  no longer keeps an earlier `Refused` when the feed's read succeeded
  (`Fetched`); a read that measured nothing keeps it as before.
  `TestARefusedFeedIsClearAfterASuccessfulCheck` (red before: the card
  stayed «unavailable»).

## v0.6.15 — 2026-12-18

**server** — saving a letter's attachment to files reads the part once, not
twice. Step 14 of the plan of the review of 15.12.2026
(`review-2026-12-15-fixes.md`, finding 34, medium).

`filesInto` read the whole part into `io.Discard` to learn its size, and
the save's POST called `filesInto` a second time: one save read the
attachment twice from the mailbox (a 168 466-byte letter read as 337 887
bytes on the counted connection). The size is now measured by
`attachmentSize` and kept in the session cache
(`session.Cache.PutPartSize/GetPartSize`), so the POST takes the number from
there; `filesInto` no longer touches the part's bytes.
`TestSavingAnAttachmentReadsItOnce` (`internal/web/mail_files_slow_test.go`):
red before (twice the letter's bytes), green after.

A read error on the sheet's GET or POST now names the reason
(`mailFailure`) and redirects to the letter instead of answering 404; the
10 s source timeout on the stream was not confirmed — a slow line with
`ProgressSourceTimeout` 200 ms opened the sheet before the change too,
since `imapclient` sets its own deadlines (as in finding 2); that test is a
characterizing one.

## v0.6.14 — 2026-12-17

**server** — deleting a record no longer removes its files and copies before
the record's own DELETE succeeds. Step 13 of the plan of the review of
15.12.2026 (`review-2026-12-15-fixes.md`, finding 22, medium; finding 21
waits for the owner).

The delete sheet's `deleteChosen` deleted the ticked attachment files and the
ticked copies first, and the caller deleted the record itself after. A 412
on the record left the file and the copy gone while the card said «Changed
elsewhere, so nothing was deleted». Now `postKindDelete` deletes the record
first, and the files and copies (`deleteBeside`) run only after it — a
refused DELETE touches nothing beside it.
`TestARefusedRecordDeleteTouchesNothing`
(`internal/web/delete_step13_test.go`): red before (the ticked file was
deleted), green after.

Finding 21 is not applied: forgetting the linked group at deletion conflicts
with spec Б16 (`carrel-server.md`), which says a group that lost a member
says so where the loss is found (the card opened, the duplicates screen
read); the attempted change broke `TestALinkedGroupThatCameApartSaysSo` and
`TestTheDuplicatesScreenSaysGroupsCameApart`, and was reverted. The finding
waits for the owner's decision.

## v0.6.13 — 2026-12-17

**server** — a bucket of records sharing one key is not paired when it is
too large. Step 7 of the plan of the review of 15.12.2026
(`review-2026-12-15-fixes.md`, finding 17, medium).

`dupes.Find` built every pair inside a bucket (one email, one phone, one
title with its day): 5000 cards sharing one address took 7.8 s and 485 MiB
in the report's measurement, and the pairs were scored before the threshold
was checked. Now `dupes.MaxBucket = 1000`: a larger bucket is not paired at
all; `Find` returns `([]Group, []Bucket)` where a `Bucket` names the signal,
the value and the record count, and the duplicates screen shows a notice
«Too many records share one key…». `TestFindBoundsABucket`
(`internal/dupes/bucket_test.go`): red before (7.77 s, 5000 records, 0
groups), green after — 13 ms, 0 groups, 1 skipped bucket;
`TestFindComparesASmallBucket` keeps a small bucket compared as before.
Memory was not measured; no pairs are built for a skipped bucket.

## v0.6.12 — 2026-12-17

**server** — three shell reads no longer clone the instance state. Step 5.1
of the plan of the review of 15.12.2026 (`review-2026-12-15-fixes.md`,
finding 5, medium).

`Snapshot` clones the whole state (json.Marshal + json.Unmarshal: users with
sealed blobs, journal, links, backup jobs). The shell's first line
(`shell.go`), the page's clock (`timefmt.go`) and the admin check
(`users.IsAdmin`) each took a clone to read one account field. `store` gains
`LoginOf`, `TimePrefsOf` and `IsAdmin`, reading under `RLock` without the
clone; the three callers use them. `TestFieldReadsDoNotCloneTheState`
(`internal/store/field_test.go`) reads the fields right and holds the
allocations near zero against a `Snapshot` of a 64 KiB blob. The page
benchmark was not run in this commit; 5.2 (catalog cache per request) waits
for the owner's decision.

## v0.6.11 — 2026-12-17

**server** — rows of the four panel lists keep `CARREL_BASE_PATH`. Step 12
of the plan of the review of 15.12.2026 (`review-2026-12-15-fixes.md`,
finding 28, high under a base path).

`Handler()` wraps the mux in `http.StripPrefix(s.basePath, …)`, so inside a
handler `r.URL.EscapedPath()` has no prefix; `panelRows` put that stripped
path into the row's `Href`, while `open` and `Page` carried the original
address with the prefix. With `CARREL_BASE_PATH=/carrel` a click on any row
of the book, the agenda, the tasks or the notes led to `/app/…` and got 404.
`stampPanel` now takes `base` and builds the row's path as
`base + r.URL.EscapedPath()`; its callers pass `sr.base` and `s.basePath`.
`TestPanelRowsKeepTheBasePath` (`internal/web/panel_links_test.go`): red
before (`/app/contacts/…` without `/carrel`), green after — the row leads
to `/carrel/app/contacts/…` and the panel opens.

## v0.6.10 — 2026-12-17

**server** — recurrence expansion is bounded. Step 6 of the plan of the
review of 15.12.2026 (`review-2026-12-15-fixes.md`, finding 16, medium).

`Expand` handed `rrule-go`'s `set.Between` all occurrences from `DTSTART` to
the window's end, and `dayOf` (series.go) and `Ended` (rewrite.go) walked
the same set without any limit. A `FREQ=SECONDLY` event without `COUNT` or
`UNTIL` — legal iCalendar — gave 86 401 instants over a day and about 31.5
million over the record page's year window, taking memory of the process.

Now `expand.go` has two shared limits: `maxInstances = 1000` per window and
`maxScan = 1_000_000` scanned occurrences before the iterator is given up;
`boundedBetween`/`boundedAfter` replace direct `set.Between`/`set.After` in
`Expand`, `dayOf` and `Ended`, and a `FREQ=SECONDLY` rule is not expanded
in `series` or `NextTime` (the rule's own start and RDATEs stay).
`TestExpandIsBounded` (`internal/provider/cal/expand_limit_test.go`): red
before (86 401 instances over a day), green after — 1 instance (the start),
0.00 s; `TestExpandWeeklyFirstThreeStay` keeps the first three occurrences
of an ordinary weekly event unchanged.

## v0.6.9 — 2026-12-17

**server** — ending a person's sessions no longer holds the instance's
state. Step 4 of the plan of the review of 15.12.2026 (`review-2026-12-15-fixes.md`,
finding 4, medium).

`s.mgr.EndAccount(...)` ran inside `s.st.Mutate` in six places —
`DeleteUser`, `EndUserSessions`, `AdminResetPassword`, `RecoverEscrow`,
`ForgotConfirmWipe`, `DisableUser`. `EndAccount` ends every session, and a
session's `OnEnd` closes its mailbox connections: `Pool.forget` waits for the
pool's turn on each connection (up to `CARREL_PROGRESS_SOURCE_TIMEOUT`) and
logs out over the network, so every other request that needed `Snapshot`
stood in line for the state lock. The call now stands after `Mutate`; the
user id is taken inside. `TestDisableUserDoesNotHoldTheStateWhileSessionsEnd`
(`internal/user/end_account_lock_test.go`): red before (`Snapshot` waits for
the session's end), green after.

## v0.6.8 — 2026-12-17

**server** — closing a stale folder watch no longer stops the current one.
Step 3 of the plan of the review of 15.12.2026 (`review-2026-12-15-fixes.md`,
finding 3, medium).

Two tabs of one session: tab A watches INBOX (`w1`), tab B opens Sent, which
ends `w1` and starts `w2`; when tab A closes, `w1.subs` falls to zero and
`c.endWatch()` ended whatever watch stood on the connection — `w2`. Tab B's
arrivals froze until its folder was asked again. `endWatch(w)` takes the
watch and stands off unless it is still the one on the connection; `Close`
passes its own. `TestClosingAStaleWatchLeavesTheCurrentOne`
(`internal/mailbox/watch_test.go`): red before the change (no arrival for
3 s), green after — 0.01 s.

## v0.6.7 — 2026-12-17

**server** — a letter without links no longer takes minutes to open. Step 1
of the plan of the review of 15.12.2026 (`review-2026-12-15-fixes.md`).

`linkAt` (`internal/mailbox/text.go`) looked for a link's scheme by
lowercasing the whole tail of the text at every word's start, so `linkify`
was quadratic in the letter's length: a solid Russian text of 200 KB took
37.1 s in the red test (a 1 MiB letter is the default ceiling,
`CARREL_MAILBOX_MAX_TEXT_BYTES`), and a digest of 50 KB seconds — all the
while holding the mailbox connection. The scheme is compared in place now
(`strings.EqualFold` over the scheme's own bytes); the search of the link's
end is untouched. The same text is read in 60 ms; the link at the tail and a
`mailto:` after long words stay links
(`TestLinkifyOfALongTextWithoutLinks`, `TestLinkAtKeepsTheTailLinks`, written
before the change).

## v0.6.6 — 2026-12-14

**server** — `GET /api/version` answers the build as JSON, no session: the
desktop app's status line names both versions as a pair (D-1.2), and it reads
the server's one here. The same words the About page says, in the same fields.
Written for the desktop app's step (app `0.1.4`); the browser is untouched.

**A sign-in can be remembered: the desktop app and «Remember this browser»
open a session after the server restarted.** Owner's decisions of 14.12.2026
(D-1.3, S-27.2): the app and a remembered browser keep a secret, and under it
the server keeps its own wrapper of the data key — the wrapper opens the
person's credentials without their password, and a session is the same
session it always was.

- **The sign-in secret.** 32 random bytes, handed out at a password sign-in;
  the state keeps only the wrapper (AAD `carrel.signin.v1|<login>|<id>`) and
  the name of the row. The desktop app keeps the secret in the OS keychain, a
  browser in the cookie `carrel_remember` (`HttpOnly`, `Secure`,
  `SameSite=Lax`, `__Host-` where the session cookie is). Counted from the
  last password sign-in, 30 days (`conf.SignInSecretTTL`); a password moves
  the day of every record.
- **«Remember this browser»** is a box under Password on `/login`, off by
  default (the frame does not draw it yet — Typecase 327). The app needs no
  box: its User-Agent (`Carrel desktop/…`, note 101) asks for the secret, and
  the session list names it «Carrel desktop · Windows».
- **A browser's secret is good once.** It rotates at every use, and a
  rotated-out one that comes back is taken for a stolen one: the record is
  revoked, its sessions end, the journal says `signin.stale`. An app's secret
  does not rotate; the OS keychain is not read by extensions.
- **The session is revived on GET and HEAD only.** A POST is checked for the
  session's CSRF token before any handler, so a session created by that very
  request would have been handed its own token; a POST without a session is a
  request for the page, not a change.
- **End means «this browser no longer enters without the password».**
  Revoking a session that a secret opened deletes the secret too
  (`session.EndSignIn`); signing out and wiping the account do the same.
- Journal: `signin.issue`, `signin.use`, `signin.rotate`, `signin.revoke`,
  `signin.stale` — the record's id and kind, never the secret.

## v0.6.5 — 2026-12-14

**Four defects the owner reported from a phone: the quick sheet, the
neighbours' menu, the compact rail's foot, and a sheet's Cancel.**

- **Save in the quick sheet comes back to the screen it stood over.** A
  sheet is a way into the desk, not a way to the new record's card: the page
  it was opened from travels with the form (a hidden `back`, never the
  address, U-6.16) and the answer returns there — or to the list of the
  collection the sheet wrote into when it stood over nothing.
- **Choosing a neighbour no longer reloads the page.** The neighbours' menu
  in the head of a card and of a letter names the zone `main` on its menu,
  so the live layer asks for the page's main column alone. Along the way the
  guard found a real hole: a sheet drawn over the page gave the body under
  its scrim no zone names at all, and the card's column under it now carries
  `main` as it does on the page without the sheet.
- **The compact rail's foot carries no status line.** The 11 px line, in a
  40 px column of a 56 px rail, broke its words across two lines; the rail
  without its rows now drops it as it already dropped the build line, and
  the davloom emblem keeps the alarm. Fixed in Typecase (`7773a19`); Carrel
  takes it with the album batch, which this pin does not carry yet.
- **Cancel of Connect account comes back where the button was pressed.**
  The foot's Connect account is on every screen, and the dialog's Cancel
  returned to Connections whatever the screen; it now reads the page the
  dialog was opened from (a `back` of the address, else the referer).

## v0.6.4 — 2026-12-14

**A mailbox's folder is made from the rail's foot: New folder, a sheet with one
name, and IMAP CREATE.** The owner's decision of 08.12.2026 («У почты можно
создавать папки как аналог коллекций») is built: the button opens
`/app/mail/newfolder` (the sheet of `s-files-23` — one field, Create and
Cancel), the form sends CREATE, a taken name or a server's refusal brings the
sheet back with what was typed and why, and a folder made opens its page. With
no mailbox connected the button stands off with its reason. Renaming and
deleting a folder stay owed: their sheets have no frames of a mailbox yet.

Two frame defects the guard found once this debt left `serverTodo` (Typecase
`cb47957`, note 268): the card batch had taken «Save to files» from the `.ics`
and `.vcf` rows (`s-mailbox-6`, `-9`, `-15`) while the contract gives it to
every attachment, and `s-mailbox-2` drew New folder on with no mailbox to make
one in. Both frames are corrected in Typecase; Carrel takes them with the
album batch, which this pin does not carry yet. The letter's fixture also gains
the `.vcf` part its frame draws.

## v0.6.3 — 2026-12-13

**The letter's Attachments rubric carries no Attach menu, the folder's head
names its storage, and the file panel gets its Copy.** Typecase `c75b65c`
(note 266) closed Carrel's task 324, the two points where the frames of the
`ca67dc2` batch disagreed with each other. Both holds leave `frameTodo` and
the U-5.5 #24 row leaves the client spec.

What the frames were right about, the server owed:

- **A chosen file's panel carries Copy** before the red Delete, as `s-files-1`
  draws it — `Details.Actions` is now `file.download, file.view, file.rename,
  file.move, file.copy, file.delete`. The product could copy a file only from
  the row's «⋯»; the panel now says it too.
- **«Show original» wears the eye icon** (`mail.original` had none, while
  every letter frame draws `i-eye`).
- The `app-mail-letter/cut` seed made its letter HTML-only, so the screen
  drew a «Shown as text» notice the frame does not; the letter now has a
  text part and an HTML twin, and «Show original» stands without that notice.

Still a server debt, recorded in [server.md](docs/plan/server.md), «Почта
своего ящика»: the rail's **New folder** for a mailbox (owner 08.12.2026,
Typecase `ab7b10b`) — IMAP `CREATE`/`RENAME`/`DELETE`, its sheet, and the
spec line that says folders are not Carrel's to make.

## v0.6.2 — 2026-12-13

**The stopped search draws its rows as columns, and the note's rail loses its
`Neighbours` section.** Typecase `2cf53a6` (note 264) closed Carrel's task
325, the last two frames of the `ca67dc2` batch that had fallen behind the
rest of their kind. The client code does not change — it already drew both
right — so the two fixtures drop their «ждёт библиотеку» holds from
`frameTodo`: `app-search/stopped` (`s-find-10`) and `app-note-edit/loss`
(`states-31`).

- `s-find-10` kept the old `tc-row--avatarcols` make-up with a caption while
  `s-find-1`, `-4`…`-9` draw `tc-row--cols`: the name with the kind's icon,
  phone, email, organisation, source. The row's reference record redrafted to
  `ColumnRow`.
- `states-31` carried the rail's `Neighbours` section, which variant В2 and
  note 258 took away — the neighbours live in the head's Drop now, as
  `s-notes-2`, `-20`, `-27`, `-32` draw them.

## v0.6.1 — 2026-12-13

**The card frames' summary tick comes back, and the contact panel follows its
frame.** Typecase `1665d7e` (note 261, accepted 12.12.2026) returned `is-part`
to the rail's combined-row tick on the nine card frames — the six named cards
and the three note-family copies with the same data; `s-notes-6` stays
`is-off`, its data is empty. The client draws that mark from the server's
data, so nothing changes in the code: six fixtures drop the «ждёт
библиотеку» row U-5.5 #23, and the row itself leaves the client spec.

The snapshot also brought two earlier fixes that reached the card shape:

- The contact card's panel now stands in its frame's order (`s-contacts-6`):
  the same person in other books, the Timeline, what Carrel keeps as the
  server sent it, then the source. `Source` was missing from the panel
  altogether — the frame draws it last, and a card's column now carries it.
- `TestTasksAndNotesNameTheirPeople` holds a page with people to the CSS
  only: no frame draws a record's people (Typecase's task 179), so its shape
  is not the frame's to compare.

`DocAttachment.Acts` left the library with the object-card candidate batch;
the client keeps its attachments on `DocAttach.Acts`, which the letter card
already used. Nine candidate frames `s-card-1..9` left the mockup; the
client never named them.

### For consumers

Nothing in the addresses or the view models. The six card fixtures
(`app-contact/normal`, `app-event/normal`, `app-task/normal`,
`app-note/normal`, `app-note-edit/normal`, `app-note/source`) now compare
against their frames again instead of being held. Typecase's task 325 stays
open: `s-find-10` still draws the search rows in the old make-up and
`states-31` still carries the rail's Neighbours section — both fixtures are
held in `frameTodo`.

## v0.6.0 — 2026-12-13

**The client moved to Typecase `ca67dc2`, and the object card came with it.**
The library's snapshot `ab7b10b`–`ca67dc2` rebuilt the record cards on one
skeleton, and Carrel's screens, its contract and its fixtures follow.

- The record's name is the document title; the head carries the mark line
  «▬ account · collection · time» on the buttons' baseline, with the place
  among the collection's neighbours as a Drop («3 of 4», the open one on) —
  the object card's variant В2, no arrows, no list in the rail. The way back
  from a card is the head's first button, named for the collection («←
  People», «← Events», «← Notes», «← Tasks»), not a row of the rail: a
  card's rail is the section's own now, as its list wears it. `Shell.Back`
  holds it for every page that has one, so `PasswordPage.Back` and
  `MailLetterPage.Back` left for it.
- The card's panel rules: a block's button lives in its rubric row (Attach,
  Show, Open the Timeline); counters are boxed badges after the block's name
  — beige for the block's own contents (Related, Attachments, Kept,
  Attendees), green `is-linked` for the linked copies. A linked record's card
  names its Attachments rubric without a counter (s-notes-32): its
  attachments are the copies' and nothing is added from there.
- The bar's date range is a typed date, not `input[type=date]`: a
  monospaced field hugging its value, `DD.MM.YYYY`, `inputmode="numeric"`
  (Typecase's task 322 — the owner on the phone: «Поля с датами выглядят
  корявыми. Текст в поле фильтра ему не соразмерен»). `FormRow.Numeric`
  carries the keyboard, `timeFmt.barDay`/`parsedBarDay` write and read the
  typed day, and the address still takes `YYYY-MM-DD` of an older link.
  Both strips follow: the person's timeline and the agenda.
- The calendar's section is «Events» everywhere the server names it (the
  owner: «Events берём»); the combined view keeps «Combined calendar».
- The neighbours of a card come in its list's order, not the index's: the
  index keeps records as the read brought them, and `cardNeighbours` sorts
  by the same rule the lists sort by (a day newest first, then the name).
- `Rail.Neighbours` and the dead `noteNeighbours` are gone: the neighbours
  live in the head's Drop (the object card's В2, note 258 of Typecase).
- The empty line «Nothing was looked for before January 2026…» leaves both
  chronologies («Это и так понятно», Typecase's batch of 12.12.2026); the
  reply sheet's «Signature of …» line leaves the letter sheet (s-mailbox-15
  draws none), and the mailbox edit carries no `headersOnly` box (the server
  probes the search itself).

### For consumers

Nothing in the addresses. `/app/calendar` stays the events section; its
server-given name is «Events» now, and a feed's «Lands in» row says
«Events». A card has no back row in the rail any more — the way back is the
head's first button. Two frames of the client lag behind the batch and are
held as Typecase's task 325: `s-find-10` still draws the search rows in the
old make-up, and `states-31` still carries the rail's Neighbours section.

Six card fixtures keep the line «ждёт библиотеку» U-5.5 #23 (the summary
row's tick without `is-part` on the card frames), and the letter and folder
fixtures keep #24 (Attach in a read letter, the folder head's storage mark):
both rows close with Typecase `1665d7e`, which this snapshot does not carry.

## v0.5.1 — 2026-12-10

**A calendar page no longer decodes records it does not need.** The review of
30.11.2026 left one measured thread open: `cal.Overrides` (the RECURRENCE-ID
siblings of a record) decoded every record's whole iCalendar document, so a
month page of 2000 events parsed 2000 documents a second time — 69.1 MB of
1073 MB allocated, 6.3%, by the profile on the `BenchmarkProfileCalendarList`
stand. Records that carry no `RECURRENCE-ID` line have no siblings, and now
answer that without decoding: `hasRecurrenceID` scans the document as bytes
(a property name always begins a physical line, a fold begins with a space)
and `decode` runs only when the line is there. The answer is unchanged —
`TestOverridesStillReadsSiblings`, plus `TestOverridesReadNothingWithoutRecurrenceIds`
and `TestHasRecurrenceIDSeesTheLine` (the name in any case, with parameters,
inside another property's value, after a fold), written before the change.

Measured on the same stand, same machine: `cal.Overrides` 69.1 MB → 2 MB
(6.3% → 0.2%); the page 2 569 684 → 2 389 656 allocations (−7.0%) and
308.8 MB → 292.6 MB (−5.2%). Time on this stand swings (2.3–4.9 s before,
0.7–2.5 s after) and is not the measure.

The plan's bookkeeping is mended in the same commit: mail steps 2, 3 and 5
and the «Отправитель и связи со столом» item were checked off in the text
but still `- [ ]` in `docs/plan/server.md`; the mail plan now reads closed
throughout, which is what `server.md` already said in words.

### For consumers

Nothing in the addresses or the view models. A record with `RECURRENCE-ID`
siblings reads exactly as before; one without them is no longer decoded for
a second time on every page.

## v0.5.0 — 2026-12-10

**One version for the product.** Carrel has been one program for a while —
`carrel/server/Dockerfile` builds the client into the server's binary, and
`deploy.sh` has always shipped both at once — but the two modules kept two
numbers, and every step advanced both whether or not it changed both. The
owner's decision of 10.12.2026: one number, `v0.5.0` first.

- `VERSION` at the root is the source; it now reads `0.5.0`. The file had
  declared itself the product's version since v0.2.33 and had no reader;
  now `carrel/server/scripts/deploy.sh` and `.github/workflows/image.yml`
  take the version from it instead of parsing a changelog.
- This file is where versions grow. `carrel/server/CHANGELOG.md` (last entry
  `v0.4.56`) and `carrel/client/CHANGELOG.md` (last entry `v0.11.85`) are
  closed as archives with a pointer at the top.
- The milestone rule stays as it was (docs/development.md, «Веха — минор,
  шаг — патч»), now about the product: a passed milestone raises the minor
  version in the commit that closes it and puts a git tag `vX.Y.Z`;
  `v1.0.0` is a mature working state, not earlier. Existing tags
  `server-v0.3.0`, `server-v0.4.0` and `client-v0.2.0`…`client-v0.11.0` are
  kept; they are history, not the scheme.
- `0.5.0`, not `0.4.57`: the product number must stand above the server's
  last `0.4.56`, and `1.0.0` means a mature state by the same rule. From
  here on `v0.5.N` is a step, `v0.6.0` a milestone.

### For consumers

`/about` and the rail's foot show `0.5.0` and the build commit: `version` is
now the product's. The image tag is `ghcr.io/<owner>/carrel:0.5.0`. A server
deployed from an earlier commit reports its own `0.4.N` or `0.11.N` there —
that is a build, not this version.
