// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/ownfiles"
	"github.com/Bananenbaas/commander/screen/internal/panics"
	"github.com/Bananenbaas/commander/screen/internal/runlock"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
	"github.com/Bananenbaas/commander/screen/internal/update"
)

const (
	firstCheck = time.Minute
	checkEvery = 24 * time.Hour
	lockWait   = 10 * time.Second
	lockRetry  = 250 * time.Millisecond
	readyWait  = 30 * time.Second
	endWait    = 10 * time.Second
	upWait     = time.Minute
	upLook     = 250 * time.Millisecond
	filesWait  = 5 * time.Second
)

var endRetry = 5 * time.Second

const (
	updateTitle    = "Commander update"
	checkFailTitle = "Could not check for updates"
	installFailed  = "Could not install the update"
	busyText       = "An update check or install is already running."
	noGitHubText   = "Commander can't reach GitHub. Check your internet connection, then try again."
	driveFullText  = "The drive is full."
	noInternetText = "Check your internet connection and try again."
	tryLaterText   = "Try again later."
)

var errUpdateBusy = errors.New(busyText)

type installError struct {
	text string
	err  error
}

func (e *installError) Error() string { return e.text }
func (e *installError) Unwrap() error { return e.err }

func causeOf(err error) error {
	var told *installError
	if errors.As(err, &told) {
		return told.err
	}
	return err
}

type starter func(exe string, args []string, image *os.File) (over <-chan string, err error)

type updater struct {
	deviceSettingsChanged func()
	releases              func(context.Context) ([]update.Release, error)
	download              func(context.Context, update.Release, string) (update.Downloaded, error)
	second                func(ctx context.Context, tag string, sums []byte)
	confirm               func(text string) bool
	notify                func(title, text string, onClick func())
	logf                  func(string, ...any)
	start                 starter
	launch                func(exe string, args []string) (*newCommander, error)
	stop                  func()
	files                 updateFiles
	disk                  *ownfiles.Disk
	unlock                func() error
	hasLetGo              bool
	upWait, upLook        time.Duration

	current, exe, dir string

	swapMu sync.Mutex

	mu      sync.Mutex
	busy    bool
	offer   update.Release
	hasOff  bool
	shown   map[string]bool
	restart func() error
	onOffer func()
}

func (u *updater) setOnOffer(f func()) {
	u.mu.Lock()
	u.onOffer = f
	u.mu.Unlock()
}

func (u *updater) begin() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.busy {
		return false
	}
	u.busy = true
	return true
}

func (u *updater) end() {
	u.mu.Lock()
	u.busy = false
	u.mu.Unlock()
}

func (u *updater) offered() (update.Release, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.offer, u.hasOff
}

func (u *updater) waitSwap() {
	u.swapMu.Lock()
	u.swapMu.Unlock()
}

func (u *updater) pendingRestart() func() error {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.restart
}

var errDevBuild = errors.New("this is a development build, so it doesn't check for updates")

func isFromNetwork(err error) bool {
	var ne net.Error
	if !errors.As(err, &ne) {
		return false
	}
	_, isOnlyACode := ne.(syscall.Errno)
	return !isOnlyACode
}

func updateReason(err error) string {
	switch {
	case errors.Is(err, update.ErrAssetAddress):
		return update.ErrAssetAddress.Error()
	case control.FolderReason(err) == control.ReasonFull:
		return driveFullText
	case isFromNetwork(err):
		return noGitHubText
	}
	if why := plainReason(err); why != "" {
		return why
	}
	return logReason
}

func checkReason(err error) string {
	if errors.Is(err, update.ErrNotConnected) {
		return noInternetText
	}
	return tryLaterText
}

type asker int

const (
	askedAuto asker = iota
	askedTray
	askedWindow
)

func (u *updater) check(ctx context.Context, manual bool) {
	by := askedAuto
	if manual {
		by = askedTray
	}
	_ = u.checkOutcome(ctx, by)
}

func (u *updater) windowCheck(ctx context.Context) error {
	return u.checkOutcome(ctx, askedWindow)
}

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

	_, err := update.ParseVersion(u.current)
	if err != nil {
		err = errDevBuild
	}
	var rels []update.Release
	if err == nil {
		rels, err = u.releases(ctx)
	}
	if errors.Is(err, errDevBuild) {
		if manual {
			u.notify(updateTitle, "This is a development build of Commander ("+u.current+"), so it doesn't check for updates.", nil)
		}
		return errDevBuild
	}
	if err != nil {
		u.logf("update check failed: %v", err)
		err = &installError{text: checkReason(err), err: err}
		if manual {
			u.notify(checkFailTitle, err.Error(), nil)
		}
		return err
	}
	rel, ok, err := update.Pick(u.current, rels)
	if err != nil {
		u.logf("update check failed: %v", err)
		err = &installError{text: checkReason(err), err: err}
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
			"To install it, select this notification, or select Update to "+rel.Tag+" in the menu.",
			func() { u.installOffer(ctx) })
	}
	return nil
}

