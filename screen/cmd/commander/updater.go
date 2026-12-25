// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/panics"
	"github.com/Bananenbaas/commander/screen/internal/plugin"
	"github.com/Bananenbaas/commander/screen/internal/runlock"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
	"github.com/Bananenbaas/commander/screen/internal/update"
)

const (
	// firstCheck is how long after the start the first automatic check
	// waits, so that it never comes right after the start's own balloons.
	firstCheck = time.Minute
	// checkEvery is the time between automatic checks.
	checkEvery = 24 * time.Hour
	// lockWait is how long a Commander started by an update waits for the
	// old one to give back the locks.
	lockWait = 10 * time.Second
	// lockRetry is the time between two tries to take the locks.
	lockRetry = 250 * time.Millisecond
	readyWait = 30 * time.Second
	endWait   = 10 * time.Second
)

var endRetry = 5 * time.Second

// Texts of the update balloons.
const (
	updateTitle    = "Commander update"
	checkFailTitle = "Could not check for updates"
	installFailed  = "Could not install the update"
	busyText       = "An update check or install is already running."
)

var errNotChecked = errors.New("it is not the file that was checked")

// errUpdateBusy means another check, confirmation or install runs.
var errUpdateBusy = errors.New(busyText)

// installError is an install that failed: its text is the body of the
// notification, which is also what the window shows, so the user reads one
// text for one failure. Unwrap gives the cause for errors.Is and the log.
type installError struct {
	text string
	err  error
}

func (e *installError) Error() string { return e.text }
func (e *installError) Unwrap() error { return e.err }

// updater checks for and installs Commander updates, one operation at a
// time. Its functions are set by the caller; the Windows ones talk to GitHub,
// show message boxes and balloons and start processes.
type updater struct {
	// releases fetches the release list; download fetches a release's
	// executable into a file that must not exist yet, checked against its
	// checksum, which it returns, and removes the file on failure.
	releases func(context.Context) ([]update.Release, error)
	download func(context.Context, update.Release, string) ([sha256.Size]byte, error)
	// confirm asks the user; true means yes.
	confirm func(text string) bool
	// notify shows a balloon; a click on it runs onClick when that is set.
	notify func(title, text string, onClick func())
	logf   func(string, ...any)
	// start starts the program exe with args and does not wait for it.
	start  func(exe string, args []string) error
	launch func(exe string, args []string) (*newCommander, error)
	// stop asks the loop to stop cleanly (installOffer calls it).
	stop func()
	// appsList writes the version that was installed, a tag such as
	// v0.2.0, into Windows' apps list when the installer put this Commander
	// there; ok is false for a portable or bare Commander, which has no
	// entry. nil: there is none.
	appsList func(tag string) (ok bool, err error)
	files    updateFiles

	// current is the running version, exe the running program's real path
	// and dir the configuration folder the restarted Commander gets.
	current, exe, dir string

	// swapMu is held while a downloaded program is put in place, so that
	// Commander never ends between the two renames of the swap.
	swapMu sync.Mutex

	mu      sync.Mutex
	busy    bool
	offer   update.Release
	hasOff  bool
	shown   map[string]bool // versions whose balloon was shown
	restart func() error    // set by installOffer after a good install
	onOffer func()          // told when the offer is set or cleared (setOnOffer)
}

// setOnOffer has f called after every check that found an update, whoever
// asked for it, so the window learns of an update found in the background,
// and after an install cleared the offer, so the window stops offering it.
func (u *updater) setOnOffer(f func()) {
	u.mu.Lock()
	u.onOffer = f
	u.mu.Unlock()
}

// begin takes the one-operation guard; false means another one runs.
func (u *updater) begin() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.busy {
		return false
	}
	u.busy = true
	return true
}

// end gives the guard back.
func (u *updater) end() {
	u.mu.Lock()
	u.busy = false
	u.mu.Unlock()
}

// offered returns the update found by the last check that found one.
func (u *updater) offered() (update.Release, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.offer, u.hasOff
}

// waitSwap returns once no swap is in progress. After the updater's context
// is canceled no new swap starts, so main can then end safely.
func (u *updater) waitSwap() {
	u.swapMu.Lock()
	u.swapMu.Unlock() //nolint:staticcheck // waiting is the point
}

// pendingRestart returns the restart of an installed update, or nil.
func (u *updater) pendingRestart() func() error {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.restart
}

