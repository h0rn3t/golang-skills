# gRPC Servers and Clients

> Sources: `google.golang.org/grpc` v1.84 package docs and source (`server.go`, `clientconn.go`, `status`, `health`, `test/bufconn`); protoc-gen-go-grpc generated code
> Authority: advisory (module forms, not stdlib)
> Last verified: 2026-10-26 against grpc v1.84.0

Keep existing generated code and interceptors. For interceptor and stream authorization
and peer identity, see [go-security](../../go-security/references/ACCESS-CONTROL.md#service-identity).

## Errors cross the wire as a status

Return `status.Error(codes.X, msg)`. Map domain errors once in the handler
with `errors.Is`. Map dependency statuses there too.

| Error | Code |
|---|---|
| Missing resource | `NotFound` |
| Duplicate | `AlreadyExists` |
| Invalid input | `InvalidArgument` |
| State conflict | `FailedPrecondition` |
| Dependency down | `Unavailable` (clients may retry) |
| Unexpected failure | `codes.Internal` with generic text |

Log unexpected causes on the server. Never send database error text with
`status.Errorf(codes.Internal, "lookup: %v", err)`.

Ordinary errors expose `Error()` as `codes.Unknown`. `context.Canceled`
and `context.DeadlineExceeded` map to their own codes. Never wrap a dependency
status with `%w`. The server calls `status.FromError`. Wrapping `Unauthenticated`
with `fmt.Errorf("load profile: %w", err)` exposes that code and all dependency text.
On the client, `status.Code(err)` also recognizes wrapped statuses.

## Generated servers embed by value

Embed `pb.UnimplementedFooServer` by value. Never embed
`*pb.UnimplementedFooServer`. New methods then return
`Unimplemented` without breaking builds. A nil `*pb.UnimplementedFooServer`
makes `RegisterFooServer` panic at startup.

## Clients

- Use `grpc.NewClient(target, opts...)`. Avoid deprecated `grpc.Dial` and
  `DialContext`. `NewClient` connects on the first call. It ignores
  `WithBlock` and `WithTimeout`.
- For a bare `host:port`, expect `dns` resolution. `Dial` used `passthrough`.
  For a test target without a resolvable name, specify `passthrough:///`.
- Share one `*grpc.ClientConn` per target across requests and goroutines. Close it at shutdown.
- Use `context.WithTimeout` per call. Pass the server's `ctx` and its deadline downstream.

## Shutdown

Bound `GracefulStop`. It waits for all RPCs, and an open stream never finishes.
On timeout, call `Stop` to close every connection.

```go
health.Shutdown() // NOT_SERVING first, so balancers drain this instance
done := make(chan struct{})
go func() { srv.GracefulStop(); close(done) }()
select {
case <-done:
case <-time.After(10 * time.Second):
	srv.Stop()
}
```

`health` is the `google.golang.org/grpc/health` server registered beside the
service; `SetServingStatus` reports one service, `Shutdown` all of them.

## Testing

Use `test/bufconn` to run the real server and interceptors in memory.

```go
lis := bufconn.Listen(1 << 20)
srv := grpc.NewServer()
pb.RegisterFooServer(srv, newServer(store))
go func() { _ = srv.Serve(lis) }() // returns once the cleanup stops the server
t.Cleanup(srv.Stop)

conn, err := grpc.NewClient("passthrough:///bufnet",
	grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
		return lis.DialContext(ctx)
	}),
	grpc.WithTransportCredentials(insecure.NewCredentials()))
if err != nil {
	t.Fatal(err)
}
t.Cleanup(func() { _ = conn.Close() }) // the test is over: nothing reads a close error
client := pb.NewFooClient(conn)
```

Assert on `status.Code(err)`, never on the error text, and add a stream case
that stays open past the shutdown deadline when the code owns shutdown.

## Protobuf evolution

Reserve removed field numbers and names. Preserve wire types and distinguish
absent fields from explicit zero where callers rely on presence. Test old
readers against new writers and the reverse. Check JSON names, unknown enum
values and generated client compatibility separately from binary decoding.
