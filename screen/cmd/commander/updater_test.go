// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/ownfiles"
	"github.com/Bananenbaas/commander/screen/internal/runlock"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
	"github.com/Bananenbaas/commander/screen/internal/update"
)

type note struct {
	title, text string
	action      bool
}

type fakeUI struct {
	mu       sync.Mutex
	notes    []note
	asked    []string
	answer   bool
	logs     []string
	releases int
	download int
}

func (f *fakeUI) notified() []note {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]note(nil), f.notes...)
}

func (f *fakeUI) releaseCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.releases
}

func beta2() update.Release {
	return update.Release{
		Tag:  "v0.1.0-beta.2",
		Page: "https://github.com/Bananenbaas/commander/releases/tag/v0.1.0-beta.2",
		Assets: []update.Asset{
			{Name: update.ExeAsset, URL: "https://example.invalid/exe"},
			{Name: update.SumsAsset, URL: "https://example.invalid/sums"},
		},
	}
}

func beta1() update.Release {
	r := beta2()
	r.Tag = "v0.1.0-beta.1"
	return r
}

func newTestUpdater(t *testing.T, current string, rels []update.Release, relErr error) (*updater, *fakeUI) {
	t.Helper()
	f := &fakeUI{answer: true}
	exe := filepath.Join(t.TempDir(), "commander.exe")
	write(t, exe, "old")
	u := &updater{
		current: current,
		exe:     exe,
		dir:     `D:\config`,
		releases: func(context.Context) ([]update.Release, error) {
			f.mu.Lock()
			f.releases++
			f.mu.Unlock()
			return rels, relErr
		},
		download: func(_ context.Context, _ update.Release, dst string) (update.Downloaded, error) {
			f.mu.Lock()
			f.download++
			f.mu.Unlock()
			return update.Downloaded{Sum: sha256.Sum256([]byte("new"))}, os.WriteFile(dst, []byte("new"), 0o644)
		},
		confirm: func(text string) bool {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.asked = append(f.asked, text)
			return f.answer
		},
		notify: func(title, text string, onClick func()) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.notes = append(f.notes, note{title, text, onClick != nil})
		},
		logf: func(format string, args ...any) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.logs = append(f.logs, fmt.Sprintf(format, args...))
		},
		start: starts(func(string, []string) error { return errors.New("no starter in this test") }),
		files: memUpdateFiles(),
	}
	t.Cleanup(func() {
		u.release()
		if u.disk != nil {
			u.disk.LetGo()
		}
	})
	return u, f
}

func TestABuildWithoutInternetSaysThatItDoesNotCheck(t *testing.T) {
	client := update.Client{HTTP: &http.Client{Transport: refusesTheWeb{}}}
	u, f := newTestUpdater(t, "v0.4.0-beta.2.2", nil, nil)
	u.releases = client.Releases
	u.check(t.Context(), false)
	if err := u.windowCheck(t.Context()); !errors.Is(err, errDevBuild) || err.Error() != errDevBuild.Error() {
		t.Errorf("in the window: %v", err)
	}
	if n := f.notified(); len(n) != 0 {
		t.Errorf("said by itself: %v", n)
	}
	u.check(t.Context(), true)
	want := []note{{updateTitle, "This is a development build of Commander (v0.4.0-beta.2.2), so it doesn't check for updates.", false}}
	if n := f.notified(); !slices.Equal(n, want) {
		t.Errorf("said %v, want %v", n, want)
	}
}

type refusesTheWeb struct{}

func (refusesTheWeb) RoundTrip(*http.Request) (*http.Response, error) { return nil, errDevBuild }

func starts(f func(exe string, args []string) error) starter {
	return func(exe string, args []string, _ *os.File) (<-chan string, error) { return nil, f(exe, args) }
}

func besideExe(t *testing.T, exe string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(exe))
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]string{}
	for _, e := range entries {
		if name := e.Name(); name != filepath.Base(exe) && !e.IsDir() && !strings.HasSuffix(name, ".lock") {
			found[numbered.ReplaceAllString(strings.TrimPrefix(name, filepath.Base(exe)), "$1-n")] = read(t, beside(exe, name))
		}
	}
	return found
}

var numbered = regexp.MustCompile(`(\.(?:new|old))-\d+$`)

func isOnlyExe(t *testing.T, exe, content string) bool {
	t.Helper()
	return read(t, exe) == content && len(besideExe(t, exe)) == 0
}

func TestManualCheckDev(t *testing.T) {
	u, f := newTestUpdater(t, "dev", []update.Release{beta2()}, nil)
	u.check(context.Background(), false)
	if n := f.notified(); len(n) != 0 {
		t.Errorf("automatic check of a dev build notified %v", n)
	}
	u.check(context.Background(), true)
	n := f.notified()
	if len(n) != 1 || !strings.Contains(n[0].title+n[0].text, "development build") {
		t.Errorf("manual check of a dev build notified %v, want one development build note", n)
	}
	if f.releaseCalls() != 0 {
		t.Errorf("releases called %d times for a dev build", f.releaseCalls())
	}
	if _, ok := u.offered(); ok {
		t.Error("a dev build offers an update")
	}
}

