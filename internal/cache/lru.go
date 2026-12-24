// Package cache stores immutable response bodies. Readers may share the same bytes.
package cache

import (
	"container/list"
	"sync"
)

type Response struct {
	Owner, Mime string
	Body        []byte
}
type entry struct {
	key   string
	value Response
	size  int
}
type LRU struct {
	// Keep a cache fill and its database read on the same side of each mutation.
	gate         sync.RWMutex
	mu           sync.Mutex
	items        map[string]*list.Element
	order        list.List
	used, budget int
}

func New(budget int) *LRU {
	return &LRU{budget: budget, items: make(map[string]*list.Element)}
}

func (c *LRU) remove(e *list.Element) {
	x := e.Value.(entry)
	delete(c.items, x.key)
	c.used -= x.size
	c.order.Remove(e)
}

func (c *LRU) Read(key string, load func() (Response, error)) (Response, error) {
	c.gate.RLock()
	defer c.gate.RUnlock()
	c.mu.Lock()
	if e := c.items[key]; e != nil {
		c.order.MoveToFront(e)
		c.mu.Unlock()
		return e.Value.(entry).value, nil
	}
	c.mu.Unlock()
	v, err := load()
	size := len(key) + len(v.Body) + len(v.Owner) + len(v.Mime)
	if err != nil || size > c.budget {
		return v, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.items[key] == nil {
		c.items[key] = c.order.PushFront(entry{key, v, size})
		c.used += size
		for c.used > c.budget || len(c.items) > 4096 {
			c.remove(c.order.Back())
		}
	}
	return v, nil
}

func (c *LRU) Write(owner string, save func() error) error {
	c.gate.Lock()
	defer c.gate.Unlock()
	if err := save(); err != nil {
		return err
	}
	for _, e := range c.items {
		if e.Value.(entry).value.Owner == owner {
			c.remove(e)
		}
	}
	return nil
}
