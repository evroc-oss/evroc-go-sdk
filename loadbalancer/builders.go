// Copyright 2026 evroc
// SPDX-License-Identifier: Apache-2.0

package loadbalancer

import (
	"context"
	"maps"
	"slices"

	lbtypes "github.com/evroc-oss/evroc-go-sdk/types/loadbalancer"
)

const builderAPIVersion = "loadbalancer/" + apiVersion

// networkSubnet is an entry in the subnet list of a load balancer network.
type networkSubnet = struct {
	SubnetRef string `json:"subnetRef"`
	Zone      string `json:"zone"`
}

// networkConfig holds a VPC and its subnets, keyed by zone.
type networkConfig struct {
	vpcRef           string
	subnetRefsByZone map[string]string
}

// subnets returns the subnets ordered by zone, so that the request is the same on every build.
func (n *networkConfig) subnets() []networkSubnet {
	subnets := make([]networkSubnet, 0, len(n.subnetRefsByZone))
	for _, zone := range slices.Sorted(maps.Keys(n.subnetRefsByZone)) {
		subnets = append(subnets, networkSubnet{SubnetRef: n.subnetRefsByZone[zone], Zone: zone})
	}
	return subnets
}

// LoadBalancerBuilder provides a fluent interface for constructing LoadbalancerRequest objects.
type LoadBalancerBuilder struct {
	name      string
	ipRef     string
	scheme    lbtypes.LoadbalancerSpecScheme
	frontend  *networkConfig
	backend   *networkConfig
	listeners []lbtypes.LoadbalancerSpecListenersItem
	labels    map[string]string
}

// NewLoadBalancerBuilder creates a new builder for a LoadBalancer with the given name.
func NewLoadBalancerBuilder(name string) *LoadBalancerBuilder {
	return &LoadBalancerBuilder{name: name}
}

// WithPublicIPRef sets the public IP reference.
func (b *LoadBalancerBuilder) WithPublicIPRef(ref string) *LoadBalancerBuilder {
	b.ipRef = ref
	return b
}

// WithScheme sets how clients reach the load balancer: lbtypes.External or lbtypes.Internal.
// If it is not set, the load balancer is external.
//
// An external load balancer needs WithPublicIPRef. An internal one has no public IP and needs
// WithFrontendNetwork and WithBackendNetwork.
func (b *LoadBalancerBuilder) WithScheme(scheme lbtypes.LoadbalancerSpecScheme) *LoadBalancerBuilder {
	b.scheme = scheme
	return b
}

// WithFrontendNetwork sets the VPC and the subnets, keyed by zone, from which an internal load
// balancer allocates its addresses. It must cover the same zones as the backend network.
func (b *LoadBalancerBuilder) WithFrontendNetwork(vpcRef string, subnetRefsByZone map[string]string) *LoadBalancerBuilder {
	b.frontend = &networkConfig{vpcRef: vpcRef, subnetRefsByZone: maps.Clone(subnetRefsByZone)}
	return b
}

// WithBackendNetwork sets the VPC and the subnets, keyed by zone, that the load balancer attaches
// to. If it is not set, the load balancer attaches to the default subnet in each zone.
func (b *LoadBalancerBuilder) WithBackendNetwork(vpcRef string, subnetRefsByZone map[string]string) *LoadBalancerBuilder {
	b.backend = &networkConfig{vpcRef: vpcRef, subnetRefsByZone: maps.Clone(subnetRefsByZone)}
	return b
}

// WithListener adds a listener to the load balancer.
func (b *LoadBalancerBuilder) WithListener(listener lbtypes.LoadbalancerSpecListenersItem) *LoadBalancerBuilder {
	b.listeners = append(b.listeners, listener)
	return b
}

// WithLabels sets user labels.
func (b *LoadBalancerBuilder) WithLabels(labels map[string]string) *LoadBalancerBuilder {
	b.labels = labels
	return b
}

