// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

var browserFlags = []string{
	"--headless=new",
	"--remote-debugging-pipe",
	"--edge-skip-compat-layer-relaunch",
	"--no-first-run",
	"--no-default-browser-check",
	"--disable-background-networking",
	"--disable-component-update",
	"--disable-default-apps",
	"--disable-extensions",
	"--disable-features=MediaRouter",
	"--disable-sync",
	"--disable-breakpad",
	"--disable-background-timer-throttling",
	"--disable-backgrounding-occluded-windows",
	"--disable-renderer-backgrounding",
	"--host-resolver-rules=MAP * ~NOTFOUND",
	"--disable-gpu",
	"--disable-partial-raster",
	"--force-device-scale-factor=1",
	"--force-color-profile=srgb",
	"--mute-audio",
}

type browser struct {
	*pipe
	process *process
	network *watch
	strayed error
	folder  string
	ends    []*os.File
	once    sync.Once
}

func startBrowser(exe string) (*browser, error) {
	folder, err := os.MkdirTemp("", "commander-browsertest-")
	if err != nil {
		return nil, err
	}
	b := &browser{folder: folder}
	if err := b.start(exe); err != nil {
		said := b.said()
		b.stop()
		return nil, fmt.Errorf("starting %s: %w%s", exe, err, said)
	}
	return b, nil
}

func (b *browser) start(exe string) error {
	theirIn, ourOut, err := os.Pipe()
	if err != nil {
		return err
	}
	defer theirIn.Close()
	ourIn, theirOut, err := os.Pipe()
	if err != nil {
		ourOut.Close()
		return err
	}
	defer theirOut.Close()
	b.ends = []*os.File{ourOut, ourIn}
	log, err := os.Create(b.logFile())
	if err != nil {
		return err
	}
	defer log.Close()
	args := append(append([]string{}, browserFlags...), "--user-data-dir="+filepath.Join(b.folder, "profile"), "about:blank")
	if b.process, err = startProcess(exe, args, theirIn, theirOut, log); err != nil {
		return err
	}
	b.network = watchNetwork(b.process)
	theirIn.Close()
	theirOut.Close()
	b.pipe = newPipe(ourOut, ourIn)
	return b.call("", "Browser.getVersion", struct{}{}, nil)
}

func (b *browser) logFile() string { return filepath.Join(b.folder, "browser.log") }

func (b *browser) said() string {
	data, _ := os.ReadFile(b.logFile())
	if text := strings.TrimSpace(string(data)); text != "" {
		return "\nthe browser said:\n" + text
	}
	return ""
}

func (b *browser) stop() {
	b.once.Do(func() {
		if b.network != nil {
			b.strayed = b.network.end()
		}
		if b.process != nil {
			b.process.stop()
		}
		for _, f := range b.ends {
			f.Close()
		}
		for end := time.Now().Add(5 * time.Second); os.RemoveAll(b.folder) != nil && time.Now().Before(end); {
			time.Sleep(50 * time.Millisecond)
		}
	})
}

var shared struct {
	once    sync.Once
	browser *browser
	err     error
}

var errNoBrowser = errors.New("the window's pages are not checked: Microsoft Edge is not installed")

func theBrowser(t testing.TB) *browser {
	t.Helper()
	shared.once.Do(func() {
		exe, err := browserPath()
		if err != nil {
			shared.err = errNoBrowser
			return
		}
		shared.browser, shared.err = startBrowser(exe)
	})
	if missing := errors.Is(shared.err, errNoBrowser); missing && !mustHaveBrowser(os.Getenv("CI")) {
		t.Skip(shared.err)
	}
	if shared.err != nil {
		t.Fatal(shared.err)
	}
	return shared.browser
}

func mustHaveBrowser(ci string) bool { return ci != "" && ci != "false" && ci != "0" }

func TestMain(m *testing.M) {
	os.Exit(func() int {
		defer func() {
			if shared.browser != nil {
				shared.browser.stop()
			}
		}()
		code := m.Run()
		if shared.browser != nil {
			shared.browser.stop()
			if err := shared.browser.strayed; err != nil {
				fmt.Println("FAIL:", err)
				return max(code, 1)
			}
			for _, line := range repaired() {
				fmt.Println("FAIL:", line)
				code = max(code, 1)
			}
		}
		return code
	}())
}
