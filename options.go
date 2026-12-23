package evcache

import (
	"fmt"
	"time"

	"github.com/mgnsk/evcache/v4/internal/backend"
)

// Policy is a cache eviction policy.
type Policy = backend.Policy

// Available cache eviction policies.
const (
	// FIFO policy evicts records in first-in, first-out order.
	FIFO Policy = backend.FIFO
	// LFU policy approximates least-frequently-used eviction by advancing an element
	// one position toward the back of the eviction list on each hit.
	LFU Policy = backend.LFU
	// LRU policy evicts least-recently-used records.
	LRU Policy = backend.LRU
)

// Option is a cache configuration option.
type Option interface {
	apply(*cacheOptions)
}

type cacheOptions struct {
	policy   Policy
	capacity int
	ttl      time.Duration
	debounce time.Duration
}

func newDefaultCacheOptions() cacheOptions {
	return cacheOptions{
		policy:   FIFO,
		capacity: 0,
		ttl:      0,
		debounce: 1 * time.Second,
	}
}

// WithCapacity option configures the cache with specified capacity.
//
// Zero or negative values configure unbounded capacity.
func WithCapacity(capacity int) Option {
	return funcOption(func(opts *cacheOptions) {
		if capacity < 0 {
			capacity = 0
		}
		opts.capacity = capacity
	})
}

// WithPolicy option configures the cache with specified eviction policy.
//
// The zero value configures the FIFO policy.
func WithPolicy(policy Policy) Option {
	return funcOption(func(opts *cacheOptions) {
		switch policy {
		case FIFO, LRU, LFU:
			opts.policy = policy

		default:
			panic(fmt.Sprintf("evcache: invalid eviction policy %d", policy))
		}
	})
}

// WithTTL option configures the cache with specified default TTL.
//
// The zero value configures infinite default TTL.
func WithTTL(ttl time.Duration) Option {
	return funcOption(func(opts *cacheOptions) {
		opts.ttl = ttl
	})
}

type funcOption func(*cacheOptions)

func (o funcOption) apply(opts *cacheOptions) {
	o(opts)
}
