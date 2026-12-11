// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import "sync"

type Data interface {
	Clone() Data
}

type Cache interface {
	Get(key string) (any, bool)
	Set(key string, value any)
	Delete(key string)
	Clear()
}

type cache struct {
	items map[string]any
	lock  *sync.Mutex
}

func NewCache() Cache {
	return &cache{
		items: make(map[string]any),
		lock:  &sync.Mutex{},
	}
}

func (c *cache) Get(key string) (any, bool) {
	c.lock.Lock()
	defer c.lock.Unlock()
	value, ok := c.items[key]
	if v, ok := value.(Data); ok {
		return v.Clone(), ok
	}
	return value, ok
}

func (c *cache) Set(key string, value any) {
	c.lock.Lock()
	defer c.lock.Unlock()
	if v, ok := value.(Data); ok {
		c.items[key] = v.Clone()
	} else {
		c.items[key] = value
	}
}

func (c *cache) Delete(key string) {
	c.lock.Lock()
	defer c.lock.Unlock()
	delete(c.items, key)
}

func (c *cache) Clear() {
	c.lock.Lock()
	defer c.lock.Unlock()
	c.items = make(map[string]any)
}
