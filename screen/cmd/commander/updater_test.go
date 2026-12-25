// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/runlock"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
	"github.com/Bananenbaas/commander/screen/internal/update"
)

// note is one balloon the updater asked for.
type note struct {
	title, text string
	action      bool
}

// fakeUI records what the updater shows and answers its questions.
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

// newTestUpdater returns an updater for current whose release list is rels
// (or relErr) and whose download writes "new" to the destination.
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
		download: func(_ context.Context, _ update.Release, dst string) ([sha256.Size]byte, error) {
			f.mu.Lock()
			f.download++
			f.mu.Unlock()
			return sha256.Sum256([]byte("new")), os.WriteFile(dst, []byte("new"), 0o644)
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
		start: func(string, []string) error { return errors.New("no starter in this test") },
		files: memUpdateFiles(),
	}
	return u, f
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

// TestOnOffer checks that every check that finds an update tells the
// window's hook, the automatic one and a second find of the same version
// included, and that a check finding none does not.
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

// TestOnOfferCleared checks that a good install, which clears the offer,
// tells the window's hook too, after the clear, and that a declined install,
// which keeps the offer, does not.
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
	if len(n) != 1 || !strings.Contains(n[0].text, "403") {
		t.Errorf("failed manual check notified %v, want the error", n)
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
	// Free again: a manual check answers normally.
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
	if read(t, u.exe) != "old" || exists(u.exe+".new") || exists(u.exe+".old") {
		t.Error("declined install touched the files")
	}
}

// TestSplitQuestion checks that the question and the explanation the update
// dialog shows apart are together confirmText, without the blank line.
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
		if strings.HasPrefix(explanation, "\n") || !strings.HasPrefix(explanation, "Commander downloads") {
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
	if exists(u.exe + ".new") {
		t.Error(".new exists")
	}
	n := f.notified()
	if len(n) != 1 || !strings.Contains(n[0].text, "Move Commander") {
		t.Errorf("notified %v, want a note that says to move Commander", n)
	}
}

func TestInstallDownloadFails(t *testing.T) {
	u, f := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	u.download = func(_ context.Context, _ update.Release, dst string) ([sha256.Size]byte, error) {
		// As update.Client.Download does: dst is removed on failure.
		os.WriteFile(dst, []byte("half"), 0o644)
		os.Remove(dst)
		return [sha256.Size]byte{}, errors.New("checksum of commander-windows-amd64.exe does not match")
	}
	restart, err := u.install(context.Background(), beta2())
	if err == nil || restart != nil {
		t.Fatalf("install with a failing download = %v, %v", restart != nil, err)
	}
	if exists(u.exe+".new") || exists(u.exe+".old") || read(t, u.exe) != "old" {
		t.Error("a failed download changed the files")
	}
	n := f.notified()
	if len(n) != 1 || !strings.Contains(n[0].text, "checksum") {
		t.Errorf("notified %v, want the download error", n)
	}
	if _, err := u.install(context.Background(), beta2()); err == nil {
		t.Error("second attempt did not fail the same way")
	} else if strings.Contains(err.Error(), "already running") {
		t.Errorf("a failed install kept the updater busy: %v", err)
	}
}

// A refused download link reaches the notification as the error's text, with
// nothing before or after it.
func TestInstallRefusedAddressNotifiesItsText(t *testing.T) {
	u, f := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	u.download = func(context.Context, update.Release, string) ([sha256.Size]byte, error) {
		return [sha256.Size]byte{}, update.ErrAssetAddress
	}
	if _, err := u.install(context.Background(), beta2()); !errors.Is(err, update.ErrAssetAddress) {
		t.Fatalf("install = %v", err)
	}
	n := f.notified()
	if len(n) != 1 || n[0].title != installFailed || n[0].text != update.ErrAssetAddress.Error() {
		t.Errorf("notified %v, want the refused-link text alone", n)
	}
}