func TestOnOffer(t *testing.T) {
	u, _ := newTestUpdater(t, "v0.1.0-beta.1", []update.Release{beta2()}, nil)
	n := 0
	u.setOnOffer(func() {
		if _, ok := u.offered(); !ok {
			t.Error("the hook ran before the offer was set")
		}
		n++
	})
	u.check(context.Background(), false)
	u.check(context.Background(), false)
	if err := u.windowCheck(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("hook ran %d times, want 3", n)
	}
	none, _ := newTestUpdater(t, "v0.1.0-beta.2", []update.Release{beta2()}, nil)
	none.setOnOffer(func() { t.Error("the hook ran without an update") })
	none.check(context.Background(), false)
}

func TestOnOfferCleared(t *testing.T) {
	u, f := newTestUpdater(t, "v0.1.0-beta.1", []update.Release{beta2()}, nil)
	u.check(context.Background(), false)
	var seen []bool
	u.setOnOffer(func() {
		_, ok := u.offered()
		seen = append(seen, ok)
	})
	f.answer = false
	if _, err := u.install(context.Background(), beta2()); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 0 {
		t.Fatalf("a declined install told the hook %d times", len(seen))
	}
	f.answer = true
	restart, err := u.install(context.Background(), beta2())
	if err != nil || restart == nil {
		t.Fatalf("install = %v, %v", restart != nil, err)
	}
	if len(seen) != 1 || seen[0] {
		t.Errorf("after a good install the hook saw an offer %v, want once without", seen)
	}
}

func TestCheckUpToDate(t *testing.T) {
	older := beta1()
	older.Tag = "v0.0.9"
	u, f := newTestUpdater(t, "v0.1.0-beta.1", []update.Release{older, beta1()}, nil)
	u.check(context.Background(), false)
	if n := f.notified(); len(n) != 0 {
		t.Errorf("automatic check notified %v", n)
	}
	u.check(context.Background(), true)
	n := f.notified()
	if len(n) != 1 || !strings.Contains(n[0].text, "up to date") || !strings.Contains(n[0].text, "v0.1.0-beta.1") {
		t.Errorf("manual check notified %v, want one up-to-date note naming the version", n)
	}
	if _, ok := u.offered(); ok {
		t.Error("an update is offered")
	}
}

func TestCheckAheadOfReleases(t *testing.T) {
	u, f := newTestUpdater(t, "v9.0.0", []update.Release{beta2()}, nil)
	u.check(context.Background(), true)
	if n := f.notified(); len(n) != 1 || !strings.Contains(n[0].text, "up to date") {
		t.Errorf("manual check ahead of every release notified %v", n)
	}
}

func TestCheckFails(t *testing.T) {
	u, f := newTestUpdater(t, "v0.1.0-beta.1", nil, errors.New("server answered 403 Forbidden"))
	u.check(context.Background(), false)
	if n := f.notified(); len(n) != 0 {
		t.Errorf("failed automatic check notified %v", n)
	}
	if !strings.Contains(strings.Join(f.logs, "\n"), "403") {
		t.Errorf("failed automatic check not logged: %q", f.logs)
	}
	u.check(context.Background(), true)
	n := f.notified()
	if len(n) != 1 || n[0].title != checkFailTitle || n[0].text != "Try again later." {
		t.Errorf("failed manual check notified %v, want to try again later", n)
	}
}

func TestCheckWithoutAConnection(t *testing.T) {
	cause := fmt.Errorf("fetching the release list: %w: %w", update.ErrNotConnected, &net.OpError{Op: "dial", Net: "tcp", Err: &net.DNSError{Err: "no such host", Name: "api.github.com"}})
	u, f := newTestUpdater(t, "v0.1.0-beta.1", nil, cause)
	u.check(context.Background(), true)
	if n := f.notified(); len(n) != 1 || n[0].title != "Could not check for updates" || n[0].text != "Check your internet connection and try again." {
		t.Errorf("a check without a connection notified %v", n)
	}
	if err := u.windowCheck(context.Background()); !errors.Is(err, cause) || err.Error() != "Check your internet connection and try again." {
		t.Errorf("a check without a connection answered the window %v", err)
	}
	if !strings.Contains(strings.Join(f.logs, "\n"), "no such host") {
		t.Errorf("the cause isn't in the log: %q", f.logs)
	}
}

func TestCheckThatFailsWithAConnection(t *testing.T) {
	for name, cause := range map[string]error{
		"a slow answer":     fmt.Errorf("reading the release list: %w", context.DeadlineExceeded),
		"a lost answer":     &net.OpError{Op: "read", Net: "tcp", Err: errors.New("connection reset")},
		"a bad certificate": errors.New("tls: failed to verify certificate"),
		"a file":            &fs.PathError{Op: "open", Path: "cert.pem", Err: fs.ErrPermission},
	} {
		t.Run(name, func(t *testing.T) {
			u, f := newTestUpdater(t, "v0.1.0-beta.1", nil, cause)
			if err := u.windowCheck(context.Background()); !errors.Is(err, cause) || err.Error() != "Try again later." {
				t.Errorf("the window got %v", err)
			}
			if !strings.Contains(strings.Join(f.logs, "\n"), cause.Error()) {
				t.Errorf("the cause isn't in the log: %q", f.logs)
			}
		})
	}
}

