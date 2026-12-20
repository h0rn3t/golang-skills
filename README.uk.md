<h1 align="center">Agent Skills для Go</h1>

<p align="center">
  <strong>26 <a href="https://agentskills.io/">скілів</a>, що допомагають агенту писати, налагоджувати й перевіряти код на Go.</strong><br>
  Claude Code · Codex · Cursor · GitHub Copilot · OpenCode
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
або правила редактора, виберіть плагін. Плагіни Claude Code, Codex і Cursor уже містять скіли.

| Варіант | Як агент добирає скіли | Автоматичні перевірки після змін у Go |
|---|---|---|
| Лише скіли | За запитом чи інструкціями проєкту | Немає |
| Плагін Claude Code | Вимагає завантажити потрібні скіли до редагування | `Edit`, `Write`, `MultiEdit` |
| Плагін Codex | Підказує скіли на початку сесії та під час запиту | `apply_patch` після схвалення хуків |
| Плагін Cursor | Завжди застосовує правило добору скілів для Go | Немає |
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
промпту, а результати перевірок — до відповіді інструмента. В OpenCode немає події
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
| Звірити надані докази з вимогами | [`go-security-audit`](skills/go-security-audit/SKILL.md) | Звіт про відповідність, зміни або JSON. Без правок, сканування й додаткових агентів. |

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
| Тестування й безпека | [`go-testing`](skills/go-testing/SKILL.md) · [`go-linting`](skills/go-linting/SKILL.md) · [`go-security`](skills/go-security/SKILL.md) · [`go-security-audit`](skills/go-security-audit/SKILL.md) |
| Підтримка проєкту | [`go-packages`](skills/go-packages/SKILL.md) · [`go-documentation`](skills/go-documentation/SKILL.md) · [`go-project-instructions`](skills/go-project-instructions/SKILL.md) |

</details>

## Інструкції для проєкту

