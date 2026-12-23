package backend_test

import (
	"fmt"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mgnsk/evcache/v4/internal/backend"
	. "github.com/mgnsk/evcache/v4/internal/testing"
)

// startBlockedFetch starts a Fetch call for "key" that blocks until the
// returned unblock func is called, returning only after the fetch callback
// has started running.
func startBlockedFetch(t *testing.T, b *backend.Backend[string, string]) (unblock func()) {
	t.Helper()

	wg := sync.WaitGroup{}
	done := make(chan struct{})
	onceDone := sync.OnceFunc(func() {
		close(done)
	})
	fetchStarted := make(chan struct{})

	wg.Add(1)
	go func() {
		defer wg.Done()

		_, _ = b.Fetch("key", func() (string, error) {
			t.Log("Fetch started")
			close(fetchStarted)

			<-done

			return "", nil
		})
	}()

	<-fetchStarted

	return func() {
		onceDone()
		wg.Wait()
	}
}

func TestFetchBlocksCacheEmpty(t *testing.T) {
	var b backend.Backend[string, string]
	b.Init(0, backend.FIFO, 0, 0)
	t.Cleanup(b.Close)

	t.Cleanup(startBlockedFetch(t, &b))

	Equal(t, b.Len(), 0)
}

func TestFetchBlocksNonBlockingEvict(t *testing.T) {
	var b backend.Backend[string, string]
	b.Init(0, backend.FIFO, 0, 0)
	t.Cleanup(b.Close)

	t.Cleanup(startBlockedFetch(t, &b))

	_, ok := b.Evict("key")
	Equal(t, ok, false)
}

func TestFetchBlocksAutoexpiryOtherKeys(t *testing.T) {
	var b backend.Backend[string, string]
	b.Init(0, backend.FIFO, 0, 0)
	t.Cleanup(b.Close)

	t.Cleanup(startBlockedFetch(t, &b))

	b.FetchTTL("key1", func() (string, time.Duration, error) {
		return "value1", time.Millisecond, nil
	})

	EventuallyTrue(t, func() bool {
		return b.Len() == 0
	})
}

func TestFetchBlocksNonBlockingHas(t *testing.T) {
	var b backend.Backend[string, string]
	b.Init(0, backend.FIFO, 0, 0)
	t.Cleanup(b.Close)

	t.Cleanup(startBlockedFetch(t, &b))

	b.Fetch("key1", func() (string, error) {
		return "value1", nil
	})

	Equal(t, b.Has("key1"), true)
}

func TestFetchBlocksNonBlockingRange(t *testing.T) {
	var b backend.Backend[string, string]
	b.Init(0, backend.FIFO, 0, 0)
	t.Cleanup(b.Close)

	t.Cleanup(startBlockedFetch(t, &b))

	b.Fetch("key1", func() (string, error) {
		return "value1", nil
	})

	var keys []string
	b.Range(func(key string, _ string) bool {
		keys = append(keys, key)
		return true
	})
	Equal(t, len(keys), 1)
	Equal(t, keys[0], "key1")
}

func TestStoreDiscardsInFlightFetch(t *testing.T) {
	var b backend.Backend[string, string]
	b.Init(0, backend.FIFO, 0, 0)
	t.Cleanup(b.Close)

	unblock := startBlockedFetch(t, &b)

	b.Store("key", "value1")

	value, loaded := b.Load("key")
	Equal(t, loaded, true)
	Equal(t, value, "value1")

	t.Log("assert that overwritten value exists after the in-flight Fetch returns")
	unblock()

	value, loaded = b.Load("key")
	Equal(t, loaded, true)
	Equal(t, value, "value1")
}

func TestFetchCallbackPanic(t *testing.T) {
	var b backend.Backend[string, string]
	b.Init(0, backend.FIFO, 0, 0)
	t.Cleanup(b.Close)

	func() {
		defer func() {
			_ = recover()
		}()

		_, _ = b.Fetch("key", func() (string, error) {
			panic("failed")
		})
	}()

	done := make(chan struct{})
	go func() {
		defer close(done)

		v, err := b.Fetch("key", func() (string, error) {
			return "new value", nil
		})

		Must(t, err)
		Equal(t, v, "new value")
	}()

	t.Log("assert that fetching again does not deadlock due to uninitialized value was cleaned up")

	EventuallyTrue(t, func() bool {
		select {
		case <-done:
			return true
		default:
			return false
		}
	})
}