// errDevBuild means a development build, which does not look for updates.
var errDevBuild = errors.New("this is a development build; it does not look for updates")

// asker is who asked for an update check, which decides where it answers.
type asker int

const (
	// askedAuto: nobody; the check is one of the automatic ones.
	askedAuto asker = iota
	// askedTray: Check now in the tray menu.
	askedTray
	// askedWindow: Check now in the window.
	askedWindow
)

// check looks for an update for the tray. A manual check, which is Check
// now in the tray menu, always answers in a balloon; an automatic one only
// logs, except that a newly found version is offered in a balloon once per
// run.
func (u *updater) check(ctx context.Context, manual bool) {
	by := askedAuto
	if manual {
		by = askedTray
	}
	_ = u.checkOutcome(ctx, by)
}

// windowCheck is the check asked in the window. It shows no balloon: it
// reports what happened, and the window says that under its own button. nil
// means that it checked (up to date, or an update found, which is then on
// offer), an error that it failed or did not run.
func (u *updater) windowCheck(ctx context.Context) error {
	return u.checkOutcome(ctx, askedWindow)
}

// checkOutcome looks for an update and reports what happened as windowCheck
// describes. Only a check asked from the tray menu answers in a balloon
// whatever it finds. A version that was found counts as shown, also when
// the window showed it, so an automatic check does not bring it up again.
func (u *updater) checkOutcome(ctx context.Context, by asker) error {
	manual := by == askedTray
	if !u.begin() {
		switch by {
		case askedTray:
			u.notify(updateTitle, busyText, nil)
		case askedAuto:
			u.logf("automatic update check skipped: another update operation runs")
		}
		return errUpdateBusy
	}
	defer u.end()

	if _, err := update.ParseVersion(u.current); err != nil {
		if manual {
			u.notify(updateTitle, "This is a development build of Commander ("+u.current+"); it does not look for updates.", nil)
		}
		return errDevBuild
	}
	rels, err := u.releases(ctx)
	if err != nil {
		u.logf("update check failed: %v", err)
		if manual {
			u.notify(checkFailTitle, err.Error(), nil)
		}
		return err
	}
	rel, ok, err := update.Pick(u.current, rels)
	if err != nil {
		u.logf("update check failed: %v", err)
		if manual {
			u.notify(checkFailTitle, err.Error(), nil)
		}
		return err
	}
	if !ok {
		u.logf("update check: Commander %s is up to date", u.current)
		if manual {
			u.notify(updateTitle, "Commander "+u.current+" is up to date.", nil)
		}
		return nil
	}
	u.logf("update check: Commander %s is available (running %s)", rel.Tag, u.current)
	u.mu.Lock()
	u.offer, u.hasOff = rel, true
	again := u.shown[rel.Tag]
	if u.shown == nil {
		u.shown = map[string]bool{}
	}
	u.shown[rel.Tag] = true
	found := u.onOffer
	u.mu.Unlock()
	if found != nil {
		found()
	}
	if manual || (by == askedAuto && !again) {
		u.notify("Commander "+rel.Tag+" is available",
			"Click here, or choose Update to "+rel.Tag+" in the menu, to install it.",
			func() { u.installOffer(ctx) })
	}
	return nil
}

// confirmText is the question asked before installing rel.
func (u *updater) confirmText(rel update.Release) string {
	return "Update Commander from " + u.current + " to " + rel.Tag + "?\n\n" +
		"Commander downloads the new version, checks it against its checksum, " +
		"puts it in place of this one and starts it again with the same configuration folder.\n\n" +
		"Release page:\n" + rel.Page
}

// splitQuestion splits a question such as confirmText's at its first blank
// line ("\n\n" or "\r\n\r\n"): the question sentence and the explanation
// after it, without the newlines that start it. Without a blank line, all of
// text is the question and the explanation is empty.
func splitQuestion(text string) (question, explanation string) {
	i, n := strings.Index(text, "\n\n"), 2
	if j := strings.Index(text, "\r\n\r\n"); j >= 0 && (i < 0 || j < i) {
		i, n = j, 4
	}
	if i < 0 {
		return text, ""
	}
	return text[:i], strings.TrimLeft(text[i+n:], "\r\n")
}

