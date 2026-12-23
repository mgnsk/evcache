/*
Package backend implements cache backend.
*/
package backend

import (
	"maps"
	"sync"
	"time"

	"github.com/mgnsk/evcache/v4/list"
)

// Policy is a cache eviction policy.
type Policy uint8

// Available cache eviction policies.
const (
	FIFO Policy = iota
	LFU
	LRU
)

// String returns the string representation of the policy.
func (p Policy) String() string {
	switch p {
	case FIFO:
		return "fifo"
	case LFU:
		return "lfu"
	case LRU:
		return "lru"
	default:
		return "unknown"
	}
}

const (
	minMapShrinkLen = 128
	maxFreeCalls    = 16
)

type call[V any] struct {
	wg          sync.WaitGroup
	val         V
	err         error
	next        *call[V]
	hasWaiters  bool
	overwritten bool
	panicked    bool
}

// Backend implements cache backend.
type Backend[K comparable, V any] struct {
	start            time.Time
	done             chan struct{}
	timer            *time.Timer                       // timer until the next element expiry.
	xmap             map[K]*list.Element[Record[K, V]] // map of initialized elements
	inflight         map[K]*call[V]                    // map of in-flight Fetch calls
	freeCalls        *call[V]                          // bounded freelist of unused call structs
	list             list.List[Record[K, V]]           // list of initialized elements
	earliestExpireAt int64
	cap              int
	defaultTTL       time.Duration
	debounce         time.Duration
	maxLen           int
	numFreeCalls     int
	mu               sync.Mutex
	closeOnce        sync.Once
	policy           Policy
	gcStarted        bool
}

// Init initializes the cache.
func (b *Backend[K, V]) Init(capacity int, policy Policy, defaultTTL time.Duration, debounce time.Duration) {
	if capacity < 0 {
		capacity = 0
	}

	b.start = time.Now()
	b.done = make(chan struct{})
	b.xmap = make(map[K]*list.Element[Record[K, V]], capacity)
	b.cap = capacity
	b.policy = policy
	b.defaultTTL = defaultTTL
	b.debounce = debounce
}

// Close stops the backend cleanup loop
// and allows the cache backend to be garbage collected.
func (b *Backend[K, V]) Close() {
	b.closeOnce.Do(func() {
		close(b.done)
	})
}

// Len returns the number of initialized values.
func (b *Backend[K, V]) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.list.Len()
}

// Has returns whether the value for key is initialized.
func (b *Backend[K, V]) Has(key K) bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	_, ok := b.xmap[key]
	return ok
}

// Load an initialized value.
func (b *Backend[K, V]) Load(key K) (value V, ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if elem, ok := b.xmap[key]; ok {
		b.hit(elem)
		return elem.Value.Value, true
	}

	var zero V
	return zero, false
}

// Range iterates over initialized cache key-value pairs in no particular order or consistency.
// If f returns false, range stops the iteration.
//
// f may modify the cache.
func (b *Backend[K, V]) Range(f func(key K, value V) bool) {
	b.mu.Lock()
	elems := make([]*list.Element[Record[K, V]], 0, len(b.xmap))
	for _, elem := range b.xmap {
		elems = append(elems, elem)
	}
	b.mu.Unlock()

	for _, elem := range elems {
		if !f(elem.Value.Key, elem.Value.Value) {
			return
		}
	}
}

// Evict an initialized value.
func (b *Backend[K, V]) Evict(key K) (V, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()

	var zero V

	if elem, ok := b.xmap[key]; ok {
		b.delete(elem)
		return elem.Value.Value, true
	}

	return zero, false
}

// Store and initialize a value with the default TTL.
func (b *Backend[K, V]) Store(key K, value V) {
	b.StoreTTL(key, value, b.defaultTTL)
}

// StoreTTL stores and initializes a value with specified TTL.
func (b *Backend[K, V]) StoreTTL(key K, value V, ttl time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if elem, ok := b.xmap[key]; ok {
		b.delete(elem)
	}

	if c, ok := b.inflight[key]; ok {
		delete(b.inflight, key)
		c.overwritten = true
		c.wg.Done()
	}

	new := list.NewElement(Record[K, V]{
		Key:      key,
		Value:    value,
		deadline: b.prepareDeadline(ttl),
	})
	b.list.PushBackElem(new)
	b.xmap[key] = new
	b.recordMaxLen()
	b.deleteOverflow()
}

// Fetch loads or stores (and initializes) a value for key with the default TTL.
// If a value exists, f will not be called, otherwise f will be called to fetch the new value.
// It panics if f panics. Concurrent fetches for the same key will block and return a single result.
func (b *Backend[K, V]) Fetch(key K, f func() (V, error)) (value V, err error) {
	return b.FetchTTL(key, func() (V, time.Duration, error) {
		value, err := f()
		return value, b.defaultTTL, err
	})
}

// FetchTTL loads or stores (and initializes) a value for key with the specified TTL.
// If a value exists, f will not be called, otherwise f will be called to fetch the new value.
// It panics if f panics. Concurrent fetches for the same key will block and return a single result.
func (b *Backend[K, V]) FetchTTL(key K, f func() (V, time.Duration, error)) (value V, err error) {
	for {
		b.mu.Lock()
		if elem, ok := b.xmap[key]; ok {
			b.hit(elem)
			b.mu.Unlock()
			return elem.Value.Value, nil
		}

		if c, ok := b.inflight[key]; ok {
			c.hasWaiters = true
			b.mu.Unlock()
			c.wg.Wait()
			if c.panicked || c.overwritten {
				continue
			}
			return c.val, c.err
		}

		c := b.getCall()
		c.wg.Add(1)
		if b.inflight == nil {
			b.inflight = make(map[K]*call[V])
		}
		b.inflight[key] = c
		b.mu.Unlock()

		return b.doFetch(key, c, f)
	}
}

