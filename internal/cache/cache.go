package cache

import (
	"sync"

	"github.com/yourusername/listen-notify-benchmark/internal/models"
)

// Cache — простой потокобезопасный in-memory кэш словаря.
type Cache struct {
	mu   sync.RWMutex
	data map[string]models.DictionaryEntry
}

func New() *Cache {
	return &Cache{
		data: make(map[string]models.DictionaryEntry),
	}
}

func (c *Cache) Get(key string) (models.DictionaryEntry, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	v, ok := c.data[key]
	return v, ok
}

func (c *Cache) Set(e models.DictionaryEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data[e.Key] = e
}

func (c *Cache) SetBatch(entries []models.DictionaryEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, e := range entries {
		c.data[e.Key] = e
	}
}