// install asks the user, downloads rel next to the running program as
// <exe>.new and swaps it in, keeping the old program as <exe>.old, or under
// the next free names (updateFiles). A failure
// is notified and returned, with the notification's text as the error's;
// the running Commander is left as it was. When
// the user declines, restart and err are both nil and the offer stays.
//
// After a good install the updater stays busy: Commander is about to end.
// restart is then called once the loop has stopped and the locks are given
// back. It starts the new program with the folder and --updated-from; if that
// fails, it puts the old program back and starts that with the folder only.
func (u *updater) install(ctx context.Context, rel update.Release) (restart func() error, err error) {
	if !u.begin() {
		u.notify(updateTitle, busyText, nil)
		return nil, errUpdateBusy
	}
	installed := false
	defer func() {
		if !installed {
			u.end()
		}
	}()
	fail := func(text string, err error) (func() error, error) {
		u.logf("update to %s not installed: %v", rel.Tag, err)
		u.notify(installFailed, text, nil)
		return nil, &installError{text: text, err: err}
	}

	if !u.confirm(u.confirmText(rel)) {
		u.logf("update to %s declined", rel.Tag)
		return nil, nil
	}
	if u.exe == "" {
		err := errors.New("Commander can't find its own program file")
		return fail(err.Error()+".", err)
	}
	if err := checkWritable(filepath.Dir(u.exe)); err != nil {
		return fail("Commander can't update itself in this folder. "+
			"Move Commander to a folder of your own and start it from there. ("+err.Error()+")", err)
	}
	newFile, oldFile, failed := u.files.reserve(u.exe)
	if failed != nil {
		return fail(failed.text, failed.err)
	}
	defer func() {
		if !installed {
			if err := u.files.save("", ""); err != nil {
				u.logf("the leftovers of an update are not noted: %v", err)
			}
		}
	}()
	u.logf("downloading Commander %s", rel.Tag)
	sum, err := u.download(ctx, rel, newFile)
	if err != nil {
		return fail(err.Error(), err)
	}
	u.swapMu.Lock()
	if err := ctx.Err(); err != nil {
		u.swapMu.Unlock()
		os.Remove(newFile)
		err = fmt.Errorf("canceled, Commander is ending: %w", err)
		return fail(err.Error(), err)
	}
	undo, err := swapIn(u.exe, newFile, oldFile)
	if err != nil {
		u.swapMu.Unlock()
		os.Remove(newFile)
		return fail(err.Error(), err)
	}
	installed = true
	u.mu.Lock()
	u.offer, u.hasOff = update.Release{}, false
	cleared := u.onOffer
	u.mu.Unlock()
	u.swapMu.Unlock()
	if cleared != nil {
		cleared()
	}
	u.logf("Commander %s is in place; the old program is kept as %s", rel.Tag, oldFile)
	return func() error { return u.restartWith(undo, rel.Tag, sum) }, nil
}

func (u *updater) startChecked(sum [sha256.Size]byte, args []string) error {
	f, err := plugin.OpenHeld(u.exe)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if [sha256.Size]byte(h.Sum(nil)) != sum {
		return errNotChecked
	}
	return u.start(u.exe, args)
}

// restartWith starts the new program, version tag; if that fails it undoes
// the swap and starts the old one. The error says what went wrong, also when
// the old program could be started instead. Once the new program has
// started, an installed Commander's entry in the apps list gets its version;
// a failure there is only logged.
func (u *updater) restartWith(undo func() error, tag string, sum [sha256.Size]byte) error {
	err := u.startChecked(sum, []string{u.dir, "--updated-from", u.current})
	if err == nil {
		if u.appsList != nil {
			if ok, err := u.appsList(tag); err != nil {
				u.logf("the apps list still shows the old version: %v", err)
			} else if ok {
				u.logf("the apps list shows %s", tag)
			}
		}
		return nil
	}
	err = fmt.Errorf("starting the new Commander: %w", err)
	if uerr := undo(); uerr != nil {
		return errors.Join(err, uerr)
	}
	if serr := u.start(u.exe, []string{u.dir}); serr != nil {
		return errors.Join(err, fmt.Errorf("starting the old Commander again: %w", serr))
	}
	return fmt.Errorf("%w; the old version of Commander was restored and started", err)
}

// installOffer installs the offered update, if there is one, and on success
// remembers the restart and stops the loop. It is what the menu item and the
// offer's balloon run. A failed install is returned, for the window to show.
func (u *updater) installOffer(ctx context.Context) error {
	rel, ok := u.offered()
	if !ok {
		return nil
	}
	restart, err := u.install(ctx, rel)
	if err != nil || restart == nil {
		return err
	}
	u.mu.Lock()
	u.restart = restart
	u.mu.Unlock()
	u.logf("stopping to restart as Commander %s", rel.Tag)
	u.stop()
	return nil
}

