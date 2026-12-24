# Time on the Wire

> Sources: source/uber-go-style/style.md (Use "time" to handle time, Start Enums at One, Use field tags in marshaled structs)
> Authority: advisory
> Last verified: 2026-09-29

## Use time.Time and time.Duration

Use the `time` package for time values in process. A raw integer appears
only on the wire, with its unit in the field name ([JSON Fields](#json-fields)).

### JSON Fields

Use `time.Duration` in process. Choose an explicit representation on the wire.

- In `encoding/json/v2`, both `Marshal` and `Unmarshal` fail by default
  with `no default representation` for durations.
- JSON v1 writes durations as bare nanoseconds.
- Both versions support `time.Time` as an RFC 3339 string.

**Bad**
```go
type Config struct {
  Interval int           `json:"interval"` // unit unknown
  Timeout  time.Duration `json:"timeout"`  // json/v2: an error; v1: nanoseconds
}
```

### Millisecond input

**Good**: an integer with the unit in the name, converted at the boundary

```go
type Config struct {
  IntervalMillis int64 `json:"intervalMillis"`
}

// The range check comes before the multiply: one millisecond past the limit
// wraps to a negative Duration, which fires a timer at once.
func (c Config) interval() (time.Duration, error) {
  const limit = math.MaxInt64 / int64(time.Millisecond)
  if c.IntervalMillis < 0 || c.IntervalMillis > limit {
    return 0, fmt.Errorf("intervalMillis %d out of range [0, %d]", c.IntervalMillis, limit)
  }
  return time.Duration(c.IntervalMillis) * time.Millisecond, nil
}
```

### Human-readable duration

**Good**: a string, when people write the value by hand

```go
type Config struct {
  Timeout string `json:"timeout"` // "1m30s"
}

func (c Config) timeout() (time.Duration, error) {
  d, err := time.ParseDuration(c.Timeout)
  if err != nil {
    return 0, fmt.Errorf("timeout: %w", err)
  }
  if d <= 0 { // "0s" and "-1s" parse; a zero http.Client.Timeout means no limit
    return 0, fmt.Errorf("timeout %q: want a positive duration", c.Timeout)
  }
  return d, nil
}
```

An existing wire format that carries nanoseconds keeps working under v2 with
the `jsonv1.FormatDurationAsNano(true)` option
([JSON-V2.md](../../go-http/references/JSON-V2.md) owns the v2 defaults).

## Calendar and precision

Store instants in UTC. For a local deadline load the named location and
define a policy for skipped or repeated wall times. Use AddDate for tomorrow
at the same local time and Add for elapsed time. Across a DST transition
test both the displayed local hour and the 23 or 25 hours elapsed.

For exact quantities define units and rounding at the boundary. Use checked
integer minor units for fixed-scale amounts. Test ties, negative values and
overflow before scaling. Reserve tolerances for approximate measurements.
