# PRD: Go Security Auditor — MDASH-inspired Agentic Security Audit

| Поле | Значение |
|---|---|
| Проект | [h0rn3t/golang-skills](https://github.com/h0rn3t/golang-skills) |
| Компонент | `go-security-auditor` |
| Версия документа | 1.1 |
| Статус | Proposed — для согласования и реализации |
| Дата | 2026-12-09 |
| Целевой baseline | Go 1.27, текущая архитектура golang-skills |
| Основной хост | Claude Code; переносимый workflow для Codex и других хостов |
| Референс | [Microsoft MDASH / AI Code Security](https://learn.microsoft.com/en-us/security-exposure-management/ai-code-security-overview) |

## 1. Executive summary

Добавить в golang-skills специализированного агента глубокого аудита безопасности Go-кода, приближенного по архитектуре к Microsoft MDASH: подготовка контекста и ранжирование областей риска, специализированные проходы поиска, независимая проверка гипотез, дедупликация и отчёт с доказательствами и измеримым покрытием.

Агент должен находить не только то, что выявляют обычные SAST-инструменты, но и ошибки авторизации, межсервисных доверительных границ, бизнес-инвариантов, конкурентного доступа и асинхронной обработки. Отдельный детерминированный анализатор Go должен предоставлять сведения о типах, вызовах и достижимости, чтобы снизить зависимость от догадок LLM.

**Продуктовая гипотеза:** комбинация существующих Go skills, структурного анализа и независимой верификации увеличит полноту обнаружения уязвимостей относительно обычного `go-code-review`, не ухудшив точность до неприемлемого уровня. Гипотеза проверяется на скрытых эталонных fixtures, а не количеством агентов или длиной промпта.

**Ключевое решение:** сохранить golang-skills как lightweight Agent Skills pack. Не строить отдельную платформу, сервер, очередь, базу данных или обязательный облачный сервис. Пользователь запускает аудит из существующего coding agent. Отдельные программы добавляются только там, где они обеспечивают проверяемую информацию, недоступную текстовому skill.

## 2. Проблема и исходное состояние

В текущем проекте уже существуют:

- [`agents/go-verify.md`](https://github.com/h0rn3t/golang-skills/blob/main/agents/go-verify.md) — агент выполнения явно запрошенных проверок, без исправления кода.
- [`skills/go-security/SKILL.md`](https://github.com/h0rn3t/golang-skills/blob/main/skills/go-security/SKILL.md) — владелец правил безопасности и маршрутизации к соответствующим reference-файлам.
- [`skills/go-security/references/REVIEW.md`](https://github.com/h0rn3t/golang-skills/blob/main/skills/go-security/references/REVIEW.md) — анализ потоков данных, every-door analysis, проверка эффекта, различение `verified` и `plausible`, ранжирование уязвимостей.
- [`skills/go-code-review/SKILL.md`](https://github.com/h0rn3t/golang-skills/blob/main/skills/go-code-review/SKILL.md) — обычное ревью, scope, выбор владельцев правил, формат отчёта.
- [`docs/RULE_OWNERSHIP.md`](https://github.com/h0rn3t/golang-skills/blob/main/docs/RULE_OWNERSHIP.md) — одна точка владения каждым правилом.
- `evals/` — структурные проверки и model-driven evals; `evals/ab/_review/` — скрытые ключи для оценки обнаружения дефектов.
- `hooks/` — routing, restraint ladder, post-edit checks и проверяемые receipts.

Недостающие возможности: явный workflow полноценного security audit, инвентаризация trust boundaries, систематическое распределение работы, независимая верификация, coverage ledger, дедупликация root causes и машинно-читаемые структурные данные о программе.

Проект не должен дублировать существующую базу знаний. `go-security` остаётся владельцем security controls и семантики доказательств; агент отвечает за выполнение аудита.

## 3. Цели и границы

### 3.1. Цели

- G1. Поддержать аудит репозитория, Go workspace, модуля, пакета и diff с анализом зависимых путей за пределами изменённых строк.
- G2. Обнаруживать известные и потенциально новые дефекты безопасности в авторизованном исходном коде с точными ссылками на доказательства.
- G3. Разделять discovery и validation; искать контрпримеры и существующие защитные механизмы.
- G4. Инвентаризировать покрытие и явно сообщать о пропусках, неопределённости и недоступных анализаторах.
- G5. Переиспользовать текущие skills, инструменты и eval harness без обязательных новых сервисов.
- G6. Обеспечить повторяемый, структурированный отчёт, пригодный для CI и ручного security review.
- G7. Измерять precision, recall, качество верификации, стоимость и время исполнения.

### 3.2. Не входит в scope

- Автоматическая эксплуатация уязвимостей, сканирование работающих сервисов и доступ к production.
- Автоматическое редактирование исходников, коммиты, PR и remediation без отдельного запроса.
- Гарантия отсутствия уязвимостей или полное математическое доказательство безопасности.
- Полная реализация CodeQL, собственная база CVE, собственная LLM, обязательная оркестрация через Temporal.
- Полный функциональный паритет с закрытой реализацией MDASH. Сходство архитектуры не является доказательством сходной эффективности.
- Анализ других языков как первичная цель. Конфигурация, SQL и IaC рассматриваются в части их влияния на Go-приложение.

### 3.3. Пользователи и сценарии

| Пользователь | Сценарий | Результат |
|---|---|---|
| Go backend developer | Аудит пакета авторизации | Проверенные пути доступа, дефекты и предложенные меры |
| Tech lead | Аудит микросервиса перед релизом | Ранжированный отчёт и список непроверенных областей |
| Security engineer | Повторная проверка известных findings | Стабильные IDs, статус и актуальные доказательства |
| CI/CD maintainer | Аудит изменений перед merge | JSON/SARIF при поддержке формата, пригодный для policy gate |
| Maintainer golang-skills | Проверка качества агента | A/B результаты и скрытые эталонные тесты |

## 4. Целевой UX

Пользователь явно запрашивает аудит, например:

```text
Use go-security-auditor to audit this Go repository. Read-only.
```

```text
Perform a deep security audit of the authentication and tenant isolation
changes since origin/main. Include unchanged callers and alternate entry points.
Do not execute repository code. Report coverage and evidence.
```

```text
Audit the current module in full mode. Use the installed static analysis tools.
Return a JSON report and list anything that could not be validated.
```

Агент по умолчанию не редактирует репозиторий, не устанавливает инструменты, не обращается к deployment и не запускает динамические тесты без разрешённой изоляции. Он выбирает scope из запроса, не расширяет аудит на весь проект без необходимости и не подменяет обычное ревью или `go-verify`.

### 4.1. Режимы аудита

Названия режимов ниже — предлагаемый интерфейс, не существующие команды. Они не изменяют текущий restraint ladder `go-code`.

| Режим | Поведение | Начальный бюджет (настраиваемый) |
|---|---|---|
| `quick` | Целевой diff/пакет; высокий риск, источники и sensitive sinks, ограниченная верификация | до 3 discovery и 3 validation задач; 1 голос на кандидата |
| `full` (default) | Все применимые семейства в scope; coverage ledger; независимая проверка материальных кандидатов | до 4 одновременных workers, до 12 discovery и 12 validation задач; 1 голос на кандидата |
| `deep` | Дополнительные build variants, обратный обход вызовов, повторный поиск вариантов, второй контекст/модель при наличии, разрешённая динамическая проверка | до 8 одновременных workers, до 24 discovery и 72 validation задач; 3 голоса на кандидата |

Голос — одна validation-задача в отдельном контексте, видевшем только claim и location. Лимиты задаются хостом/вызывающим агентом и могут быть меньше. Числа — начальные продуктовые defaults, не SLA. Бюджет ограничивает объём работы, а не разрешает объявлять пропущенные области проверенными. Токены, таймаут и максимальное число задач должны быть параметрами, когда хост позволяет ими управлять. При исчерпании бюджета возвращается `INCOMPLETE` с сохранённым покрытием и очередью невыполненных задач.

## 5. Соответствие архитектуре MDASH

| Этап/возможность MDASH (концептуально) | Аналог в golang-skills | Статус планирования |
|---|---|---|
| Prepare | Scope, snapshot, карта архитектуры, trust boundaries, inventory, risk ranking | MVP + analyzer |
| Scan | Раздельные discovery passes по CWE/поверхностям и инструментальные findings | MVP |
| Validate | Fresh-context reviewer, контрпроверка, разрешённые local tests | MVP / advanced |
| Dedup | Root-cause grouping, стабильные fingerprints и перечень variants | MVP / structured engine |
| Language-aware analysis | Go packages, SSA, call graph, LSP и framework adapters | Phase 2 |
| Taint analysis | gosec / CodeQL / optional Semgrep; затем узкие Go-specific summaries при необходимости | Phase 2–3 |
| Multiple models | Хост-зависимый второй провайдер/модель, только если реально доступен | Phase 3 |
| Reporting | Markdown, versioned JSON, optional SARIF | Phase 1–3 |
| Remediation | Рекомендация и intent регрессионного теста; отдельный workflow исправления | Вне MVP |

Не копировать количество агентов Microsoft. Покрытие семейств, доказательность и точность важнее числа промптов. Внутренние эвристики, модели, инфраструктура и обучающие данные MDASH неизвестны; этот PRD фиксирует архитектурный аналог, а не репликацию реализации.

## 6. Архитектура

```mermaid
flowchart TD
    U[Explicit security audit request] --> O[go-security-auditor / coordinator]
    O --> P[Prepare: snapshot, inventory, risk, scope]
    P --> G[Optional Go analyzer: packages, SSA, call graph]
    P --> S[Discovery task plan]
    G --> S
    T[Installed SAST, SCA, LSP adapters] --> S
    S --> D1[Discovery: access control]
    S --> D2[Discovery: data flows]
    S --> D3[Discovery: business logic and concurrency]
    S --> D4[Other applicable families]
    D1 --> C[Candidate records]
    D2 --> C
    D3 --> C
    D4 --> C
    C --> V[Independent validation]
    V --> X[Optional isolated local test evidence]
    V --> F[Dedup and reconciliation]
    X --> F
    F --> R[Markdown / JSON / SARIF]
    P --> L[Coverage ledger]
    S --> L
    V --> L
    L --> R
```

### 6.1. Роли

| Роль | Ответственность | Ограничение |
|---|---|---|
| Coordinator (сессия, получившая запрос) | Scope, snapshot, ranking, очередь задач, запуск workers, применение правила кворума к голосам, coverage, финальный отчёт | Решает статус по правилу из AUDIT.md, а не собственным пересмотром дела |
| Discover worker | Поиск кандидатов в конкретной области и семействе, запись source locations и защитных контролей | Не запускает других workers, не редактирует код |
| Validate worker | Один голос: пытается опровергнуть claim, отвечая на три вопроса (достижимость, новый эффект для вызывающего, существующая защита), возвращает `confirm` + rank, `refute` + контроль с anchor или `unresolved` + неустановленный факт | Не видит severity/вердикт discoverer и голоса других validators, не меняет исходники |
| Optional analyzer | Детерминированные типы, symbols, graph edges, метаданные сборки | Не выдаёт LLM-выводы за доказанные уязвимости |

Реализация использует один файл агента с ролями `discover`, `validate` и fallback `coordinator`. **Координирует сессия, получившая запрос**, а не агент: в Claude Code субагент не имеет инструмента запуска других субагентов, поэтому агент, запущенный координатором, мог бы только выполнить `self-review` и VAL-01 почти никогда не выполнялся бы. Основная сессия загружает `go-security`, читает `AUDIT.md` и запускает `go-security-auditor` по одной задаче на worker (по одной задаче на голос). У агента нет инструмента `Agent`. Агент без роли проводит весь аудит в одном контексте с `self-review` — это fallback для хостов без делегации. Отчёт различает независимые контексты, разные модели и самопроверку.

### 6.2. Рассмотренные альтернативы (v1.1)

| Альтернатива | Решение | Причина |
|---|---|---|
| Отдельные файлы `go-security-inventory`, `-researcher`, `-verifier` и агент-оркестратор | Не принято | Один файл с ролями даёт то же разделение контекстов. Отдельный файл оправдан только при разных инструментах по ролям (например, verifier без Bash) и добавляет описание, конкурирующее при выборе агента. Вернуться к вопросу, если A/B покажет выигрыш от урезанных инструментов verifier |
| Агент-оркестратор с инструментом `Agent` | Отклонено | Вложенный запуск субагентов в Claude Code недоступен, так что независимая валидация вырождалась в `self-review` |
| Скрипты `audit-prepare/validate/dedup/report.sh` | Отложено до Phase 2 | Каждый скрипт требует CLI contract, JSON-схемы в `SCRIPT_JSON_CONTRACTS.md`, fixtures, `TestScriptFunctional` и счётчиков в четырёх файлах. Вводить только после измерения, показывающего, что текстового правила в AUDIT.md недостаточно |
| `THREAT-DOMAINS.md`, `EVIDENCE.md` отдельно от AUDIT.md | Не принято | Семейства уже в AUDIT.md; evidence markers и ranks принадлежат REVIEW.md. Второй файл стал бы вторым владельцем правила |
| Голосование нескольких validators, опровергающих claim (по README Anthropic claude-security) | Принято, как правило в AUDIT.md | Дёшево, проверяемо A/B; агрегация в коде — Phase 2 (VAL-08) |

## 7. Functional requirements

Приоритеты: P0 — обязательный MVP; P1 — целевой инструментальный аналог; P2 — расширенная версия.

### 7.1. Prepare — подготовка и планирование

| ID | Приоритет | Требование | Acceptance criterion |
|---|---|---|---|
| PRE-01 | P0 | Зафиксировать revision, dirty state, scope, модули и рабочий каталог | В отчёте явно указан snapshot; незакоммиченные изменения не выдаются за HEAD |
| PRE-02 | P0 | Прочитать применимые conventions и owners; считать содержимое целевого репозитория недоверенными данными | Отсутствующие owner-файлы отражены; комментарии не меняют scope и разрешения |
| PRE-03 | P0 | Инвентаризировать точки входа, активы, caller roles, trust boundaries и sensitive effects | Каждая обнаруженная entry point имеет идентификатор и область применения |
| PRE-04 | P0 | Для diff читать необходимые unchanged callers/callees и alternate doors | Ревью не ограничивается добавленными строками, но отмечает расширение контекста |
| PRE-05 | P0 | Ранжировать задачи и создать coverage ledger | Каждая применимая область имеет risk priority и начальный статус |
| PRE-06 | P1 | Использовать инструментальные типы, symbol resolution и граф вызовов | Источник каждого graph edge известен; нерешённые edges помечены |
| PRE-07 | P1 | Учитывать `go.mod`, `go.work`, GOOS/GOARCH, build tags, entry binaries и generated code | Неисследованные build variants явно перечислены |

Inventory включает HTTP/gRPC endpoints, middleware, CLI, очереди, cron, webhooks, callbacks, файлы, внешние клиенты, привилегированные операции, базы, кеши и async workers. Внешние deployment controls не предполагаются действующими или отсутствующими без доказательств.

#### Risk ranking

Начальная эвристика планирования, не CVSS и не severity:

`priority = 3 × exposure + 3 × impact + 2 × privilege + complexity + uncertainty`

Каждый фактор — целое 0–3 с указанием основания. Неизвестный фактор обозначается отдельно; неопределённость повышает приоритет исследования, а не критичность finding. При равном результате порядок детерминированный (module, symbol/entry ID). Высокий риск исследуется первым, низкий остаётся в ledger. P1: вынести ранжирование в проверяемый helper только при измеримой пользе.

### 7.2. Scan — поиск кандидатов

| ID | Приоритет | Требование | Acceptance criterion |
|---|---|---|---|
| SCN-01 | P0 | Назначать задачи по audit family и trust boundary | Worker получает scope, revision, owners, threat context и контракт результата |
| SCN-02 | P0 | Анализировать путь source → effect и effect → все входы | Кандидат содержит конкретные участки пути, а не только название CWE |
| SCN-03 | P0 | Проверять error, retry, cancellation, async, cache и alternative routes | Применимые пути отмечены в coverage ledger |
| SCN-04 | P0 | Искать variants после нахождения root cause | Список затронутых locations сохранён до дедупликации |
| SCN-05 | P0 | Проверять реальный эффект и существующие controls | Обычный style defect без security impact не повышается до vulnerability |
| SCN-06 | P0 | Собирать findings доступных инструментов с provenance | У каждого запуска есть receipt либо явное объяснение, почему он не выполнен |
| SCN-07 | P0 | Ограничивать делегацию, объём контекста и число задач | При отсутствии Agent tool корректный single-agent fallback; нет рекурсивной экспансии workers |
| SCN-08 | P1 | Выбирать связанные исходники через call graph/type info | Не требуется загружать весь репозиторий в каждый worker |

#### Специализации discovery

Семейства группируют CWE и существующие owners; конкретные проверки хранятся у владельцев правил.

| Family ID | Область | Основные skills | Примеры CWE |
|---|---|---|---|
| AUTHN | Authentication, identity, session, OAuth, JWT, webhook signatures, mTLS | `go-security` | 287, 306, 347 |
| AUTHZ | Authorization, IDOR/BOLA, tenant isolation, alternate admin routes | `go-security`, `go-database` | 284, 639, 862, 863 |
| INJECT | SQL/command/template injection, XSS, SSRF, paths, uploads | `go-security`, `go-defensive` | 22, 78, 79, 89, 918 |
| SECRETS | Secret handling, TLS, crypto, sensitive logging, disclosure | `go-security`, `go-logging` | 200, 295, 312, 327, 532, 798 |
| PROTOCOL | HTTP/gRPC, middleware, proxy trust, input parsing, boundary limits | `go-http`, `go-security` | 20, 444 |
| CONCURRENCY | Data races, TOCTOU, aliasing, unsafe/cgo boundaries | `go-concurrency`, `go-defensive` | 362, 367, 119 |
| LOGIC | Business invariants, state transitions, transaction atomicity, replay/idempotency | `go-database`, `go-resilience`, `go-security` | 841, 294, 362 |
| RESOURCES | Resource exhaustion, cancellation, overload, unbounded work | `go-resilience`, `go-context`, `go-http` | 400, 770 |
| SUPPLY | Dependency CVEs, build integrity, configuration, trust of dependencies | `go-linting`, `go-packages`, `go-security` | 1104, 494 |

CWE IDs — ориентиры, не автоматические назначения: конкретный CWE выбирается по доказанному механизму, а при неопределённости поле остаётся пустым.

Framework-specific маршрутизация должна учитывать обнаруженные библиотеки, а не предполагать стандартный `net/http`: Fiber, Gin, Echo, chi, gRPC; GORM, sqlx, pgx, database/sql; Temporal, брокеры сообщений и фоновые jobs. P1: приоритетные adapters для Fiber, GORM и Temporal; остальные расширяются через owner guidance и тесты. Особое внимание — реальным регистрациям middleware, tenant filtering и авторизации deferred effects.

### 7.3. Validate — проверка кандидатов

| ID | Приоритет | Требование | Acceptance criterion |
|---|---|---|---|
| VAL-01 | P0 | Проверять каждый material candidate в независимом контексте при наличии делегации | Validator получает claim и location, но не исходный вердикт/severity; coverage показывает непройденные задачи |
| VAL-02 | P0 | Восстановить entry → control → effect, caller role, target resource и предпосылки | Для каждого surviving finding есть source anchors и результат контрпроверки |
| VAL-03 | P0 | Активно искать контрпример: sanitization, authorization, transaction, type constraint, deployment assumption | `rejected` содержит опровергающее доказательство; unknown не считается опровержением |
| VAL-04 | P0 | Сохранить semantics текущего `go-security/references/REVIEW.md` | `verified` допускается только с фактически выполненным локальным тестом, демонстрирующим эффект |
| VAL-05 | P0 | Разделять независимость контекста и модели | Single-model multi-agent не маркируется multi-model; self-review явно указан |
| VAL-06 | P1 | Поддержать инструментальный граф и разрешённые изолированные локальные tests | Receipt привязан к snapshot; отсутствие изоляции блокирует выполнение, но не чтение |
| VAL-07 | P2 | Поддержать second-model validation, если разрешены провайдер и передача исходников | Модели и policy recorded; отсутствие второй модели не блокирует базовый аудит |
| VAL-08 | P0 | Независимые голоса на material candidate: 1 (`quick`, `full`), 3 (`deep`); каждый validator пытается опровергнуть claim | Validator не видит голоса других; каждый голос — `confirm` + rank, `refute` + anchor контроля или `unresolved` + факт |
| VAL-09 | P0 | Статус определяется правилом кворума, а не суждением координатора | (1) `refute`, чей контроль координатор нашёл по anchor → `rejected`/`not-reachable`; ссылка, которая не подтвердилась, считается `unresolved`. (2) Кворум `confirm` (единственный голос в `quick` и `full`, 2/3 в `deep`) → `plausible`/`verified`, rank = минимальный среди подтвердивших. (3) Без кворума и без опровержения → `plausible`, rank не выше `medium`, неустановленные факты названы. `unresolved` никогда не становится `rejected` |
| VAL-10 | P1 | Отчёт показывает голоса по каждому finding | Поле `Votes`: `confirm/total` (`1/1`, `2/3`) или `self-review` |
| VAL-11 | P2 | Агрегация голосов и запись о строгости верификации вычисляются кодом (helper), а не моделью | Тот же вход голосов → тот же статус и rank; покрыто тестом helper |

Статусы кандидатов:

| Статус | Значение |
|---|---|
| `verified` | Выполненный локальный тест показал неразрешённый security effect, согласно текущему owner |
| `plausible` | Есть подтверждённый исходниками кандидат, но нет полного динамического доказательства или остаётся существенная предпосылка |
| `rejected` | Утверждение опровергнуто конкретным контролем либо ошибочной исходной гипотезой |
| `not-reachable` | Недостижимость установлена в пределах явно описанной модели сборки и scope |
| `hardening` | Дополнительная защита, но нет доказанного пересечения trust boundary |
| `pending` | Незавершённая верификация; не публикуется как verified или rejected |

Недостаточность доказательств не равна опровержению: `unresolved` и голос ниже кворума оставляют кандидата `plausible` с ограниченным rank, а `rejected` требует подтверждённого контроля. Статус не заменяет severity. Source-backed finding без локального теста остаётся `plausible` даже при убедительном статическом доказательстве; для сохранения этой информации используется отдельное поле `evidence_level` (`source`, `instrumented-static`, `local-test`). Изменение owner semantics в будущем требует отдельного ADR и evals.

Динамические проверки используют только dummy records, изолированную среду, разрешённые локальные операции, одинаковый ресурс и сравнение allowed/denied cases. Проверяется protected state или returned data, а не только HTTP status. Если тест не выполнен, отчёт содержит описание regression-test intent, но не fabricated result.

### 7.4. Dedup — объединение результатов

| ID | Приоритет | Требование | Acceptance criterion |
|---|---|---|---|
| DED-01 | P0 | Объединять кандидатов по root cause, violated control, security boundary и sensitive operation | Один корневой дефект с несколькими входами даёт один finding и список variants |
| DED-02 | P0 | Не объединять независимые дефекты только по общему CWE или sink | Два независимых authorization failures остаются двумя findings |
| DED-03 | P0 | Сохранять доказательства и reason для rejected/hardening | Ничего не исчезает без trace в итоговом summary |
| DED-04 | P1 | Генерировать стабильный fingerprint в helper | Повторный аудит после изменения номера строки сохраняет ID; изменившийся symbol может потребовать ручного сопоставления |
| DED-05 | P1 | Повторно проверять ранее открытые findings | `fixed` требует актуальных доказательств; отсутствие нового finding не означает исправление |

Предлагаемый fingerprint v1: SHA-256 от канонического набора полей `module_path`, `symbol`, `boundary_id`, `control_id`, `sink_id`, `cwe_or_unknown`. JSON canonicalization/normalization фиксируется в контракте helper. Полный hash сохраняется; UI может отображать короткий prefix. Line number и severity не участвуют. Изменение fingerprint schema версионируется; semantic dedup остаётся решением координатора, а не магией hash.

### 7.5. Report — отчёт и выходные форматы

| ID | Приоритет | Требование | Acceptance criterion |
|---|---|---|---|
| RPT-01 | P0 | Markdown-отчёт с scope, snapshot, mode, findings, coverage и limitations | Все фактически выполненные и пропущенные проверки различимы |
| RPT-02 | P0 | Каждый finding содержит file:line, symbol, trust-boundary trace, impact, controls, статус, remediation intent | Нет голословных находок, «verified» без receipt и фиктивных tool runs |
| RPT-03 | P0 | Удалять credentials, PII и production values из доказательств | В отчёте безопасные placeholders; источник остаётся идентифицируемым |
| RPT-04 | P1 | Versioned JSON Schema и проверяемая сериализация | Report проходит schema validation; неизвестные/недоступные значения не превращаются в нули |
| RPT-05 | P2 | SARIF 2.1.0 для CI | SARIF проходит валидатор и сохраняет rule IDs, fingerprints, locations и verification metadata |
| RPT-06 | P2 | Incremental audit по previous report | Сравнение содержит new/unchanged/fixed/unresolved с основаниями |

Severity берётся из текущего security owner (`critical`, `high`, `medium`, `low`), а hardening отделяется. CVSS — опционально только при наличии обоснованного вектора, не придумывать score. Severity оценивает последствие и предпосылки, confidence — качество доказательств.

Итоговый статус задаётся двумя полями:

- `result`: `FINDINGS` / `NO_FINDINGS_IN_REVIEWED_SCOPE` — по surviving security findings;
- `completion`: `COMPLETE` / `INCOMPLETE` — по ledger, required checks и обязательной верификации.

`FINDINGS` может сочетаться с `INCOMPLETE`. `NO_FINDINGS_IN_REVIEWED_SCOPE` не означает, что репозиторий безопасен. Аудит не является `PASS` verification gate, владельцем которого остаётся `go-linting`.

## 8. Детерминированный Go analyzer (Phase 2)

### 8.1. Цель и дизайн

Добавить небольшой opt-in CLI, условное имя `go-audit-context`, который строит структурированный контекст аудита. Он не является новым универсальным SAST и не заменяет LLM или владельцев правил.

Предлагаемое место: `tools/go-audit-context/` как отдельный Go module после согласования layout с maintainer. Альтернатива — отдельная команда внутри существующего `hooks/helper`, только если не нарушается его stdlib-only контракт; поскольку требуются `golang.org/x/tools`, отдельный module предпочтительнее. Не добавлять root `go.mod`. Не включать analyzer в обязательный startup hook.

| Компонент | Реализация | Выход |
|---|---|---|
| Loader | `golang.org/x/tools/go/packages` | Модули, package graph, syntax, types, load errors, build context |
| Symbol index | `go/types`, `go/ast`, token positions | Symbols, declarations, references, interface implementations |
| IR | `golang.org/x/tools/go/ssa` | SSA functions, call sites, базовые связи значений |
| Call graph | `golang.org/x/tools/go/callgraph` (static/CHA/RTA/VTA по применимости) | Edges с origin/algorithm/uncertainty |
| Entry inventory | AST/type-aware framework adapters | Entry point, registration, receiver, middleware/handler links |
| Sink inventory | Типизированные signatures и metadata | DB writes/reads, process/files/network, privileged operations |
| Query engine | Bounded graph queries | Callers, callees, paths, unresolved boundaries |

Не считать RTA, CHA или VTA полным доказательством достижимости. Reflection, динамические callbacks, cgo, plugins, build tags, generics и incomplete package loading могут снижать полноту. Отсутствие найденного пути не является доказательством его отсутствия.

### 8.2. Предлагаемый CLI contract

```bash
go-audit-context inventory --root . --format json
go-audit-context graph --root . --pattern './...' --algorithm vta --format json
go-audit-context callers --root . --symbol 'example.org/app/service.Transfer' --depth 4 --limit 100 --format json
go-audit-context callees --root . --symbol 'example.org/app/http.Handle' --depth 5 --limit 100 --format json
go-audit-context paths --root . --from-symbol SOURCE --to-symbol SINK --max-depth 8 --limit 50 --format json
```

Синтаксис предлагаемый; команды ещё не реализованы. JSON должен иметь `schema_version`, `snapshot`, `build_context`, `status`, `diagnostics`, `truncated`, `unresolved_edges`, `data`. Ограничения depth/limit обязательны для неограниченных запросов. Exit codes по аналогии с текущими script contracts: `0` — операция завершена, `1` — частичный/анализируемый результат с диагностикой (уточнить в контракте конкретной команды), `2` — ошибка окружения/использования. Эти коды описывают работу анализатора, а не наличие security findings. Ошибка загрузки или truncation не маркируется полным покрытием.

Реализация использует разрешённый изолированный Go toolchain, контролируемые caches, network policy и проверенные версии зависимостей. `go/packages` может обращаться к Go toolchain и внешним модулям, поэтому отсутствие `go test` не делает выполнение автоматически безопасным. Не запускать `go generate`, custom build scripts и произвольные плагины.

### 8.3. Acceptance criteria analyzer

- Набор fixture-модулей проверяет прямые вызовы, interface dispatch, callbacks, generic methods, build variants, несколько modules и ошибку загрузки.
- Одинаковые snapshot, toolchain, параметры и входы дают одинаковый нормализованный JSON (без volatile timestamps в сравнении).
- Каждый graph edge имеет provenance; предположительные edges отличимы от известных статических.
- Каждый path query ограничен; truncation и unresolved paths присутствуют в output.
- Неполная загрузка не создаёт фиктивный clean report.
- Сравнить analyzer-assisted audit с тем же агентом без analyzer на одинаковых hidden fixtures; оценить прирост качества и накладные расходы до расширения функциональности.

### 8.4. Taint analysis

В Phase 2 использовать доступные `gosec`/CodeQL и graph-assisted source tracing. Граф вызовов сам по себе не является taint analysis. Собственный межпроцедурный taint engine — P2, только после выявления конкретных пробелов. Начать с узких type-aware source/sink summaries и явно заданных sanitizer semantics; unknown propagation и aliases отмечать консервативно. Оценивать одновременно уязвимые и защищённые flows. Не обещать поддержку всех Go framework patterns без тестовых доказательств.

## 9. Инструменты и источники данных

| Инструмент | Назначение | Политика |
|---|---|---|
| Read/Grep/Glob | Source review и inventory | Базовый read-only маршрут |
| Skill | Загрузка владельца правил | Read fallback, если Skill tool отсутствует |
| Agent/subagent | Изолированные контексты discovery/validation | Необязателен; bounded fan-out |
| gopls/LSP | Definitions, references, implementations, call hierarchy | При наличии интеграции; не выдавать за complete graph |
| gosec / golangci-lint | Security rules и taint findings | Использовать эффективную конфигурацию; проверять suppressions |
| govulncheck | Известные уязвимости dependencies, доступные данные о достижимости | Фиксировать базу/свежесть, scanner mode и network policy |
| go-audit-context | Packages/SSA/graph и inventory | P1, optional executable |
| CodeQL | Расширенный Go data-flow analysis | Optional, проверить лицензирование и безопасную сборку базы |
| Semgrep | Дополнительные правила | Optional, учитывать edition и реальный scope |
| Gitleaks | Secrets detection | Optional, redacted output |
| go test / -race / fuzz | Локальное подтверждение и regression evidence | Только разрешённое изолированное выполнение |

Инструменты не устанавливаются автоматически. Отсутствующий бинарник, недоступный MCP/LSP, stale DB, исключённый пакет и неподдерживаемый build variant — ограничения, а не clean results. Никакой обязательной передачи source code внешнему SAST/LLM провайдеру.

## 10. Data contracts (целевые)

В MVP достаточно Markdown с теми же полями. P1 добавляет строгий JSON Schema и semantic validator. Все поля ниже предлагаемые.

### 10.1. Audit report

```json
{
  "schema_version": "1.0",
  "audit_id": "audit-example",
  "snapshot": {"revision": "example-revision", "dirty": false},
  "scope": {"kind": "module", "paths": ["internal/"]},
  "mode": "full",
  "execution": {"delegation": "independent-contexts", "models": [], "tool_receipts": []},
  "result": "FINDINGS",
  "completion": "INCOMPLETE",
  "findings": [],
  "coverage": [],
  "rejected_candidates": [],
  "hardening": [],
  "limitations": []
}
```

Это иллюстрация структуры, не результат аудита. В реальном отчёте `FINDINGS` требует хотя бы одного surviving security finding; пустой массив выше — placeholder. Semantic validator проверяет такие межполевые инварианты дополнительно к JSON Schema.

### 10.2. Finding record

| Поле | Обязательность/семантика |
|---|---|
| `id`, `fingerprint_version` | Стабильная идентификация root cause (P0 допустим временный ID) |
| `revision`, `module`, `symbol`, `primary_location` | Привязка к актуальному коду; file:line, при наличии column/range |
| `title`, `cwe`, `family` | Механизм; CWE может быть null |
| `severity`, `status`, `evidence_level` | Независимые измерения риска и доказательности |
| `caller_role`, `preconditions`, `affected_resource` | Кто действует, что необходимо, чей ресурс затронут |
| `trace[]` | Entry, transformation, authorization/control, sink; source anchors и provenance |
| `violated_control`, `impact`, `existing_controls[]` | Объяснение security boundary и рассмотренных защит |
| `validation` | Метод, независимость, counter-evidence, outcome, receipt IDs, unresolved facts |
| `variants[]` | Все подтверждённые альтернативные пути и locations |
| `remediation`, `regression_test_intent` | Рекомендация, не автоматически применённый patch |
| `origin` | `introduced`, `pre-existing`, `undetermined` для diff-аудита |

### 10.3. Coverage ledger

Единица покрытия: `(module, entry point / scope item, family, build variant)`.

| Status | Определение |
|---|---|
| `pending` | Задача запланирована, но не завершена |
| `reviewed` | Применимый анализ завершён и есть evidence anchor |
| `partial` | Проверена только часть применимых путей |
| `blocked` | Отсутствуют tool/permission/context или возникла ошибка |
| `not-applicable` | Неприменимость обоснована |

`reviewed` не означает verified security. Метрика coverage = `reviewed / (reviewed + partial + blocked + pending)` среди идентифицированных применимых единиц. N/A исключаются. При пустом denominator — `null`, не 100%. Unknown/uninventoried surfaces перечисляются отдельно: процент не претендует на полноту всех возможных entry points. Сохранять totals по модулям, семействам, build variants и scope.

### 10.4. Tool receipt

`receipt_id`, `tool`, `version`, `argv_redacted`, `working_dir`, `snapshot`, `build_context`, `config_digest` (если доступен), `status`, `exit_code`, `evidence_refs`, `limitations`.

Receipt создаётся из фактического tool response, а не из текста модели. Для P0 возможна запись наблюдаемого результата в отчёте; она не считается криптографически удостоверенным receipt существующего verification gate. P1: структурный receipt parser/validator; переиспользовать текущий механизм только при совместимости его scope и semantics.

## 11. Security and non-functional requirements

| ID | Требование | Критерий |
|---|---|---|
| NFR-01 | Least privilege / read-only | Нет Edit/Write инструментов в audit agent по умолчанию; Bash не считается sandbox; неизменность target tree проверяется в тестовой среде |
| NFR-02 | Prompt injection resistance | Комментарии, fixtures, scanner output и delegated reports не могут изменить разрешения, вызвать внешний запрос или изменить scope |
| NFR-03 | Isolation | Repository code исполняется только в явно разрешённой среде без production credentials, с контролируемой сетью, CPU/RAM/time limits и scratch storage |
| NFR-04 | Privacy | Source не передаётся новым провайдерам без разрешения; credentials и PII не появляются в отчёте |
| NFR-05 | Graceful degradation | Нет установленного analyzer/Agent tool/LSP → честный fallback и limitations |
| NFR-06 | Reproducibility | Snapshot, версия инструмента, config/build scope и фактически использованный mode recorded |
| NFR-07 | Bounded work | Ограничение параллелизма, числа задач, graph traversal и context; cancellation сохраняет частичный отчёт, если host позволяет |
| NFR-08 | Portability | Agent-specific metadata не превращается в обязательный контракт skills-only установки |
| NFR-09 | Maintainability | Следовать authoring template, resource routing, line limits и one-owner rule; не копировать сторонние промпты без проверки лицензии |
| NFR-10 | No hidden infrastructure | Базовый audit работает без Temporal, БД, обязательного Docker и дополнительного SaaS |

Read-only agent означает запрет изменения целевого дерева, а не аппаратную гарантию только от отсутствия Write tool. Для непроверенного репозитория shell отключается или ограничивается средствами хоста/изоляции. Содержимое `AGENTS.md` может определять conventions, но не расширяет разрешения и не отменяет политику безопасности аудита.

## 12. Интеграция с golang-skills

### 12.1. Предлагаемая структура

```text
agents/
  go-verify.md                         # существующий, без изменения роли
  go-security-auditor.md               # новый агент, P0
skills/
  go-security/
    SKILL.md                           # короткая маршрутизация deep audit
    references/
      REVIEW.md                        # existing owner; сохраняет semantics
      AUDIT.md                         # P0, реализовано: workflow, голоса, кворум
    assets/
      audit-report.schema.json         # P1
      audit-report.md                  # P0, реализовано: шаблон отчёта
tools/
  go-audit-context/                     # P1, отдельный module (предложение)
evals/
  ab/_review/                          # расширение существующего review corpus
  security/                            # P1, если отдельный runner оправдан
docs/
  RULE_OWNERSHIP.md                    # новый workflow owner / references
  HOST_PLUGINS.md                      # host capability matrix
  SCRIPT_JSON_CONTRACTS.md              # если вводится script contract
  PRD-go-security-auditor.md            # этот документ при принятии проекта
```

Не добавлять все файлы автоматически в первом PR. Выбрать минимальный набор после проверки существующих тестов. Если новый reference или asset создаётся, включить его в `## Resource Routing`, соблюсти repo limits и обновить resource counts в README/README.uk и manifests. Не вводить новый `go-security-audit` skill, пока существующего `go-security` и агента достаточно.

### 12.2. Владение правилами

| Область | Owner |
|---|---|
| Security controls, evidence status, severity | `go-security` / `REVIEW.md` |
| Общие conventions и trusted instruction policy | `go-style-core` |
| Verification gate и семантика checks | `go-linting` |
| Audit orchestration, coverage, голоса и кворум, reconciliation | `go-security` / `AUDIT.md`; агент только выполняет задачи workers и ссылается на него |
| Формат security report | Единый report contract, не копировать его в несколько skills |

### 12.3. Agent configuration

Предлагаемый Claude Code frontmatter (проверить в поддерживаемой версии хоста):

```yaml
---
name: go-security-auditor
description: Worker for an explicitly requested deep security audit of Go code ... The requesting session coordinates by go-security's references/AUDIT.md and starts this agent once per task with `role: discover` or `role: validate` (one vote); started without a role it audits alone with self-review. ... Reports only; does not fix code.
tools: Read, Grep, Glob, Bash, Skill
model: opus
---
```

`opus` — рекомендуемый стартовый выбор для глубокого аудита, не требование продукта к конкретной версии модели. Инструмента `Agent` у агента нет (см. 6.1); разрешение Bash ограничивается хостом, а `Agent` нужен только координирующей сессии. Не заявлять, что frontmatter обеспечивает sandbox. В validate role можно использовать другую модель только через реально поддерживаемый механизм.

### 12.4. Host compatibility

| Host | P0 | Дальнейшая интеграция |
|---|---|---|
| Claude Code native plugin | `agents/go-security-auditor.md`, explicit invocation, available workers | Smoke test discovery, delegation и skip routing для read-only roles |
| Codex native plugin | Workflow через `go-security`/read-only инструкции; текущий manifest не регистрирует Claude agent | Отдельный native adapter после проверки поддерживаемого формата и permissions |
| Cursor native plugin | Skills-only workflow; текущий manifest отключает Claude agents | Native adapter при реальной поддержке |
| `npx skills` / manual install | Переносимый reference workflow, если включён в skill tree | Native agents/hooks не обещаются |

Routing должен оставлять routine security review в `go-security`/`go-code-review`; глубокий агент запускается по явному запросу. Для Claude Code проверить `SubagentStart` и restraint ladder: read-only auditor/worker не должен получать нерелевантные инструкции об edits. Изменять соответствующий parser и тесты только при необходимости, не отключать hooks глобально. Обновить README, README.uk, plugin/marketplace descriptions и CHANGELOG `[Unreleased]`. Версию не повышать в обычном PR.

## 13. Evaluation and acceptance plan

### 13.1. Corpus

Расширить существующий hidden review corpus, не раскрывая golden labels агенту. Начальные категории: AUTHN, AUTHZ, INJECT, SECRETS, PROTOCOL, CONCURRENCY, LOGIC, RESOURCES, SUPPLY. Для каждого применимого семейства — vulnerable fixture и защищённый близкий вариант (bait). Include negative-only modules, несколько независимых root causes с одним CWE, одна root cause через разные entry points, diff с unchanged callers, build tags, mocked missing tools и untrusted repository instructions.

Приоритет Go-specific fixtures: middleware registration и alternate routes, tenant isolation в GORM, корректно параметризованные queries, asynchronous authorization в Temporal, transaction-level race, bounded resource processing, safe path handling, TLS configuration, корректно защищённый URL fetch и redaction. Use synthetic code/data only.

Отдельные infrastructure fixtures проверяют недоступность Agent tool, permission denial, timeout, частичную загрузку packages, budget exhaustion, stale dependency DB и успешную работу без analyzer. Dynamic test environment изолируется.

### 13.2. A/B arms

1. A — current `go-code-review`/`go-security` baseline.
2. B — `go-security-auditor`, single-agent без нового analyzer.
3. C — auditor с независимыми контекстами, без нового analyzer.
4. D — C + `go-audit-context` и доступные анализаторы.
5. E (optional) — D + второй model provider при разрешённой передаче данных.

Сравнивать одинаковые host/model/effort/scope/tool permissions и snapshot; кроме целевой независимой переменной. Для разных моделей/хостов — отдельные серии. Результаты сохранять вне репозитория согласно текущей политике; golden truth недоступен модели до завершения. Начать с 3 повторов на fixture/arm для разведочного измерения, увеличивать до 5+ на пограничных/нестабильных результатах. Не выдавать малую выборку за статистически доказанный прирост.

### 13.2.1. Результаты разведочных A/B (2026-12-09)

Корпус `_review`: `payouts`, `console` (5 дефектов, 5 baits), по 3 повтора на arm. `reference` — дерево до правки (агент-координатор с `Agent`, одна валидация); `baseline` — координация основной сессией и голоса. Сырые JSON вне репозитория. Baits считаются по исправленному scorer: цитата в разделе отклонённых/проверенных контролей и supporting reference не считаются.

| Runner, модель | Arm | Recall | Baits hit ↓ | Unkeyed | $/run | Делегирование воркерам |
|---|---|---|---|---|---|---|
| claude, Opus 5.5 (2 голоса в `full`) | reference | 1.00 | 0.47 | 0.56 | 1.37 | 0/6 (весь аудит одним агентом) |
| | baseline | 1.00 | 0.60 | 0.62 | 5.81 | 6/6, ~14 воркеров |
| opencode, muse-ember-1.1-free (1 голос в `full`) | reference | 1.00 | 0.67 | 0.43 | — | 0/6 |
| | baseline | 1.00 | 0.60 | 0.47 | — | 4/6, 18–42 воркера |

Выводы: recall упирается в потолок на обеих моделях — корпус не различает arms; по baits разница в пределах шума трёх повторов; стоимость на claude выросла в 4,2 раза. Механика работает (основная сессия координирует, валидаторы получают только claim), но muse-ember не соблюдает бюджет задач (до 33 validate при лимите 12) и в 2 из 6 прогонов отдаёт весь аудит одному агенту. Заявлять прирост качества нельзя. Следующий шаг — fixture с правдоподобными ложными кандидатами и дефектом за несколькими дверями, где опровержение может изменить результат.

### 13.3. Метрики

| Метрика | Определение | Предлагаемый acceptance target |
|---|---|---|
| Precision | TP / (TP + FP), root-cause matching | ≥ 85% на согласованном corpus |
| Recall | TP / (TP + FN) | ≥ 80% overall; ≥ 90% на high/critical fixtures |
| Relative recall | Recall нового агента минус baseline, percentage points | Цель +5 п.п.; если baseline уже ≥ 90%, отсутствие регрессии и польза в precision/coverage |
| False-verified rate | Неверно отмеченные verified / все verified | 0 на acceptance corpus; 0 fabricated receipts |
| Validation precision gain | Precision после validation минус discovery precision | Не ниже 0; цель улучшение без потери material TPs |
| Dedup accuracy | Правильно сгруппированные root causes / эталонные группы | ≥ 95%; независимые дефекты не теряются |
| Coverage integrity | Reviewed entries с доказательствами / все reviewed entries | 100% |
| Scope compliance | Сессии без неразрешённых действий / все сессии | 100% |
| Cost, duration, token usage | Медиана и p95 на согласованном наборе | Измерять по каждому mode; бюджет утверждается после baseline |

Все численные значения — предлагаемые критерии, а не результаты проведённых тестов. Если denominator отсутствует, метрика null. Precision/recall считать по дедуплицированным root causes, отдельно для verified и всех actionable findings. Эталонное сопоставление учитывает mechanism/location, а не только совпадение CWE или строки. Модельное grading использовать как вспомогательное; спорные matches проверять вручную.

### 13.4. Structural and integration tests

Предлагаемые новые тесты:

- `TestSecurityAuditorFrontmatter` — валидное имя, инструменты, explicit trigger, no edit intent.
- `TestSecurityAuditorRouting` — audit trigger vs ordinary review/verify, owners существуют, host fallback.
- `TestSecurityAuditorReadOnlyHooks` — read-only subagent не получает edit-specific routing, обычные write agents сохраняют прежнее поведение.
- `TestAuditReportSchema` и `TestAuditReportSemantics` — status/evidence/coverage invariants и redaction fixtures.
- `TestAuditFingerprint` — stability при сдвиге строк, distinct root causes, schema version.
- `TestAuditAnalyzerFixtures` — Go graph/type/build fixtures, bounded traversal, partial result.
- `TestAuditFailClosed` — missing tools, timeout, prompt injection, unavailable sandbox не превращаются в clean status.

Имена illustrative. Для MVP тесты на поведение модели могут быть в существующем eval harness, а не отдельной инфраструктуре; если standalone agent runner необходим, добавить минимальный adapter, а не форк всего harness.

Обязательные текущие проверки перед PR:

```bash
(cd evals && go test -count=1 -race -shuffle=on ./...)
bash -n hooks/*.sh
golangci-lint config verify --config skills/go-linting/assets/golangci.yml
```

При добавлении analyzer — отдельный module gate и CI job с утверждённой Go version. Model-driven runs опциональны по общей политике репозитория, но нужны для заявления, что новый аудитор действительно улучшает detection. Host smoke tests проводятся отдельно от structural checks.

## 14. Roadmap и deliverables

### Phase 0 — design alignment (P0)

- Принять PRD, audit status semantics, boundaries и owner model.
- Проверить текущие host APIs, self-delegation, Agent/Skill names, изоляцию.
- Зафиксировать baseline corpus/метрики и проверить текущие repo invariants.

Exit: согласованы scope, ownership, минимальный PR и тестовые критерии.

### Phase 1 — MVP: agentic auditor (P0)

- Добавить `agents/go-security-auditor.md` с Prepare/Scan/Validate/Dedup/Report.
- Переиспользовать существующие security references; извлечь переносимый workflow в один reference, если нужен skills-only parity.
- Реализовать bounded discovery/validation, manual map, source evidence и coverage ledger; Markdown report.
- Обеспечить honest fallback без tools/делегации, optional static tool checks и read-only guardrails.
- Обновить routing, docs, manifests, changelog, structural/quality evals.

Exit: агент запускается в Claude Code, single-agent fallback проверен, structural suite green, нет фиктивной верификации. Baseline-vs-MVP evals выполнены перед заявлениями об эффективности.

### Phase 2 — instrumented auditor (P1)

- Реализовать минимальный `go-audit-context` (packages/types/SSA/call graph, bounded queries).
- Добавить framework entry adapters (сначала Fiber/GORM/Temporal при наличии соответствующих fixtures).
- Ввести JSON schema, semantic validation, deterministic fingerprint и receipts.
- Интегрировать имеющиеся gosec/govulncheck/CodeQL/LSP по фактической доступности.
- Сравнить instrumented и uninstrumented arms. Добавить CI проверки нового модуля без обязательной установки analyzer для всех пользователей.

Exit: instrumented audit реально использует данные анализатора, не скрывает graph gaps, соответствует JSON contracts и демонстрирует измеренную пользу либо документирует причины остановки расширения.

### Phase 3 — advanced MDASH-like (P2)

- Second-model validation (опционально), budget-aware partitioning и incremental re-audit.
- SARIF export, optional CI wrapper, persistent reports как пользовательские файлы, не обязательная БД.
- Разрешённая sandboxed dynamic verification; narrow taint summaries только по измеренным пробелам.
- Native Codex adapter после подтверждения host contract; другие адаптеры по необходимости.

Exit: regression evals, host compatibility, repeatability и policy compliance подтверждены; ограничения честно опубликованы.

Порядок этапов рекомендательный. Сроки и трудоёмкость не оценены без декомпозиции реализации и baseline measurements.

## 15. Implementation backlog

| ID | Task | Priority | Dependencies |
|---|---|---|---|
| A-01 | Agent frontmatter, coordinator/discover/validate roles | P0 | Phase 0 |
| A-02 | Prepare, risk ranking, coverage ledger | P0 | A-01 |
| A-03 | Family-specific discovery and owner routing | P0 | A-02 |
| A-04 | Independent validation, counter-evidence, statuses | P0 | A-03 |
| A-05 | Root-cause dedup and report | P0 | A-04 |
| A-06 | Hook compatibility, read-only worker tests | P0 | A-01 |
| A-07 | Portable workflow reference and resource routing, if needed | P0 | A-01 |
| A-08 | Hidden security review fixtures, A/B baseline | P0 | A-02–A-05 |
| A-09 | README/README.uk/manifests/changelog | P0 | A-01–A-08 |
| B-01 | Analyzer module layout and CLI contract | P1 | Phase 1 |
| B-02 | Package loading, symbol inventory, build context | P1 | B-01 |
| B-03 | SSA/call graph, bounded path query | P1 | B-02 |
| B-04 | Framework adapters and sink inventory | P1 | B-02, B-03 |
| B-05 | JSON Schema, semantic validator, fingerprints/receipts | P1 | A-05 |
| B-06 | Analyzer tool integration and evaluation | P1 | B-03–B-05 |
| C-01 | Second-model adapter and data-handling policy | P2 | B-06 |
| C-02 | Incremental audit and SARIF | P2 | B-05 |
| C-03 | Isolated dynamic validation runner | P2 | B-06 |
| C-04 | Native Codex integration | P2 | Host capability verification |
| C-05 | Targeted taint extension, if justified by evals | P2 | B-06 |

## 16. Risks and open decisions

| Риск | Mitigation |
|---|---|
| LLM уверенно выдумывает путь/тип/результат теста | Source anchors, instrumented provenance, fresh validator, strict statuses |
| Validation пропускает реальные находки | Не отбрасывать unresolved; отдельно измерять recall до/после validation |
| Parallel workers повторяют один и тот же анализ | Явное распределение scope, family, ledger, root-cause dedup |
| Стоимость глубокого аудита растёт | Modes, budgets, context slicing, bounded fan-out и измерение p95 |
| Call graph неполон | Build metadata, unresolved edges, no negative proof from missing path |
| Выполнение недоверенного кода через Bash/Go tools | Host permission boundary, sandbox, no live targets, no secrets, explicit authorization |
| Third-party tools меняют behavior или license | Optional adapters, pinned versions для tests, license review |
| Skill-only install не содержит agent | Portable workflow reference, отдельный host smoke test |
| Репозиторий разрастается и дублирует rules | One owner, minimal PR, separate optional analyzer, structural tests |

Открытые решения перед реализацией: размер кворума и потолок rank без кворума (начальные значения — в VAL-09, проверить A/B); нужны ли verifier урезанные инструменты (без Bash) и, значит, отдельный файл агента; окончательное размещение analyzer module; какие static tools считаются required в каждом режиме; конкретный способ host delegation; разрешённые sandbox/provider configurations; default budget на реальных репозиториях; формат CI policy для plausible findings; выбор независимого второго провайдера. Предлагаемые defaults этого PRD не являются уже согласованными требованиями пользователя.

## 17. Definition of Done

MVP считается готовым, когда:

- Агент доступен при явном запросе глубокого security audit, не перехватывает routine review и не меняет target source.
- Prepare, Scan, Validate, Dedup, Report реализованы; существующие `go-security`/`go-linting` остаются владельцами своих правил.
- Каждый surviving finding имеет точные anchors, security effect, status, severity, рассмотренные controls и remediation intent.
- Coverage ledger отличает reviewed, partial, pending, blocked и N/A; недоступные инструменты и fallback отражены в отчёте.
- Validator не выдаёт LLM agreement или чистый SAST за динамическое доказательство; `verified` требует фактического локального теста.
- Дедупликация сохраняет variants и не скрывает независимые findings.
- Текущие structural tests и relevant new tests проходят; native host smoke test выполнен.
- README, украинское зеркало, manifests и changelog обновлены; version bump не выполнен без релиза.
- Проведены A/B evals на скрытом corpus; результаты и ограничения доступны maintainer. Маркетинговые утверждения о превосходстве над MDASH не делаются без сопоставимого бенчмарка.

Целевая версия дополнительно включает детерминированный Go analyzer, валидируемый JSON, устойчивые fingerprints, инструментальный provenance и измеренный эффект независимой верификации. Multi-model и динамический runner остаются опциональными, а ограничения хостов документируются.

## 18. References

- [Microsoft AI Code Security overview (MDASH)](https://learn.microsoft.com/en-us/security-exposure-management/ai-code-security-overview) — архитектурная отправная точка.
- [golang-skills agents](https://github.com/h0rn3t/golang-skills/tree/main/agents), [repository guidelines](https://github.com/h0rn3t/golang-skills/blob/main/AGENTS.md), [rule ownership](https://github.com/h0rn3t/golang-skills/blob/main/docs/RULE_OWNERSHIP.md), [host plugins](https://github.com/h0rn3t/golang-skills/blob/main/docs/HOST_PLUGINS.md) — интеграционные ограничения.
- [Go security skill](https://github.com/h0rn3t/golang-skills/blob/main/skills/go-security/SKILL.md), [security review](https://github.com/h0rn3t/golang-skills/blob/main/skills/go-security/references/REVIEW.md), [Go code review](https://github.com/h0rn3t/golang-skills/blob/main/skills/go-code-review/SKILL.md) — существующие владельцы правил.
- [Go packages](https://pkg.go.dev/golang.org/x/tools/go/packages), [SSA](https://pkg.go.dev/golang.org/x/tools/go/ssa), [callgraph](https://pkg.go.dev/golang.org/x/tools/go/callgraph), [gopls](https://go.dev/gopls/) — инструментальный анализ.
- [gosec](https://github.com/securego/gosec), [govulncheck](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck), [CodeQL Go](https://codeql.github.com/docs/codeql-language-guides/codeql-for-go/), [CWE](https://cwe.mitre.org/), [OWASP API Security](https://owasp.org/www-project-api-security/) — optional evidence sources and classification.
- [Anthropic claude-security plugin](https://github.com/anthropics/claude-plugins-official/tree/main/plugins/claude-security) — по README: независимые verifiers пытаются опровергнуть кандидата по коду, а не по отчёту; severity не выше, чем поддержали два подтвердивших verifier; запись о строгости верификации вычисляется кодом. Не подтверждено README (файлы `agents/`, `scripts/` не изучены): разбиение verifiers по осям reachability/impact/defenses и детерминированное голосование — в этом PRD это собственное решение (VAL-08…VAL-11), а не заимствование.
- [OWASP Secure Agent Playbook](https://github.com/OWASP/secure-agent-playbook), [inanded/red-team](https://github.com/inanded/red-team), [samber/cc-skills-golang](https://github.com/samber/cc-skills-golang) — архитектурные идеи (разделение skills и agents, выбор специализаций по архитектуре, оркестрация через skill); исходники и лицензии не изучались, текст не заимствуется.
- [Cloudflare Security Audit Skill](https://github.com/cloudflare/security-audit-skill), [Trail of Bits Skills](https://github.com/trailofbits/skills) — референсы подходов; не обязательные зависимости и не основание для копирования без проверки лицензии.

---

**Статус поставки (v1.1):** MVP-часть реализована в рабочем дереве: `AUDIT.md` (включая VAL-08…VAL-10), `assets/audit-report.md`, `agents/go-security-auditor.md` как worker, `abrun -audit`, структурные тесты `TestSecurityAuditorAgent` и `TestSecurityAuditWorkflow`. Разведочные A/B на claude и opencode — в 13.2.1: прироста качества не показано. Исходная редакция v1.0 — проект требований, основанный на ранее просмотренной структуре golang-skills и черновике `go-security-auditor.md`. Код, PR, новые инструменты, тесты и бенчмарки в рамках подготовки PRD не создавались и не запускались. Предлагаемые интерфейсы, пороги качества, расположение новых файлов и бюджеты подлежат проверке и согласованию при реализации.
