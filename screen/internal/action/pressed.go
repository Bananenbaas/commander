// SPDX-License-Identifier: GPL-2.0-or-later

package action

import (
	"slices"
	"sync"
)

type Keys struct {
	in Injector

	mu   sync.Mutex
	down []downKey
}

type downKey struct {
	key Key
	by  []*claim
}

type claim struct{ keys []Key }

func NewKeys(in Injector) *Keys { return &Keys{in: in} }

func (k *Keys) press(keys []Key) (*claim, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	c := &claim{}
	for _, key := range keys {
		if err := k.in.Down(key); err != nil {
			_ = k.drop(c)
			return nil, err
		}
		k.take(key, c)
	}
	return c, nil
}

func (k *Keys) release(c *claim) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.drop(c)
}

func (k *Keys) retry() error {
	if k == nil {
		return nil
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	var first error
	for i := len(k.down) - 1; i >= 0; i-- {
		first = firstOf(first, k.upUnlessHeld(i))
	}
	return first
}

func (k *Keys) find(key Key) int {
	return slices.IndexFunc(k.down, func(d downKey) bool { return d.key == key })
}

func (k *Keys) take(key Key, c *claim) {
	i := k.find(key)
	if i < 0 {
		i = len(k.down)
		k.down = append(k.down, downKey{key: key})
	}
	k.down[i].by = append(k.down[i].by, c)
	c.keys = append(c.keys, key)
}

func (k *Keys) drop(c *claim) error {
	var first error
	for _, key := range slices.Backward(c.keys) {
		i := k.find(key)
		if i < 0 {
			continue
		}
		k.down[i].by = slices.DeleteFunc(k.down[i].by, func(o *claim) bool { return o == c })
		first = firstOf(first, k.upUnlessHeld(i))
	}
	c.keys = nil
	return first
}

func (k *Keys) upUnlessHeld(i int) error {
	if len(k.down[i].by) > 0 {
		return nil
	}
	if err := k.in.Up(k.down[i].key); err != nil {
		return err
	}
	k.down = slices.Delete(k.down, i, i+1)
	return nil
}

func firstOf(a, b error) error {
	if a != nil {
		return a
	}
	return b
}