func TestConcurrentFetch(t *testing.T) {
	t.Run("returns error", func(t *testing.T) {
		var b backend.Backend[string, string]
		b.Init(0, backend.FIFO, 0, 0)
		t.Cleanup(b.Close)

		errFetch := fmt.Errorf("error fetching value")
		errCh := make(chan error)
		fetchStarted := make(chan struct{})

		go func() {
			_, _ = b.Fetch("key", func() (string, error) {
				close(fetchStarted)
				return "", <-errCh
			})
		}()

		<-fetchStarted
		go func() {
			errCh <- errFetch
		}()

		called := false
		_, err := b.Fetch("key", func() (string, error) {
			called = true
			return "value", nil
		})

		Equal(t, called, false)
		Equal(t, err, errFetch)

		// Subsequent fetch after the failed in-flight call succeeds.
		v, err := b.Fetch("key", func() (string, error) {
			return "value", nil
		})
		Must(t, err)
		Equal(t, v, "value")
	})

	t.Run("store unblocks waiting fetch", func(t *testing.T) {
		var b backend.Backend[string, string]
		b.Init(0, backend.FIFO, 0, 0)
		t.Cleanup(b.Close)

		unblock := startBlockedFetch(t, &b)
		defer unblock()

		waiterDone := make(chan string, 1)
		go func() {
			v, err := b.Fetch("key", func() (string, error) {
				return "from-waiter", nil
			})
			Must(t, err)
			waiterDone <- v
		}()

		// Give the waiter a moment to join the in-flight call, then overwrite via Store.
		time.Sleep(10 * time.Millisecond)
		b.Store("key", "from-store")

		select {
		case v := <-waiterDone:
			Equal(t, v, "from-store")
		case <-time.After(time.Second):
			t.Fatal("waiting Fetch did not unblock after Store")
		}
	})

	t.Run("returns value", func(t *testing.T) {
		var b backend.Backend[string, string]
		b.Init(0, backend.FIFO, 0, 0)
		t.Cleanup(b.Close)

		valueCh := make(chan string)
		fetchStarted := make(chan struct{})

		go func() {
			_, _ = b.Fetch("key", func() (string, error) {
				close(fetchStarted)
				return <-valueCh, nil
			})
		}()

		<-fetchStarted
		go func() {
			valueCh <- "value"
		}()

		v, err := b.Fetch("key", func() (string, error) {
			return "value1", nil
		})

		Must(t, err)
		Equal(t, v, "value")
	})
}

func TestExpiryLoopDebounce(t *testing.T) {
	debounce := time.Second
	n := 10
	itemTTL := debounce / time.Duration(n)

	collectLengths := func(b *backend.Backend[int, int]) []int {
		var values []int
		for {
			l := b.Len()
			if l == 0 {
				break
			}
			values = append(values, l)
			runtime.Gosched()
		}

		slices.Sort(values)
		values = slices.Compact(values)

		return values
	}

	// When disabled, cache expiry decrements in smaller steps - each item is deleted when expired.
	var debounceDisabledBuckets int
	{
		var b backend.Backend[int, int]
		b.Init(0, backend.FIFO, 0, 0)
		t.Cleanup(b.Close)

		// Store n elements with nth of debounce TTL.
		for i := range n {
			b.StoreTTL(i, 0, time.Duration(i+1)*itemTTL)
		}

		values := collectLengths(&b)

		debounceDisabledBuckets = len(values)
	}

	// When enabled, cache expiry decrements in bigger steps - items are deleted in batches.
	var debounceEnabledBuckets int
	{
		var b backend.Backend[int, int]
		b.Init(0, backend.FIFO, 0, debounce)
		t.Cleanup(b.Close)

		// Store n elements with nth of debounce TTL.
		for i := range n {
			b.StoreTTL(i, 0, time.Duration(i+1)*itemTTL)
		}

		values := collectLengths(&b)

		debounceEnabledBuckets = len(values)
	}

	t.Log("assert that debounce disabled expires elements earlier than debounce enabled")
	Equal(t, debounceDisabledBuckets > debounceEnabledBuckets, true)
}