func TestOfferOncePerVersion(t *testing.T) {
	u, f := newTestUpdater(t, "v0.1.0-beta.1", []update.Release{beta1(), beta2()}, nil)
	u.check(context.Background(), false)
	u.check(context.Background(), false)
	n := f.notified()
	if len(n) != 1 || !strings.Contains(n[0].title+n[0].text, "v0.1.0-beta.2") || !n[0].action {
		t.Fatalf("two automatic checks notified %v, want one clickable note for v0.1.0-beta.2", n)
	}
	rel, ok := u.offered()
	if !ok || rel.Tag != "v0.1.0-beta.2" {
		t.Errorf("offered() = %v, %v", rel.Tag, ok)
	}
	u.check(context.Background(), true)
	if n := f.notified(); len(n) != 2 || !n[1].action {
		t.Errorf("manual check after the offer notified %v, want a second clickable note", n)
	}
}

func TestBusy(t *testing.T) {
	u, f := newTestUpdater(t, "v0.1.0-beta.1", []update.Release{beta1()}, nil)
	entered := make(chan struct{})
	unblock := make(chan struct{})
	u.releases = func(context.Context) ([]update.Release, error) {
		close(entered)
		<-unblock
		return []update.Release{beta1()}, nil
	}
	done := make(chan struct{})
	go func() {
		u.check(context.Background(), false)
		close(done)
	}()
	<-entered
	u.check(context.Background(), false)
	if n := f.notified(); len(n) != 0 {
		t.Errorf("automatic check while busy notified %v", n)
	}
	u.check(context.Background(), true)
	n := f.notified()
	if len(n) != 1 || !strings.Contains(n[0].text, "already running") {
		t.Errorf("manual check while busy notified %v, want already running", n)
	}
	if _, err := u.install(context.Background(), beta2()); err == nil {
		t.Error("install while busy did not fail")
	}
	close(unblock)
	<-done
	u.releases = func(context.Context) ([]update.Release, error) { return []update.Release{beta1()}, nil }
	u.check(context.Background(), true)
	if n := f.notified(); !strings.Contains(n[len(n)-1].text, "up to date") {
		t.Errorf("check after the busy one notified %v", n)
	}
}

func TestInstallDeclined(t *testing.T) {
	u, f := newTestUpdater(t, "v0.1.0-beta.1", []update.Release{beta2()}, nil)
	f.answer = false
	u.check(context.Background(), false)
	restart, err := u.install(context.Background(), beta2())
	if err != nil || restart != nil {
		t.Errorf("declined install = %v, %v", restart != nil, err)
	}
	if len(f.asked) != 1 {
		t.Fatalf("asked %d times", len(f.asked))
	}
	for _, want := range []string{"v0.1.0-beta.1", "v0.1.0-beta.2", beta2().Page} {
		if !strings.Contains(f.asked[0], want) {
			t.Errorf("confirm text %q lacks %q", f.asked[0], want)
		}
	}
	if f.download != 0 {
		t.Error("declined install downloaded")
	}
	if rel, ok := u.offered(); !ok || rel.Tag != "v0.1.0-beta.2" {
		t.Error("declining dropped the offer")
	}
	if !isOnlyExe(t, u.exe, "old") {
		t.Error("declined install touched the files")
	}
}

func TestSplitQuestion(t *testing.T) {
	for _, tc := range []struct{ current, tag string }{
		{"v0.1.0-beta.1", "v0.1.0-beta.2"},
		{"dev", "v10.20.30-rc.1.x-y"},
	} {
		u := &updater{current: tc.current}
		rel := update.Release{Tag: tc.tag, Page: "https://github.com/Bananenbaas/commander/releases/tag/" + tc.tag}
		text := u.confirmText(rel)
		question, explanation := splitQuestion(text)
		if want := "Update Commander from " + tc.current + " to " + tc.tag + "?"; question != want {
			t.Errorf("question = %q, want %q", question, want)
		}
		if question+"\n\n"+explanation != text {
			t.Errorf("question %q and explanation %q are not %q", question, explanation, text)
		}
		if strings.HasPrefix(explanation, "\n") || !strings.HasPrefix(explanation, "This downloads the new version") {
			t.Errorf("explanation starts wrong: %q", explanation)
		}
		if !strings.HasSuffix(explanation, "Release page:\n"+rel.Page) {
			t.Errorf("explanation lacks the release page: %q", explanation)
		}
	}
	for _, tc := range []struct{ text, question, explanation string }{
		{"One line?", "One line?", ""},
		{"Windows lines?\r\n\r\nWhy.\r\nMore.", "Windows lines?", "Why.\r\nMore."},
		{"Extra newlines?\n\n\n\r\nWhy.", "Extra newlines?", "Why."},
		{"Mixed?\r\n\r\nFirst.\n\nSecond.", "Mixed?", "First.\n\nSecond."},
	} {
		if q, e := splitQuestion(tc.text); q != tc.question || e != tc.explanation {
			t.Errorf("splitQuestion(%q) = %q, %q, want %q, %q", tc.text, q, e, tc.question, tc.explanation)
		}
	}
}

