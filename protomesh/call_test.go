package protomesh_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Paymentbox-com/proto-service-mesh-go/internal/memtransport"
	"github.com/Paymentbox-com/proto-service-mesh-go/internal/testproto/shop"
	"github.com/Paymentbox-com/proto-service-mesh-go/protomesh"
	"github.com/Paymentbox-com/service-mesh-go/mesh"
	"google.golang.org/genproto/googleapis/rpc/code"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"
)

func TestCallSendsTheEncodedRequestAndDecodesTheReply(t *testing.T) {
	var got *shop.Order
	hub := serveMem(t, shop.OrderService{
		Place: func(_ context.Context, req *shop.Order) (*shop.Order, error) {
			got = req
			return order("reply"), nil
		},
	})

	resp, _, err := protomesh.Call[*shop.Order, *shop.Order](context.Background(), shop.OrderTargets.Place, order("ask"), nil)
	if err != nil {
		t.Fatal(err)
	}

	if got.GetId() != "ask" {
		t.Errorf("handler received %v", got)
	}
	if resp.GetId() != "reply" {
		t.Errorf("Call returned %v", resp)
	}
	sent := hub.Runtimes()[0].Client().(*memtransport.Client).Requests()
	if len(sent) != 1 {
		t.Fatalf("Request ran %d times, want 1", len(sent))
	}
	if !sent[0].Message.Target.Equal(shop.OrderTargets.Place) {
		t.Errorf("sent to %v", sent[0].Message.Target)
	}
	if len(sent[0].Message.Metadata) != 1 || sent[0].Message.Metadata[protomesh.MeshContentTypeKey] != protomesh.ContentTypeProtobuf {
		t.Errorf("sent metadata = %v, want only Mesh-Content-Type", sent[0].Message.Metadata)
	}
	var wire shop.Order
	if err := proto.Unmarshal(sent[0].Message.Payload, &wire); err != nil {
		t.Fatal(err)
	}
	if wire.GetId() != "ask" {
		t.Errorf("sent payload decodes to %v", &wire)
	}
}

func TestCallSendsTheMetadataAsMessageMetadata(t *testing.T) {
	hub := serveMem(t, shop.OrderService{
		Place: func(context.Context, *shop.Order) (*shop.Order, error) { return &shop.Order{}, nil },
	})

	_, _, err := shop.OrderClient.Place(context.Background(), &shop.Order{}, map[string]string{
		"Request-Id": "7", protomesh.MeshContentTypeKey: "text/plain", "Content-Type": "text/plain", "Grpc-Status": "5",
	})
	if err != nil {
		t.Fatal(err)
	}

	sent := hub.Runtimes()[0].Client().(*memtransport.Client).Requests()[0]
	if sent.Message.Metadata["Request-Id"] != "7" {
		t.Errorf("sent metadata = %v, want Request-Id", sent.Message.Metadata)
	}
	if sent.Message.Metadata[protomesh.MeshContentTypeKey] != protomesh.ContentTypeProtobuf {
		t.Errorf("Mesh-Content-Type = %q, want the package's value over the caller's", sent.Message.Metadata[protomesh.MeshContentTypeKey])
	}
	for _, k := range []string{"Content-Type", "Grpc-Status"} {
		if v, ok := sent.Message.Metadata[k]; ok {
			t.Errorf("%s = %q, want the caller's value dropped", k, v)
		}
	}
	if len(sent.Options) != 0 {
		t.Errorf("options = %v, want none", sent.Options)
	}
}

func TestCallPassesOptionKeysAsTransportOptions(t *testing.T) {
	hub := serveMem(t, shop.OrderService{
		Place: func(context.Context, *shop.Order) (*shop.Order, error) { return &shop.Order{}, nil },
	})
	md := map[string]string{"Request-Id": "7", "Transport-Option-request_timeout": "2000"}

	if _, _, err := shop.OrderClient.Place(context.Background(), &shop.Order{}, md); err != nil {
		t.Fatal(err)
	}

	sent := hub.Runtimes()[0].Client().(*memtransport.Client).Requests()[0]
	if len(sent.Options) != 1 || sent.Options["request_timeout"] != "2000" {
		t.Errorf("options = %v, want only request_timeout 2000", sent.Options)
	}
	if len(sent.Message.Metadata) != 2 || sent.Message.Metadata["Request-Id"] != "7" {
		t.Errorf("sent metadata = %v, want Request-Id and Mesh-Content-Type only", sent.Message.Metadata)
	}
	if len(md) != 2 || md["Transport-Option-request_timeout"] != "2000" {
		t.Errorf("caller's map = %v, want it unchanged", md)
	}
}

