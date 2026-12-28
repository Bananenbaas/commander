// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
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
	process   *process
	network   *watch
	strayed   error
	folder    string
	ends      []*os.File
	once      sync.Once
	pagesOpen int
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
		if b.pipe != nil {
			b.end(errors.New("the browser stopped"))
		}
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

const pagesInABrowser = 4

var shared struct {
	mu       sync.Mutex
	browsers []*browser
	starting chan struct{}
}

var errNoBrowser = errors.New("the window's pages are not checked: Microsoft Edge is not installed")

func theBrowser(t testing.TB) *browser {
	t.Helper()
	return acquireBrowser(t, false)
}

func browserWithRoom(t testing.TB) *browser {
	t.Helper()
	return acquireBrowser(t, true)
}

func acquireBrowser(t testing.TB, page bool) *browser {
	t.Helper()
	deadline := time.After(answerTime)
	for {
		shared.mu.Lock()
		b := leastBusy()
		if b != nil && (!page || b.pagesOpen < pagesInABrowser) {
			if page {
				b.pagesOpen++
				t.Cleanup(func() {
					shared.mu.Lock()
					defer shared.mu.Unlock()
					b.pagesOpen--
				})
			}
			shared.mu.Unlock()
			return b
		}
		starting := shared.starting
		if starting == nil {
			shared.starting = make(chan struct{})
			shared.mu.Unlock()
			addBrowser(t)
			continue
		}
		shared.mu.Unlock()
		select {
		case <-starting:
		case <-deadline:
			t.Fatalf("no browser available after %v", answerTime)
		}
	}
}

func leastBusy() *browser {
	var best *browser
	for _, b := range shared.browsers {
		if b.life.Err() == nil && (best == nil || b.pagesOpen < best.pagesOpen) {
			best = b
		}
	}
	return best
}

func addBrowser(t testing.TB) {
	t.Helper()
	defer func() {
		shared.mu.Lock()
		defer shared.mu.Unlock()
		close(shared.starting)
		shared.starting = nil
	}()
	exe, err := browserPath()
	if err != nil {
		if !mustHaveBrowser(os.Getenv("CI")) {
			t.Skip(errNoBrowser)
		}
		t.Fatal(errNoBrowser)
	}
	b, err := startBrowser(exe)
	if err != nil {
		t.Fatal(err)
	}
	shared.mu.Lock()
	shared.browsers = append(shared.browsers, b)
	shared.mu.Unlock()
	go func() {
		<-b.life.Done()
		b.stop()
	}()
}

func stopBrowsers() error {
	var strayed []error
	for _, b := range shared.browsers {
		b.stop()
		strayed = append(strayed, b.strayed)
	}
	return errors.Join(strayed...)
}

func mustHaveBrowser(ci string) bool { return ci != "" && ci != "false" && ci != "0" }

func TestMain(m *testing.M) {
	if runtime.GOOS != "windows" {
		fmt.Println("the window's pages are only checked on Windows")
		return
	}
	flag.Parse()
	parallel := flag.Lookup("test.parallel")
	limit := max(pagesInABrowser, runtime.NumCPU()*3/4)
	if n, err := strconv.Atoi(parallel.Value.String()); err == nil && n > limit {
		if err := parallel.Value.Set(strconv.Itoa(limit)); err != nil {
			panic(err)
		}
	}
	os.Exit(func() int {
		defer stopBrowsers()
		code := m.Run()
		if len(shared.browsers) > 0 {
			if err := stopBrowsers(); err != nil {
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