// Build creates the LoadbalancerRequest.
func (b *LoadBalancerBuilder) Build() *lbtypes.LoadbalancerRequest {
	req := &lbtypes.LoadbalancerRequest{
		ApiVersion: builderAPIVersion,
		Kind:       "LoadBalancer",
		Metadata:   lbtypes.RegionalMetadataRequest{Id: b.name},
	}
	if b.ipRef != "" {
		ipRef := b.ipRef
		req.Spec.PublicIPRef = &ipRef
	}
	if b.scheme != "" {
		scheme := b.scheme
		req.Spec.Scheme = &scheme
	}
	if b.frontend != nil {
		req.Spec.FrontendNetwork = &lbtypes.LoadbalancerSpecFrontendNetwork{
			VpcRef:  b.frontend.vpcRef,
			Subnets: b.frontend.subnets(),
		}
	}
	if b.backend != nil {
		req.Spec.BackendNetwork = &lbtypes.LoadbalancerSpecBackendNetwork{
			VpcRef:  b.backend.vpcRef,
			Subnets: b.backend.subnets(),
		}
	}
	if len(b.listeners) > 0 {
		listeners := b.listeners
		req.Spec.Listeners = &listeners
	}
	if len(b.labels) > 0 {
		ul := lbtypes.UserLabels(b.labels)
		req.Metadata.UserLabels = &ul
	}
	return req
}

// Create builds and creates the LoadBalancer in one call.
func (b *LoadBalancerBuilder) Create(ctx context.Context, client *LoadBalancersService) (*lbtypes.Loadbalancer, error) {
	return client.Create(ctx, b.Build())
}

// BackendPoolBuilder provides a fluent interface for constructing BackendpoolRequest objects.
type BackendPoolBuilder struct {
	name        string
	backendRefs []string
	labels      map[string]string
}

// NewBackendPoolBuilder creates a new builder for a BackendPool with the given name.
func NewBackendPoolBuilder(name string) *BackendPoolBuilder {
	return &BackendPoolBuilder{name: name}
}

// WithBackendRefs sets the backend VM references.
func (b *BackendPoolBuilder) WithBackendRefs(refs []string) *BackendPoolBuilder {
	b.backendRefs = refs
	return b
}

// WithLabels sets user labels.
func (b *BackendPoolBuilder) WithLabels(labels map[string]string) *BackendPoolBuilder {
	b.labels = labels
	return b
}

// Build creates the BackendpoolRequest.
func (b *BackendPoolBuilder) Build() *lbtypes.BackendpoolRequest {
	req := &lbtypes.BackendpoolRequest{
		ApiVersion: builderAPIVersion,
		Kind:       "BackendPool",
		Metadata:   lbtypes.RegionalMetadataRequest{Id: b.name},
	}
	if len(b.backendRefs) > 0 {
		refs := b.backendRefs
		req.Spec.BackendRefs = &refs
	}
	if len(b.labels) > 0 {
		ul := lbtypes.UserLabels(b.labels)
		req.Metadata.UserLabels = &ul
	}
	return req
}

// Create builds and creates the BackendPool in one call.
func (b *BackendPoolBuilder) Create(ctx context.Context, client *BackendPoolsService) (*lbtypes.Backendpool, error) {
	return client.Create(ctx, b.Build())
}

// BackendServiceBuilder provides a fluent interface for constructing BackendserviceRequest objects.
type BackendServiceBuilder struct {
	name                            string
	port                            int32
	backendPoolRef                  string
	proxyProtocol                   bool
	healthCheck                     *lbtypes.BackendserviceSpecHealthCheck
	healthCheckPort                 int32
	healthCheckDisableProxyProtocol *bool
	ipProtocol                      lbtypes.BackendserviceSpecIpProtocolSelection
	labels                          map[string]string
}

// NewBackendServiceBuilder creates a new builder for a BackendService with the given name.
func NewBackendServiceBuilder(name string) *BackendServiceBuilder {
	return &BackendServiceBuilder{name: name}
}

// WithPort sets the backend port.
func (b *BackendServiceBuilder) WithPort(port int32) *BackendServiceBuilder {
	b.port = port
	return b
}