Щоб агент щоразу дотримувався одного порядку роботи, скопіюйте [блок для свого агента](docs/PROJECT_INSTRUCTIONS.md)
в `AGENTS.md` чи `CLAUDE.md`. Спочатку агент завантажить `go-code` або
`go-code-refactor`, потім `go-style-core` і добере
[тематичні скіли](skills/go-code/SKILL.md#route-before-the-first-edit) для конкретної зміни.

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

Докладніше про [перевірку налаштувань Codex і Cursor](docs/HOST_PLUGINS.md).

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
| Cursor | Оновіть плагін у **Customize**. |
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

На 15 завданнях із написання коду всі три моделі Claude пройшли перевірку лінтером
без зауважень у **93% запусків із плагіном** проти 53–67% без нього. Приховані тести
пройшли у 97–100% запусків в обох групах. Сесії з плагіном коштували приблизно у 2–7 разів більше.

**Без плагіна → з плагіном** · Claude Code 2.1.311 · Плагін 1.45.0 · 2026-10-27

| Показник | Haiku 5.5 | Sonnet 5.5 | Opus 5.5 |
|---|---:|---:|---:|
| Без зауважень лінтера | 66.7% → 93.3% | 53.3% → 93.3% | 60.0% → 93.3% |
| Додано рядків на реалізацію | 66.3 → 42.7 | 60.6 → 41.5 | 67.2 → 46.1 |
| Видалено рядків за рефакторинг | 2.4 → 16.9 | 10.4 → 18.5 | 9.4 → 19.7 |
| Виявлено закладених помилок | 92.3% → 94.1% | 90.0% → 96.8% | 93.2% → 95.5% |

Це історичні результати на власних прикладах проєкту. Кожен приклад виконували
двічі в кожній групі. Невеликі відмінності можуть бути випадковими.

<details>
<summary><strong>Claude Code</strong> · Усі результати, вартість і критерії оцінювання</summary>

`abrun` запускав однакові запити в ізольованих Go-модулях. У групі `baseline`
працював плагін із хуками. У групі `no-skill` не було ані плагіна, ані інструмента
`Skill`. Сесії запускали через `claude -p --restricted` із рівнем зусиль `medium`.
Виняток — `low` для завдань Opus на швидкодію. Лише для завдань на швидкодію
дозволяли `-shell go`. Вартість взято з `total_cost_usd`. Запуски з помилками CLI виключено.

| Модель | Завдання | Результат | Без зауважень лінтера | USD за запуск |
|---|---|---:|---:|---:|
| Haiku 5.5 | implement | 100.0% → 96.7% | 66.7% → 93.3% | 0.0045 → 0.0301 |
| Haiku 5.5 | refactor | 100.0% → 100.0% | 60.0% → 80.0% | 0.0039 → 0.0171 |
| Haiku 5.5 | review | 92.3% → 94.1% | — | 0.0058 → 0.0141 |
| Haiku 5.5 | perf | 66.7% → 82.4% | — | 0.01 → 0.0438 |
| Haiku 5.5 | quality evals | 57.3% → 70.7% | — | 0.002 → 0.0085 |
| Haiku 5.5 | trigger evals | — → 61.8% | — | — |
| Sonnet 5.5 | implement | 100.0% → 100.0% | 53.3% → 93.3% | 0.0478 → 0.2355 |
| Sonnet 5.5 | refactor | 100.0% → 100.0% | 40.0% → 80.0% | 0.0456 → 0.1977 |
| Sonnet 5.5 | review | 90.0% → 96.8% | — | 0.0705 → 0.1836 |
| Sonnet 5.5 | perf | 88.9% → 100.0% | — | 0.0785 → 0.4048 |
| Sonnet 5.5 | quality evals | 62.7% → 74.7% | — | 0.0226 → 0.1294 |
| Sonnet 5.5 | trigger evals | — → 76.4% | — | — |
| Opus 5.5 | implement | 96.7% → 100.0% | 60.0% → 93.3% | 0.1084 → 0.6364 |
| Opus 5.5 | refactor | 100.0% → 100.0% | 80.0% → 80.0% | 0.0976 → 0.4331 |
| Opus 5.5 | review | 93.2% → 95.5% | — | 0.1546 → 0.3525 |
| Opus 5.5 | perf | 83.3% → 88.9% | — | 0.1619 → 0.7344 |
| Opus 5.5 | quality evals | 68.0% → 78.7% | — | 0.0652 → 0.2599 |
| Opus 5.5 | trigger evals | — → 74.5% | — | — |

- **implement (15)** і **refactor (5)** оцінювали прихованими тестами для нового коду
  та перевірками збереження поведінки. Рядки тестів не враховували.
- **review (11)** враховував закладені помилки, для яких агент назвав файл і рядок.
- **perf (9)** вимагав виміряного прискорення зі збереженням поведінки або обґрунтованої
  відмови від зміни коду.
- **trigger (110)** перевіряв вибір скілів. Для **quality (75)** окрема сесія Claude
  мала підтвердити виконання кожної вимоги. Кожен сценарій виконували один раз на групу.

</details>

<details>
<summary><strong>Grok Build та OpenCode</strong> · Рефакторинг і написання коду</summary>

**Grok Build** · 2026-10-27 · П’ять завдань із рефакторингу, два запуски на групу,
версія 1.45.0 без хуків. Grok видаляв у середньому **1.4 → 14.1 рядка**
зі збереженням поведінки. У кожному запуску зі скілами модель повністю читала `SKILL.md`.

| Модель | Завдання | Пройдено тестів | Без зауважень лінтера | USD за запуск |
|---|---|---:|---:|---:|
| Grok 4.7 | refactor | 100.0% → 100.0% | 60.0% → 70.0% | 0.1548 → 0.9430 |

**OpenCode 2.1.1** · 2026-10-24 · Дванадцять завдань із написання коду, три запуски
на групу з Go 1.27 і `--standalone`. Обидві моделі пройшли приховані тести в усіх
36 запусках у кожній групі. Ці заміри показують вплив доступності скілів.
Встановити, які саме скіли викликала модель, за ними неможливо.

| Модель | Додано рядків | Без зауважень лінтера | USD за запуск |
|---|---:|---:|---:|
| DeepSeek V4.1 Flash | 77.5 → 58.2 | 23/36 → 32/36 | 0.0068 → 0.0136 |
| Muse Spark 1.3 | 76.0 → 52.7 | 21/36 → 29/36 | 0.0034 → 0.0075 |

</details>

<details>
<summary><strong>Локальне порівняння</strong> · За бажанням, використовує платні сесії моделей</summary>

Запускайте з кореня цього репозиторію. Команди використовують поточну локальну версію
й зберігають звіти в тимчасовому каталозі. Від часу цих замірів набір завдань збільшився.

```bash
cd evals
out=$(mktemp -d)
go run ./cmd/abrun -corpus implement -arms no-skill,baseline -n 2 -j 3 \
  -effort medium -model claude-sonnet-5-5 -out "$out/implement.json"
go run ./cmd/evalrun -set all -kind all -model claude-sonnet-5-5 -out "$out/evals.json"
go run ./cmd/evalrun -set all -kind quality -no-skill -model claude-sonnet-5-5 -out "$out/control.json"
go run ./cmd/abrun -corpus refactor -runner grok -model grok-4.7 \
  -effort medium -arms no-skill,baseline -n 2 -j 3 -out "$out/refactor.json"
go run ./cmd/abrun -corpus implement -runner opencode \
  -model opencode-go/muse-spark-1.3-contributor \
  -arms baseline,no-skill -n 3 -j 4 -out "$out/ab.json"
```

</details>

## Структура проєкту

У [`skills/`](skills/) є **26 модульних скілів**, **106 довідкових файлів**,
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