func TestCallReturnsTheMeshErrorAReplyCarries(t *testing.T) {
	serveMem(t, shop.OrderService{
		Place: func(context.Context, *shop.Order) (*shop.Order, error) {
			return nil, protomesh.NewMeshError(code.Code_NOT_FOUND, "no such key", &errdetails.ErrorInfo{Reason: "GONE"})
		},
	})

	resp, _, err := shop.OrderClient.Place(context.Background(), &shop.Order{}, nil)

	if resp != nil {
		t.Errorf("resp = %v, want nil", resp)
	}
	var me *protomesh.MeshError
	if !errors.As(err, &me) {
		t.Fatalf("err = %v, want *MeshError", err)
	}
	if me.Code() != code.Code_NOT_FOUND || me.Message() != "no such key" {
		t.Errorf("MeshError = %v %q", me.Code(), me.Message())
	}
	var info errdetails.ErrorInfo
	if len(me.Details()) != 1 || me.Details()[0].UnmarshalTo(&info) != nil || info.GetReason() != "GONE" {
		t.Errorf("Details = %v, want one ErrorInfo GONE", me.Details())
	}
}

func TestCallReturnsTheMeshErrorOfAReplyFromAnOlderVersion(t *testing.T) {
	logs := captureWarnings(t)
	serveRaw(t, []mesh.Endpoint{{Target: shop.OrderTargets.Place, Handler: func(context.Context, mesh.Message) (mesh.Message, error) {
		md := map[string]string{"Content-Type": protomesh.ContentTypeProtobuf, "Grpc-Status": "5"}
		return mesh.Message{Metadata: md, Payload: mustMarshal(t, protomesh.NewNotFoundError("no such key").Proto())}, nil
	}}}, nil)

	_, _, err := shop.OrderClient.Place(context.Background(), &shop.Order{}, nil)

	var me *protomesh.MeshError
	if !errors.As(err, &me) {
		t.Fatalf("err = %v, want *MeshError", err)
	}
	if me.Code() != code.Code_NOT_FOUND || me.Message() != "no such key" {
		t.Errorf("MeshError = %v %q", me.Code(), me.Message())
	}
	for _, want := range []string{"key=Content-Type replacement=Mesh-Content-Type", "key=Grpc-Status replacement=Mesh-Status"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("logged %q, want a warning with %s", logs.String(), want)
		}
	}
}

func TestCallReturnsTheReplyMetadataOfASuccessfulReply(t *testing.T) {
	serveMem(t, shop.OrderService{
		Place: func(ctx context.Context, _ *shop.Order) (*shop.Order, error) {
			protomesh.SetReplyMetadata(ctx, map[string]string{"Request-Id": "7"})
			return &shop.Order{}, nil
		},
	})

	_, md, err := shop.OrderClient.Place(context.Background(), &shop.Order{}, nil)
	if err != nil {
		t.Fatal(err)
	}

	if len(md) != 2 || md["Request-Id"] != "7" || md[protomesh.MeshContentTypeKey] != protomesh.ContentTypeProtobuf {
		t.Errorf("reply metadata = %v, want Request-Id and Mesh-Content-Type", md)
	}
}

func TestCallReturnsTheReplyMetadataOfAMeshErrorReply(t *testing.T) {
	serveMem(t, shop.OrderService{
		Place: func(ctx context.Context, _ *shop.Order) (*shop.Order, error) {
			protomesh.SetReplyMetadata(ctx, map[string]string{"Retry-After": "30"})
			return nil, protomesh.NewNotFoundError("no such key")
		},
	})

	_, md, err := shop.OrderClient.Place(context.Background(), &shop.Order{}, nil)

	var me *protomesh.MeshError
	if !errors.As(err, &me) {
		t.Fatalf("err = %v, want *MeshError", err)
	}
	if md["Retry-After"] != "30" || md[protomesh.MeshStatusKey] != "5" {
		t.Errorf("reply metadata = %v, want Retry-After and Mesh-Status 5", md)
	}
}

func TestCallDropsOptionKeysFromTheReplyMetadata(t *testing.T) {
	serveRaw(t, []mesh.Endpoint{{Target: shop.OrderTargets.Place, Handler: func(context.Context, mesh.Message) (mesh.Message, error) {
		md := map[string]string{"Request-Id": "7", "Transport-Option-request_timeout": "2000"}
		return mesh.Message{Metadata: md, Payload: mustMarshal(t, order("reply"))}, nil
	}}}, nil)

	_, md, err := shop.OrderClient.Place(context.Background(), &shop.Order{}, nil)
	if err != nil {
		t.Fatal(err)
	}

	if len(md) != 1 || md["Request-Id"] != "7" {
		t.Errorf("reply metadata = %v, want only Request-Id", md)
	}
}

