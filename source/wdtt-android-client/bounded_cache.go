package main

import (
	"container/list"
	"sync"
)

// Lock-free hits; serialized FIFO insertion bounds retained keys without
// adding a lock or an allocation to every encrypted packet.
type boundedCache struct {
	values   sync.Map
	mu       sync.Mutex
	keys     map[string]*list.Element
	order    list.List
	capacity int
}

func newBoundedCache(capacity int) *boundedCache {
	if capacity < 1 {
		panic("cache capacity must be positive")
	}
	return &boundedCache{capacity: capacity, keys: make(map[string]*list.Element, capacity)}
}

func (cache *boundedCache) Load(key string) (any, bool) { return cache.values.Load(key) }

func (cache *boundedCache) Delete(key string) {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	cache.remove(key)
}

func (cache *boundedCache) remove(key string) {
	if entry := cache.keys[key]; entry != nil {
		cache.order.Remove(entry)
		delete(cache.keys, key)
		cache.values.Delete(key)
	}
}

func (cache *boundedCache) Store(key string, value any) {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.keys[key] == nil {
		if len(cache.keys) == cache.capacity {
			cache.remove(cache.order.Front().Value.(string))
		}
		cache.keys[key] = cache.order.PushBack(key)
	}
	cache.values.Store(key, value)
}
