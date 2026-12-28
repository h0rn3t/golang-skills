<h1 align="center">Agent Skills для Go</h1>

<p align="center">
  <strong>26 <a href="https://agentskills.io/">скілів</a>, що допомагають агенту писати, налагоджувати й перевіряти код на Go.</strong><br>
  Claude Code · Codex · Cursor · GitHub Copilot · Antigravity CLI · OpenCode
</p>

<p align="center">
  <a href="README.md">English</a> · <strong>Українська</strong>
  &nbsp; | &nbsp;
  <a href="#встановлення">Встановлення</a> ·
  <a href="#вибір-скіла">Скіли</a> ·
  <a href="#інструкції-для-проєкту">Хуки</a> ·
  <a href="#аудит-безпеки">Аудит безпеки</a> ·
  <a href="#оновлення">Оновлення</a> ·
  <a href="#бенчмарки">Бенчмарки</a>
</p>

## Швидкий старт

**1. Встановіть скіли.** Виконайте команду в корені проєкту й виберіть агента.
Потрібен [Go 1.27 або новіший](skills/go-style-core/references/COMPATIBILITY.md). У директиві `go` файлу `go.mod` також має бути версія 1.27 або новіша.

```bash
npx skills add h0rn3t/golang-skills --skill '*'
```

**2. Відкрийте нову сесію** в Go-проєкті й попросіть агента перевірити локальні зміни.

> Перевір зміни відносно `main` за допомогою `go-code-review`. Для кожної помилки
> вкажи файл, рядок і вхідні дані, які її спричиняють. Не змінюй файлів.

**3. Виберіть, що виправити.** Якщо агент знайшов помилку в обробці порожнього запиту, уточніть завдання.

> Виправ лише обробку порожнього запиту. Додай регресійний тест і запусти тести пакета.

## Встановлення

Швидкий старт встановлює **лише скіли**. Якщо потрібні автоматичні перевірки
або правила редактора, виберіть плагін. Плагіни Claude Code, Codex, Cursor, VS Code і Antigravity CLI уже містять скіли.

| Варіант | Як агент добирає скіли | Автоматичні перевірки після змін у Go |
|---|---|---|
| Лише скіли | За запитом чи інструкціями проєкту | Немає |
| Плагін Claude Code | Вимагає завантажити потрібні скіли до редагування | `Edit`, `Write`, `MultiEdit` |
| Плагін Codex | Підказує скіли на початку сесії та під час запиту | `apply_patch` після схвалення хуків |
| Плагін Cursor | Завжди застосовує правило добору скілів для Go | Немає |
| VS Code + GitHub Copilot | Правило добору скілів для Go | Немає |
| Плагін Antigravity CLI | Завжди застосовує правило добору скілів для Go | `edit_file`, `write_file` |
| OpenCode 2 з адаптером | Вимагає завантажити потрібні скіли до редагування | `edit`, `write` |

> [!IMPORTANT]
> Для хуків потрібні Bash і Go. Тести пакета автоматично виконують код репозиторію,
> зокрема `init` і `TestMain`. Якщо ви не довіряєте репозиторію, встановіть лише скіли
> або задайте `GOLANG_SKILLS_EDIT_TESTS=off` і `GOLANG_SKILLS_EDIT_LINT=off` до початку сесії.

<details>
<summary><strong>npx skills або Bun</strong> · Вибір агента й каталогу встановлення</summary>

Вкажіть агента через `-a`. Додайте `-g`, щоб скіли були доступні в усіх ваших проєктах.
Наприклад, так можна встановити всі Go-скіли для GitHub Copilot.

```bash
npx skills add h0rn3t/golang-skills --skill '*' -a github-copilot -g
```

| Агент | `-a` | Проєкт | Користувач (`-g`) |
|---|---|---|---|
| Claude Code | `claude-code` | `.claude/skills/` | `~/.claude/skills/` |
| Codex | `codex` | `.agents/skills/` | `~/.codex/skills/` |
| Cursor | `cursor` | `.agents/skills/` | `~/.cursor/skills/` |
| GitHub Copilot | `github-copilot` | `.agents/skills/` | `~/.copilot/skills/` |
| OpenCode | `opencode` | `.agents/skills/` | `~/.config/opencode/skills/` |