type newCommander struct {
	ready func(wait time.Duration) error
	end   func(wait time.Duration) error
	close func()
}

type handover struct {
	mark   func() (release func() error, err error)
	pause  func() error
	resume func() error
}

func (u *updater) restartIn(dir string, prepare func(dir string) (func() error, error), h handover) error {
	if !u.begin() {
		return errUpdateBusy
	}
	if u.exe == "" {
		u.end()
		return errors.New("Commander can't find its own program file")
	}
	undo, err := prepare(dir)
	if err != nil {
		u.end()
		return err
	}
	u.logf("handing over to a new Commander with the configuration folder %s", dir)
	release, err := h.mark()
	if err != nil {
		err = fmt.Errorf("marking the switch: %w", err)
		u.logf("the new Commander was not started: %v", err)
		uerr := undo()
		u.end()
		return restartFailed(err, uerr)
	}
	unmark := func() {
		if err := release(); err != nil {
			u.logf("the mark of the switch stays until this Commander ends: %v", err)
		}
	}
	back := func(err error) error {
		uerr := undo()
		rerr := h.resume()
		unmark()
		u.end()
		return restartFailed(err, uerr, rerr)
	}
	if err := h.pause(); err != nil {
		u.logf("the new Commander was not started: %v", err)
		return back(err)
	}
	next, err := u.launch(u.exe, []string{dir, restartedFlag})
	if err != nil {
		u.logf("the new Commander did not start: %v", err)
		return back(err)
	}
	err = next.ready(readyWait)
	if err == nil {
		next.close()
		unmark()
		u.logf("the new Commander runs with the configuration folder %s: this one ends", dir)
		u.stop()
		return nil
	}
	u.logf("the new Commander did not take over: %v", err)
	eerr := next.end(endWait)
	if eerr == nil {
		next.close()
		return back(err)
	}
	u.logf("the devices stay off here until the new Commander is gone: %v", eerr)
	go func() {
		defer panics.Log()
		for next.end(endWait) != nil {
			time.Sleep(endRetry)
		}
		next.close()
		u.logf("the new Commander is gone")
		u.logf("this Commander goes on: %v", back(err))
	}()
	return restartFailed(err, eerr)
}

func restartFailed(err error, rollback ...error) error {
	if rerr := errors.Join(rollback...); rerr != nil {
		return fmt.Errorf("%w: %v", control.ErrRollback, errors.Join(err, rerr))
	}
	return fmt.Errorf("%w: %w", control.ErrRestart, err)
}

func heldByAnother(err error) bool {
	return errors.Is(err, runlock.ErrHeld) || errors.Is(err, runlock.ErrUserHeld)
}

func takeLocksWithin(take func() error, wait time.Duration) error {
	deadline := time.Now().Add(wait)
	for {
		err := take()
		left := time.Until(deadline)
		if err == nil || !heldByAnother(err) || left <= 0 {
			return err
		}
		time.Sleep(min(lockRetry, left))
	}
}

var errSwitching = errors.New("another Commander is changing its configuration folder")

func startUnlessSwitching[T io.Closer](restarted bool, switching func() bool, start func() (T, error)) (T, error) {
	got, err := start()
	if restarted || !switching() {
		return got, err
	}
	var none T
	if err == nil {
		return none, errors.Join(errSwitching, got.Close())
	}
	return none, errSwitching
}

// newWithRetry calls newSup. When retry is set and it fails because another
// Commander or kb7screen run holds the locks, it tries again every lockRetry
// until wait has passed: after an update the old Commander may still be
// ending.
func newWithRetry(ctx context.Context, newSup func() (*supervisor.Supervisor, error), wait time.Duration, retry bool) (*supervisor.Supervisor, error) {
	deadline := time.Now().Add(wait)
	for {
		sup, err := newSup()
		if err == nil || !retry || !heldByAnother(err) {
			return sup, err
		}
		left := time.Until(deadline)
		if left <= 0 {
			return nil, err
		}
		t := time.NewTimer(min(lockRetry, left))
		select {
		case <-ctx.Done():
			t.Stop()
			return nil, err
		case <-t.C:
		}
	}
}
