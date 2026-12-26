// SPDX-License-Identifier: GPL-2.0-or-later

package keys

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

const (
	inputClass = "/sys/class/input"
	devInput   = "/dev/input"
	chanSize   = 64
)

const readEvents = 16

func findEventNodes(classDir, devDir string) ([]string, error) {
	entries, err := os.ReadDir(classDir)
	if err != nil {
		return nil, fmt.Errorf("keys: the KB7's input device was not found: %w", err)
	}
	var nodes []string
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "event") {
			continue
		}
		dev := filepath.Join(classDir, name, "device")
		if sysfsValue(filepath.Join(dev, "id", "vendor")) != "10f5" ||
			sysfsValue(filepath.Join(dev, "id", "product")) != "5038" {
			continue
		}
		if caps := sysfsValue(filepath.Join(dev, "capabilities", "key")); caps == "" || strings.Trim(caps, "0 ") == "" {
			continue
		}
		nodes = append(nodes, filepath.ToSlash(filepath.Join(devDir, name)))
	}
	if len(nodes) == 0 {
		return nil, errors.New("keys: the KB7's input device was not found")
	}
	sort.Strings(nodes)
	return nodes, nil
}

func sysfsValue(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(string(b)))
}

func Listen(ctx context.Context, seen func(Event)) (<-chan Event, error) {
	paths, err := findEventNodes(inputClass, devInput)
	if err != nil {
		return nil, err
	}
	var files []*os.File
	denied := false
	var firstErr error
	for _, p := range paths {
		f, err := os.OpenFile(p, os.O_RDONLY, 0)
		if err != nil {
			if errors.Is(err, os.ErrPermission) {
				denied = true
			}
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		files = append(files, f)
	}
	if len(files) == 0 {
		if denied {
			return nil, fmt.Errorf("keys: no permission to read the KB7's input device (the optional udev rule 71-kb7screen-keys.rules gives it): %w", firstErr)
		}
		return nil, fmt.Errorf("keys: cannot open the KB7's input device: %w", firstErr)
	}

	out := make(chan Event, chanSize)
	var wg sync.WaitGroup
	for _, f := range files {
		wg.Add(1)
		go func(f *os.File) {
			defer panics.Log()
			defer wg.Done()
			defer f.Close()
			readNode(f, out, seen)
		}(f)
	}
	done := make(chan struct{})
	go func() {
		defer panics.Log()
		select {
		case <-ctx.Done():
			for _, f := range files {
				f.Close()
			}
		case <-done:
		}
	}()
	go func() {
		defer panics.Log()
		wg.Wait()
		close(done)
		close(out)
	}()
	return out, nil
}

func readNode(r io.Reader, out chan<- Event, seen func(Event)) {
	buf := make([]byte, evdevSize*readEvents)
	for {
		n, err := r.Read(buf)
		for off := 0; off+evdevSize <= n; off += evdevSize {
			code, value, ok := decodeEvdev(buf[off : off+evdevSize])
			if !ok || value == 2 {
				continue
			}
			key, ok := action.KeyFromLinuxCode(code)
			if !ok {
				continue
			}
			deliver(out, seen, Event{Key: key, Down: value == 1, At: time.Now()})
		}
		if err != nil {
			return
		}
	}
}
