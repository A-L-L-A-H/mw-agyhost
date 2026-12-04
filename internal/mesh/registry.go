// Package mesh provides the loopback-only endpoint registry used by Magpie
// and TaskOS discovery.  It deliberately contains no dialing or listener code.
package mesh

import (
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
)

const (
	DefaultMaxEntries       = 64
	DefaultMaxNameBytes     = 64
	DefaultMaxEndpointBytes = 128

	// Short aliases keep the limit names convenient for callers.
	MaxRegistryEntries  = DefaultMaxEntries
	MaxEntriesDefault   = DefaultMaxEntries
	DefaultRegistrySize = DefaultMaxEntries
	MaxNameLength       = DefaultMaxNameBytes
	MaxNameBytes        = DefaultMaxNameBytes
	MaxEndpointLength   = DefaultMaxEndpointBytes
	MaxEndpointBytes    = DefaultMaxEndpointBytes
	MaxPayloadBytes     = 16 * 1024
)

var (
	ErrInvalidName     = errors.New("invalid registry name")
	ErrInvalidEndpoint = errors.New("invalid loopback endpoint")
	ErrRegistryFull    = errors.New("mesh registry is full")
	ErrPayloadTooLarge = errors.New("mesh registry payload is too large")
)

// Options configures the registry payload limits. Zero values use defaults.
type Options struct {
	MaxEntries       int
	MaxNameBytes     int
	MaxEndpointBytes int
}

// Config is an alias retained for callers that use configuration terminology.
type Config = Options

// Registry is a bounded, concurrency-safe, loopback-only endpoint registry.
// The zero value is ready for use and uses the package defaults.
type Registry struct {
	mu sync.RWMutex

	entries map[string]string

	MaxEntries       int
	MaxNameBytes     int
	MaxEndpointBytes int
}

var defaultRegistry = NewRegistry()

// NewRegistry creates an empty registry. It accepts no arguments for the
// common case, or one Options value or an integer entry limit.
func NewRegistry(options ...any) *Registry {
	r := &Registry{
		entries:          make(map[string]string),
		MaxEntries:       DefaultMaxEntries,
		MaxNameBytes:     DefaultMaxNameBytes,
		MaxEndpointBytes: DefaultMaxEndpointBytes,
	}
	if len(options) == 0 {
		return r
	}

	switch v := options[0].(type) {
	case Options:
		applyOptions(r, v)
	case *Options:
		if v != nil {
			applyOptions(r, *v)
		}
	case int:
		if v > 0 {
			r.MaxEntries = v
		}
	}
	return r
}

func applyOptions(r *Registry, o Options) {
	if o.MaxEntries > 0 {
		r.MaxEntries = o.MaxEntries
	}
	if o.MaxNameBytes > 0 {
		r.MaxNameBytes = o.MaxNameBytes
	}
	if o.MaxEndpointBytes > 0 {
		r.MaxEndpointBytes = o.MaxEndpointBytes
	}
}

// NewRegistryWithLimits creates a registry with explicit limits.
func NewRegistryWithLimits(maxEntries, maxNameBytes, maxEndpointBytes int) *Registry {
	return NewRegistry(Options{
		MaxEntries:       maxEntries,
		MaxNameBytes:     maxNameBytes,
		MaxEndpointBytes: maxEndpointBytes,
	})
}

// NewRegistryWithMaxEntries creates a registry with an explicit entry limit.
func NewRegistryWithMaxEntries(maxEntries int) *Registry {
	return NewRegistry(maxEntries)
}

// IsLoopbackEndpoint reports whether endpoint is an exact host:port IPv4 or
// IPv6 loopback endpoint with a concrete TCP port in the range 1-65535.
func IsLoopbackEndpoint(endpoint string) bool {
	if endpoint == "" || len(endpoint) > DefaultMaxEndpointBytes {
		return false
	}
	if strings.TrimSpace(endpoint) != endpoint {
		return false
	}
	for _, c := range endpoint {
		if c < 0x21 || c > 0x7e {
			return false
		}
	}

	host, portText, err := net.SplitHostPort(endpoint)
	if err != nil || host == "" || portText == "" {
		return false
	}
	if strings.TrimSpace(portText) != portText {
		return false
	}
	for i := 0; i < len(portText); i++ {
		if portText[i] < '0' || portText[i] > '9' {
			return false
		}
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return false
	}

	ip := net.ParseIP(host)
	if ip == nil || ip.IsUnspecified() {
		return false
	}

	if strings.Contains(host, ":") {
		// Only the IPv6 loopback address is accepted; IPv4-mapped loopback and
		// wildcard IPv6 forms are not aliases for ::1.
		return ip.Equal(net.IPv6loopback) && ip.To4() == nil
	}

	ipv4 := ip.To4()
	return ipv4 != nil && ipv4[0] == 127
}

