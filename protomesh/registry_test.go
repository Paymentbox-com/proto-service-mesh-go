package protomesh_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Paymentbox-com/proto-service-mesh-go/internal/testproto/shop"
	"github.com/Paymentbox-com/proto-service-mesh-go/protomesh"
	"github.com/Paymentbox-com/service-mesh-go/mesh"
)

// served is an RPCService built from raw endpoints and subscribers.
type served struct {
	endpoints   []mesh.Endpoint
	subscribers []mesh.Subscriber
}

func (s served) Endpoints() []mesh.Endpoint     { return s.endpoints }
func (s served) Subscribers() []mesh.Subscriber { return s.subscribers }

func route(transport string, segments ...string) mesh.Target {
	return mesh.Target{Segments: segments, Kind: mesh.KindRoute, Metadata: map[string]string{protomesh.TransportKey: transport}}
}

func topic(transport string, segments ...string) mesh.Target {
	return mesh.Target{Segments: segments, Kind: mesh.KindTopic, Metadata: map[string]string{protomesh.TransportKey: transport}}
}

func orderService() shop.OrderService {
	return shop.OrderService{
		Place:  func(context.Context, *shop.Order) (*shop.Order, error) { return nil, nil },
		Placed: func(context.Context, *shop.Order) error { return nil },
	}
}

func TestRegisterAcceptsAGeneratedService(t *testing.T) {
	registry := protomesh.NewRegistry()

	registry.Register(orderService())

	endpoints, subscribers := registry.Endpoints(), registry.Subscribers()
	if len(endpoints) != 1 || !endpoints[0].Target.Equal(shop.OrderTargets.Place) {
		t.Errorf("Endpoints = %v, want Place", endpoints)
	}
	if len(subscribers) != 1 || !subscribers[0].Target.Equal(shop.OrderTargets.Placed) {
		t.Errorf("Subscribers = %v, want Placed", subscribers)
	}
	if got := subscribers[0].ConsumerGroup; got != "audit" {
		t.Errorf("Placed ConsumerGroup = %q, want the generated audit", got)
	}
	if len(subscribers[0].Metadata) != 0 {
		t.Errorf("Placed metadata = %v, want none", subscribers[0].Metadata)
	}
}

func TestRegistryReturnsEveryEndpointAndSubscriberRegistered(t *testing.T) {
	registry := protomesh.NewRegistry()
	registry.Register(served{
		endpoints:   []mesh.Endpoint{{Target: route("mem", "shop", "A", "Get")}, {Target: route("nats", "billing", "B", "Get")}},
		subscribers: []mesh.Subscriber{{Target: topic("mem", "shop", "A", "Made")}, {Target: topic("nats", "billing", "B", "Made")}},
	})

	if got := len(registry.Endpoints()); got != 2 {
		t.Errorf("Endpoints = %d, want 2", got)
	}
	if got := len(registry.Subscribers()); got != 2 {
		t.Errorf("Subscribers = %d, want 2", got)
	}
}

func TestWithConsumerGroupReplacesTheGeneratedGroupOfASubscriber(t *testing.T) {
	registry := protomesh.NewRegistry()

	registry.Register(orderService(), protomesh.WithConsumerGroup(shop.OrderTargets.Placed, "billing-ledger"))

	if got := registry.Subscribers()[0].ConsumerGroup; got != "billing-ledger" {
		t.Errorf("Placed ConsumerGroup = %q, want billing-ledger", got)
	}
}

func TestWithConsumerGroupSetsTheGroupOfAnEndpoint(t *testing.T) {
	registry := protomesh.NewRegistry()

	registry.Register(orderService(), protomesh.WithConsumerGroup(shop.OrderTargets.Place, "orders"))

	if got := registry.Endpoints()[0].ConsumerGroup; got != "orders" {
		t.Errorf("Place ConsumerGroup = %q, want orders", got)
	}
}

func TestWithConsumerGroupEmptyRemovesTheGeneratedGroup(t *testing.T) {
	registry := protomesh.NewRegistry()

	registry.Register(orderService(), protomesh.WithConsumerGroup(shop.OrderTargets.Placed, ""))

	if got := registry.Subscribers()[0].ConsumerGroup; got != "" {
		t.Errorf("Placed ConsumerGroup = %q, want none", got)
	}
}