// The error of a failed install reads as the notification's body, which is
// what the window shows, and still has its cause.
func TestInstallErrorIsTheNotificationText(t *testing.T) {
	cause := errors.New("checksum of commander-windows-amd64.exe does not match SHA256SUMS")
	for name, setup := range map[string]func(u *updater){
		"folder": func(u *updater) { u.exe = filepath.Join(t.TempDir(), "missing", "commander.exe") },
		"download": func(u *updater) {
			u.download = func(context.Context, update.Release, string) ([sha256.Size]byte, error) {
				return [sha256.Size]byte{}, cause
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
	u.download = func(_ context.Context, _ update.Release, dst string) ([sha256.Size]byte, error) {
		cancel() // Quit chosen just as the download finishes
		return sha256.Sum256([]byte("new")), os.WriteFile(dst, []byte("new"), 0o644)
	}
	restart, err := u.install(ctx, beta2())
	if err == nil || restart != nil || !strings.Contains(err.Error(), "canceled") {
		t.Fatalf("install = %v, %v", restart != nil, err)
	}
	if read(t, u.exe) != "old" || exists(u.exe+".new") || exists(u.exe+".old") {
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
	if err := u.files.save(stale, ""); err != nil {
		t.Fatal(err)
	}
	var newDuring, oldDuring string
	fetch := u.download
	u.download = func(ctx context.Context, rel update.Release, dst string) ([sha256.Size]byte, error) {
		newDuring, oldDuring, _ = u.files.load()
		return fetch(ctx, rel, dst)
	}
	if restart, err := u.install(context.Background(), beta2()); err != nil || restart == nil {
		t.Fatalf("install = %v, %v", restart != nil, err)
	}
	if newDuring != u.exe+".new" || oldDuring != u.exe+".old-2" {
		t.Errorf("noted before the download: %q, %q", newDuring, oldDuring)
	}
	if exists(stale) {
		t.Error("the file of an earlier update stays")
	}
	if read(t, u.exe+".old-2") != "old" {
		t.Error("the old program is not where it was noted")
	}
}

func TestInstallFailsWithoutANote(t *testing.T) {
	u, f := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	u.files.save = func(string, string) error { return errors.New("disk full") }
	if _, err := u.install(context.Background(), beta2()); err == nil || err.Error() != "Commander can't save its settings." {
		t.Errorf("install = %v", err)
	}
	if f.download != 0 || read(t, u.exe) != "old" {
		t.Error("the update went on without a note of its files")
	}
}

func TestFailedInstallLeavesNoNote(t *testing.T) {
	u, _ := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	u.download = func(context.Context, update.Release, string) ([sha256.Size]byte, error) {
		return [sha256.Size]byte{}, errors.New("no network")
	}
	if _, err := u.install(context.Background(), beta2()); err == nil {
		t.Fatal("installed")
	}
	if n, o, _ := u.files.load(); n != "" || o != "" {
		t.Errorf("noted %q, %q", n, o)
	}
}

func TestFailedInstallNotesADownloadThatStays(t *testing.T) {
	u, f := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	left := u.exe + ".new"
	u.download = func(_ context.Context, _ update.Release, dst string) ([sha256.Size]byte, error) {
		if err := os.Mkdir(dst, 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(dst, "holds it"), "x")
		return [sha256.Size]byte{}, errors.New("no network")
	}
	if _, err := u.install(context.Background(), beta2()); err == nil || err.Error() != "no network" {
		t.Fatalf("install = %v, want the download error alone", err)
	}
	if n, o, _ := u.files.load(); n != left || o != "" {
		t.Errorf("noted %q, %q; want %q alone", n, o, left)
	}
	if !slices.ContainsFunc(f.logs, func(line string) bool { return strings.Contains(line, "not removed") }) {
		t.Errorf("the log doesn't say that the download stays: %q", f.logs)
	}
	if err := os.Remove(filepath.Join(left, "holds it")); err != nil {
		t.Fatal(err)
	}
	u.files.clean(u.exe, false, t.Logf)
	if n, _, _ := u.files.load(); exists(left) || n != "" {
		t.Errorf("after the next start: exists %v, noted %q", exists(left), n)
	}
}

func TestFailedInstallRemovesAHalfDownload(t *testing.T) {
	u, _ := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	u.download = func(_ context.Context, _ update.Release, dst string) ([sha256.Size]byte, error) {
		write(t, dst, "half")
		return [sha256.Size]byte{}, errors.New("no network")
	}
	if _, err := u.install(context.Background(), beta2()); err == nil {
		t.Fatal("installed")
	}
	if n, _, _ := u.files.load(); exists(u.exe+".new") || n != "" {
		t.Errorf("exists %v, noted %q", exists(u.exe+".new"), n)
	}
}

func TestFailedInstallKeepsAFileThatCameInBetween(t *testing.T) {
	u, _ := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	u.download = func(_ context.Context, _ update.Release, dst string) ([sha256.Size]byte, error) {
		write(t, dst, "mine")
		_, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
		return [sha256.Size]byte{}, fmt.Errorf("creating %s: %w", dst, err)
	}
	if _, err := u.install(context.Background(), beta2()); err == nil {
		t.Fatal("installed")
	}
	if n, _, _ := u.files.load(); !exists(u.exe+".new") || n != "" {
		t.Errorf("exists %v, noted %q", exists(u.exe+".new"), n)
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
	if read(t, u.exe) != "new" || read(t, u.exe+".old") != "old" || exists(u.exe+".new") {
		t.Fatalf("after install: exe %q, .old %q", read(t, u.exe), read(t, u.exe+".old"))
	}
	if _, ok := u.offered(); ok {
		t.Error("an installed update is still offered")
	}
	// The updater stays busy: Commander is about to end.
	u.check(context.Background(), true)
	if n := f.notified(); len(n) < 1 || !strings.Contains(n[len(n)-1].text, "already running") {
		t.Errorf("check after a finished install notified %v", n)
	}

	var calls [][]string
	u.start = func(exe string, args []string) error {
		if exe != u.exe {
			t.Errorf("started %q, want %q", exe, u.exe)
		}
		calls = append(calls, args)
		return errors.New("cannot start")
	}
	if err := restart(); err == nil {
		t.Error("restart with a failing starter did not fail")
	}
	want := [][]string{{`D:\config`, "--updated-from", "v0.1.0-beta.1"}, {`D:\config`}}
	if !reflect.DeepEqual(calls, want) {
		t.Errorf("starts %q, want %q", calls, want)
	}
	if read(t, u.exe) != "old" || exists(u.exe+".old") {
		t.Errorf("after the failed restart: exe %q, .old exists %v", read(t, u.exe), exists(u.exe+".old"))
	}
}

func TestRestartRefusesAReplacedProgram(t *testing.T) {
	u, _ := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	restart, err := u.install(context.Background(), beta2())
	if err != nil || restart == nil {
		t.Fatalf("install = %v, %v", restart != nil, err)
	}
	write(t, u.exe, "someone else's")
	var started []string
	u.start = func(exe string, _ []string) error {
		started = append(started, read(t, exe))
		return nil
	}
	if err := restart(); err == nil || !errors.Is(err, errNotChecked) {
		t.Errorf("restart = %v, want %v", err, errNotChecked)
	}
	if !slices.Equal(started, []string{"old"}) {
		t.Errorf("started %q, want the old program alone", started)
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
	u.start = func(exe string, _ []string) error {
		if os.WriteFile(exe, []byte("x"), 0o644) == nil || os.Rename(exe, exe+".aside") == nil || os.Remove(exe) == nil {
			t.Error("the program could be changed while it was started")
		}
		return nil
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
	u.start = func(_ string, args []string) error {
		calls = append(calls, args)
		return nil
	}
	if err := restart(); err != nil {
		t.Fatal(err)
	}
	want := [][]string{{`D:\config`, "--updated-from", "v0.1.0-beta.1"}}
	if !reflect.DeepEqual(calls, want) {
		t.Errorf("starts %q, want %q", calls, want)
	}
	if read(t, u.exe) != "new" || read(t, u.exe+".old") != "old" {
		t.Error("a good restart undid the swap")
	}
}

// An installed Commander's entry in the apps list gets the new version once
// the new program has started, and only then; a failure there is logged.
func TestRestartWritesTheAppsList(t *testing.T) {
	u, f := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	var tags []string
	u.appsList = func(tag string) (bool, error) {
		tags = append(tags, tag)
		return true, errors.New("access denied")
	}
	restart, err := u.install(context.Background(), beta2())
	if err != nil || restart == nil {
		t.Fatalf("install = %v, %v", restart != nil, err)
	}
	if len(tags) != 0 {
		t.Fatalf("apps list written before the restart: %q", tags)
	}
	u.start = func(string, []string) error { return errors.New("cannot start") }
	restart()
	if len(tags) != 0 {
		t.Fatalf("apps list written for a restart that failed: %q", tags)
	}

	u, f = newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	u.appsList = func(tag string) (bool, error) {
		tags = append(tags, tag)
		return true, errors.New("access denied")
	}
	restart, _ = u.install(context.Background(), beta2())
	u.start = func(string, []string) error { return nil }
	if err := restart(); err != nil {
		t.Fatalf("restart = %v; the apps list must not fail it", err)
	}
	if len(tags) != 1 || tags[0] != "v0.1.0-beta.2" {
		t.Errorf("apps list written with %q", tags)
	}
	f.mu.Lock()
	logs := strings.Join(f.logs, "\n")
	f.mu.Unlock()
	if !strings.Contains(logs, "access denied") {
		t.Errorf("the failure was not logged:\n%s", logs)
	}
}

// A portable Commander restarts on its folder config, by which the new one
// knows it is portable; the asset is the same as for any other.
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
	u.start = func(_ string, a []string) error { args = a; return nil }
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

// installOffer hands the window what install returned: the failure, in the
// words of its notification, and nil for a declined or a good install.
func TestInstallOfferReturnsTheFailure(t *testing.T) {
	// A failing download.
	u, f := newTestUpdater(t, "v0.1.0-beta.1", []update.Release{beta2()}, nil)
	u.stop = func() {}
	u.download = func(context.Context, update.Release, string) ([sha256.Size]byte, error) {
		return [sha256.Size]byte{}, update.ErrAssetAddress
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

	// A declined confirmation.
	u, f = newTestUpdater(t, "v0.1.0-beta.1", []update.Release{beta2()}, nil)
	u.stop = func() {}
	u.check(context.Background(), false)
	f.answer = false
	if err := u.installOffer(context.Background()); err != nil {
		t.Errorf("declined install returned %v", err)
	}

	// A good install.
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

	// fails returns a newSup that fails with errs in turn, then succeeds.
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

// TestWindowCheckAnswersInTheWindow checks that a check asked in the window
// reports what happened to the window and shows no balloon, whatever the
// outcome: the window says it under its own button.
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
	// The window shows the offer, which is there for it and for the menu.
	if rel, ok := u.offered(); !ok || rel.Tag != "v0.1.0-beta.2" {
		t.Errorf("offered() = %v, %v, want v0.1.0-beta.2", rel.Tag, ok)
	}
	// The user has seen this version: an automatic check does not bring
	// it up again, a check from the tray menu still answers.
	u.check(context.Background(), false)
	if n := f.notified(); len(n) != 0 {
		t.Errorf("automatic check after the window's notified %v, want nothing", n)
	}
	u.check(context.Background(), true)
	if n := f.notified(); len(n) != 1 || !n[0].action {
		t.Errorf("tray check after the window's notified %v, want one clickable note", n)
	}

	u, f = newTestUpdater(t, "v0.1.0-beta.1", nil, errors.New("server answered 403 Forbidden"))
	if err := u.windowCheck(context.Background()); err == nil || !strings.Contains(err.Error(), "403") {
		t.Errorf("failed check: %v, want the error", err)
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

// TestTrayCheckStillAnswersInABalloon keeps the check asked from the tray
// menu as it was: every outcome in a balloon.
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
	if n := f.notified(); len(n) != 1 || n[0].title != "Commander v0.1.0-beta.2 is available" || !n[0].action {
		t.Errorf("update found notified %v", n)
	}
	u, f = newTestUpdater(t, "v0.1.0-beta.1", nil, errors.New("server answered 403 Forbidden"))
	u.check(context.Background(), true)
	if n := f.notified(); len(n) != 1 || n[0].title != checkFailTitle || !strings.Contains(n[0].text, "403") {
		t.Errorf("failed check notified %v", n)
	}
}