func validName(name string, maxBytes int) bool {
	if name == "" || len(name) > maxBytes {
		return false
	}
	if strings.TrimSpace(name) != name {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' {
			continue
		}
		return false
	}
	return true
}

// Add registers name at endpoint. Updating an existing name is allowed and
// does not consume an additional registry slot.
func (r *Registry) Add(name string, endpoint string) error {
	if r == nil {
		return errors.New("nil mesh registry")
	}

	maxEntries := r.effectiveMaxEntries()
	maxName := r.effectiveMaxNameBytes()
	maxEndpoint := r.effectiveMaxEndpointBytes()

	if len(name) > maxName {
		return fmt.Errorf("%w: name exceeds %d bytes", ErrPayloadTooLarge, maxName)
	}
	if !validName(name, maxName) {
		return ErrInvalidName
	}
	if len(endpoint) > maxEndpoint {
		return fmt.Errorf("%w: endpoint exceeds %d bytes", ErrPayloadTooLarge, maxEndpoint)
	}
	if !IsLoopbackEndpointWithLimit(endpoint, maxEndpoint) {
		return ErrInvalidEndpoint
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.entries == nil {
		r.entries = make(map[string]string)
	}
	if _, exists := r.entries[name]; !exists && len(r.entries) >= maxEntries {
		return ErrRegistryFull
	}
	r.entries[name] = endpoint
	return nil
}

// IsLoopbackEndpointWithLimit is the internal bounded form used by Registry.
// It is also exported for callers that need an explicit endpoint payload limit.
func IsLoopbackEndpointWithLimit(endpoint string, maxBytes int) bool {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxEndpointBytes
	}
	if len(endpoint) > maxBytes {
		return false
	}
	return IsLoopbackEndpoint(endpoint)
}

// RegisterLoopback validates and registers a name and endpoint in this registry.
func (r *Registry) RegisterLoopback(name string, endpoint string) error {
	return r.Add(name, endpoint)
}

// Endpoints returns a bounded, deterministic copy of all endpoint strings.
// It never exposes the registry's internal backing storage.
func (r *Registry) Endpoints() []string {
	if r == nil {
		return []string{}
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.entries) == 0 {
		return []string{}
	}

	names := make([]string, 0, len(r.entries))
	for name := range r.entries {
		names = append(names, name)
	}
	sort.Strings(names)

	result := make([]string, 0, len(names))
	for _, name := range names {
		result = append(result, r.entries[name])
	}
	return result
}

// Get returns a copy of the endpoint registered for name.
func (r *Registry) Get(name string) (string, bool) {
	if r == nil {
		return "", false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	endpoint, ok := r.entries[name]
	return endpoint, ok
}

// Len reports the number of registered names.
func (r *Registry) Len() int {
	if r == nil {
		return 0
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.entries)
}

// Snapshot returns a new read-only-by-convention map copy. Callers may mutate
// the returned map without changing the registry.
func (r *Registry) Snapshot() map[string]string {
	if r == nil {
		return map[string]string{}
	}
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make(map[string]string, len(r.entries))
	for name, endpoint := range r.entries {
		result[name] = endpoint
	}
	return result
}

func (r *Registry) effectiveMaxEntries() int {
	if r == nil {
		return DefaultMaxEntries
	}
	if r.MaxEntries <= 0 {
		return DefaultMaxEntries
	}
	return r.MaxEntries
}

func (r *Registry) effectiveMaxNameBytes() int {
	if r == nil {
		return DefaultMaxNameBytes
	}
	if r.MaxNameBytes <= 0 {
		return DefaultMaxNameBytes
	}
	return r.MaxNameBytes
}

func (r *Registry) effectiveMaxEndpointBytes() int {
	if r == nil {
		return DefaultMaxEndpointBytes
	}
	if r.MaxEndpointBytes <= 0 {
		return DefaultMaxEndpointBytes
	}
	return r.MaxEndpointBytes
}

// RegisterLoopback validates and registers through the package default registry.
// It also provides package-level access for the Magpie and TaskOS callers.
func RegisterLoopback(name string, endpoint string) error {
	return defaultRegistry.RegisterLoopback(name, endpoint)
}

// DefaultRegistry exposes the package default snapshot registry. Mutations
// should use RegisterLoopback; callers receive normal Registry methods.
func DefaultRegistry() *Registry {
	return defaultRegistry
}