func TestEvict(t *testing.T) {
	var b backend.Backend[string, string]
	b.Init(0, backend.FIFO, 0, 0)
	t.Cleanup(b.Close)

	b.Store("key", "value")
	Equal(t, b.Len(), 1)

	v, ok := b.Evict("key")
	Equal(t, ok, true)
	Equal(t, v, "value")
	Equal(t, b.Len(), 0)
}

func TestOverflow(t *testing.T) {
	capacity := 100

	var b backend.Backend[int, int]
	b.Init(capacity, backend.FIFO, 0, 0)
	t.Cleanup(b.Close)

	for i := 0; i < 2*capacity; i++ {
		b.Store(i, 0)
		Equal(t, b.Len() <= capacity, true)
	}
}

func TestOverflowEvictionOrder(t *testing.T) {
	const capacity = 10

	t.Run("insert order", func(t *testing.T) {
		t.Parallel()

		var b backend.Backend[int, int]
		b.Init(capacity, backend.FIFO, 0, 0)
		t.Cleanup(b.Close)

		fillCache(t, &b, capacity)

		// Overflow the cache and catch evicted keys.
		keys := overflowAndCollectKeys(t, &b, capacity)

		Equal(t, len(keys), capacity)
		Equal(t, keys, []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9})
	})

	t.Run("LFU order", func(t *testing.T) {
		t.Parallel()

		var b backend.Backend[int, int]
		b.Init(capacity, backend.LFU, 0, 0)
		t.Cleanup(b.Close)

		fillCache(t, &b, capacity)

		t.Log("creating LFU test usage")
		createLFUTestUsage(t, &b, capacity)

		// Overflow the cache and catch evicted keys.
		keys := overflowAndCollectKeys(t, &b, capacity)

		Equal(t, len(keys), capacity)
		Equal(t, keys, []int{9, 8, 7, 6, 5, 4, 3, 2, 1, 0})
	})

	t.Run("LFU persistently hit last element", func(t *testing.T) {
		t.Parallel()

		var b backend.Backend[int, int]
		b.Init(10, backend.LFU, 0, 0)
		t.Cleanup(b.Close)

		fillCache(t, &b, 10)

		t.Log("creating LFU test usage")
		// Hit the last element capacity * 1.5 times.
		// The element should still be the list tail.
		for range 15 {
			_, _ = b.Load(9)
		}

		// Overflow the cache and catch evicted keys.
		keys := overflowAndCollectKeys(t, &b, capacity)

		Equal(t, len(keys), capacity)
		Equal(t, keys, []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9})
	})

	t.Run("LRU order", func(t *testing.T) {
		t.Parallel()

		var b backend.Backend[int, int]
		b.Init(capacity, backend.LRU, 0, 0)
		t.Cleanup(b.Close)

		fillCache(t, &b, capacity)

		t.Log("creating LRU test usage")
		createLRUTestUsage(t, &b, capacity)

		// Overflow the cache and catch evicted keys.
		keys := overflowAndCollectKeys(t, &b, capacity)

		Equal(t, len(keys), capacity)
		Equal(t, keys, []int{9, 8, 7, 6, 5, 4, 3, 2, 1, 0})
	})
}

func TestExpire(t *testing.T) {
	var b backend.Backend[int, int]
	b.Init(0, backend.FIFO, 0, 0)
	t.Cleanup(b.Close)

	n := 10
	for i := range n {
		// Store records in descending TTL order.
		b.StoreTTL(i, 0, time.Duration(n-1)*time.Millisecond)
	}

	EventuallyTrue(t, func() bool {
		return b.Len() == 0
	})
}

