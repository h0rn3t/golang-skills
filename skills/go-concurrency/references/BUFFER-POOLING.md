# Buffer Pooling with Channels

> Sources: source/effective-go/effective_go.html (A leaky buffer); https://pkg.go.dev/net/http#RoundTripper
> Authority: advisory
> Last verified: 2026-10-11

Use a buffered channel as a free list to reuse allocated buffers, avoiding
repeated allocations. This "leaky buffer" pattern uses `select` with `default`
for non-blocking operations.

```go
var freeList = make(chan *bytes.Buffer, 100)

func getBuffer() *bytes.Buffer {
    select {
    case b := <-freeList:
        return b
    default:
        return new(bytes.Buffer)
    }
}

func putBuffer(b *bytes.Buffer) {
    if b.Cap() > 64<<10 {
        return // oversized: drop it, or the list pins the peak size
    }
    b.Reset()
    select {
    case freeList <- b:
    default: // free list full: drop b for the GC
    }
}
```

## Production Alternative

For a [measured allocation cost](../../go-performance/SKILL.md#benchmarking-and-profiling),
consider `sync.Pool`. Copy any data that leaves the function before you
return the buffer. The next `getBuffer` can reuse its backing array.

```go
var bufferPool = sync.Pool{
    New: func() any {
        return new(bytes.Buffer)
    },
}

func getBuffer() *bytes.Buffer {
    return bufferPool.Get().(*bytes.Buffer)
}

func putBuffer(b *bytes.Buffer) {
    if b.Cap() > 64<<10 {
        return // oversized: drop it, or the pool pins the peak size
    }
    b.Reset()
    bufferPool.Put(b)
}

func render(name string) []byte {
    buf := getBuffer()
    defer putBuffer(buf)
    fmt.Fprintf(buf, "hello %s", name)
    return bytes.Clone(buf.Bytes()) // not buf.Bytes(): putBuffer hands this array to the next caller
}
```

**HTTP request bodies.** Never return a request body buffer to the pool.
The transport may read it after `Do` returns and, on HTTP/2, after it closes
the body ([go-http](../../go-http/SKILL.md#clients)).
Avoid both a deferred `putBuffer` around `Do` and a body `Close` hook.

`sync.Pool` supports concurrent use and can improve performance under load.
The garbage collector can clear pooled items. You need no pool-size bound,
but you must cap buffer capacity before each return. For example, `fmt`
drops print buffers larger than 64 KiB
([golang.org/issue/23199](https://golang.org/issue/23199)).
