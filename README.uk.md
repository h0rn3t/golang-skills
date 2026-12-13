# Agent Skills для Go

**Українська** | [English](README.md)

Набір [Agent Skills](https://agentskills.io/) для ідіоматичного та
production-ready коду на Go 1.27. Пакет містить **26 модульних скілів**,
**96 довідкових файлів**, **13 вбудованих скриптів** і **7 шаблонів-ассетів**.
Плагін Claude Code також містить агента `go-verify`, read-only агентів
безпеки для глибокого аудиту (mapper, auditor, validator, attack-path,
business-logic, supply-chain і judge), двох opt-in агентів, що тестують і
виправляють дозволені вами знахідки, та хуки маршрутизації й перевірки після
редагування.

Настанови походять із [Google Go Style Guide](https://google.github.io/styleguide/go/),
[Effective Go](https://go.dev/doc/effective_go), [Uber Go Style Guide](https://github.com/uber-go/guide/blob/master/style.md)
і [Go Wiki CodeReviewComments](https://github.com/golang/go/wiki/CodeReviewComments).

## Скіли

Пакет охоплює маршрутизацію, рефакторинг, рев'ю, HTTP, бази даних,
безпеку, стійкість, діагностику, стиль, імена, помилки, тестування,
конкурентність, generics, логування, документацію, продуктивність і структуру
пакетів. Актуальні назви — це директорії `skills/go-*/`.

### Вибір скіла

Почніть із найближчої мети користувача. Підключайте наступні скіли, коли дійдете до відповідного етапу.

| Запит | З чого почати | Наступний крок |
|---|---|---|
| Реалізувати функцію або виправити відомий дефект | `go-code` | Вибрати скіли за [таблицею](skills/go-code/SKILL.md#route-before-the-first-edit) |
| Спростити код зі збереженням поведінки | `go-code-refactor` | Зіставити поведінку до і після змін |
| Пояснити збій, витік чи незрозуміле уповільнення | `go-troubleshooting` | Підтвердити причину перед виправленням |
| Оптимізувати відоме вузьке місце | `go-code` з `go-performance` | Перевірити коректність і виміряти результат |
| Перевірити зміни | `go-code-review` | Описати підтверджені проблеми |
| Усунути вже відомі зауваження | `go-code` або `go-code-refactor` | Повторно перевірити кожне зауваження |
| Оновити залежності чи лише `go.mod`, `go.sum` або `go.work` | `go-code` з `go-packages` | Перевірити вибір залежностей |
| Звірити надані вимоги й докази, порівняти звіти або отримати JSON | [`go-security-audit`](skills/go-security-audit/SKILL.md) | Лише за явним запитом, без агентів і сканування |
| Провести поглиблений аудит безпеки | `go-security` | Виконати процедуру аудиту нижче |
| Оновити інструкції проєкту | `go-project-instructions` | Звірити команди з CI |

Для запиту «знайди й усунь витік» спочатку підтвердьте причину. Якщо горутина
ігнорує скасування, перейдіть до `go-code` з `go-concurrency`, `go-context`
і `go-testing`. Відтворіть витік і повторіть перевірку після виправлення.
Для «зроби рев’ю й виправ» завершіть рев’ю, усуньте підтверджені проблеми
та перевірте їх повторно. Якщо запит лише на аналіз, завершіть звітом.

[`go-project-instructions`](skills/go-project-instructions/SKILL.md) звіряє
`AGENTS.md` і `CLAUDE.md` зі структурою Go-модулів, командами збірки та CI.
Приклад запиту «Оптимізуй обидва файли для цього Go-проєкту. Звір команди
з CI та об’єднай спільні правила в AGENTS.md. У CLAUDE.md залиш лише
імпорт і специфічні для Claude інструкції».

Для глибокого security-аудиту замість рев'ю попросіть його явно, наприклад
«Run a deep security audit of this Go module with the security agents.
Read-only.» Сесія Claude Code координує аудит за
[`AUDIT.md`](skills/go-security/references/AUDIT.md) зі скіла `go-security`
з агентами, які називає
[`ORCHESTRATION.md`](skills/go-security/references/ORCHESTRATION.md):
`go-security-mapper` будує карту застосунку, окремий контекст перевіряє цю
карту на пропущені точки входу, воркери `go-security-auditor` шукають по
одному сімейству й повертають кандидатів без статусу
(`go-business-logic-auditor` бере бізнес-інваріанти,
`go-supply-chain-auditor` — довіру збірки до залежностей, CI й образів), а
`go-security-validator` віддає кожен голос із позиції, що твердження хибне.
Координатор вирішує долю кожного кандидата за
[`VALIDATION.md`](skills/go-security/references/VALIDATION.md); після dedup
`go-security-attack-path` шукає знахідки, які разом перетинають межу, якої
жодна не перетинає сама. Записи запуску лишаються поза перевірюваним
деревом через `audit-store.sh`, пізніший аудит можна порівняти з попереднім
за fingerprint знахідки, а звіт подає `result` і `completion` разом з усіма
перевірками, які не запускалися; далі `go-security-judge` звіряє звіт із
записами запуску й просить подивитися ще раз там, де твердження не має
доказів. Інші хости виконують ті самі references в одному контексті.

### Як запустити security-аудит

Встановіть плагін ([Встановлення](#встановлення)), відкрийте Claude Code у
модулі й назвіть у запиті scope і режим. Режим задає бюджет з
[`AUDIT.md`](skills/go-security/references/AUDIT.md#modes-and-budgets); без
нього аудит іде в `full`.

| Режим | Попросіть, наприклад | Що запускається |
|---|---|---|
| `quick` | «Run a quick security audit of the diff against main. Read-only.» | лише високоризикові точки входу, 1 голос на кандидата |
| `full` | «Run a full security audit of ./internal/api with the security agents. Read-only.» | усі застосовні сімейства, coverage ledger, 1 голос на кандидата |
| `deep` | «Run a security audit of this module in deep mode with the security agents; cast one vote per candidate on a different model. Read-only.» | `full` плюс варіанти збірки й зворотне трасування, 3 голоси на кандидата |

`deep` запускає найбільше агентів (до 72 задач валідації), здебільшого на
Opus; почніть із `quick` або `full` на одному пакеті, а не на всьому модулі.
Звіт починається з `result`, `completion`, `mode`, `execution` (моделі, що
працювали, і `multi-model`, коли голоси за одного кандидата дали різні
моделі) та `coverage`.

Сховище запуску лежить у
`${XDG_STATE_HOME:-~/.local/state}/golang-skills/security-audit/`, ніколи не
в перевірюваному дереві, і звіт називає його шлях. Звірте звіт зі сховищем,
продовжте перерваний запуск або порівняйте з попереднім аудитом (скрипт
лежить у `skills/go-security/scripts/` плагіна):

```bash
bash audit-store.sh status --store <store>              # coverage і completion
bash audit-store.sh resume --store <store> --target .   # що ще відкрито
bash audit-store.sh diff --store <store> --baseline <old-store>/baseline.jsonl
```

Аудит не змінює жодного файлу, і запит на аудит не є запитом на
виправлення. Щоб виправити знахідки, попросіть про це окремо й назвіть їх,
наприклад «Fix findings F1 and F3 from the audit.» Тоді
[`REMEDIATION.md`](skills/go-security/references/REMEDIATION.md) запускає
власний workflow: `go-security-test-engineer` пише тест, що показує ефект,
в ізольованій копії, `go-security-remediator` виправляє root cause і його
variants через `go-code`, не чіпаючи контрактів і сусіднього коду, а
валідатор, який не бачив міркувань remediator, перевіряє, чи ефект досі
досяжний.

## Вбудовані скрипти

**13 скриптів автоматизують** типові перевірки. Вони підтримують `--help`,
структурований вивід `--json` і задокументовані коди завершення; аналітичні
скрипти також мають `--limit`, а скрипти, що пишуть файли, вимагають `--force`.

Плагін містить `agents/go-verify.md`, агентів безпеки поруч із ним у `agents/`, хуки в `hooks/` і маніфести в
`.claude-plugin/`. У Go-проєкті хуки виводять драбину стриманості на старті
сесії та в кожного сабагента, крім `go-verify`, read-only агентів безпеки (test engineer і remediator пишуть Go, тож отримують драбину й лишаються під routing gate) і хостових Explore,
claude-code-guide та statusline-setup; `/go-code ultra <задача>` або `lite mode`
змінює її рівень до кінця сесії, `GOLANG_SKILLS_LADDER=lite|ultra` задає
рівень на старті сесії, а `off` вимикає її. Коли Claude Fable 5.2 або Mythos 5.2
завантажує `go-code-refactor`, хук маршрутизації додає речення про власника коду
з гайда Anthropic щодо промптів для Fable 5.2, щоб модель об'єднувала
дубльований код, а не дописувала поруч; `GOLANG_SKILLS_OWNERSHIP=off` вимикає це.

## Встановлення

### npx skills

З кореня виконайте `rtk go -C evals run ./cmd/skilldrift` для порівняння з `~/.agents/skills` або вкажіть `-installed DIR`. Команда лише читає файли. Перевірте різницю й збережіть локальні зміни перед повторним встановленням у тій самій області командою нижче. Звірте версію ще раз. Зібрана програма повертає 0 за збігу, 1 за розбіжності й 2 за помилки.

```bash
npx skills add h0rn3t/golang-skills --all
```

### bun

`bunx` запускає той самий CLI без встановлення, або встановіть його один раз
глобально (`bun add -g skills` додає `skills` у `PATH`):

```bash
# запустити без встановлення
bunx skills add h0rn3t/golang-skills --all

# або встановити CLI один раз і користуватися ним
bun add -g skills
skills add h0rn3t/golang-skills --all
```

Оновлення працює так само: `bunx skills update` (додайте `-g` для глобальної
області).

### Codex, Copilot і Cursor

Той самий CLI встановлює скіли в кожен агент, який виявить; назвіть цілі
прапорцем `-a`, якщо встановлено кілька. Усі три читають проєктну директорію
`.agents/skills/`, а `-g` встановлює для користувача:

```bash
bunx skills add h0rn3t/golang-skills --all -a codex -a github-copilot -a cursor -g
```

| Агент | `--agent` | Глобальний шлях |
| --- | --- | --- |
| Codex | `codex` | `~/.codex/skills/` |
| GitHub Copilot | `github-copilot` | `~/.copilot/skills/` |
| Cursor | `cursor` | `~/.cursor/skills/` |

Після встановлення відкрийте нову сесію агента.

### Нативні плагіни Codex і Cursor

Codex може встановити повний плагін із підказками маршрутизації та
перевірками після правок через `apply_patch`:

```bash
codex plugin marketplace add h0rn3t/golang-skills
codex plugin add golang-skills@golang-skills
```

У новій сесії Codex перегляньте й підтвердьте довіру до хуків через `/hooks`.
У Cursor імпортуйте `h0rn3t/golang-skills` через
**Customize → From GitHub Repository**, потім встановіть плагін. Cursor
отримає скіли та правило маршрутизації Go з `alwaysApply: true`.
[Інструкція для хостів](docs/HOST_PLUGINS.md) описує оновлення, локальне
встановлення, перевірку інтеграції та межі роботи хуків.

### Плагін Claude Code

```text
/plugin marketplace add h0rn3t/golang-skills
/plugin install golang-skills@golang-skills
```

### Ручне встановлення

Копіюйте повні директорії скілів разом із `references/`, `scripts/` і `assets/`:

```bash
cp -R skills/go-* ~/.claude/skills/
```

## Оновлення

### Claude Code

Оновіть знімок маркетплейсу, потім сам плагін і перезапустіть Claude Code, щоб
підхопити нову версію:

```bash
claude plugin marketplace update golang-skills
claude plugin update golang-skills@golang-skills
claude plugin list   # показує встановлену версію
```

### Codex, Copilot і Cursor

Оновіть глобальну інсталяцію і відкрийте нову сесію агента:

```bash
bunx skills update -g
```

Повторний `bunx skills add h0rn3t/golang-skills --all -g` теж працює і додає
скіли, що з'явилися після попереднього встановлення.

### Ручне встановлення

Оновіть checkout і замініть директорії скілів, а не копіюйте поверх них, щоб
видалені в апстрімі файли не залишалися:

```bash
git pull
rm -rf ~/.claude/skills/go-* && cp -R skills/go-* ~/.claude/skills/
```

Для Codex цільова директорія — `~/.codex/skills/` (глобальний шлях із таблиці вище) або `.agents/skills/` проєкту.

## Інструкції для проєкту

Скіл завантажується, коли його обирає matcher хоста або модель. Для робочого
проєкту, де кожна правка Go має починатися з router, вставте короткий блок із
[`docs/PROJECT_INSTRUCTIONS.md`](docs/PROJECT_INSTRUCTIONS.md) у його
`CLAUDE.md` або `AGENTS.md`: спершу router, потім `go-style-core` з його
карткою ідіом, потім лише ті owner-скіли, які потрібні задачі. У плагіні
Claude Code routing gate до того ж тримає кожну правку `.go` через Edit,
Write або MultiEdit, доки ці завантаження не зафіксовано, а після
автокомпакції — доки їх не зроблено знову; правку з shell
(`sed -i`, `gofmt -w`) він не тримає, а без `go` у PATH вимкнений і раз за
сесію про це повідомляє (`GOLANG_SKILLS_ROUTING_GATE=off` його вимикає). Хукам
не потрібно нічого, крім bash і Go: їхній парсер — невелика програма на
стандартній бібліотеці в `hooks/helper`, що збирається при першому запуску в
кеш-каталог користувача. Скіли, встановлені через
`npx skills` або скопійовані, хуків не мають, тож там працює лише інструкція.
Нативний плагін Codex використовує `hooks/codex.json` і адаптує `apply_patch`
до post-edit перевірки; його skill-load gate вимкнений. Нативний плагін
Cursor встановлює правило маршрутизації автоматично й не запускає хуків.

Після кожної правки `.go` post-edit хук без запиту запускає gofmt,
`check-bounds.sh` зі skill go-security (робота, розмір якої задає запит без
межі: тіло відповіді, прочитане цілком, errgroup без ліміту, горутина на
кожен запит), `go vet`, `go fix -diff`, тести пакета (`go test -short`) і
golangci-lint з конфігом репозиторію: виконується код репозиторію
(`TestMain`, `init`). Неперевірену зміну переглядайте з
`GOLANG_SKILLS_EDIT_TESTS=off` і `GOLANG_SKILLS_EDIT_LINT=off`;
`GOLANG_SKILLS_EDIT_BOUNDS=off` вимикає перевірку меж. Конфіг лінтера, що завантажує плагіни
`custom:`, хук замінює бандловим baseline. У git-репозиторії хук також
відзначає кожну функцію зміненого файлу, яку робота від HEAD підняла вище
цикломатичної складності 10 або яка зросла, вже бувши вище: це порада, а не
провалена перевірка. `GOLANG_SKILLS_EDIT_COMPLEXITY` задає поріг або `off`.

Хуки ведуть локальний журнал використання, `usage.jsonl` у каталозі даних
плагіна (`~/.claude/plugins/data/golang-skills-*/`): один рядок на кожне
завантаження скіла зі способом завантаження (інструмент Skill, читання
`SKILL.md` або slash-команда), на кожне блокування routing gate зі скілами,
які він назвав, і на кожен запуск post-edit хука зі статусом кожної перевірки
та, якщо lint упав, з лінтерами й правилами, що спрацювали. Кожен рядок має ще
час, версію плагіна та id сесії, який пов'язує його з транскриптом цієї сесії
на тій самій машині. Крім них, у журналі лише назви скілів, статуси й назви
лінтерів і правил (без шляхів до файлів, промптів чи коду), і він нікуди не
надсилається. `bash <plugin-root>/hooks/go-hook-helper.sh stats` підсумовує
його: які скіли сесії завантажують, а які ніколи, як часто й через які скіли
блокує gate і в скількох сесіях спрацював кожен лінтер. `--days N` обмежує
вікно, `--json` друкує один об'єкт на журнал. Із термінала команда шукає
журнали в каталозі конфігурації Claude Code (`CLAUDE_CONFIG_DIR`, інакше
`~/.claude`); інший хост тримає дані плагіна деінде, тож файл треба назвати:
`stats <data-dir>/usage.jsonl`. Хуки, підключені без каталогу даних плагіна,
пишуть журнал у `$TMPDIR/golang-skills-hooks/`, і він живе, доки живе
тимчасовий каталог. Журнал ротується на 4 МБ; `GOLANG_SKILLS_USAGE_LOG=off`
його вимикає.

## Перевірка

`evals/` містить структурні Go-тести, fixtures, golden-тести та опційні
раннери `evalrun`/`abrun`. У робочій ревізії від 2026-12-12 (база `46d5bcc`) є **149 eval'ів на тригери** і
**124 eval'ів на якість**; `evalrun -kind quality -ids 65,66 -n 3 -no-skill`
повторює вибрані кейси без плагіна — це контроль, з яким звіряють новий кейс;
`-go-doc` дозволяє сесіям перевірити API через `go doc`.
Результати модельних прогонів — локальні тимчасові
артефакти й не зберігаються в репозиторії. Набір також перевіряє кожен
`SKILL.md` на відповідність специфікації Agent Skills
(`TestStructure`), тож для перевірок потрібен Go, а Node.js — ні.

Основні перевірки:

```bash
(cd evals && go test -count=1 -race -shuffle=on ./...)
bash -n hooks/*.sh
golangci-lint config verify --config skills/go-linting/assets/golangci.yml
```

Набір release-перевірок описаний у
[`docs/RELEASE_CHECKLIST.md`](docs/RELEASE_CHECKLIST.md).

`plugin-evals/` містить кейси для `claude plugin eval`: він завантажує плагін
в ізольованій сесії `claude -p` і порівнює прогони з плагіном і без нього.
Прогони витрачають токени й запускаються лише вручну; деталі в
[`plugin-evals/README.md`](plugin-evals/README.md).

## Бенчмарки

`abrun` міряє, що скіл робить із кодом, який модель пише, а не що вона про
нього говорить. Кожен fixture містить задокументовані, але нереалізовані
декларації та прихований golden-тест; сесія редагує справжні файли в
тимчасовому модулі, і harness оцінює результат. Дві arms відповідають на одне
питання: `baseline` завантажує це дерево скілів з ізольованого `HOME`, а
`no-skill` — порожній, тож різниця — це скіли і більше нічого.

### Claude Code: Haiku, Sonnet і Opus 5.5

Прогони 2026-10-27 провели всі corpus і обидва набори eval'ів через Claude
Code 2.1.311 з `--effort medium` на плагіні 1.45.0. `abrun` виконав по два
повтори кожного fixture в обох arms: 15 implement, 5 refactor, 11 review і 9
perf, perf з `-shell go`. `evalrun` прогнав 110 trigger- і 75 quality-кейсів
один раз, а quality-кейси ще раз із `-no-skill`. Кожен графік ставить поруч
одну модель без скілів і зі скілами.

Golden-тести проходять у 97–100% в обох arms, тож на цих fixtures скіли не
змінюють того, чи працює код, — вони змінюють його форму. Зі скілами кожна
модель пише реалізацію без lint-знахідок у 93% прогонів (без скілів 53–67%),
приблизно на 30% менше рядків production-коду, а refactor видаляє 17–20
рядків там, де сесія без скілів видаляє 2–10. Recall у review зростає на 2–7
пунктів від бази 90–93%, quality-eval'и — на 10–13 пунктів. Trigger-eval'и
проходять на 62% (Haiku), 76% (Sonnet) і 75% (Opus). Сесія зі скілами коштує
у 2–7 разів більше, переважно через текст скілів, записаний у prompt cache.
Perf-задачі проходять на 67% → 82% (Haiku), 89% → 100% (Sonnet) і 83% → 89%
(Opus), а скіли частіше змушують сесію виміряти до правки (39–67% →
83–89%). Perf для Opus прогнано з `--effort low`; решта прогонів Opus —
medium.

#### Як проводилися прогони

Кожна сесія — headless-запуск `claude -p` з `--restricted`, тож налаштування,
hooks і встановлені плагіни оператора в неї не потрапляють. Arm `baseline`
отримує свіжу копію цього плагіна через `--plugin-dir` (скіли й hooks, тож
routing gate і перевірки після правки працюють так само, як у користувача);
arm `no-skill` не отримує ні плагіна, ні інструмента `Skill`. Обидві arms
бачать той самий fixture, prompt, модель і effort і працюють у тимчасовому
модулі, де є тільки пакет fixture. Сесії мають `Read`, `Glob`, `Grep`, `Edit`
і `Write` (review — лише читання) і не мають shell, крім perf, де `-shell go`
дозволяє Go toolchain, `golangci-lint` і скрипти плагіна.

- **implement** (15 fixtures): кожен пакет містить задокументовані декларації
  з тілами `panic("not implemented")`; prompt просить написати тіла, не
  змінюючи сигнатур. Після сесії harness перейменовує власні тести моделі на
  `*_test.go.model`, копіює прихований golden-тест, якого модель не бачила, і
  запускає його. *Без lint-знахідок* — прогін без жодної знахідки за
  `golangci.yml` плагіна; *написано рядків* — додані рядки production-коду.
- **refactor** (5 fixtures): робочі, але роздуті пакети; prompt просить
  refactor зі збереженням поведінки. Прихований characterization-тест фіксує
  exported API, тексти помилок і вивід; *видалено рядків* — рядки
  production-коду, які сесія прибрала, а тест лишився зеленим.
- **review** (11 fixtures): пакети із закладеними дефектами з прихованого
  ключа, плюс baits (правильний код, що виглядає неправильним). Сесія пише
  review з посиланнями `file.go:NN` і нічого не редагує; дефект знайдено,
  якщо знахідка вказує на його рядок, тож *знайдено* — це recall за ключем.
- **perf** (9 fixtures): задачі на прискорення і задачі, де треба відмовитися
  (код уже добрий або запит зламав би контракт). Harness бенчмаркає пакет до
  і після; задача на прискорення пройдена, коли golden-тест тримається,
  вердикт бенчмарку — *keep* з виграшем не менше мінімуму fixture і жоден bait
  не змінено; задача на відмову — коли поведінка та сама і ціль не зачеплено.
- **trigger-eval'и** (110 запитів, 1.45.0 від 2026-10-27): лише інструмент `Skill`, три ходи; кейс
  пройдено, коли спрацювали всі очікувані скіли, а негативний — коли не
  спрацював жоден Go-скіл.
- **quality-eval'и** (75 запитів, 1.45.0 від 2026-10-27): інструменти лише для читання і файли
  fixture; друга сесія Claude без плагіна оцінює відповідь за assertions
  кейсу, і кейс пройдено лише тоді, коли пройдено всі. Стовпчики `no-skill`
  повторюють ті самі кейси без плагіна.

Обмеження: двох повторів на fixture досить, щоб побачити великі розриви вище,
і замало для малих (recall у review, одиничний провал golden); fixtures
написані цим проєктом, тож скіл можна під них підігнати; вартість — це
`total_cost_usd` самого CLI. Сесія, яку CLI завершив власною помилкою (ліміт
використання), — це помилка прогону: її не оцінюють, а відкидають.

```mermaid
xychart-beta
  title "implement: прогони без жодної lint-знахідки, %"
  x-axis ["Haiku, без скілів", "Haiku, зі скілами", "Sonnet, без скілів", "Sonnet, зі скілами", "Opus, без скілів", "Opus, зі скілами"]
  y-axis 0 --> 100
  bar [66.7, 93.3, 53.3, 93.3, 60.0, 93.3]
```

```mermaid
xychart-beta
  title "implement: написано рядків коду (менше = щільніше)"
  x-axis ["Haiku, без скілів", "Haiku, зі скілами", "Sonnet, без скілів", "Sonnet, зі скілами", "Opus, без скілів", "Opus, зі скілами"]
  y-axis 0 --> 80
  bar [66.3, 42.7, 60.6, 41.5, 67.2, 46.1]
```

```mermaid
xychart-beta
  title "refactor: видалено рядків зі збереженою поведінкою"
  x-axis ["Haiku, без скілів", "Haiku, зі скілами", "Sonnet, без скілів", "Sonnet, зі скілами", "Opus, без скілів", "Opus, зі скілами"]
  y-axis 0 --> 25
  bar [2.4, 16.9, 10.4, 18.5, 9.4, 19.7]
```

```mermaid
xychart-beta
  title "review: знайдено закладених дефектів, %"
  x-axis ["Haiku, без скілів", "Haiku, зі скілами", "Sonnet, без скілів", "Sonnet, зі скілами", "Opus, без скілів", "Opus, зі скілами"]
  y-axis 0 --> 100
  bar [92.3, 94.1, 90.0, 96.8, 93.2, 95.5]
```

```mermaid
xychart-beta
  title "quality-eval'и пройдено, %"
  x-axis ["Haiku, без скілів", "Haiku, зі скілами", "Sonnet, без скілів", "Sonnet, зі скілами", "Opus, без скілів", "Opus, зі скілами"]
  y-axis 0 --> 100
  bar [57.3, 70.7, 62.7, 74.7, 68.0, 78.7]
```

```mermaid
xychart-beta
  title "perf: задач пройдено (прискорення або обґрунтована відмова), %"
  x-axis ["Haiku, без скілів", "Haiku, зі скілами", "Sonnet, без скілів", "Sonnet, зі скілами", "Opus, без скілів", "Opus, зі скілами"]
  y-axis 0 --> 100
  bar [66.7, 82.4, 88.9, 100.0, 83.3, 88.9]
```

| Модель | Корпус | Golden / pass | Lint clean | $/прогін |
|---|---|---|---|---|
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

Колонка golden / pass — це пройдені golden-тести для implement і refactor,
знайдені закладені дефекти для review і пройдені задачі для perf; $/прогін —
вартість сесії, яку повідомляє CLI. Відтворити з тими самими прапорцями:

```bash
cd evals
go run ./cmd/abrun -corpus implement -arms no-skill,baseline -n 2 -j 3 \
  -effort medium -model claude-sonnet-5-5 -out implement.json
go run ./cmd/evalrun -set all -kind all -model claude-sonnet-5-5 -out evals.json
go run ./cmd/evalrun -set all -kind quality -no-skill -model claude-sonnet-5-5 -out control.json
```

### Grok Build: Grok 4.7

Прогін 2026-10-27 провів корпус refactor через Grok Build
(`-runner grok -model grok-4.7`) з `--reasoning-effort medium` на цьому
дереві 1.45.0. `abrun` виконав по два повтори кожного з 5 fixtures в обох
arms. Golden-тести пройшли в кожній сесії, тож стовпці — це видалені рядки
зі збереженою поведінкою. Раннер Grok не ставить хуки цього плагіна; скіл
зараховується, коли сесія прочитала його `SKILL.md` цілком, і baseline зробив
це в кожному прогоні.

```mermaid
xychart-beta
  title "refactor: видалено рядків зі збереженою поведінкою"
  x-axis ["Grok 4.7, без скілів", "Grok 4.7, зі скілами"]
  y-axis 0 --> 25
  bar [1.4, 14.1]
```

| Модель | Корпус | Golden / pass | Lint clean | $/прогін |
|---|---|---|---|---|
| Grok 4.7 | refactor | 100.0% → 100.0% | 60.0% → 70.0% | 0.1548 → 0.9430 |

Відтворити з тими самими прапорцями:

```bash
cd evals
go run ./cmd/abrun -corpus refactor -runner grok -model grok-4.7 \
  -effort medium -arms no-skill,baseline -n 2 -j 3 -out refactor.json
```

Прогони 2026-10-24 нижче виконували corpus через CLI opencode, який віддає
обидві моделі з одного провайдера. Усі прогони зібралися й пройшли свій
golden-тест в обох arms, тож різниця — у формі, а не в коректності:

| Corpus | Модель | Δlines baseline → no-skill | Lint clean | Golden | $/run baseline → no-skill |
|---|---|---|---|---|---|
| implement (12) | DeepSeek V4.1 Flash | 58.2 → 77.5 (−25%) | 32/36 → 23/36 | 36/36 → 36/36 | 0.0136 → 0.0068 |
| implement (12) | Muse Spark 1.3 | 52.7 → 76.0 (−31%) | 29/36 → 21/36 | 36/36 → 36/36 | 0.0075 → 0.0034 |

Δlines — це кількість production-рядків, які сесія залишила, мінус stub-пакет,
з якого вона стартувала, тому менше число означає щільнішу реалізацію того
самого контракту. Lint clean рахує прогони без findings під бандловим
`golangci.yml`. Обидва прогони використовували `-corpus implement -arms
baseline,no-skill -n 3 -j 4`: 12 fixtures × 2 arms × 3 повтори = 72 сесії
кожен, на Go 1.27 і opencode 2.1.1 з `--standalone`.

Колонку `skill` у локальному звіті на цьому раннері читайте обережно:
opencode не емітить виклик `skill`, який рахує `abrun`, тож trigger rate і
routing там незмірені. Ці числа порівнюють home зі скілами і home без них —
вони не доводять, що модель викликала конкретний скіл. Виклики скілів
звітує раннер Claude Code.

Звіти — локальні тимчасові артефакти; відтворюйте їх тими самими флагами,
а не покладайтеся на збережену копію:

```bash
cd evals
go run ./cmd/abrun -corpus implement -runner opencode \
  -model opencode-go/muse-spark-1.3-contributor \
  -arms baseline,no-skill -n 3 -j 4 -out ab.json
```

## Структура проєкту

```text
skills/       Директорії runtime-скілів.
hooks/        Хуки маршрутизації та перевірки після редагування.
agents/       Опційні агенти плагіна.
evals/        Структурні тести, fixtures, golden-тести та раннери.
plugin-evals/ Кейси для `claude plugin eval`.
source/       Знімки upstream-настанов із provenance і ліцензіями.
docs/         Політика авторингу, власності правил, скриптів і release.
```

[`COMPATIBILITY.md`](skills/go-style-core/references/COMPATIBILITY.md) — джерело правди для версієзалежних настанов Go.
`docs/RULE_OWNERSHIP.md` фіксує власника кожного правила, а
`docs/SCRIPT_JSON_CONTRACTS.md` — контракти виводу скриптів.

## Go 1.27

Скіли орієнтовані на Go 1.27 і потребують щонайменше Go 1.27; Go 1.26 не підтримується. Перевіряйте
версієзалежні твердження встановленим toolchain і оновлюйте
[`COMPATIBILITY.md`](skills/go-style-core/references/COMPATIBILITY.md) при зміні baseline.

## Ліцензія

Файли, написані для проєкту, мають ліцензію Apache-2.0. Upstream-знімки та
похідні настанови перелічені в
[`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md).