func (b *Backend[K, V]) getCall() *call[V] {
	if c := b.freeCalls; c != nil {
		b.freeCalls = c.next
		c.next = nil
		b.numFreeCalls--
		return c
	}
	return &call[V]{}
}

func (b *Backend[K, V]) putCall(c *call[V]) {
	if b.numFreeCalls >= maxFreeCalls {
		return
	}
	var zero V
	c.val = zero
	c.err = nil
	c.hasWaiters = false
	c.overwritten = false
	c.panicked = false
	c.next = b.freeCalls
	b.freeCalls = c
	b.numFreeCalls++
}

func (b *Backend[K, V]) doFetch(key K, c *call[V], f func() (V, time.Duration, error)) (V, error) {
	normalReturn := false
	defer b.cleanupFetchPanic(key, c, &normalReturn)

	value, ttl, err := f()
	normalReturn = true

	b.mu.Lock()
	if c.overwritten {
		b.mu.Unlock()
		return value, err
	}

	delete(b.inflight, key)
	c.val = value
	c.err = err

	if err == nil {
		new := list.NewElement(Record[K, V]{
			Key:      key,
			Value:    value,
			deadline: b.prepareDeadline(ttl),
		})
		b.list.PushBackElem(new)
		b.xmap[key] = new
		b.recordMaxLen()
		b.deleteOverflow()
	}

	c.wg.Done()
	if !c.hasWaiters {
		b.putCall(c)
	}
	b.mu.Unlock()

	return value, err
}

func (b *Backend[K, V]) cleanupFetchPanic(key K, c *call[V], normalReturn *bool) {
	if *normalReturn {
		return
	}
	b.mu.Lock()
	if !c.overwritten {
		c.panicked = true
		delete(b.inflight, key)
		c.wg.Done()
		if !c.hasWaiters {
			b.putCall(c)
		}
	}
	b.mu.Unlock()
}

func (b *Backend[K, V]) now() int64 {
	return int64(time.Since(b.start))
}

func (b *Backend[K, V]) prepareDeadline(ttl time.Duration) int64 {
	var deadline int64

	if ttl > 0 {
		b.onceStartCleanupLoop()

		now := b.now()
		deadline = now + int64(ttl)
		if b.debounce > 0 {
			d := int64(b.debounce)
			deadline = (deadline/d + 1) * d
		}

		if b.earliestExpireAt == 0 || deadline < b.earliestExpireAt {
			b.resetTimer(now, deadline)
		}
	}

	return deadline
}

func (b *Backend[K, V]) resetTimer(now, deadline int64) {
	b.earliestExpireAt = deadline
	after := max(time.Duration(deadline-now), 0)
	b.timer.Reset(after)
}

func (b *Backend[K, V]) hit(elem *list.Element[Record[K, V]]) {
	switch b.policy {
	case LFU:
		if next := elem.Next(); next != nil {
			b.list.MoveAfter(elem, next)
		}
	case LRU:
		b.list.MoveToBack(elem)
	default:
	}
}

func (b *Backend[K, V]) deleteOverflow() {
	if b.cap > 0 && b.list.Len() > b.cap {
		b.delete(b.list.Front())
	}
}

func (b *Backend[K, V]) recordMaxLen() {
	if b.cap == 0 && len(b.xmap) > b.maxLen {
		b.maxLen = len(b.xmap)
	}
}

// delete an initialized element.
func (b *Backend[K, V]) delete(elem *list.Element[Record[K, V]]) {
	delete(b.xmap, elem.Value.Key)
	b.list.Remove(elem)

	if b.cap == 0 && b.maxLen >= minMapShrinkLen && len(b.xmap) <= b.maxLen/2 {
		b.maxLen = len(b.xmap)
		b.xmap = maps.Clone(b.xmap)
	}
}

func (b *Backend[K, V]) onceStartCleanupLoop() {
	if b.gcStarted {
		return
	}

	b.gcStarted = true
	b.timer = time.NewTimer(0)
	if !b.timer.Stop() {
		<-b.timer.C
	}

	go func() {
		defer b.timer.Stop()

		for {
			select {
			case <-b.done:
				return

			case <-b.timer.C:
				b.mu.Lock()
				b.doCleanupLocked(b.now())
				b.mu.Unlock()
			}
		}
	}()
}

// DoCleanup runs the cache cleanup.
func (b *Backend[K, V]) DoCleanup(nowNano int64) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.doCleanupLocked(nowNano)
}

func (b *Backend[K, V]) doCleanupLocked(nowNano int64) {
	var earliest int64

	for elem := b.list.Front(); elem != nil; {
		next := elem.Next()
		deadline := elem.Value.deadline

		if deadline > 0 {
			if deadline <= nowNano {
				b.delete(elem)
			} else if earliest == 0 || deadline < earliest {
				earliest = deadline
			}
		}

		elem = next
	}

	switch earliest {
	case 0:
		b.earliestExpireAt = 0

	default:
		b.resetTimer(nowNano, earliest)
	}
}