func TestInstallNotWritable(t *testing.T) {
	u, f := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	u.exe = filepath.Join(t.TempDir(), "missing", "commander.exe")
	restart, err := u.install(context.Background(), beta2())
	if err == nil || restart != nil {
		t.Fatalf("install in an unwritable folder = %v, %v", restart != nil, err)
	}
	if f.download != 0 {
		t.Error("download called")
	}
	n := f.notified()
	if len(n) != 1 || !strings.Contains(n[0].text, "Move Commander") {
		t.Errorf("notified %v, want a note that says to move Commander", n)
	}
}

func TestInstallDownloadFails(t *testing.T) {
	u, f := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	u.download = func(_ context.Context, _ update.Release, dst string) (update.Downloaded, error) {
		os.WriteFile(dst, []byte("half"), 0o644)
		os.Remove(dst)
		return update.Downloaded{}, errors.New("checksum of commander-windows-amd64.exe does not match")
	}
	restart, err := u.install(context.Background(), beta2())
	if err == nil || restart != nil {
		t.Fatalf("install with a failing download = %v, %v", restart != nil, err)
	}
	if !isOnlyExe(t, u.exe, "old") {
		t.Error("a failed download changed the files")
	}
	n := f.notified()
	if len(n) != 1 || n[0].text != logReason {
		t.Errorf("notified %v, want %q", n, logReason)
	}
	if _, err := u.install(context.Background(), beta2()); err == nil {
		t.Error("second attempt did not fail the same way")
	} else if strings.Contains(err.Error(), "already running") {
		t.Errorf("a failed install kept the updater busy: %v", err)
	}
}

func TestInstallSaysTheCauseInPlainWords(t *testing.T) {
	const newFile = `C:\Games\commander.exe.new`
	at := func(err error) error {
		return fmt.Errorf("creating the file: %w", &fs.PathError{Op: "open", Path: newFile, Err: err})
	}
	cases := map[string]struct {
		err  error
		want string
	}{
		"no connection":        {fmt.Errorf("downloading commander: %w", &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("no such host")}), noGitHubText},
		"too slow":             {fmt.Errorf("downloading commander: %w", context.DeadlineExceeded), noGitHubText},
		"a file Windows holds": {at(fs.ErrPermission), "Windows won't let Commander open " + newFile + "."},
		"a file not moved":     {&os.LinkError{Op: "rename", Old: newFile, New: `C:\Games\commander.exe`, Err: syscall.Errno(17)}, logReason},
		"another cause":        {errors.New("server answered 500 Internal Server Error"), logReason},
	}
	if runtime.GOOS == "windows" {
		cases["a file in use"] = struct {
			err  error
			want string
		}{at(errSharingViolation), "Another program is using " + newFile + ". Close that program, then try again."}
		cases["a full drive"] = struct {
			err  error
			want string
		}{at(syscall.Errno(112)), "The drive is full."}
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			u, f := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
			var logged strings.Builder
			u.logf = func(format string, args ...any) { fmt.Fprintf(&logged, format+"\n", args...) }
			u.download = func(context.Context, update.Release, string) (update.Downloaded, error) {
				return update.Downloaded{}, c.err
			}
			_, err := u.install(context.Background(), beta2())
			if n := f.notified(); err == nil || err.Error() != c.want || len(n) != 1 || n[0].text != c.want {
				t.Errorf("install = %v, notified %v, want %q", err, n, c.want)
			}
			if !errors.Is(err, c.err) || !strings.Contains(logged.String(), c.err.Error()) {
				t.Errorf("the cause is gone: error %v, log %q", err, logged.String())
			}
		})
	}
}

func TestInstallWithAFileInTheWay(t *testing.T) {
	u, f := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	write(t, u.exe+".update", "a list of someone")
	const want = "A file from an earlier update is in the way. " + logReason
	_, err := u.install(context.Background(), beta2())
	if n := f.notified(); err == nil || err.Error() != want || len(n) != 1 || n[0].text != want {
		t.Errorf("install = %v, notified %v, want %q", err, n, want)
	}
	if read(t, u.exe+".update") != "a list of someone" {
		t.Error("the file in the way changed")
	}
}

func TestReasonOfAFileLeftByAnUpdate(t *testing.T) {
	const old = `C:\Games\commander.exe.old`
	remove := func(err error) error { return &fs.PathError{Op: "remove", Path: old, Err: err} }
	if got, want := leftoverReason(remove(fs.ErrPermission)), "A file from an earlier update is in the way. Windows won't let Commander open "+old+"."; got != want {
		t.Errorf("protected: %q, want %q", got, want)
	}
	if runtime.GOOS != "windows" {
		return
	}
	if got, want := leftoverReason(remove(errSharingViolation)), "Another program is using "+old+", a file left over from an earlier update. Close that program, then try again."; got != want {
		t.Errorf("in use: %q, want %q", got, want)
	}
}