// WithBackendPoolRef sets the backend pool reference.
func (b *BackendServiceBuilder) WithBackendPoolRef(ref string) *BackendServiceBuilder {
	b.backendPoolRef = ref
	return b
}

// WithIPProtocol sets which IP address type (IPv4 or IPv6) is used to reach
// backends. Required by the API.
func (b *BackendServiceBuilder) WithIPProtocol(p lbtypes.BackendserviceSpecIpProtocolSelection) *BackendServiceBuilder {
	b.ipProtocol = p
	return b
}

// WithProxyProtocol enables PROXY protocol.
func (b *BackendServiceBuilder) WithProxyProtocol(enabled bool) *BackendServiceBuilder {
	b.proxyProtocol = enabled
	return b
}

// WithHealthCheck sets a custom health check configuration.
func (b *BackendServiceBuilder) WithHealthCheck(hc *lbtypes.BackendserviceSpecHealthCheck) *BackendServiceBuilder {
	b.healthCheck = hc
	return b
}

// WithTCPHealthCheck configures a TCP health check on the backend service port.
func (b *BackendServiceBuilder) WithTCPHealthCheck() *BackendServiceBuilder {
	b.healthCheck = &lbtypes.BackendserviceSpecHealthCheck{
		Tcp: &struct {
			Receive *string `json:"receive,omitempty"`
			Send    *string `json:"send,omitempty"`
		}{},
	}
	return b
}

// WithHTTPHealthCheck configures an HTTP health check on the given path.
func (b *BackendServiceBuilder) WithHTTPHealthCheck(path string) *BackendServiceBuilder {
	b.healthCheck = &lbtypes.BackendserviceSpecHealthCheck{
		Http: &struct {
			ExpectedStatuses *[]int32                                         `json:"expectedStatuses,omitempty"`
			Host             *string                                          `json:"host,omitempty"`
			Method           *lbtypes.BackendserviceSpecHealthCheckHttpMethod `json:"method,omitempty"`
			Path             string                                           `json:"path"`
		}{
			Path: path,
		},
	}
	return b
}

// WithHealthCheckPort sets the port the health check probes, instead of the
// backend service port. It applies to whichever health check is configured
// and has no effect without one.
func (b *BackendServiceBuilder) WithHealthCheckPort(port int32) *BackendServiceBuilder {
	b.healthCheckPort = port
	return b
}

// WithHealthCheckDisableProxyProtocol controls whether health checks omit PROXY
// headers while preserving the backend traffic setting. False restores inheritance.
// It applies to whichever health check is configured, regardless of call order,
// and has no effect without a health check.
func (b *BackendServiceBuilder) WithHealthCheckDisableProxyProtocol(disabled bool) *BackendServiceBuilder {
	b.healthCheckDisableProxyProtocol = &disabled
	return b
}

// WithLabels sets user labels.
func (b *BackendServiceBuilder) WithLabels(labels map[string]string) *BackendServiceBuilder {
	b.labels = labels
	return b
}

// Build creates the BackendserviceRequest.
func (b *BackendServiceBuilder) Build() *lbtypes.BackendserviceRequest {
	req := &lbtypes.BackendserviceRequest{
		ApiVersion: builderAPIVersion,
		Kind:       "BackendService",
		Metadata:   lbtypes.RegionalMetadataRequest{Id: b.name},
		Spec: lbtypes.BackendserviceSpec{
			Port:                b.port,
			IpProtocolSelection: b.ipProtocol,
		},
	}
	if b.backendPoolRef != "" {
		req.Spec.BackendPoolRef = &b.backendPoolRef
	}
	if b.proxyProtocol {
		pp := true
		req.Spec.ProxyProtocol = &pp
	}
	if b.healthCheck != nil {
		hc := *b.healthCheck
		if b.healthCheckDisableProxyProtocol != nil {
			disabled := *b.healthCheckDisableProxyProtocol
			hc.DisableProxyProtocol = &disabled
		}
		if b.healthCheckPort != 0 {
			hc.TargetPort = &b.healthCheckPort
		}
		req.Spec.HealthCheck = &hc
	}
	if len(b.labels) > 0 {
		ul := lbtypes.UserLabels(b.labels)
		req.Metadata.UserLabels = &ul
	}
	return req
}

