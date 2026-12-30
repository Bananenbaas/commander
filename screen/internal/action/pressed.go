// SPDX-License-Identifier: GPL-2.0-or-later

package action

import (
	"slices"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

const (
	firstTry = 100 * time.Millisecond
	lastTry  = time.Second
)

type Keys struct {
	in Injector

	mu     sync.Mutex
	down   []downKey
	trying bool
	over   bool
	end    chan struct{}
}

type downKey struct {
	key Key
	by  []*claim
}

type claim struct{ keys []Key }

func NewKeys(in Injector) *Keys { return &Keys{in: in, end: make(chan struct{})} }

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
	return k.upAll()
}

func (k *Keys) upAll() error {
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
		k.tryLater()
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

func (k *Keys) tryLater() {
	if k.trying || k.over {
		return
	}
	k.trying = true
	panics.Go(k.keepTrying)
}

func (k *Keys) keepTrying() {
	for pause := firstTry; ; pause = min(2*pause, lastTry) {
		t := time.NewTimer(pause)
		select {
		case <-t.C:
		case <-k.end:
			t.Stop()
		}
		k.mu.Lock()
		if err := k.upAll(); err == nil || k.over {
			k.trying = false
			k.mu.Unlock()
			return
		}
		k.mu.Unlock()
	}
}

func (k *Keys) Close() {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.over {
		k.over = true
		close(k.end)
	}
}