func TestInstallRefusedAddressNotifiesItsText(t *testing.T) {
	u, f := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	u.download = func(context.Context, update.Release, string) (update.Downloaded, error) {
		return update.Downloaded{}, update.ErrAssetAddress
	}
	if _, err := u.install(context.Background(), beta2()); !errors.Is(err, update.ErrAssetAddress) {
		t.Fatalf("install = %v", err)
	}
	n := f.notified()
	if len(n) != 1 || n[0].title != installFailed || n[0].text != update.ErrAssetAddress.Error() {
		t.Errorf("notified %v, want the refused-link text alone", n)
	}
}

func TestInstallErrorIsTheNotificationText(t *testing.T) {
	cause := errors.New("checksum of commander-windows-amd64.exe does not match SHA256SUMS")
	for name, setup := range map[string]func(u *updater){
		"folder": func(u *updater) { u.exe = filepath.Join(t.TempDir(), "missing", "commander.exe") },
		"download": func(u *updater) {
			u.download = func(context.Context, update.Release, string) (update.Downloaded, error) {
				return update.Downloaded{}, cause
			}
		},
	} {
		u, f := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
		setup(u)
		_, err := u.install(context.Background(), beta2())
		n := f.notified()
		if err == nil || len(n) != 1 || err.Error() != n[0].text {
			t.Errorf("%s: error %v, notified %v, want the same text", name, err, n)
		}
		if name == "download" && !errors.Is(err, cause) {
			t.Errorf("download error lost its cause: %v", err)
		}
	}
}

func TestInstallCanceledAfterDownload(t *testing.T) {
	u, _ := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	u.download = func(_ context.Context, _ update.Release, dst string) (update.Downloaded, error) {
		cancel()
		return update.Downloaded{Sum: sha256.Sum256([]byte("new"))}, os.WriteFile(dst, []byte("new"), 0o644)
	}
	restart, err := u.install(ctx, beta2())
	if !errors.Is(err, context.Canceled) || restart != nil || err.Error() != logReason {
		t.Fatalf("install = %v, %v", restart != nil, err)
	}
	if !isOnlyExe(t, u.exe, "old") {
		t.Error("a canceled install touched the files")
	}
	u.waitSwap()
	if !u.begin() {
		t.Error("a canceled install kept the updater busy")
	}
}

func TestInstallNotesItsFiles(t *testing.T) {
	u, _ := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	stale := u.exe + ".new-7"
	write(t, stale, "stale")
	write(t, u.exe+".old", "mine")
	if err := u.files.save(appdata.UpdateFiles{New: stale}); err != nil {
		t.Fatal(err)
	}
	var during appdata.UpdateFiles
	fetch := u.download
	u.download = func(ctx context.Context, rel update.Release, dst string) (update.Downloaded, error) {
		during, _ = u.files.load()
		return fetch(ctx, rel, dst)
	}
	if restart, err := u.install(context.Background(), beta2()); err != nil || restart == nil {
		t.Fatalf("install = %v, %v", restart != nil, err)
	}
	if !madeByUpdate(u.exe, during.New, newSuffix) || !madeByUpdate(u.exe, during.Old, oldSuffix) || during.New == stale || during.Old == u.exe+".old" || during.OldSum != sumOf("old") {
		t.Errorf("noted before the download: %q", during)
	}
	if exists(stale) {
		t.Error("the file of an earlier update stays")
	}
	if read(t, during.Old) != "old" || read(t, u.exe+".old") != "mine" {
		t.Error("the old program is not where it was noted")
	}
}

func TestInstallFailsWithoutANote(t *testing.T) {
	u, f := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	u.files.save = func(appdata.UpdateFiles) error { return errors.New("disk full") }
	if _, err := u.install(context.Background(), beta2()); err == nil || err.Error() != "Commander can't save its settings." {
		t.Errorf("install = %v", err)
	}
	if f.download != 0 || read(t, u.exe) != "old" {
		t.Error("the update went on without a note of its files")
	}
}

func TestFailedInstallLeavesNoNote(t *testing.T) {
	u, _ := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	u.download = func(context.Context, update.Release, string) (update.Downloaded, error) {
		return update.Downloaded{}, errors.New("no network")
	}
	if _, err := u.install(context.Background(), beta2()); err == nil {
		t.Fatal("installed")
	}
	notNoted(t, u.files)
}

func TestFailedInstallNotesADownloadThatStays(t *testing.T) {
	u, f := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	left := ""
	u.download = func(_ context.Context, _ update.Release, dst string) (update.Downloaded, error) {
		left = dst
		if err := os.Mkdir(dst, 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(dst, "holds it"), "x")
		return update.Downloaded{}, errors.New("no network")
	}
	if _, err := u.install(context.Background(), beta2()); err == nil || err.Error() != logReason {
		t.Fatalf("install = %v, want %q alone", err, logReason)
	}
	if noted, _ := u.files.load(); noted != (appdata.UpdateFiles{New: left}) {
		t.Errorf("noted %q; want %q alone", noted, left)
	}
	if !slices.ContainsFunc(f.logs, func(line string) bool { return strings.Contains(line, "not removed") }) {
		t.Errorf("the log doesn't say that the download stays: %q", f.logs)
	}
	if err := os.Remove(filepath.Join(left, "holds it")); err != nil {
		t.Fatal(err)
	}
	o := newOwnProgram(u.exe, u.files, t.Logf)
	if then := o.start(""); then != ownfiles.GoOn || !o.settle(t.Context(), nil) {
		t.Errorf("the next start: %s", then)
	}
	if noted, _ := u.files.load(); exists(left) || noted.New != "" {
		t.Errorf("after the next start: exists %v, noted %q", exists(left), noted)
	}
}

