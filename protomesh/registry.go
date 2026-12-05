package protomesh

import (
	"fmt"
	"maps"

	"github.com/Paymentbox-com/service-mesh-go/mesh"
)

// RPCService is what generated service types implement: the Endpoints and
// Subscribers of the rpc methods an application serves.
type RPCService interface {
	Endpoints() []mesh.Endpoint
	Subscribers() []mesh.Subscriber
}

// Registry collects every Endpoint and Subscriber a process serves. Services
// are registered at boot, before any RPCRuntime is built.
type Registry struct {
	endpoints   []mesh.Endpoint
	subscribers []mesh.Subscriber
}

// DefaultRegistry is the process-wide registry that Register and
// NewRPCRuntime use.
var DefaultRegistry = NewRegistry()

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{}
}

// RegisterOption adjusts the Endpoints and Subscribers of one Register call.
type RegisterOption func(*registration)

type registration struct {
	overrides []override // one per option, in the order given
}

// override changes the Endpoint or Subscriber for target. option names the
// RegisterOption, for the panic message.
type override struct {
	option string
	target mesh.Target
	apply  func(consumerGroup *string, metadata *map[string]string)
}

// WithConsumerGroup sets the consumer group of the service's Endpoint or
// Subscriber for target, replacing the one the generated code carries from
// the method's consumer_group option. "" removes it, so the runtime's
// deployment group applies, and mesh.ConsumerGroupNone means no group. When
// one target is given more than once, the last value wins.
func WithConsumerGroup(target mesh.Target, group string) RegisterOption {
	return func(r *registration) {
		r.overrides = append(r.overrides, override{
			option: "WithConsumerGroup",
			target: target,
			apply:  func(consumerGroup *string, _ *map[string]string) { *consumerGroup = group },
		})
	}
}

// WithTransportOption sets the transport option key to value in the metadata
// of the service's Endpoint or Subscriber for target, which the transport
// reads before the target's metadata. The value is used as written, so ""
// sets the key to "". When one target and key are given more than once, the
// last value wins. It panics for the key transport, which the router reads
// from the target, and the key consumer_group, which WithConsumerGroup sets.
func WithTransportOption(target mesh.Target, key, value string) RegisterOption {
	if key == TransportKey || key == "consumer_group" {
		panic(fmt.Sprintf("protomesh: WithTransportOption does not take the key %q", key))
	}
	return func(r *registration) {
		r.overrides = append(r.overrides, override{
			option: "WithTransportOption",
			target: target,
			apply: func(_ *string, metadata *map[string]string) {
				md := maps.Clone(*metadata)
				if md == nil {
					md = map[string]string{}
				}
				md[key] = value
				*metadata = md
			},
		})
	}
}

// Register adds svc's Endpoints and Subscribers to DefaultRegistry, with the
// overrides opts set. It panics when an option names a target that is not
// one of svc's, since registering happens at boot.
func Register(svc RPCService, opts ...RegisterOption) {
	DefaultRegistry.Register(svc, opts...)
}

// Register adds svc's Endpoints and Subscribers, with the overrides opts
// set, applied in the order given. Every Endpoint and Subscriber is kept, so
// two registrations of one Target hand the transport two of them. It panics
// when an option names a target that is not one of svc's, since registering
// happens at boot.
func (r *Registry) Register(svc RPCService, opts ...RegisterOption) {
	var reg registration
	for _, opt := range opts {
		opt(&reg)
	}
	endpoints, subscribers := svc.Endpoints(), svc.Subscribers()
	for _, o := range reg.overrides {
		found := false
		for i := range endpoints {
			if endpoints[i].Target.Equal(o.target) {
				o.apply(&endpoints[i].ConsumerGroup, &endpoints[i].Metadata)
				found = true
			}
		}
		for i := range subscribers {
			if subscribers[i].Target.Equal(o.target) {
				o.apply(&subscribers[i].ConsumerGroup, &subscribers[i].Metadata)
				found = true
			}
		}
		if !found {
			panic(fmt.Sprintf("protomesh: %s names target %v, which is not an rpc method of the registered service", o.option, o.target.Segments))
		}
	}
	r.endpoints = append(r.endpoints, endpoints...)
	r.subscribers = append(r.subscribers, subscribers...)
}

// Endpoints returns every registered Endpoint.
func (r *Registry) Endpoints() []mesh.Endpoint {
	return r.endpoints
}

// Subscribers returns every registered Subscriber.
func (r *Registry) Subscribers() []mesh.Subscriber {
	return r.subscribers
}