func TestCallReturnsInternalForAnUndecodableResponse(t *testing.T) {
	serveRaw(t, []mesh.Endpoint{{Target: shop.OrderTargets.Place, Handler: func(context.Context, mesh.Message) (mesh.Message, error) {
		return mesh.Message{Payload: garbage}, nil
	}}}, nil)

	_, _, err := shop.OrderClient.Place(context.Background(), &shop.Order{}, nil)

	var me *protomesh.MeshError
	if !errors.As(err, &me) {
		t.Fatalf("err = %v, want *MeshError", err)
	}
	if me.Code() != code.Code_INTERNAL || !strings.HasPrefix(me.Message(), "reply does not decode as shop.Order: ") {
		t.Errorf("MeshError = %v %q, want INTERNAL naming the response type", me.Code(), me.Message())
	}
}

func TestCallReturnsInternalForAnUndecodableStatusPayload(t *testing.T) {
	serveRaw(t, []mesh.Endpoint{{Target: shop.OrderTargets.Place, Handler: func(context.Context, mesh.Message) (mesh.Message, error) {
		return mesh.Message{Metadata: map[string]string{protomesh.MeshStatusKey: "5"}, Payload: garbage}, nil
	}}}, nil)

	_, _, err := shop.OrderClient.Place(context.Background(), &shop.Order{}, nil)

	var me *protomesh.MeshError
	if !errors.As(err, &me) {
		t.Fatalf("err = %v, want *MeshError", err)
	}
	if me.Code() != code.Code_INTERNAL || !strings.HasPrefix(me.Message(), "reply does not decode as google.rpc.Status: ") {
		t.Errorf("MeshError = %v %q, want INTERNAL naming google.rpc.Status", me.Code(), me.Message())
	}
}

func TestCallPassesTransportErrorsThroughWithNoReplyMetadata(t *testing.T) {
	serveRaw(t, nil, nil)

	_, md, err := shop.OrderClient.Place(context.Background(), &shop.Order{}, nil)

	if !errors.Is(err, memtransport.ErrNoReceiver) {
		t.Errorf("err = %v, want the transport's error unchanged", err)
	}
	if md != nil {
		t.Errorf("reply metadata = %v, want nil", md)
	}
}

func TestCallUnknownTransport(t *testing.T) {
	freshSingletons(t)

	_, _, err := shop.OrderClient.Place(context.Background(), &shop.Order{}, nil)

	if !errors.Is(err, protomesh.ErrUnknownTransport) {
		t.Errorf("err = %v, want ErrUnknownTransport", err)
	}
}

func TestPublishSendsTheEncodedMessageToTheSubscriber(t *testing.T) {
	var got *shop.Order
	hub := serveMem(t, shop.OrderService{
		Placed: func(_ context.Context, req *shop.Order) error {
			got = req
			return nil
		},
	})

	err := shop.OrderClient.Placed(context.Background(), order("made"), nil)
	if err != nil {
		t.Fatal(err)
	}

	if got.GetId() != "made" {
		t.Errorf("subscriber received %v", got)
	}
	sent := hub.Runtimes()[0].Client().(*memtransport.Client).Publishes()
	if len(sent) != 1 {
		t.Fatalf("Publish ran %d times, want 1", len(sent))
	}
	if !sent[0].Message.Target.Equal(shop.OrderTargets.Placed) {
		t.Errorf("sent to %v", sent[0].Message.Target)
	}
	if sent[0].Message.Metadata[protomesh.MeshContentTypeKey] != protomesh.ContentTypeProtobuf {
		t.Errorf("sent metadata = %v, want Mesh-Content-Type", sent[0].Message.Metadata)
	}
}

func TestPublishSplitsOptionKeysFromTheMessageMetadata(t *testing.T) {
	hub := serveMem(t, shop.OrderService{
		Placed: func(context.Context, *shop.Order) error { return nil },
	})
	md := map[string]string{"Request-Id": "7", "Transport-Option-publish_timeout": "2000"}

	if err := shop.OrderClient.Placed(context.Background(), &shop.Order{}, md); err != nil {
		t.Fatal(err)
	}

	sent := hub.Runtimes()[0].Client().(*memtransport.Client).Publishes()[0]
	if len(sent.Options) != 1 || sent.Options["publish_timeout"] != "2000" {
		t.Errorf("options = %v, want only publish_timeout 2000", sent.Options)
	}
	if len(sent.Message.Metadata) != 2 || sent.Message.Metadata["Request-Id"] != "7" {
		t.Errorf("sent metadata = %v, want Request-Id and Mesh-Content-Type only", sent.Message.Metadata)
	}
}

func TestPublishPassesKindMismatchThrough(t *testing.T) {
	serveRaw(t, nil, nil)

	err := protomesh.Publish(context.Background(), shop.OrderTargets.Place, &shop.Order{}, nil)

	if !errors.Is(err, mesh.ErrKindMismatch) {
		t.Errorf("err = %v, want mesh.ErrKindMismatch unchanged", err)
	}
}