func TestFailedInstallRemovesAHalfDownload(t *testing.T) {
	u, _ := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	u.download = func(_ context.Context, _ update.Release, dst string) (update.Downloaded, error) {
		write(t, dst, "half")
		return update.Downloaded{}, errors.New("no network")
	}
	if _, err := u.install(context.Background(), beta2()); err == nil {
		t.Fatal("installed")
	}
	if noted, _ := u.files.load(); !isOnlyExe(t, u.exe, "old") || noted.New != "" {
		t.Errorf("there is %q, noted %q", besideExe(t, u.exe), noted)
	}
}

func TestFailedInstallKeepsAFileThatCameInBetween(t *testing.T) {
	u, _ := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	u.download = func(_ context.Context, _ update.Release, dst string) (update.Downloaded, error) {
		write(t, dst, "mine")
		_, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
		return update.Downloaded{}, fmt.Errorf("creating %s: %w", dst, err)
	}
	if _, err := u.install(context.Background(), beta2()); err == nil {
		t.Fatal("installed")
	}
	if noted, _ := u.files.load(); besideExe(t, u.exe)[".new-n"] != "mine" || noted.New != "" {
		t.Errorf("there is %q, noted %q", besideExe(t, u.exe), noted)
	}
}

func TestInstallKeepsFilesItDidNotMake(t *testing.T) {
	u, _ := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	write(t, u.exe+".new", "mine new")
	write(t, u.exe+".old", "mine old")
	restart, err := u.install(context.Background(), beta2())
	if err != nil || restart == nil {
		t.Fatalf("install = %v, %v", restart != nil, err)
	}
	if read(t, u.exe) != "new" {
		t.Errorf("exe holds %q", read(t, u.exe))
	}
	if !exists(u.exe+".new") || read(t, u.exe+".new") != "mine new" || read(t, u.exe+".old") != "mine old" {
		t.Error("the update touched files it did not make")
	}
}

func TestInstallSwaps(t *testing.T) {
	u, f := newTestUpdater(t, "v0.1.0-beta.1", []update.Release{beta2()}, nil)
	u.check(context.Background(), false)
	restart, err := u.install(context.Background(), beta2())
	if err != nil || restart == nil {
		t.Fatalf("install = %v, %v", restart != nil, err)
	}
	if b := besideExe(t, u.exe); read(t, u.exe) != "new" || b[".old-n"] != "old" || b[".new-n"] != "" {
		t.Fatalf("after install: exe %q, and beside it %q", read(t, u.exe), b)
	}
	if _, ok := u.offered(); ok {
		t.Error("an installed update is still offered")
	}
	u.check(context.Background(), true)
	if n := f.notified(); len(n) < 1 || !strings.Contains(n[len(n)-1].text, "already running") {
		t.Errorf("check after a finished install notified %v", n)
	}

	var calls [][]string
	u.start = starts(func(exe string, args []string) error {
		if exe != u.exe {
			t.Errorf("started %q, want %q", exe, u.exe)
		}
		calls = append(calls, args)
		return errors.New("cannot start")
	})
	if err := restart(); err == nil {
		t.Error("restart with a failing starter did not fail")
	}
	want := [][]string{{`D:\config`, "--updated-from", "v0.1.0-beta.1"}, {`D:\config`}}
	if !reflect.DeepEqual(calls, want) {
		t.Errorf("starts %q, want %q", calls, want)
	}
	if b := besideExe(t, u.exe); read(t, u.exe) != "old" || b[".old-n"] != "" {
		t.Errorf("after the failed restart: exe %q, and beside it %q", read(t, u.exe), b)
	}
}

func TestRestartHoldsTheProgram(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows keeps an open file from being changed")
	}
	u, _ := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	restart, err := u.install(context.Background(), beta2())
	if err != nil || restart == nil {
		t.Fatalf("install = %v, %v", restart != nil, err)
	}
	isChanged := func() bool {
		return os.WriteFile(u.exe, []byte("x"), 0o644) == nil || os.Rename(u.exe, u.exe+".aside") == nil || os.Remove(u.exe) == nil
	}
	if isChanged() {
		t.Error("the program could be changed before it was started")
	}
	u.start = func(exe string, _ []string, image *os.File) (<-chan string, error) {
		if isChanged() {
			t.Error("the program could be changed while it was started")
		}
		got, err := image.Stat()
		want, werr := os.Stat(exe)
		if err != nil || werr != nil || !os.SameFile(got, want) {
			t.Errorf("another file is held than the one that starts: %v, %v", err, werr)
		}
		return nil, nil
	}
	if err := restart(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(u.exe, u.exe+".aside"); err != nil {
		t.Errorf("the program is still held after the start: %v", err)
	}
}
func TestRestartStartsNew(t *testing.T) {
	u, _ := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	restart, err := u.install(context.Background(), beta2())
	if err != nil || restart == nil {
		t.Fatalf("install = %v, %v", restart != nil, err)
	}
	var calls [][]string
	u.start = starts(func(_ string, args []string) error {
		calls = append(calls, args)
		return nil
	})
	if err := restart(); err != nil {
		t.Fatal(err)
	}
	want := [][]string{{`D:\config`, "--updated-from", "v0.1.0-beta.1"}}
	if !reflect.DeepEqual(calls, want) {
		t.Errorf("starts %q, want %q", calls, want)
	}
	if read(t, u.exe) != "new" || besideExe(t, u.exe)[".old-n"] != "old" {
		t.Error("a good restart undid the swap")
	}
}