func (u *updater) confirmText(rel update.Release) string {
	return "Update Commander from " + u.current + " to " + rel.Tag + "?\n\n" +
		"This downloads the new version, verifies the download, and restarts Commander. Your settings stay the same.\n\n" +
		"Release page:\n" + rel.Page
}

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
		return fail("Commander can't update itself because it can't save files in this folder. "+
			"Move Commander to a folder where you can save files, and start it from there.", err)
	}
	unlock, err := ownfiles.Lock(filepath.Dir(u.exe), 0)
	if errors.Is(err, ownfiles.ErrLocked) {
		return fail(busyText, err)
	}
	if err != nil {
		return fail(updateReason(err), err)
	}
	defer func() {
		if !installed {
			unlock()
		}
	}()
	disk := ownfiles.NewDisk(u.exe, u.logf)
	made, failed := u.files.reserve(disk)
	if failed != nil {
		return fail(failed.text, failed.err)
	}
	newFile := made.New
	ours := true
	defer func() {
		if !installed {
			u.files.dropNew(newFile, ours, u.logf)
		}
	}()
	u.logf("downloading Commander %s", rel.Tag)
	got, err := u.download(ctx, rel, newFile)
	if err != nil {
		ours = !errors.Is(err, fs.ErrExist)
		return fail(updateReason(err), err)
	}
	sum := hex.EncodeToString(got.Sum[:])
	held, err := disk.Hold(newFile, sum)
	if err != nil {
		ours = !ownfiles.IsOther(err)
		return fail(updateReason(err), err)
	}
	defer func() {
		if !installed {
			held.Close()
		}
	}()
	if u.second != nil {
		u.second(ctx, rel.Tag, got.Sums)
	}
	u.swapMu.Lock()
	if err := ctx.Err(); err != nil {
		u.swapMu.Unlock()
		err = fmt.Errorf("canceled, Commander is ending: %w", err)
		return fail(updateReason(err), err)
	}
	err = disk.Swap(ownfiles.Journal{
		From: u.current, To: rel.Tag, NewSum: sum, OldSum: made.OldSum,
		Old: filepath.Base(made.Old), New: filepath.Base(newFile),
	}, held)
	if err != nil {
		u.swapMu.Unlock()
		return fail(updateReason(err), err)
	}
	installed = true
	u.disk, u.unlock = disk, unlock
	u.mu.Lock()
	u.offer, u.hasOff = update.Release{}, false
	cleared := u.onOffer
	u.mu.Unlock()
	u.swapMu.Unlock()
	if cleared != nil {
		cleared()
	}
	u.logf("Commander %s is in place; the old program is kept as %s", rel.Tag, made.Old)
	return u.startNew, nil
}

func (u *updater) release() {
	if u.unlock == nil {
		return
	}
	if err := u.unlock(); err != nil {
		u.logf("letting go of the files of the update: %v", err)
	}
	u.unlock = nil
}

func (u *updater) startNew() error {
	u.release()
	over, err := u.start(u.exe, []string{u.dir, updatedFlag, u.current}, u.disk.InPlace())
	u.disk.LetGo()
	switch {
	case err != nil:
		err = fmt.Errorf("starting the new Commander: %w", err)
	case !u.hasLetGo:
		return nil
	default:
		err = u.watch(over)
	}
	if err == nil {
		return nil
	}
	return u.goBack(err)
}

func (u *updater) watch(over <-chan string) error {
	limit := time.NewTimer(u.upWait)
	defer limit.Stop()
	look := time.NewTicker(u.upLook)
	defer look.Stop()
	for u.disk.IsPending() {
		select {
		case how := <-over:
			if u.disk.IsPending() {
				return fmt.Errorf("the new Commander ended before it was up: %s", how)
			}
		case <-limit.C:
			u.logf("the new Commander isn't up after %v: this one ends, and the next start decides", u.upWait)
			return nil
		case <-look.C:
		}
	}
	return nil
}

func (u *updater) goBack(err error) error {
	unlock, lerr := ownfiles.Lock(filepath.Dir(u.exe), filesWait)
	if lerr != nil {
		return errors.Join(err, lerr)
	}
	u.unlock = unlock
	_, then, rerr := u.disk.Run(ownfiles.Died, ownfiles.Left{})
	defer u.disk.LetGo()
	u.release()
	if then != ownfiles.StartOld {
		return errors.Join(err, rerr, errors.New("the old Commander wasn't put back"))
	}
	if _, serr := u.start(u.exe, []string{u.dir}, u.disk.InPlace()); serr != nil {
		return errors.Join(err, fmt.Errorf("starting the old Commander again: %w", serr))
	}
	return fmt.Errorf("%w; the old version of Commander was restored and started", err)
}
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
