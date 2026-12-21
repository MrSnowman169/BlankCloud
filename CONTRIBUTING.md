# Contributing to BlankCloud

[English](#english) · [Русский](#русский) · [Українська](#українська)

---

## English

Thanks for wanting to improve BlankCloud! Changes of any size are welcome: a new theme, a translation fix, a feature or a bug fix.

### Build and run

You need [Go 1.27+](https://go.dev/dl/), [mpv](https://mpv.io/installation/) and [yt-dlp](https://github.com/yt-dlp/yt-dlp#installation).

```bash
git clone https://github.com/MrSnowman169/BlankCloud && cd BlankCloud
go build -o blankcloud .
./blankcloud
```

Use a separate profile while testing, so your real playlists and API keys stay untouched:

```bash
BLANKCLOUD_HOME=/tmp/bc-test ./blankcloud            # Linux / macOS
$env:BLANKCLOUD_HOME="$env:TEMP\bc-test"; .\blankcloud.exe   # Windows PowerShell
```

Before sending changes, check that every platform still compiles:

```bash
gofmt -l .                                  # must print nothing
for os in windows linux darwin; do GOOS=$os go vet ./...; done
```

### Where things live

| File | What's inside |
|---|---|
| `main.go` | start-up, command-line flags |
| `ui.go` | the interface: layout, lists, player panel, mouse, actions |
| `keys.go` | rebindable actions and their default keys |
| `settings.go` | the settings screen (`Z`) |
| `styles.go`, `style_*.go`, `anim_*.go` | interface styles: the list, each style's screen and its greeting / farewell |
| `theme.go` | built-in themes, custom theme generator, glyph sets for old consoles |
| `i18n.go`, `i18n_settings.go` | all texts in Russian, Ukrainian and English |
| `cover.go` | the spinning ASCII cover |
| `wave.go` | WAVE radio logic |
| `sources.go`, `spotify.go` | YouTube / SoundCloud / Spotify search and import |
| `ytmusic.go` | YouTube Music search (songs, albums, artists) |
| `search.go`, `uisearch.go` | search sources, junk filter, library search |
| `icon_windows.go`, `assets/icon.png` | the app icon in the window title / Alt+Tab |
| `tools/winres`, `rsrc_windows_*.syso` | the .exe icon; after changing `assets/icon.png` run `go run ./tools/winres` |
| `player.go` | talks to mpv over JSON IPC |
| `mpris*.go` | Linux media keys and the desktop's media widget (MPRIS over D-Bus) |
| `extras.go`, `localart.go` | the sound equalizer, the accent color palette, the "what's new" window and update history; covers embedded in local files |
| `localfiles.go`, `assoc_unix.go`, `assoc_windows.go` | local audio files and folders from the command line or the search line; registering the player as the app for audio files |
| `link.go`, `linkview.go`, `i18n_link.go` | phone link: the local server for the Android app, pairing, remote commands, hand-over, the QR screen |
| `mpdsrv.go` | the mpd protocol server: mpc, ncmpcpp and widgets control the player (Settings → Sound) |
| `playlistedit.go` | editing playlists with the mouse: drag and drop, moving, the picker's buttons, shuffling a playlist |
| `shortcut_*.go` | the "desktop shortcut" action in the settings (Windows) |
| `install*.go`, `install.ps1`, `install.sh` | the `blankcloud` / `bcd` commands and one-line installers |

Typical changes:
- **new theme**: add an entry to `themes` in `theme.go`;
- **new language**: add a column to every string in `i18n*.go` and its code to `langCodes`;
- **new action / key**: add it to `actions` in `keys.go`, handle it in `doAction` in `ui.go`, and give it a name `a.<id>` in `i18n_settings.go`.

### Rules of thumb

- Keep it light: no heavy dependencies, no background services.
- Every user-visible text goes through `T()` and gets all three languages.
- Test in a classic `cmd.exe` window too: it uses a reduced symbol set (`BLANKCLOUD_COMPAT=1` forces it anywhere).
- Update all three READMEs when a feature changes.

### Sending changes

1. Fork the repository and create a branch.
2. Make the change, run the checks above.
3. Open a pull request and describe what changed and why. Screenshots are welcome for visual changes.

---

## Русский

Спасибо, что хочешь сделать BlankCloud лучше! Подходят изменения любого размера: новая тема, исправление перевода, новая функция или исправление ошибки.

### Сборка и запуск

Нужны [Go 1.27+](https://go.dev/dl/), [mpv](https://mpv.io/installation/) и [yt-dlp](https://github.com/yt-dlp/yt-dlp#installation).

```bash
git clone https://github.com/MrSnowman169/BlankCloud && cd BlankCloud
go build -o blankcloud .
./blankcloud
```

Во время тестов используй отдельный профиль, чтобы не задеть свои плейлисты и ключи API:

```bash
BLANKCLOUD_HOME=/tmp/bc-test ./blankcloud            # Linux / macOS
$env:BLANKCLOUD_HOME="$env:TEMP\bc-test"; .\blankcloud.exe   # Windows PowerShell
```

Перед отправкой проверь, что проект собирается под все системы:

```bash
gofmt -l .                                  # не должно ничего вывести
for os in windows linux darwin; do GOOS=$os go vet ./...; done
```

### Где что лежит

| Файл | Что внутри |
|---|---|
| `main.go` | запуск, параметры командной строки |
| `ui.go` | интерфейс: раскладка, списки, панель плеера, мышь, действия |
| `keys.go` | действия, которые можно переназначать, и их клавиши по умолчанию |
| `settings.go` | экран настроек (`Z`) |
| `styles.go`, `style_*.go`, `anim_*.go` | стили интерфейса: список, экран каждого стиля и его приветствие / прощание |
| `theme.go` | встроенные темы, генератор своей темы, символы для старой консоли |
| `i18n.go`, `i18n_settings.go` | все тексты на русском, украинском и английском |
| `cover.go` | крутящаяся ASCII-обложка |
| `wave.go` | логика волны |
| `sources.go`, `spotify.go` | поиск и импорт YouTube / SoundCloud / Spotify |
| `ytmusic.go` | поиск YouTube Music (песни, альбомы, артисты) |
| `search.go`, `uisearch.go` | источники поиска, фильтр мусора, поиск по библиотеке |
| `icon_windows.go`, `assets/icon.png` | иконка программы в заголовке окна и Alt+Tab |
| `tools/winres`, `rsrc_windows_*.syso` | иконка .exe; после изменения `assets/icon.png` запусти `go run ./tools/winres` |
| `player.go` | связь с mpv через JSON IPC |
| `mpris*.go` | медиа-кнопки и медиа-виджет рабочего стола в Linux (MPRIS через D-Bus) |
| `extras.go`, `localart.go` | эквалайзер звука, палитра акцентного цвета, окно «Что нового» и история обновлений; обложки из тегов локальных файлов |
| `localfiles.go`, `assoc_unix.go`, `assoc_windows.go` | свои аудиофайлы и папки из командной строки или строки поиска; регистрация плеера как приложения для аудиофайлов |
| `link.go`, `linkview.go`, `i18n_link.go` | связь с телефоном: локальный сервер для Android-приложения, привязка, команды пульта, передача трека, экран с QR |
| `mpdsrv.go` | сервер протокола mpd: mpc, ncmpcpp и виджеты управляют плеером (Настройки → Звук) |
| `playlistedit.go` | правка плейлистов мышкой: перетаскивание, перенос, окно выбора с кнопками, перемешивание плейлиста |
| `shortcut_*.go` | действие «ярлык на рабочем столе» в настройках (Windows) |
| `install*.go`, `install.ps1`, `install.sh` | команды `blankcloud` / `bcd` и установка одной командой |

Типичные изменения:
- **новая тема**: добавь запись в `themes` в `theme.go`;
- **новый язык**: добавь колонку каждой строке в `i18n*.go` и код языка в `langCodes`;
- **новое действие или клавиша**: добавь в `actions` в `keys.go`, обработай в `doAction` в `ui.go` и дай название `a.<id>` в `i18n_settings.go`.

### Простые правила

- Плеер должен оставаться лёгким: без тяжёлых зависимостей и фоновых служб.
- Любой текст, который видит пользователь, идёт через `T()` и переводится на все три языка.
- Проверяй и в классическом `cmd.exe`: там упрощённый набор символов (`BLANKCLOUD_COMPAT=1` включает его где угодно).
- Обновляй все три README, когда меняется функция.

### Как прислать изменения

1. Сделай fork репозитория и создай ветку.
2. Внеси изменения, запусти проверки выше.
3. Открой pull request и опиши, что изменилось и зачем. Для визуальных изменений приложи скриншоты.

---

## Українська

Дякуємо, що хочеш зробити BlankCloud кращим! Підходять зміни будь-якого розміру: нова тема, виправлення перекладу, нова функція чи виправлення помилки.

### Збирання та запуск

Потрібні [Go 1.27+](https://go.dev/dl/), [mpv](https://mpv.io/installation/) і [yt-dlp](https://github.com/yt-dlp/yt-dlp#installation).

```bash
git clone https://github.com/MrSnowman169/BlankCloud && cd BlankCloud
go build -o blankcloud .
./blankcloud
```

Під час тестів використовуй окремий профіль, щоб не зачепити свої плейлисти й ключі API:

```bash
BLANKCLOUD_HOME=/tmp/bc-test ./blankcloud            # Linux / macOS
$env:BLANKCLOUD_HOME="$env:TEMP\bc-test"; .\blankcloud.exe   # Windows PowerShell
```

Перед надсиланням перевір, що проєкт збирається під усі системи:

```bash
gofmt -l .                                  # нічого не має вивести
for os in windows linux darwin; do GOOS=$os go vet ./...; done
```

### Де що лежить

| Файл | Що всередині |
|---|---|
| `main.go` | запуск, параметри командного рядка |
| `ui.go` | інтерфейс: розкладка, списки, панель плеєра, миша, дії |
| `keys.go` | дії, які можна перепризначати, та їхні типові клавіші |
| `settings.go` | екран налаштувань (`Z`) |
| `styles.go`, `style_*.go`, `anim_*.go` | стилі інтерфейсу: список, екран кожного стилю та його привітання / прощання |
| `theme.go` | вбудовані теми, генератор своєї теми, символи для старої консолі |
| `i18n.go`, `i18n_settings.go` | усі тексти російською, українською та англійською |
| `cover.go` | обертова ASCII-обкладинка |
| `wave.go` | логіка хвилі |
| `sources.go`, `spotify.go` | пошук та імпорт YouTube / SoundCloud / Spotify |
| `ytmusic.go` | пошук YouTube Music (пісні, альбоми, артисти) |
| `search.go`, `uisearch.go` | джерела пошуку, фільтр сміття, пошук у бібліотеці |
| `icon_windows.go`, `assets/icon.png` | іконка програми в заголовку вікна та Alt+Tab |
| `tools/winres`, `rsrc_windows_*.syso` | іконка .exe; після зміни `assets/icon.png` запусти `go run ./tools/winres` |
| `player.go` | зв'язок із mpv через JSON IPC |
| `mpris*.go` | медіа-кнопки та медіа-віджет робочого столу в Linux (MPRIS через D-Bus) |
| `extras.go`, `localart.go` | еквалайзер звуку, палітра акцентного кольору, вікно «Що нового» та історія оновлень; обкладинки з тегів локальних файлів |
| `localfiles.go`, `assoc_unix.go`, `assoc_windows.go` | свої аудіофайли й папки з командного рядка або рядка пошуку; реєстрація плеєра як застосунку для аудіофайлів |
| `link.go`, `linkview.go`, `i18n_link.go` | зв'язок із телефоном: локальний сервер для Android-застосунку, прив'язка, команди пульта, передача треку, екран із QR |
| `mpdsrv.go` | сервер протоколу mpd: mpc, ncmpcpp і віджети керують плеєром (Налаштування → Звук) |
| `playlistedit.go` | редагування плейлистів мишкою: перетягування, перенесення, вікно вибору з кнопками, перемішування плейлиста |
| `shortcut_*.go` | дія «ярлик на робочому столі» в налаштуваннях (Windows) |
| `install*.go`, `install.ps1`, `install.sh` | команди `blankcloud` / `bcd` і встановлення однією командою |

Типові зміни:
- **нова тема**: додай запис у `themes` у `theme.go`;
- **нова мова**: додай колонку кожному рядку в `i18n*.go` і код мови в `langCodes`;
- **нова дія чи клавіша**: додай до `actions` у `keys.go`, оброби в `doAction` в `ui.go` і дай назву `a.<id>` в `i18n_settings.go`.

### Прості правила

- Плеєр має лишатися легким: без важких залежностей і фонових служб.
- Будь-який текст, який бачить користувач, іде через `T()` і перекладається трьома мовами.
- Перевіряй і в класичному `cmd.exe`: там спрощений набір символів (`BLANKCLOUD_COMPAT=1` вмикає його будь-де).
- Оновлюй усі три README, коли змінюється функція.

### Як надіслати зміни

1. Зроби fork репозиторію та створи гілку.
2. Внеси зміни, запусти перевірки вище.
3. Відкрий pull request і опиши, що змінилося і навіщо. Для візуальних змін додай скриншоти.