Якщо користуєтеся Bun, замініть `npx` на `bunx`. Щоб встановити CLI один раз, виконайте `bun add -g skills`.
Прапорець `--all` встановлює всі скіли для **всіх агентів** без додаткових запитань.
Перед повторним встановленням [перевірте локальні зміни](#оновлення).

</details>

<details>
<summary><strong>Claude Code</strong> · Хуки, go-verify та агенти безпеки</summary>

Виконайте обидві команди в Claude Code і перезапустіть його.

```text
/plugin marketplace add h0rn3t/golang-skills
/plugin install golang-skills@golang-skills
```

Плагін реєструє скіли у форматі `golang-skills:<назва>`, наприклад
`golang-skills:go-code-review`. До нього також входять [`go-verify`](agents/go-verify.md)
та [агенти безпеки](agents/).

</details>

<details>
<summary><strong>Codex</strong> · Підказки щодо скілів і перевірки для apply_patch</summary>

```bash
codex plugin marketplace add h0rn3t/golang-skills
codex plugin add golang-skills@golang-skills
```

У новій сесії Codex відкрийте `/hooks` і схваліть хуки, яким довіряєте.
[Хуки Codex](hooks/codex.json) перевіряють Go-файли після `apply_patch`.
Агент сам вирішує, які скіли завантажити.

</details>

<details>
<summary><strong>Cursor</strong> · Правило добору скілів для Go</summary>

Відкрийте **Customize → From GitHub Repository**, введіть `h0rn3t/golang-skills`
і встановіть `golang-skills`. У новому чаті перевірте [правило для Go](rules/go-skills.mdc).

</details>

<details>
<summary><strong>Antigravity CLI</strong> · Правило добору скілів і перевірки після правок</summary>

```bash
agy plugin install https://github.com/h0rn3t/golang-skills
```

Почніть нову сесію `agy`. [Правило для Go](rules/go-skills.md) допомагає агенту
вибрати скіл. [Хук](hooks.json) перевіряє Go-файли, змінені через `edit_file`
і `write_file`, та додає знахідки до результату інструмента.

</details>

<details>
<summary><strong>VS Code + GitHub Copilot</strong></summary>

1. У VS Code з підтримкою Agent Plugins 1.0 виберіть Copilot і виконайте
   `Chat: Install Plugin from Source` через палітру команд.
2. Вкажіть шлях до кореня цього репозиторію або URL версії з [plugin.json](plugin.json)
   (`https://github.com/h0rn3t/golang-skills`). Окремо запускати `npx skills` не потрібно.
3. Через `Chat: Configure Skills` знайдіть `go-code-review`. У новому чаті попросіть
   «Зроби рев’ю змін у Go за допомогою go-code-review, файли не змінюй».

[Правило Copilot](com.github.copilot/rules/go-skills.instructions.md) допомагає
вибрати скіл. Автоматичних перевірок після редагування немає.

</details>

<details>
<summary><strong>OpenCode 2</strong> · Підключення адаптера хуків</summary>

Виконайте команди з кореня локальної копії цього репозиторію. Залиште її
на місці, щоб символічне посилання працювало.

```bash
mkdir -p ~/.config/opencode/skills ~/.config/opencode/plugins
cp -R skills/go-* ~/.config/opencode/skills/
ln -s "$PWD/hooks/opencode/golang-skills.ts" ~/.config/opencode/plugins/
```

[Адаптер](hooks/opencode/golang-skills.ts) викликає `go-hook-helper.sh opencode`
([реалізація на Go](hooks/helper/opencode.go)). Він додає підказки до системного
промпту, а результати перевірок — до відповіді інструмента. Після правок
наступний запит містить перелік перевірок, що потребують уваги. В OpenCode немає події
`Stop` для перевірки останнього повідомлення. Для замірів із хуками використовуйте `abrun -runner opencode -opencode-hooks`.

</details>

<details>
<summary><strong>Ручне встановлення</strong> · Копіювання скілів із локального репозиторію</summary>

Копіюйте каталоги скілів разом із `references/`, `scripts/` і `assets/`.
Для Claude Code виконайте ці команди з кореня цього репозиторію.

```bash
mkdir -p ~/.claude/skills
cp -R skills/go-* ~/.claude/skills/
```

</details>

## Вибір скіла

Опишіть завдання своїми словами або вкажіть назву скіла. Почніть з найближчої
мети. Якщо запит стосується лише аналізу, завершіть роботу звітом.

| Завдання | З чого почати | Що перевірити |
|---|---|---|
| Додати функцію або виправити відому помилку | [`go-code`](skills/go-code/SKILL.md) | Нову поведінку й регресійні тести |
| Спростити код | [`go-code-refactor`](skills/go-code-refactor/SKILL.md) | Чи збереглася поведінка |
| Знайти причину збою, витоку чи сповільнення | [`go-troubleshooting`](skills/go-troubleshooting/SKILL.md) | Як відтворити проблему та що її спричинило |
| Перевірити зміни | [`go-code-review`](skills/go-code-review/SKILL.md) | Докази для кожного зауваження |
| Усунути зауваження після рев’ю | `go-code` або `go-code-refactor` | Чи усунено кожну з проблем |
| Оптимізувати відоме вузьке місце | `go-code` + [`go-performance`](skills/go-performance/SKILL.md) | Коректність і заміри до та після змін |
| Оновити залежності, `go.mod`, `go.sum` чи `go.work` | `go-code` + [`go-packages`](skills/go-packages/SKILL.md) | Які версії залежностей вибрано |
| Оновити `AGENTS.md` чи `CLAUDE.md` | [`go-project-instructions`](skills/go-project-instructions/SKILL.md) | Чи відповідають команди структурі модулів і CI |
| Провести аудит безпеки коду | [`go-security`](skills/go-security/SKILL.md) | [Межі й повноту аудиту](#аудит-безпеки) |
| Звірити надані докази з вимогами | [`go-compliance-review`](skills/go-compliance-review/SKILL.md) | Звіт про відповідність, зміни або JSON. Без правок, сканування й додаткових агентів. |

**«Знайди й усунь витік горутин».** Відтворіть проблему за допомогою `go-troubleshooting`.
Якщо горутина ігнорує скасування, перейдіть до `go-code` разом із `go-concurrency`,
`go-context` і `go-testing`. Після виправлення повторіть той самий сценарій.

**«Зроби рев’ю та виправ зауваження».** Спершу завершіть рев’ю. Для зміни поведінки
використайте `go-code`, для спрощення зі збереженням поведінки — `go-code-refactor`.

<details>
<summary><strong>Усі 26 скілів за темами</strong></summary>

| Тема | Скіли |
|---|---|
| Щоденні завдання | [`go-code`](skills/go-code/SKILL.md) · [`go-code-refactor`](skills/go-code-refactor/SKILL.md) · [`go-code-review`](skills/go-code-review/SKILL.md) · [`go-troubleshooting`](skills/go-troubleshooting/SKILL.md) |
| Ідіоми Go | [`go-style-core`](skills/go-style-core/SKILL.md) · [`go-naming`](skills/go-naming/SKILL.md) · [`go-error-handling`](skills/go-error-handling/SKILL.md) · [`go-defensive`](skills/go-defensive/SKILL.md) |
| Проєктування API | [`go-functions`](skills/go-functions/SKILL.md) · [`go-interfaces`](skills/go-interfaces/SKILL.md) · [`go-generics`](skills/go-generics/SKILL.md) · [`go-data-structures`](skills/go-data-structures/SKILL.md) |
| Сервіси | [`go-http`](skills/go-http/SKILL.md) · [`go-database`](skills/go-database/SKILL.md) · [`go-logging`](skills/go-logging/SKILL.md) · [`go-resilience`](skills/go-resilience/SKILL.md) |
| Конкурентність і швидкодія | [`go-concurrency`](skills/go-concurrency/SKILL.md) · [`go-context`](skills/go-context/SKILL.md) · [`go-performance`](skills/go-performance/SKILL.md) |
| Тестування й безпека | [`go-testing`](skills/go-testing/SKILL.md) · [`go-linting`](skills/go-linting/SKILL.md) · [`go-security`](skills/go-security/SKILL.md) · [`go-compliance-review`](skills/go-compliance-review/SKILL.md) |
| Підтримка проєкту | [`go-packages`](skills/go-packages/SKILL.md) · [`go-documentation`](skills/go-documentation/SKILL.md) · [`go-project-instructions`](skills/go-project-instructions/SKILL.md) |

</details>

## Інструкції для проєкту

Щоб агент щоразу дотримувався одного порядку роботи, скопіюйте [блок для свого агента](docs/PROJECT_INSTRUCTIONS.md)
в `AGENTS.md` чи `CLAUDE.md`. Для документованої функції на кшталт Double(n int)
в одному пакеті go-code містить правила стилю, контрактних тестів і перевірки.
Спершу прочитайте контракт. Для синхронізації або інтеграційних тестів
завантажте повний go-testing. Якщо виявили HTTP-обробник клієнтських даних,
до правки завантажте go-http і go-security. За сумнівів щодо меж чи наявності
правил завантажте go-style-core і всі [потрібні скіли](skills/go-code/SKILL.md#route-before-the-first-edit).
Для рефакторингу зі збереженням поведінки використовуйте go-code-refactor.

<details>
<summary><strong>Хуки</strong> · Що відбувається до та після редагування</summary>

- **До редагування.** Claude Code й адаптер OpenCode можуть призупинити зміну файлу `.go`,
  доки агент не завантажить потрібні скіли. Claude Code повторює перевірку після
  автоматичного стиснення контексту. Правки через оболонку оминають цю перевірку.
  Під час першого запуску допоміжна програма компілюється в кеші користувача. Без `go` у `PATH` блокування не працює.
- **Після редагування.** Хук перевіряє форматування через `gofmt`, шукає необмежене
  споживання ресурсів через `check-bounds.sh` і запускає `go vet`, `go fix -diff`,
  `go test -short` та `golangci-lint`, якщо вони доступні. Хук показує пропозиції
  `go fix` без зміни файлів. Якщо проєкт підключає плагіни через `custom:`, хук
  використовує [вбудовану конфігурацію](skills/go-linting/assets/golangci.yml).
- **У Git.** Хук повідомляє, якщо відносно `HEAD` цикломатична складність функції
  перевищила 10 або зросла ще більше. Це попередження не впливає на результат перевірки.

Докладніше про [перевірку налаштувань Codex, Cursor, VS Code і Antigravity](docs/HOST_PLUGINS.md).

</details>

<details>
<summary><strong>Налаштування</strong> · Керування перевірками й обсягом змін</summary>

Команда `/go-code ultra <завдання>` допомагає обмежити зміни явно вказаними вимогами.
Щоб повернутися до звичайного режиму, вкажіть `full mode`, а щоб послабити обмеження — `lite mode`.
[Режим](skills/go-code/references/INTENSITY.md) діє до кінця сесії або до наступного перемикання.

| Змінна середовища | Дія |
|---|---|
| `GOLANG_SKILLS_LADDER` | Задає початковий режим `lite`, `full` (типово), `ultra` або `off` |
| `GOLANG_SKILLS_ROUTING_GATE=off` | Дозволяє редагування до завантаження скілів |
| `GOLANG_SKILLS_EDIT_TESTS=off` | Вимикає тести пакета |
| `GOLANG_SKILLS_EDIT_LINT=off` | Вимикає `golangci-lint` |
| `GOLANG_SKILLS_EDIT_BOUNDS=off` | Вимикає `check-bounds.sh` |
| `GOLANG_SKILLS_EDIT_COMPLEXITY` | Задає поріг складності або вимикає перевірку через `off` |
| `GOLANG_SKILLS_OWNERSHIP=off` | Прибирає додаткову підказку для рефакторингу у Fable 5.2 та Mythos 5.2 |
| `GOLANG_SKILLS_USAGE_LOG=off` | Вимикає локальний журнал |

</details>

<details>
<summary><strong>Локальний журнал</strong> · Які скіли й перевірки спрацювали</summary>

Хуки записують завантаження скілів, заблоковані правки, результати перевірок і назви правил лінтера в
`usage.jsonl`. Кожен запис містить час, версію плагіна й ідентифікатор сесії.
Журнал зберігається локально, не містить шляхів, запитів чи коду й оновлюється після досягнення 4 МБ.

Ця команда показує статистику сесій Claude Code за тиждень. Запустіть її з кореня плагіна.

```bash
bash hooks/go-hook-helper.sh stats --days 7
```

`stats` шукає журнали в `~/.claude/plugins/data/golang-skills-*/` або у відповідному каталозі
`CLAUDE_CONFIG_DIR`. Для інших клієнтів вкажіть шлях до `usage.jsonl` після `stats`.
Якщо плагін не має каталогу даних, хуки використовують `$TMPDIR/golang-skills-hooks/`.
Додайте `--json`, щоб отримати окремий об’єкт для кожного журналу.

</details>

## Аудит безпеки

Явно попросіть про **аудит без змін у коді** та вкажіть, що перевірити — зміни, пакет або модуль.

> Проведи аудит безпеки змін відносно `main` у режимі `quick`. Вкажи, що вдалося
> перевірити й що довелося пропустити. Залиш код без змін.

| Режим | Що охоплює | Голосів на одну знахідку |
|---|---|---|
| `quick` | Найризикованіші точки входу в змінах або пакеті | 1 голос |
| `full` (типово) | Усі доречні категорії проблем і журнал перевірок | 1 голос |
| `deep` | Повний аудит, варіанти збірки й аналіз викликів у зворотному напрямку | 3 голоси |

Почніть з одного пакета. [Режим deep](skills/go-security/references/AUDIT.md#modes-and-budgets)
може потребувати до 72 завдань для перевірки знахідок. Перегляньте `completion` і `coverage`
разом із `result`, щоб оцінити повноту звіту. **Виправлення потребують окремого запиту**,
наприклад «Виправ лише F1 і F3 зі звіту».

<details>
<summary><strong>Процедура аудиту</strong> · Перевірка знахідок, історія та виправлення</summary>

Плагін Claude Code залучає [спеціалізованих агентів](skills/go-security/references/ORCHESTRATION.md),
які складають карту точок входу, аналізують бізнес-логіку й залежності, звіряють
твердження з [доказами](skills/go-security/references/VALIDATION.md) і перевіряють звіт.
Інші клієнти виконують [ті самі кроки в одному контексті](skills/go-security/references/ORCHESTRATION.md#one-context).

Звіт містить шлях до каталогу аудиту за межами перевіреного проєкту, зазвичай у
`${XDG_STATE_HOME:-~/.local/state}/golang-skills/security-audit/`. Вкажіть цей
каталог у `STORE`, шлях до проєкту в `TARGET`, а каталог попереднього аудиту в `PREVIOUS`.
З кореня цього репозиторію можна переглянути охоплення, незавершені завдання й відмінності між звітами.

```bash
audit=skills/go-security/scripts/audit-store.sh
bash "$audit" status --store "$STORE"
bash "$audit" resume --store "$STORE" --target "$TARGET"
bash "$audit" diff --store "$STORE" --baseline "$PREVIOUS/baseline.jsonl"
```

Для [виправлень за запитом](skills/go-security/references/REMEDIATION.md) агент спершу
відтворює проблему тестом в ізольованій копії, усуває причину й перевіряє,
чи можна досі відтворити проблему.

</details>

## Оновлення

Оновлюйте скіли тим самим способом і в тому самому каталозі, а потім відкрийте нову сесію.

| Спосіб встановлення | Як оновити |
|---|---|
| npx або Bun | `npx skills update -p` для проєкту або `npx skills update -g` для користувача. З Bun замініть `npx` на `bunx`. |
| Claude Code | `claude plugin marketplace update golang-skills`, потім `claude plugin update golang-skills@golang-skills`. Звірте версію через `claude plugin list`. |
| Codex | `codex plugin marketplace upgrade golang-skills`, потім `codex plugin add golang-skills@golang-skills`. Перегляньте змінені хуки через `/hooks`. |
| VS Code + Copilot | Виконайте `Chat: Update Plugins` для плагіна з Git. |
| Cursor | Оновіть плагін у **Customize**. |
| Antigravity CLI | Ще раз виконайте `agy plugin install https://github.com/h0rn3t/golang-skills`. |
| Вручну або через адаптер OpenCode | Оновіть локальний репозиторій. Збережіть власні правки й замініть лише каталоги скілів із цього набору. |

<details>
<summary><strong>Як перевірити локальні зміни перед повторним встановленням</strong></summary>

З кореня цього репозиторію порівняйте скіли з копією в `~/.agents/skills` або вкажіть
інший каталог через `-installed DIR`. Команда лише читає файли.

```bash
go -C evals run ./cmd/skilldrift
```

Скомпільована утиліта повертає `0` за повного збігу, `1` за наявності відмінностей і `2`
у разі помилки. Збережіть власні зміни й повторіть команду встановлення, щоб додати нові скіли.

</details>

## Бенчмарки

**OpenCode 2.6.4 і Claude Code 2.1.353 із хуками** · 2026-12-21 · Дванадцять
завдань із написання коду, три запуски на групу з Go 1.27. Група `skill` мала
скіли й плагін із хуками. Група `no-skill` не мала ані скілів, ані плагіна.
В OpenCode плагін потребує `-opencode-hooks`. Haiku 5.5 працювала з рівнем зусиль `medium`.
Групи `skill` для Muse Ember 1.1 і Haiku 5.5 працювали на коміті `a7149f4`,
який зберігає контрактні тести моделі в диффі.

| Модель | Агент | Група | Додано рядків коду | Запуски без зауважень лінтера | Пройдено прихованих тестів | Запуски, у яких модель завантажила скіл | Запуски, у яких тести моделі пройшли | Кроків моделі за запуск |
|---|---|---|---:|---:|---:|---:|---:|---:|
| DeepSeek V4.1 Flash | OpenCode | no-skill | 69.5 | 23/36 | 36/36 | 0/36 | 0/36 | 5.7 |
| DeepSeek V4.1 Flash | OpenCode | skill | 56.4 | 31/36 | 36/36 | 35/36 | 30/36 | 11.4 |
| Muse Ember 1.1 | OpenCode | no-skill | 87.7 | 24/36 | 36/36 | 0/36 | 0/36 | 15.2 |
| Muse Ember 1.1 | OpenCode | skill | 58.0 | 33/36 | 36/36 | 36/36 | 35/36 | 28.5 |
| Haiku 5.5 | Claude Code | no-skill | 73.9 | 23/36 | 36/36 | 0/36 | 0/36 | 5.1 |
| Haiku 5.5 | Claude Code | skill | 49.9 | 33/36 | 36/36 | 36/36 | 36/36 | 8.3 |

Без хуків DeepSeek V4.1 Flash завантажила скіл лише в 3 із 36 запусків.
Тоді вона додавала в середньому 73.0 рядка, а без зауважень лінтера були 25 із 36 запусків.

У порівнянні DeepSeek з хуками нових зауважень лінтера не було у 26/36 запусків без
скілів і 34/36 зі скілами. В обох групах було по 36 зауважень, з яких 18
припадали на незмінений старий код. Один запуск `fetch` із хуками додав 17.
Кількість розгалужень зросла в середньому на 12 і 10 відповідно.

### Рефакторинг

**Claude Code 2.1.354 і OpenCode 2.6.4** · 2026-12-22 · Sonnet 5.6 працювала з рівнем
зусиль `low` без Bash. DeepSeek V4.1 Flash працювала зі стандартним рівнем зусиль,
з `-opencode-hooks` і shell. Кожна група виконала 5 завдань із рефакторингу
по одному разу, зі скілами версії 1.73.0.
Один запуск на завдання дає лише орієнтовний результат: малі відмінності можуть бути шумом.

| Модель | Агент | Група | Середня зміна рядків коду | Запуски без росту коду | Пройдено прихованих тестів | Зауважень лінтера за запуск (було 6.8) | Додано тест-кейсів у середньому | Кроків моделі за запуск | USD/запуск |
|---|---|---|---:|---:|---:|---:|---:|---:|---:|
| Sonnet 5.6 | Claude Code | no-skill | -7.4 | 4/5 | 5/5 | 0.6 | 0 | 4.0 | 0.45 |
| Sonnet 5.6 | Claude Code | skill | -18.2 | 5/5 | 5/5 | 0.2 | 8.6 | 4.8 | 0.63 |
| DeepSeek V4.1 Flash | OpenCode | no-skill | -8.2 | 4/5 | 5/5 | 0.6 | 0 | 5.0 | — |
| DeepSeek V4.1 Flash | OpenCode | skill | -16.8 | 5/5 | 5/5 | 0.2 | 15.4 | 17.0 | — |


<details>
<summary><strong>Локальне порівняння</strong> · За бажанням, використовує платні сесії моделей</summary>

Запускайте з кореня цього репозиторію. Команди використовують поточну локальну версію
й зберігають звіти в тимчасовому каталозі.

```bash
cd evals
out=$(mktemp -d)
go run ./cmd/abrun -corpus implement -arms no-skill,baseline -n 2 -j 3 \
  -effort medium -model claude-sonnet-5-6 -out "$out/implement.json"
go run ./cmd/evalrun -set all -kind all -model claude-sonnet-5-6 -out "$out/evals.json"
go run ./cmd/evalrun -set all -kind quality -no-skill -model claude-sonnet-5-6 -out "$out/control.json"
go run ./cmd/abrun -corpus refactor -runner grok -model grok-4.7 \
  -effort medium -arms no-skill,baseline -n 2 -j 3 -out "$out/refactor.json"
go run ./cmd/abrun -corpus implement -runner opencode \
  -model opencode-go/deepseek-v4.1-flash -opencode-hooks \
  -tasks account,catalog,feed,fetch,gateway,ledger,lintfix,pool,profile,purge,roster,signup \
  -arms no-skill,baseline -n 3 -j 4 -out "$out/ab.json"
```

Щоб охопити всі 26 завдань на реалізацію, приберіть `-tasks` з команди OpenCode.
Додайте `-mutants 8 -race-tests`, щоб перевірити тести моделі на щонайбільше
восьми внесених дефектах і запустити тести моделі та приховані тести з детектором
гонок. Параметр `-prove-tests` запускає збережені тести на початковому коді.
Для [оцінювання внеску однієї навички](docs/MAINTAINER_GUIDE.md#compare-skill-bodies)
використовуйте `-arms baseline,without-go-testing`.
Ці додаткові перевірки не входили до наведеного порівняння.

</details>

## Структура проєкту

У [`skills/`](skills/) є **26 модульних скілів**, **108 довідкових файлів**,
**13 вбудованих скриптів** і **7 шаблонів-ассетів**.

| Каталог | Вміст |
|---|---|
| [`hooks/`](hooks/) · [`rules/`](rules/) · [`agents/`](agents/) | Інтеграції з клієнтами й агенти Claude Code |
| [`evals/`](evals/) · [`plugin-evals/`](plugin-evals/README.md) | Структурні тести, приклади завдань і порівняння моделей |
| [`docs/`](docs/) | [Відповідальність за правила](docs/RULE_OWNERSHIP.md), [створення скілів](docs/SKILL_AUTHORING_TEMPLATE.md) і [випуски](docs/RELEASE_CHECKLIST.md) |
| [`source/`](source/) | Ліцензовані копії першоджерел |

### Вбудовані скрипти

**13 скриптів автоматизують** перевірки, зокрема пошук відсутніх коментарів до коду
й порівняння бенчмарків. Параметр `--help` показує довідку, а `--json` надає
[структуровані результати](docs/SCRIPT_JSON_CONTRACTS.md).

### Перевірка

Запустіть перевірки з кореня репозиторію. `TestStructure` перевіряє кожен `SKILL.md`.

```bash
(cd evals && go test -count=1 -race -shuffle=on ./...)
(cd hooks/helper && go test -count=1 -race -shuffle=on ./...)
bash -n hooks/*.sh
golangci-lint config verify --config skills/go-linting/assets/golangci.yml
```

[Набір для оцінювання](docs/EVALUATION.md) містить **170 eval’ів на тригери** й
**142 eval’и на якість**. Запуски моделей необов’язкові й витрачають токени. Зберігайте звіти поза репозиторієм.

## Ліцензія

Власні матеріали проєкту поширюються за ліцензією [Apache-2.0](LICENSE). Настанови спираються на
[Effective Go](https://go.dev/doc/effective_go),
[Google Go Style Guide](https://google.github.io/styleguide/go/),
[Uber Go Style Guide](https://github.com/uber-go/guide/blob/master/style.md) і
[Go Code Review Comments](https://github.com/golang/go/wiki/CodeReviewComments).
Авторів і ліцензії вказано в [переліку сторонніх матеріалів](THIRD_PARTY_NOTICES.md).