func TestWithConsumerGroupLastValueForATargetWins(t *testing.T) {
	registry := protomesh.NewRegistry()

	registry.Register(orderService(),
		protomesh.WithConsumerGroup(shop.OrderTargets.Placed, "first"),
		protomesh.WithConsumerGroup(shop.OrderTargets.Placed, "second"))

	if got := registry.Subscribers()[0].ConsumerGroup; got != "second" {
		t.Errorf("Placed ConsumerGroup = %q, want second", got)
	}
}

func TestWithConsumerGroupPanicsForATargetOutsideTheService(t *testing.T) {
	registry := protomesh.NewRegistry()
	defer func() {
		p := recover()
		if msg, _ := p.(string); !strings.Contains(msg, "[billing Invoice Made]") {
			t.Errorf("panic = %v, want one naming the target", p)
		}
		if len(registry.Endpoints()) != 0 || len(registry.Subscribers()) != 0 {
			t.Error("the service was registered despite the panic")
		}
	}()

	registry.Register(orderService(), protomesh.WithConsumerGroup(topic("mem", "billing", "Invoice", "Made"), "x"))
}

func TestWithTransportOptionSetsAKeyInASubscribersMetadata(t *testing.T) {
	registry := protomesh.NewRegistry()

	registry.Register(orderService(), protomesh.WithTransportOption(shop.OrderTargets.Placed, "ack_wait", "300000"))

	if md := registry.Subscribers()[0].Metadata; len(md) != 1 || md["ack_wait"] != "300000" {
		t.Errorf("Placed metadata = %v, want only ack_wait 300000", md)
	}
}

func TestWithTransportOptionSetsAKeyInAnEndpointsMetadata(t *testing.T) {
	registry := protomesh.NewRegistry()

	registry.Register(orderService(), protomesh.WithTransportOption(shop.OrderTargets.Place, "concurrency", "4"))

	if md := registry.Endpoints()[0].Metadata; len(md) != 1 || md["concurrency"] != "4" {
		t.Errorf("Place metadata = %v, want only concurrency 4", md)
	}
}

func TestWithTransportOptionLastValueForAKeyWins(t *testing.T) {
	registry := protomesh.NewRegistry()

	registry.Register(orderService(),
		protomesh.WithTransportOption(shop.OrderTargets.Placed, "ack_wait", "1000"),
		protomesh.WithTransportOption(shop.OrderTargets.Placed, "ack_wait", "2000"))

	if got := registry.Subscribers()[0].Metadata["ack_wait"]; got != "2000" {
		t.Errorf("Placed ack_wait = %q, want 2000", got)
	}
}

func TestWithTransportOptionEmptyValueSetsTheKeyToEmpty(t *testing.T) {
	registry := protomesh.NewRegistry()

	registry.Register(orderService(), protomesh.WithTransportOption(shop.OrderTargets.Placed, "ack_wait", ""))

	if v, ok := registry.Subscribers()[0].Metadata["ack_wait"]; !ok || v != "" {
		t.Errorf("Placed ack_wait = %q, present %v, want present and empty", v, ok)
	}
}

func TestWithTransportOptionPanicsForTheKeyTransport(t *testing.T) {
	defer func() {
		if msg, _ := recover().(string); !strings.Contains(msg, `"transport"`) {
			t.Errorf("panic = %q, want one naming the key transport", msg)
		}
	}()

	protomesh.WithTransportOption(shop.OrderTargets.Placed, "transport", "nats")
}

func TestWithTransportOptionPanicsForTheKeyConsumerGroup(t *testing.T) {
	defer func() {
		if msg, _ := recover().(string); !strings.Contains(msg, `"consumer_group"`) {
			t.Errorf("panic = %q, want one naming the key consumer_group", msg)
		}
	}()

	protomesh.WithTransportOption(shop.OrderTargets.Placed, "consumer_group", "audit")
}

func TestWithTransportOptionPanicsForATargetOutsideTheService(t *testing.T) {
	registry := protomesh.NewRegistry()
	defer func() {
		msg, _ := recover().(string)
		if !strings.Contains(msg, "WithTransportOption") || !strings.Contains(msg, "[billing Invoice Made]") {
			t.Errorf("panic = %q, want one naming the option and the target", msg)
		}
		if len(registry.Endpoints()) != 0 || len(registry.Subscribers()) != 0 {
			t.Error("the service was registered despite the panic")
		}
	}()

	registry.Register(orderService(), protomesh.WithTransportOption(topic("mem", "billing", "Invoice", "Made"), "ack_wait", "1000"))
}
