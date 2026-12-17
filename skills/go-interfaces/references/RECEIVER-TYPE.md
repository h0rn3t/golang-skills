# Receiver Type: Pointer vs Value

> Sources: source/golang-wiki/CodeReviewComments.md (Receiver Type)
> Authority: advisory
> Last verified: 2026-09-10

When in doubt, use a pointer receiver.

## When to Use Pointer Receiver

- Use a pointer if the method changes the receiver or if changes by
  concurrent or called methods must remain visible on the original.
- Use a pointer for a type that contains `sync.Mutex` or another lock.
- Prefer a pointer for a large struct or array. Consider the cost of passing
  all its elements as arguments.
- Prefer a pointer when elements point to mutable data and a pointer
  makes the intent clearer.

## When to Use Value Receiver

- Use a value for a map, function or channel.
- Use a slice value when the method neither reslices nor reallocates it.
- Use a value for basic types such as `int` and `string` and small immutable
  structs. See the decoder exception for `time.Time` and `netip.Addr`.

## Consistency Rule

**Don't mix receiver types**. Choose either pointers or struct types for all
available methods on a type. If any method needs a pointer receiver, use pointer
receivers for all methods.

The exception is a value type whose only pointer methods are decoders
(`UnmarshalJSON`, `UnmarshalText`, `Scan`): its encoders and `String` stay on
the value. For values that are not addressable, `encoding/json` v1 and `fmt` skip these
methods on `*T`. Both print the raw value without an error. See the pair in
[go-interfaces](../SKILL.md#receiver-type).
