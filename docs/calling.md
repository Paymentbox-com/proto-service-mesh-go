# Calling

An application calls a service through its [generated
client](generated-code.md), a package-level variable with one method per rpc
method. Every call looks up the transport's `Client` through the router, so the
same calling code works in a process that serves and in one that only calls,
once the router holds a client for the transport, as described under
[Setup](setup.md).

Each method takes the context, the request, and a metadata map. A `ROUTE`
method returns the decoded response, the reply's metadata, and an error. A
`TOPIC` method publishes and returns an error or nil.

```go
md := map[string]string{
    "Tenant": "acme",
    protomesh.TransportOptionPrefix + "request_timeout": "2000",
}

order, reply, err := shop.OrderClient.Place(ctx, &shop.Order{Item: proto.String("book")}, md)

var me *protomesh.MeshError
switch {
case err == nil:
    fmt.Println(order.GetId(), reply["Request-Id"])
case errors.As(err, &me):
    // me.Code(), me.Message(), me.Details(); a detail unpacks with UnmarshalTo
    for _, d := range me.Details() {
        var info errdetails.ErrorInfo
        if d.UnmarshalTo(&info) == nil {
            fmt.Println(info.GetReason())
        }
    }
case errors.Is(err, protomesh.ErrUnknownTransport):
    // the target's transport is not configured on the router
default:
    // a Service Mesh API or transport error, unchanged, such as
    // mesh.ErrKindMismatch or the transport's timeout error
}

event := &shop.Order{Id: proto.String("o-1"), Item: proto.String("book")}
err = shop.OrderClient.Placed(ctx, event, md)
```

## Metadata and Transport Options

The keys of the metadata map that start with `Transport-Option-`
(`protomesh.TransportOptionPrefix`) are transport options. `Call` and
`Publish` remove them from the message metadata, so they are not sent with the
message, and pass each one to the transport's `Request` or `Publish` options
with the prefix removed. The match is exact and case-sensitive.

For example, `Transport-Option-request_timeout: 2000` reaches the transport as
the option `request_timeout: 2000`.

A generated target carries its method's transport options in its metadata, as
defaults. The transport reads a caller's options before the target's, so a
caller's `request_timeout` replaces the one on the target for that call.

What the transport does with an option is up to the transport. It may send a
value based on an option along with the message, such as the time left before
a timeout, and each transport documents which of its options it sends and how.

Every other key is sent as message metadata. The caller's map is not modified.
A nil map sends a message whose only metadata is `Mesh-Content-Type`, with no
options.

## Reply Metadata

The map a `ROUTE` method returns is a copy of the reply's metadata, on a
successful reply and on a `*MeshError` reply. It is nil when no reply
arrived, such as on a transport error. Reply metadata never carries keys that
start with `Transport-Option-`. The serving side drops them from what a handler
sets with `SetReplyMetadata`, and the calling side drops them from the reply
it receives.

## Reply Decoding

`Call` reads `Mesh-Status` on the reply before the payload, or `Grpc-Status`
when the reply has no `Mesh-Status`. When either is set, the payload is
decoded as `google.rpc.Status` and returned as a `*MeshError`, whose code is
the one inside the `Status`. When neither is set, the payload is decoded as
the response type.

A payload that does not decode returns an `INTERNAL` (13) `*MeshError` whose
message names the expected type, such as
`reply does not decode as shop.Order: ...`. A request that does not encode
returns an `INTERNAL` `*MeshError` the same way, from `Call` and from
`Publish`.

A transport name the router does not hold returns `ErrUnknownTransport`, a
library error listed under [Library Errors](mesherror.md#library-errors).
Errors from the Service Mesh API and from the transport are returned
unchanged.

## Wire Format

Every message the package sends carries the metadata
`Mesh-Content-Type: application/x-protobuf`. A `Mesh-Content-Type` in the
metadata map is overwritten, and a `Mesh-Status`, `Content-Type`, or
`Grpc-Status` is dropped.

A reply that reports a `*MeshError` also carries `Mesh-Status`, the code as a
decimal integer string, and its payload is the encoded `google.rpc.Status`.
Every other payload is the message's binary protobuf encoding.

## Older Versions

Versions before v0.18.0 send `Content-Type` in place of `Mesh-Content-Type`
and `Grpc-Status` in place of `Mesh-Status`. Those keys are deprecated, and a
later version stops reading and writing them.

- A request that carries `Content-Type` without `Mesh-Content-Type` comes from
  an older version. Its reply also carries `Content-Type`, and `Grpc-Status`
  beside `Mesh-Status` for a `*MeshError`.
- `Call` reads `Grpc-Status` when a reply has no `Mesh-Status`.
- The first message on a target that carries `Content-Type` without
  `Mesh-Content-Type`, or `Grpc-Status` without `Mesh-Status`, logs a warning
  through `slog.Default()` naming the key and the target. Later messages on
  that target with the same key log nothing.