func TestPortableRestartsOnItsFolder(t *testing.T) {
	u, _ := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	config := filepath.Join(filepath.Dir(u.exe), "config")
	if err := os.Mkdir(config, 0o755); err != nil {
		t.Fatal(err)
	}
	u.dir = portableConfig(u.exe)
	restart, err := u.install(context.Background(), beta2())
	if err != nil || restart == nil {
		t.Fatalf("install = %v, %v", restart != nil, err)
	}
	var args []string
	u.start = starts(func(_ string, a []string) error { args = a; return nil })
	if err := restart(); err != nil {
		t.Fatal(err)
	}
	st, err := parseStart(args, portableConfig(u.exe), func() (string, error) { return `E:\elsewhere`, nil })
	if err != nil || !st.portable || st.dir != config || st.updatedFrom != "v0.1.0-beta.1" {
		t.Errorf("the restarted Commander reads %q as %+v, %v; want portable on %s", args, st, err, config)
	}
	if read(t, u.exe) != "new" {
		t.Error("the program was not replaced in its folder")
	}
}

func TestInstallOffer(t *testing.T) {
	u, _ := newTestUpdater(t, "v0.1.0-beta.1", []update.Release{beta2()}, nil)
	stopped := 0
	u.stop = func() { stopped++ }
	u.installOffer(context.Background())
	if stopped != 0 || u.pendingRestart() != nil {
		t.Fatal("installOffer without an offer did something")
	}
	u.check(context.Background(), false)
	u.installOffer(context.Background())
	if stopped != 1 || u.pendingRestart() == nil {
		t.Errorf("after installOffer: stopped %d, restart pending %v", stopped, u.pendingRestart() != nil)
	}
}

func TestInstallOfferReturnsTheFailure(t *testing.T) {
	u, f := newTestUpdater(t, "v0.1.0-beta.1", []update.Release{beta2()}, nil)
	u.stop = func() {}
	u.download = func(context.Context, update.Release, string) (update.Downloaded, error) {
		return update.Downloaded{}, update.ErrAssetAddress
	}
	u.check(context.Background(), false)
	before := len(f.notified())
	err := u.installOffer(context.Background())
	n := f.notified()
	if err == nil || len(n) != before+1 || err.Error() != n[len(n)-1].text {
		t.Errorf("failed install: error %v, notified %v, want an error with the notified text", err, n)
	}
	if !errors.Is(err, update.ErrAssetAddress) {
		t.Errorf("failed install: %v lost its cause", err)
	}

	u, f = newTestUpdater(t, "v0.1.0-beta.1", []update.Release{beta2()}, nil)
	u.stop = func() {}
	u.check(context.Background(), false)
	f.answer = false
	if err := u.installOffer(context.Background()); err != nil {
		t.Errorf("declined install returned %v", err)
	}

	u, _ = newTestUpdater(t, "v0.1.0-beta.1", []update.Release{beta2()}, nil)
	u.stop = func() {}
	u.check(context.Background(), false)
	if err := u.installOffer(context.Background()); err != nil {
		t.Errorf("good install returned %v", err)
	}
}

func TestUpdatedFromRetry(t *testing.T) {
	held := fmt.Errorf("already running: %w", runlock.ErrHeld)
	userHeld := fmt.Errorf("already running: %w", runlock.ErrUserHeld)
	other := errors.New("not a folder")
	sup := new(supervisor.Supervisor)

	fails := func(calls *int, errs ...error) func() (*supervisor.Supervisor, error) {
		return func() (*supervisor.Supervisor, error) {
			*calls++
			if *calls <= len(errs) {
				return nil, errs[*calls-1]
			}
			return sup, nil
		}
	}
	ctx := context.Background()

	calls := 0
	if got, err := newWithRetry(ctx, fails(&calls), time.Second, true); got != sup || err != nil || calls != 1 {
		t.Errorf("success: %v, %v after %d calls", got, err, calls)
	}

	calls = 0
	if got, err := newWithRetry(ctx, fails(&calls, held, userHeld), 10*time.Second, true); got != sup || err != nil || calls != 3 {
		t.Errorf("held then free: %v, %v after %d calls", got, err, calls)
	}

	calls = 0
	begin := time.Now()
	always := func() (*supervisor.Supervisor, error) { calls++; return nil, held }
	if _, err := newWithRetry(ctx, always, 600*time.Millisecond, true); !errors.Is(err, runlock.ErrHeld) || calls < 2 {
		t.Errorf("always held: %v after %d calls", err, calls)
	}
	if d := time.Since(begin); d < 600*time.Millisecond || d > 3*time.Second {
		t.Errorf("always held gave up after %v", d)
	}

	calls = 0
	if _, err := newWithRetry(ctx, fails(&calls, other), 10*time.Second, true); err != other || calls != 1 {
		t.Errorf("other error: %v after %d calls", err, calls)
	}

	calls = 0
	if _, err := newWithRetry(ctx, fails(&calls, held), 10*time.Second, false); !errors.Is(err, runlock.ErrHeld) || calls != 1 {
		t.Errorf("without retry: %v after %d calls", err, calls)
	}
}

