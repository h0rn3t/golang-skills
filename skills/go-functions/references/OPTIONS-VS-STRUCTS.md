# Functional Options vs Config Structs

> Sources: source/google-go-styleguide/best-practices.md; source/uber-go-style/style.md; [Go comparison rules](https://go.dev/ref/spec#Comparison_operators); [Go compatibility](https://go.dev/doc/go1compat)
> Authority: project policy
> Last verified: 2026-10-01

Choose the configuration API from actual caller needs. Consider who uses
the API, how it must grow and how much complexity each choice adds.

Keep the repository's option convention. Without a convention, start with
function-valued options for simple updates. Use concrete option types only
if callers need their capabilities. Test constructor behavior. An interface
cannot guarantee that its options are comparable.

## Contents

- [Decision Framework](#decision-framework)
- [Config Struct Pattern](#config-struct-pattern)
- [Comparison](#comparison)
- [When to Prefer Config Structs](#when-to-prefer-config-structs)
- [When to Prefer Functional Options](#when-to-prefer-functional-options)
- [Caller Ergonomics](#caller-ergonomics)
- [Functional Options Implementation](#functional-options-implementation)
- [Hybrid Approach](#hybrid-approach)

## Decision Framework

```
Need optional configuration?
├─ Internal or test-only API?
│   └─ Config struct (simpler, less boilerplate)
├─ All options usually specified together?
│   └─ Config struct (one literal, no With* ceremony)
├─ Public API with independently optional, growing settings?
│   └─ Consider functional options if they improve call sites
└─ Validation or interdependencies?
    └─ Either form; validate the final configuration in the constructor
```

Keep required inputs separate. Use the option count to review caller needs.
Do not apply a fixed threshold. Distinguish an unset value from an explicit
zero when the contract requires it. Validate after applying overrides to defaults.

## Config Struct Pattern

A config struct groups optional parameters into a single struct passed to the
constructor. Zero values serve as defaults, or provide a `DefaultConfig()`.

**Good**
```go
type Config struct {
    Timeout  time.Duration // zero = no timeout
    MaxRetry int           // zero = no retries
    Logger   *slog.Logger  // nil = discard
}

func NewClient(addr string, cfg Config) *Client {
    if cfg.Logger == nil {
        cfg.Logger = slog.New(slog.DiscardHandler)
    }
    return &Client{addr: addr, cfg: cfg}
}
```

```go
c := NewClient("localhost:8080", Config{
    Timeout:  5 * time.Second,
    MaxRetry: 3,
})
```

**Bad** — Relying on unexported config fields in a public API:
```go
type config struct {  // unexported: callers can't construct it
    timeout time.Duration
}

func NewClient(addr string, cfg config) *Client { ... }
```

### When Zero Values Don't Work

If zero is valid and differs from the default, use a pointer field or a sentinel
value. For example, a timeout of 0 can mean "no timeout" when the default is 30s.

```go
type Config struct {
    Timeout *time.Duration // nil = use default (30s), zero = no timeout
}

func NewClient(addr string, cfg Config) *Client {
    if cfg.Timeout == nil {
        cfg.Timeout = new(30 * time.Second) // new(expr)
    }
    return &Client{addr: addr, cfg: cfg}
}

c := NewClient(addr, Config{Timeout: new(5 * time.Second)})
off := NewClient(addr, Config{Timeout: new(time.Duration(0))}) // new(0) is *int
```

## Comparison

| Aspect | Functional Options | Config Struct |
|--------|-------------------|---------------|
| **Boilerplate** | Option type + With* functions; concrete types add methods | Low (one struct) |
| **Extensibility** | Add `With*`; preserve existing defaults and behavior | Adding fields preserves keyed literals; unkeyed callers can break |
| **Backward compat** | Preserve required parameters and option semantics | Preserve zero-value meaning and constructor semantics |
| **Defaults** | Built into constructor | Zero values or `DefaultConfig()` |
| **Validation** | In constructor, after every option is applied | In constructor after struct received |
| **Discoverability** | `With*` functions appear in godoc | All fields visible in one struct |
| **Testability** | Assert configured behavior; compare only known comparable values | Assert fields/behavior; slices and maps also prevent `==` |
| **Caller experience** | Only specify what differs from defaults | Keyed literals can omit fields and be shared as data |
| **Zero-value ambiguity** | None — unset options not applied | May need pointer fields |

## When to Prefer Config Structs

- **Internal APIs** — less ceremony, easier to read at call sites
- **Simple settings** — consider whether named fields already clarify the call
- **All options typically set together** — no benefit to variadic style
- **Validation is straightforward** — the constructor can validate a config struct too
- **Options are data, not behavior** — struct fields map naturally

```go
srv := NewServer(Config{
    Port:    8080,
    TLSCert: "/path/to/cert.pem",
    TLSKey:  "/path/to/key.pem",
})
```

## When to Prefer Functional Options

- **Public/library APIs** — callers shouldn't track internal config evolution
- **Several settings** that are independently optional at call sites
- **Complex defaults** — default computation depends on other options
- **Options may grow** — new `With*` functions are purely additive

```go
srv := NewServer(
    WithPort(8080),
    WithTLS("/path/to/cert.pem", "/path/to/key.pem"),
    WithLogger(logger),
)
```

## Caller Ergonomics

Functional options are most valuable when they keep call sites focused on the
settings that differ from defaults.

**Before** — positional optional arguments hide meaning and force callers to
remember default sentinel values:

```go
conn, err := db.Open(addr, false, slog.New(slog.DiscardHandler), 30*time.Second)
```

**After** — options name each non-default setting and allow the rest to stay
inside the constructor:

```go
conn, err := db.Open(
    addr,
    db.WithCache(false),
    db.WithLogger(logger),
)
```

## Functional Options Implementation

For simple updates, use a function type. This avoids a type and method per setting.
Keep required inputs separate. Apply options to the defaults.
Validate the result before allocating external resources.
Document the effect of repeating an option.

The following excerpt defines an option that updates one setting:

```go
type Config struct {
    cache bool
}

type Option func(*Config)

func WithCache(c bool) Option {
    return func(opts *Config) {
        opts.cache = c
    }
}
```

Apply each option with `o(&cfg)` in the constructor. An interface with an
unexported method remains useful when an existing API requires it or concrete
option values provide needed inspection or other behavior:

```go
type Option interface {
    apply(*Config)
}
```

Function values cannot be compared to each other with `==`; interface values
also panic on equality when their matching dynamic type is not comparable.
Named function types can have methods and implement interfaces. Choose by API
needs and repository convention, and test observable configured behavior.

## Hybrid Approach

For APIs that need both convenience and extensibility, accept a config struct
for common settings and functional options for advanced overrides:

```go
func NewServer(cfg Config, opts ...Option) *Server {
    s := &Server{cfg: cfg}
    for _, o := range opts {
        o(&s.cfg)
    }
    return s
}
```

Use this sparingly — it adds complexity. Prefer one approach per API.
