# proto-service-mesh-go

> This repository has moved to [proto-service-mesh/go](https://github.com/Paymentbox-com/proto-service-mesh/tree/main/go) and is archived. The module is now
> `github.com/Paymentbox-com/proto-service-mesh/go`, and its releases are tagged `go/vX.Y.Z`.

proto-service-mesh-go is the Go implementation of the
[Proto Service Mesh API](https://github.com/Paymentbox-com/proto-service-mesh-api).
It carries protobuf messages over any transport that implements the
[Service Mesh API Specification](https://github.com/Paymentbox-com/service-mesh-api)
through the Go contract in
[service-mesh-go](https://github.com/Paymentbox-com/service-mesh-go).

This library implements the Proto Service Mesh API v0.13.0.

This library is compatible with the Service Mesh API Specification v0.5.0.

The `protomesh` package holds the specification's non-generated types:
* `TransportRouter`
* `Registry`
* `RPCRuntime`
* `MeshError`

It also holds the generic helpers that generated code calls:
* `NewEndpoint`
* `NewSubscriber`
* `Call`
* `Publish`

Generated code comes from `proto-service-mesh-gen` in the specification
repository and lives in a definitions project.

## Install

The module is `github.com/Paymentbox-com/proto-service-mesh-go`, and its one
package, `protomesh`, is imported as
`github.com/Paymentbox-com/proto-service-mesh-go/protomesh`.

```sh
go get github.com/Paymentbox-com/proto-service-mesh-go
```

```go
import "github.com/Paymentbox-com/proto-service-mesh-go/protomesh"
```

Requires Go 1.26 or newer. The module depends on
`github.com/Paymentbox-com/service-mesh-go/mesh`, `google.golang.org/protobuf`,
and `google.golang.org/genproto/googleapis/rpc`.

No transport is a dependency. The application adds the transport module it uses.

## Usage

An application uses this library through the generated code that depends on it. The
[Proto Service Mesh API](https://github.com/Paymentbox-com/proto-service-mesh-api) describes how Go code is
generated from `.proto` files.

### Reference Examples

The examples in these docs use the reference definitions in `internal/testproto/definitions/`. They declare
`shop.OrderService`, with a `ROUTE` method `Place` and a `TOPIC` method `Placed`, in deployment group `shop` over the
transport named `mem`, the in-memory transport the tests use. The generated package is `shop`, and the generated
per-transport maps are in `servicemaps`. The generated code is in `internal/testproto/`, written by
`proto-service-mesh-gen` as a consumer would generate it, and described under [Generated Code](docs/generated-code.md).

## Documentation

- [Setup](docs/setup.md): configuring the `TransportRouter`, registering services, and running an `RPCRuntime`
- [Handlers](docs/handlers.md): implementing an `RPCService`, endpoint and subscriber handlers, returning errors, reply metadata, and message metadata
- [Calling](docs/calling.md): calling generated clients, metadata and transport options, reply metadata, and the wire format
- [MeshError](docs/mesherror.md): constructing and reading `MeshError`, and the errors the library returns
- [Generated Code](docs/generated-code.md): the generated reference output for Go, and what generated code relies on in this package
- [Public API](docs/public-api.md): every exported name in `protomesh`
- [Development](docs/development.md): the specification protos, the recipes, and the tests