func TestWindowCheckAnswersInTheWindow(t *testing.T) {
	older := beta1()
	older.Tag = "v0.0.9"
	u, f := newTestUpdater(t, "v0.1.0-beta.1", []update.Release{older}, nil)
	if err := u.windowCheck(context.Background()); err != nil {
		t.Errorf("up to date: %v, want nil", err)
	}
	if n := f.notified(); len(n) != 0 {
		t.Errorf("up to date notified %v, want nothing", n)
	}
	if !strings.Contains(strings.Join(f.logs, "\n"), "is up to date") {
		t.Errorf("up to date not logged: %q", f.logs)
	}

	u, f = newTestUpdater(t, "v0.1.0-beta.1", []update.Release{beta2()}, nil)
	if err := u.windowCheck(context.Background()); err != nil {
		t.Errorf("update found: %v, want nil", err)
	}
	if n := f.notified(); len(n) != 0 {
		t.Errorf("update found notified %v, want nothing", n)
	}
	if rel, ok := u.offered(); !ok || rel.Tag != "v0.1.0-beta.2" {
		t.Errorf("offered() = %v, %v, want v0.1.0-beta.2", rel.Tag, ok)
	}
	u.check(context.Background(), false)
	if n := f.notified(); len(n) != 0 {
		t.Errorf("automatic check after the window's notified %v, want nothing", n)
	}
	u.check(context.Background(), true)
	if n := f.notified(); len(n) != 1 || !n[0].action {
		t.Errorf("tray check after the window's notified %v, want one clickable note", n)
	}

	u, f = newTestUpdater(t, "v0.1.0-beta.1", nil, errors.New("server answered 403 Forbidden"))
	if err := u.windowCheck(context.Background()); err == nil || err.Error() != "Try again later." {
		t.Errorf("failed check: %v, want to try again later", err)
	}
	if n := f.notified(); len(n) != 0 {
		t.Errorf("failed check notified %v, want nothing", n)
	}
	if !strings.Contains(strings.Join(f.logs, "\n"), "403") {
		t.Errorf("failed check not logged: %q", f.logs)
	}

	u, f = newTestUpdater(t, "dev", nil, nil)
	if err := u.windowCheck(context.Background()); !errors.Is(err, errDevBuild) {
		t.Errorf("dev build: %v, want errDevBuild (nothing was checked)", err)
	}
	if n := f.notified(); len(n) != 0 {
		t.Errorf("dev build notified %v, want nothing", n)
	}

	u, f = newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	if !u.begin() {
		t.Fatal("guard taken")
	}
	if err := u.windowCheck(context.Background()); !errors.Is(err, errUpdateBusy) {
		t.Errorf("busy: %v, want errUpdateBusy", err)
	}
	if n := f.notified(); len(n) != 0 {
		t.Errorf("busy check notified %v, want nothing", n)
	}
	u.end()
}

func TestTrayCheckStillAnswersInABalloon(t *testing.T) {
	older := beta1()
	older.Tag = "v0.0.9"
	u, f := newTestUpdater(t, "v0.1.0-beta.1", []update.Release{older}, nil)
	u.check(context.Background(), true)
	if n := f.notified(); len(n) != 1 || n[0].title != updateTitle || n[0].text != "Commander v0.1.0-beta.1 is up to date." {
		t.Errorf("up to date notified %v", n)
	}
	u, f = newTestUpdater(t, "v0.1.0-beta.1", []update.Release{beta2()}, nil)
	u.check(context.Background(), true)
	const how = "To install it, select this notification, or select Update to v0.1.0-beta.2 in the menu."
	if n := f.notified(); len(n) != 1 || n[0].title != "Commander v0.1.0-beta.2 is available" || n[0].text != how || !n[0].action {
		t.Errorf("update found notified %v", n)
	}
	u, f = newTestUpdater(t, "v0.1.0-beta.1", nil, errors.New("server answered 403 Forbidden"))
	u.check(context.Background(), true)
	if n := f.notified(); len(n) != 1 || n[0].title != checkFailTitle || n[0].text != "Try again later." {
		t.Errorf("failed check notified %v", n)
	}
}

func TestWaitSwapWaitsForASwapInProgress(t *testing.T) {
	u := &updater{}
	u.swapMu.Lock()
	over := make(chan struct{})
	go func() {
		u.waitSwap()
		close(over)
	}()
	select {
	case <-over:
		t.Fatal("waitSwap returned during a swap")
	case <-time.After(50 * time.Millisecond):
	}
	u.swapMu.Unlock()
	select {
	case <-over:
	case <-time.After(5 * time.Second):
		t.Fatal("waitSwap did not return after the swap")
	}
}