// Create builds and creates the BackendService in one call.
func (b *BackendServiceBuilder) Create(ctx context.Context, client *BackendServicesService) (*lbtypes.Backendservice, error) {
	return client.Create(ctx, b.Build())
}

// L4RouteBuilder provides a fluent interface for constructing L4routeRequest objects.
type L4RouteBuilder struct {
	name              string
	backendServiceRef string
	labels            map[string]string
}

// NewL4RouteBuilder creates a new builder for an L4Route with the given name.
func NewL4RouteBuilder(name string) *L4RouteBuilder {
	return &L4RouteBuilder{name: name}
}

// WithBackendServiceRef sets the default backend service reference.
func (b *L4RouteBuilder) WithBackendServiceRef(ref string) *L4RouteBuilder {
	b.backendServiceRef = ref
	return b
}

// WithLabels sets user labels.
func (b *L4RouteBuilder) WithLabels(labels map[string]string) *L4RouteBuilder {
	b.labels = labels
	return b
}

// Build creates the L4routeRequest.
func (b *L4RouteBuilder) Build() *lbtypes.L4routeRequest {
	req := &lbtypes.L4routeRequest{
		ApiVersion: builderAPIVersion,
		Kind:       "L4Route",
		Metadata:   lbtypes.RegionalMetadataRequest{Id: b.name},
		Spec: lbtypes.L4routeSpec{
			BackendServiceRef: b.backendServiceRef,
		},
	}
	if len(b.labels) > 0 {
		ul := lbtypes.UserLabels(b.labels)
		req.Metadata.UserLabels = &ul
	}
	return req
}

// Create builds and creates the L4Route in one call.
func (b *L4RouteBuilder) Create(ctx context.Context, client *L4RoutesService) (*lbtypes.L4route, error) {
	return client.Create(ctx, b.Build())
}

// HTTPRouteBuilder provides a fluent interface for constructing HttprouteRequest objects.
type HTTPRouteBuilder struct {
	name      string
	hostnames []string
	rules     []lbtypes.HttprouteSpecRulesItem
	labels    map[string]string
}

// NewHTTPRouteBuilder creates a new builder for an HTTPRoute with the given name.
func NewHTTPRouteBuilder(name string) *HTTPRouteBuilder {
	return &HTTPRouteBuilder{name: name}
}

// WithHostnames limits the route to requests with matching Host headers.
func (b *HTTPRouteBuilder) WithHostnames(hostnames ...string) *HTTPRouteBuilder {
	b.hostnames = append(b.hostnames, hostnames...)
	return b
}

// WithRule adds a rule that forwards matching requests to a backend service.
// A rule without matches is a catch-all.
func (b *HTTPRouteBuilder) WithRule(rule lbtypes.HttprouteSpecRulesItem) *HTTPRouteBuilder {
	b.rules = append(b.rules, rule)
	return b
}

// WithLabels sets user labels.
func (b *HTTPRouteBuilder) WithLabels(labels map[string]string) *HTTPRouteBuilder {
	b.labels = labels
	return b
}

// Build creates the HttprouteRequest.
func (b *HTTPRouteBuilder) Build() *lbtypes.HttprouteRequest {
	req := &lbtypes.HttprouteRequest{
		ApiVersion: builderAPIVersion,
		Kind:       "HTTPRoute",
		Metadata:   lbtypes.RegionalMetadataRequest{Id: b.name},
		Spec:       lbtypes.HttprouteSpec{Rules: b.rules},
	}
	if len(b.hostnames) > 0 {
		req.Spec.Hostnames = &b.hostnames
	}
	if len(b.labels) > 0 {
		ul := lbtypes.UserLabels(b.labels)
		req.Metadata.UserLabels = &ul
	}
	return req
}