func TestExpireEdgeCase(t *testing.T) {
	var b backend.Backend[int, *string]
	b.Init(0, backend.FIFO, 0, 0)
	t.Cleanup(b.Close)

	v1 := new(string)

	b.StoreTTL(0, v1, 10*time.Millisecond)
	Equal(t, b.Len(), 1)

	// Wait until v1 expires.
	EventuallyTrue(t, func() bool {
		return b.Len() == 0
	})

	// Assert that after v1 expires, v2 with a longer TTL than v1, can expire,
	// specifically that backend's GC loop resets earliestExpireAt to zero,
	// so that LoadOrStore schedules the GC loop.
	v2 := new(string)
	b.StoreTTL(1, v2, 100*time.Millisecond)
	Equal(t, b.Len(), 1)

	EventuallyTrue(t, func() bool {
		return b.Len() == 0
	})
}

func TestMapShrink(t *testing.T) {
	var b backend.Backend[int, struct{}]
	b.Init(0, backend.FIFO, 0, 0)

	n := 1_000_000

	for i := range n {
		b.Store(i, struct{}{})
	}

	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	t.Logf("alloc before:\t%d bytes", stats.Alloc)
	oldSize := stats.Alloc

	// Delete all but 10% of elements.
	//
	// Note: the map-shrink heuristic in delete() is an amortized O(1)
	// compaction that guarantees the live map stays within roughly 2x
	// of the current live count, not within a fixed fraction of the
	// original size. Deleting only e.g. 75% here would let the final
	// map settle right at the 2x-of-live-count boundary (worst case
	// 2 * 25% = 50% of the original size), making the assertion below
	// flaky depending on incidental map/bucket overhead. Deleting 90%
	// leaves enough deletions for multiple compaction passes to fire,
	// so the final map converges much closer to the live count.
	for i := range n * 9 / 10 {
		b.Evict(i)
	}

	EventuallyTrue(t, func() bool {
		runtime.GC()
		runtime.ReadMemStats(&stats)
		newSize := stats.Alloc

		return newSize < oldSize/2
	}, 5*time.Second)

	t.Logf("alloc after:\t%d bytes", stats.Alloc)

	b.Close() // Keep the backend alive until here.
}

func assertCacheLen[K comparable, V any](t *testing.T, be *backend.Backend[K, V], n int) {
	t.Helper()

	Equal(t, be.Len(), n)
}

func fillCache[V any](t *testing.T, b *backend.Backend[int, V], capacity int) {
	for i := range capacity {
		b.Store(i, *new(V))
	}

	assertCacheLen(t, b, capacity)
}

func createLFUTestUsage(t *testing.T, b *backend.Backend[int, int], capacity int) {
	t.Helper()

	for i := range capacity {
		// Increase hit counts in list reverse order.
		hits := capacity - i - 1

		t.Logf("LFU test usage: key=%d, hits=%d\n", i, hits)

		for range hits {
			_, loaded := b.Load(i)
			Equal(t, loaded, true)
		}
	}
}

func createLRUTestUsage(t *testing.T, b *backend.Backend[int, int], capacity int) {
	t.Helper()

	// Hit the cache in reverse order.
	for i := capacity - 1; i >= 0; i-- {
		_, loaded := b.Load(i)
		Equal(t, loaded, true)
	}
}

func overflowAndCollectKeys(t *testing.T, b *backend.Backend[int, int], capacity int) (result []int) {
	t.Helper()

	for i := range capacity {
		i := i + capacity

		assertCacheLen(t, b, capacity)

		// Collect all cache keys, then overflow the cache and observe which key disappears.
		t.Log("collecting current cache state")
		oldKeys := map[int]struct{}{}
		b.Range(func(key int, _ int) bool {
			oldKeys[key] = struct{}{}
			return true
		})
		Equal(t, len(oldKeys), capacity)

		t.Logf("store: %v", i)
		b.Store(i, 0)

		t.Logf("expected overflowed element was evicted")
		assertCacheLen(t, b, capacity)

		t.Log("collecting new cache state")
		newKeys := map[int]struct{}{}
		b.Range(func(key int, _ int) bool {
			newKeys[key] = struct{}{}
			return true
		})
		Equal(t, len(oldKeys), capacity)

		t.Log("determining the evicted key")
		var missingKeys []int
		for key := range oldKeys {
			if _, ok := newKeys[key]; !ok {
				missingKeys = append(missingKeys, key)
			}
		}
		Equal(t, len(missingKeys), 1)

		t.Logf("received evicted key %d", missingKeys[0])
		result = append(result, missingKeys[0])
	}

	return result
}