// Create builds and creates the HTTPRoute in one call.
func (b *HTTPRouteBuilder) Create(ctx context.Context, client *HTTPRoutesService) (*lbtypes.Httproute, error) {
	return client.Create(ctx, b.Build())
}

// TLSRouteBuilder provides a fluent interface for constructing TlsrouteRequest objects.
type TLSRouteBuilder struct {
	name              string
	hostnames         []string
	backendServiceRef string
	labels            map[string]string
}

// NewTLSRouteBuilder creates a new builder for a TLSRoute with the given name.
func NewTLSRouteBuilder(name string) *TLSRouteBuilder {
	return &TLSRouteBuilder{name: name}
}

// WithHostnames adds hostnames to match against the TLS Server Name Indication (SNI)
// sent by the client. At least one is required.
func (b *TLSRouteBuilder) WithHostnames(hostnames ...string) *TLSRouteBuilder {
	b.hostnames = append(b.hostnames, hostnames...)
	return b
}

// WithBackendServiceRef sets the backend service that receives matching connections.
func (b *TLSRouteBuilder) WithBackendServiceRef(ref string) *TLSRouteBuilder {
	b.backendServiceRef = ref
	return b
}

// WithLabels sets user labels.
func (b *TLSRouteBuilder) WithLabels(labels map[string]string) *TLSRouteBuilder {
	b.labels = labels
	return b
}

// Build creates the TlsrouteRequest.
func (b *TLSRouteBuilder) Build() *lbtypes.TlsrouteRequest {
	req := &lbtypes.TlsrouteRequest{
		ApiVersion: builderAPIVersion,
		Kind:       "TLSRoute",
		Metadata:   lbtypes.RegionalMetadataRequest{Id: b.name},
		Spec: lbtypes.TlsrouteSpec{
			Hostnames:         b.hostnames,
			BackendServiceRef: b.backendServiceRef,
		},
	}
	if len(b.labels) > 0 {
		ul := lbtypes.UserLabels(b.labels)
		req.Metadata.UserLabels = &ul
	}
	return req
}

// Create builds and creates the TLSRoute in one call.
func (b *TLSRouteBuilder) Create(ctx context.Context, client *TLSRoutesService) (*lbtypes.Tlsroute, error) {
	return client.Create(ctx, b.Build())
}

// LoadBalancerCertificateBuilder provides a fluent interface for constructing
// LoadbalancercertificateRequest objects. The certificate itself is uploaded
// afterwards with LoadBalancerCertificatesService.UploadContent.
type LoadBalancerCertificateBuilder struct {
	name   string
	labels map[string]string
}

// NewLoadBalancerCertificateBuilder creates a new builder for a LoadBalancerCertificate with the given name.
func NewLoadBalancerCertificateBuilder(name string) *LoadBalancerCertificateBuilder {
	return &LoadBalancerCertificateBuilder{name: name}
}

// WithLabels sets user labels.
func (b *LoadBalancerCertificateBuilder) WithLabels(labels map[string]string) *LoadBalancerCertificateBuilder {
	b.labels = labels
	return b
}

// Build creates the LoadbalancercertificateRequest.
func (b *LoadBalancerCertificateBuilder) Build() *lbtypes.LoadbalancercertificateRequest {
	req := &lbtypes.LoadbalancercertificateRequest{
		ApiVersion: builderAPIVersion,
		Kind:       "LoadBalancerCertificate",
		Metadata:   lbtypes.RegionalMetadataRequest{Id: b.name},
		// The spec is intentionally empty, but the API requires an object, not null.
		Spec: lbtypes.LoadbalancercertificateSpec{},
	}
	if len(b.labels) > 0 {
		ul := lbtypes.UserLabels(b.labels)
		req.Metadata.UserLabels = &ul
	}
	return req
}

// Create builds and creates the LoadBalancerCertificate in one call.
func (b *LoadBalancerCertificateBuilder) Create(ctx context.Context, client *LoadBalancerCertificatesService) (*lbtypes.Loadbalancercertificate, error) {
	return client.Create(ctx, b.Build())
}
