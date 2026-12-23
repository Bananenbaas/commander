// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const stampLayout = "2006-01-02 15:04:05"

// now is the clock of the log; tests replace it.
var now = time.Now

// The limit of all of Commander's logs together (Settings, "Maximum log
// size"), in whole MB.
const (
	DefaultLogLimitMB = 4
	MinLogLimitMB     = 2
	MaxLogLimitMB     = 128
)

// mib is one MB of the logs: 1 MiB. Tests make it smaller, so a limit is
// reached without writing megabytes.
var mib int64 = 1 << 20

// The two logs share the limit. The window's log is small: it gets two
// parts of a quarter of the limit, at most 1 MB each. Commander's log gets
// the rest, in parts of half of it, at most 8 MB each. At the default of
// 4 MB that is what the logs always had: a file of 1 MB and one older file,
// for each log.
const (
	windowPartMB = 1
	mainPartMB   = 8
)

// windowPart and windowShare are the size of a part of window.log and what
// window.log and its older parts may take together, for a limit in bytes.
func windowPart(limit int64) int64  { return min(limit/4, windowPartMB*mib) }
func windowShare(limit int64) int64 { return 2 * windowPart(limit) }

// mainPart and mainShare are the same for commander.log: the rest of the
// limit, in parts of at most half of it.
func mainShare(limit int64) int64 { return limit - windowShare(limit) }
func mainPart(limit int64) int64  { return min(mainShare(limit)/2, mainPartMB*mib) }

// logLimits is the limit in bytes and whether "No limit" is on.
type logLimits struct {
	bytes     int64
	unlimited bool
}

// pushed is the limit Commander's process set with SetLogLimit; until it
// does, and in the window's process, every log reads the settings, at most
// once a minute.
var pushed struct {
	set  atomic.Bool
	mb   atomic.Int64
	none atomic.Bool
}

// mainLog is the open commander.log of this process, nil when none is open;
// SetLogLimit brings it within a lower limit at once.
var mainLog atomic.Pointer[logFile]

// clampLogLimit puts mb within MinLogLimitMB and MaxLogLimitMB; 0 is the
// default.
func clampLogLimit(mb int) int {
	if mb == 0 {
		return DefaultLogLimitMB
	}
	return max(MinLogLimitMB, min(mb, MaxLogLimitMB))
}

// ValidLogLimit reports whether mb is a limit the setting takes.
func ValidLogLimit(mb int) bool { return mb >= MinLogLimitMB && mb <= MaxLogLimitMB }

// LoadLogLimit returns the limit of the logs in MB and whether "No limit"
// is on. Without settings, or without the keys, it is DefaultLogLimitMB and
// off; a value outside the range (written by hand) is taken as the nearest
// end of it.
func LoadLogLimit() (mb int, none bool, err error) {
	s, _, err := load()
	if err != nil {
		return 0, false, err
	}
	return clampLogLimit(s.LogLimitMB), s.LogNoLimit, nil
}

// SaveLogLimit remembers the limit of the logs in MB, MinLogLimitMB to
// MaxLogLimitMB, and keeps the other settings; a value outside the range is
// refused. It does not change the limit in use (SetLogLimit does).
func SaveLogLimit(mb int) error {
	if !ValidLogLimit(mb) {
		return fmt.Errorf("a log limit of %d MB is outside %d to %d MB", mb, MinLogLimitMB, MaxLogLimitMB)
	}
	return update(func(s *settings) { s.LogLimitMB = mb })
}

// SaveLogNoLimit remembers whether "No limit" is on and keeps the other
// settings. It does not change the limit in use (SetLogLimit does).
func SaveLogNoLimit(none bool) error {
	return update(func(s *settings) { s.LogNoLimit = none })
}

// SetLogLimit puts the logs at a limit of mb MB (taken into the range), or
// at no limit, at once: commander.log of this process rotates when it is
// larger than a part now, and the oldest parts of both logs are deleted
// until they fit. The current window.log is never touched here: it is the
// window process's to write and rotate, which it does at its next line
// after it read the new limit (within a minute).
func SetLogLimit(mb int, none bool) {
	pushed.mb.Store(int64(clampLogLimit(mb)))
	pushed.none.Store(none)
	pushed.set.Store(true)
	if none {
		return
	}
	limit := int64(clampLogLimit(mb)) * mib
	if l := mainLog.Load(); l != nil {
		l.enforce(logLimits{bytes: limit})
	} else {
		pruneParts(LogPath(), mainShare(limit)-max(fileSize(LogPath()), mainPart(limit)), false)
	}
	w := WindowLogPath()
	pruneParts(w, windowShare(limit)-max(fileSize(w), windowPart(limit)), false)
}

// settingsLimits reads the limit from the settings; settings that cannot
// be read give the default.
func settingsLimits() logLimits {
	mb, none, err := LoadLogLimit()
	if err != nil {
		return logLimits{bytes: DefaultLogLimitMB * mib}
	}
	return logLimits{bytes: int64(mb) * mib, unlimited: none}
}

const logName = "commander.log"

var logDir struct {
	mu  sync.Mutex
	dir string
}

func setLogDir(dir string) {
	logDir.mu.Lock()
	defer logDir.mu.Unlock()
	logDir.dir = dir
}

func currentLogDir() string {
	logDir.mu.Lock()
	defer logDir.mu.Unlock()
	return logDir.dir
}

// LogPath is the path of Commander's log file.
func LogPath() string {
	if d := currentLogDir(); d != "" {
		return filepath.Join(d, logName)
	}
	return localPath(logName)
}

func LoadLogFolder() (string, error) {
	s, _, err := load()
	if err != nil {
		return "", err
	}
	return s.LogFolder, nil
}

var changeMu sync.Mutex

func ChangeLogFolder(dir string) (string, error) {
	changeMu.Lock()
	defer changeMu.Unlock()
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("%q is not a full path", dir)
	}
	dir = filepath.Clean(dir)
	path := filepath.Join(dir, logName)
	_, statErr := os.Lstat(path)
	existed := statErr == nil
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return "", err
	}
	if err := update(func(s *settings) { s.LogFolder = dir }); err != nil {
		f.Close()
		if !existed {
			os.Remove(path)
		}
		return "", err
	}
	setLogDir(dir)
	if l := mainLog.Load(); l != nil {
		l.moveTo(path, f)
	} else {
		f.Close()
	}
	return path, nil
}

// OpenLog opens the log for appending. Every line written gets the date and
// time in front. When the next line would take the file past the size of a
// part (half of what the limit leaves Commander's log, at most 8 MB: 1 MB at
// the default limit of 4 MB), the older parts move up one number
// (commander.log.1 to commander.log.2, and so on), the file becomes
// commander.log.1 and a new one is started; then the oldest parts are
// deleted until the log and its older parts fit in their share of the
// limit. With "No limit" nothing is deleted. Callers write whole lines (as
// log.Logger does): the size check is made at the start of a line, so a
// line is never split over two files. When a rename fails the current file
// keeps growing and the rotation is tried again at most once a minute; when
// the file cannot be opened again, the next Write tries once more. The
// writer is safe for concurrent use.
func OpenLog() (io.WriteCloser, error) {
	l, err := openIn(logName, false)
	if err != nil {
		return nil, err
	}
	mainLog.Store(l)
	return l, nil
}

func openIn(name string, window bool) (*logFile, error) {
	setLogDir("")
	d, err := LoadLogFolder()
	var unusable error
	if err == nil && d != "" {
		if unusable = usableFolder(d); unusable == nil {
			l, err := openLogAt(filepath.Join(d, name), window)
			if err == nil {
				setLogDir(d)
				return l, nil
			}
			unusable = err
		}
	}
	l, err := openLogAt(localPath(name), window)
	if err != nil {
		return nil, err
	}
	if unusable != nil {
		fmt.Fprintf(l, "the log folder %s cannot be used, so the log is in %s: %v\n", d, filepath.Dir(l.path), unusable)
	}
	return l, nil
}

func usableFolder(dir string) error {
	fi, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return fmt.Errorf("%s is not a folder", dir)
	}
	return nil
}

const windowLogName = "window.log"

// WindowLogPath is the path of the window process's log file.
func WindowLogPath() string {
	if d := currentLogDir(); d != "" {
		return filepath.Join(d, windowLogName)
	}
	return localPath(windowLogName)
}

// OpenWindowLog opens the log of the window process (commander.exe
// --window), %LOCALAPPDATA%\Commander\window.log, which works and rotates
// as OpenLog does, in its own share of the limit: two parts of a quarter of
// the limit, at most 1 MB each. The window has a log of its own so that two
// processes never write and rotate the same file.
func OpenWindowLog() (io.WriteCloser, error) {
	l, err := openIn(windowLogName, true)
	if err != nil {
		return nil, err
	}
	l.folderAt = now()
	return l, nil
}

// WebView2Dir is the folder WebView2 keeps the window's data in.
func WebView2Dir() string {
	return localPath("WebView2")
}

// LogsSize is what all of Commander's logs take on disk together:
// commander.log, window.log and their older parts. WebView2's own files are
// not counted.
func LogsSize() int64 {
	return logSize(LogPath()) + logSize(WindowLogPath())
}

func logSize(path string) int64 {
	var total int64
	if fi, err := os.Lstat(path); err == nil && fi.Mode().IsRegular() {
		total = fi.Size()
	}
	for _, p := range parts(path) {
		total += p.size
	}
	return total
}

// RoundMB is n bytes in whole MB, rounded; less than 1 MB is 0, so the
// window can say so instead of rounding it up.
func RoundMB(n int64) int {
	if n < mib {
		return 0
	}
	return int((n + mib/2) / mib)
}

// partNumber is the number of an older part from the end of its name, 0
// when it is not one.
func partNumber(s string) int {
	if s == "" || s[0] == '0' {
		return 0
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

// part is an older part of a log: its number and size.
type part struct {
	n    int
	size int64
}

// parts lists the older parts of the log at path, newest (1) first. Only
// regular files count.
func parts(path string) []part {
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return nil
	}
	base := filepath.Base(path) + "."
	var out []part
	for _, e := range entries {
		rest, ok := strings.CutPrefix(e.Name(), base)
		if !ok || !e.Type().IsRegular() {
			continue
		}
		n := partNumber(rest)
		if n == 0 {
			continue
		}
		var size int64
		if fi, err := e.Info(); err == nil {
			size = fi.Size()
		}
		out = append(out, part{n, size})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].n < out[j].n })
	return out
}

func partPath(path string, n int) string { return path + "." + strconv.Itoa(n) }

// fileSize is the size of the file at path, 0 when there is none.
func fileSize(path string) int64 {
	fi, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return fi.Size()
}

// shiftParts moves every older part of the log at path up one number,
// the highest first so that no rename replaces a file, and then the log
// itself to number 1. It stops at the first rename that fails.
func shiftParts(path string) error {
	ps := parts(path)
	for i := len(ps) - 1; i >= 0; i-- {
		if err := os.Rename(partPath(path, ps[i].n), partPath(path, ps[i].n+1)); err != nil {
			return err
		}
	}
	return os.Rename(path, partPath(path, 1))
}

// pruneParts deletes the oldest parts of the log at path until its older
// parts take at most budget bytes (none when budget is below zero). It
// stops at a part it cannot delete, so a newer part is never deleted
// while an older one stays. keepNewest keeps part 1, the file a rotation
// has just moved aside: it is larger than a part only after a rotation
// that failed for a while (or a single line longer than a part), and
// those lines are not lost for a few bytes over the limit.
func pruneParts(path string, budget int64, keepNewest bool) {
	ps := parts(path)
	var total int64
	for _, p := range ps {
		total += p.size
	}
	for i := len(ps) - 1; i >= 0 && total > max(budget, 0); i-- {
		if keepNewest && ps[i].n == 1 {
			return
		}
		if err := os.Remove(partPath(path, ps[i].n)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return
		}
		total -= ps[i].size
	}
}

// openLogAt opens the log at path for appending; see OpenLog. window says
// it is the window's log, with the window's share of the limit.
func openLogAt(path string, window bool) (*logFile, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("opening the log: %w", err)
	}
	l := &logFile{path: path, window: window, lineStart: true}
	if err := l.open(); err != nil {
		return nil, err
	}
	return l, nil
}

// rotateRetry is how long a failed rotation waits before it is tried again,
// and how long the limit read from the settings is used before it is read
// again.
const rotateRetry = time.Minute

type logFile struct {
	mu        sync.Mutex
	path      string
	window    bool     // the window's log, with the window's share of the limit
	f         *os.File // nil after a failed open; the next Write opens it
	size      int64
	lineStart bool      // the next byte written starts a line
	retryAt   time.Time // no rotation before this, after a failed rename
	closed    bool

	read   logLimits // the limit last read from the settings
	readAt time.Time // when; zero before the first read

	folderAt time.Time
}

// limits is the limit in use at t: the one SetLogLimit pushed, else the
// settings', read at most once a minute. l.mu must be held.
func (l *logFile) limits(t time.Time) logLimits {
	if pushed.set.Load() {
		return logLimits{bytes: pushed.mb.Load() * mib, unlimited: pushed.none.Load()}
	}
	if l.readAt.IsZero() || t.Sub(l.readAt) >= rotateRetry || t.Before(l.readAt) {
		l.read, l.readAt = settingsLimits(), t
	}
	return l.read
}

// part and share are the size of a part of this log and what it and its
// older parts may take together, for lim.
func (l *logFile) part(lim logLimits) int64 {
	if l.window {
		return windowPart(lim.bytes)
	}
	return mainPart(lim.bytes)
}

func (l *logFile) share(lim logLimits) int64 {
	if l.window {
		return windowShare(lim.bytes)
	}
	return mainShare(lim.bytes)
}

func (l *logFile) open() error {
	f, err := os.OpenFile(l.path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("opening the log: %w", err)
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return fmt.Errorf("opening the log: %w", err)
	}
	l.f, l.size = f, fi.Size()
	return nil
}

// rotate moves the full log aside and starts a new one, then deletes the
// oldest parts that no longer fit (none with "No limit"). The file is
// closed first, as Windows does not rename an open file. When a rename
// fails the same file is opened again and keeps growing until the next
// attempt, and nothing is deleted. l.mu must be held.
func (l *logFile) rotate(lim logLimits) error {
	if l.f != nil {
		l.f.Close()
		l.f = nil
	}
	if err := shiftParts(l.path); err != nil {
		l.retryAt = now().Add(rotateRetry)
	} else if !lim.unlimited {
		pruneParts(l.path, l.share(lim)-l.part(lim), true)
	}
	return l.open()
}

// enforce brings this log within a limit that was just set: it rotates when
// the current file is larger than a part, and deletes the oldest parts that
// no longer fit.
func (l *logFile) enforce(lim logLimits) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return
	}
	// Half a line is never split over two files: in the middle of one, the
	// rotation waits for the next line.
	if l.lineStart && l.size > l.part(lim) && !now().Before(l.retryAt) {
		l.rotate(lim)
		return
	}
	pruneParts(l.path, l.share(lim)-max(l.size, l.part(lim)), false)
}

// Write writes p, putting a timestamp in front of every line. n counts the
// bytes of p written, not the timestamps.
func (l *logFile) Write(p []byte) (n int, err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return 0, os.ErrClosed
	}
	if l.f == nil {
		if err := l.open(); err != nil {
			return 0, err
		}
	}
	for len(p) > 0 {
		seg := p
		if i := bytes.IndexByte(p, '\n'); i >= 0 {
			seg = p[:i+1]
		}
		// The profile folder never reaches a file (see redact.go). Writers
		// give whole lines (log.Logger does, one Write per line), so a
		// folder is not split over two calls; one that is, stays as it is.
		orig := len(seg)
		seg = redact(seg)
		var chunk []byte
		if l.lineStart {
			t := now()
			chunk = append(t.AppendFormat(chunk, stampLayout), ' ')
			l.follow(t)
			lim := l.limits(t)
			full := l.size > 0 && l.size+int64(len(chunk)+len(seg)) > l.part(lim)
			if full && !t.Before(l.retryAt) {
				if err := l.rotate(lim); err != nil {
					return n, err
				}
			}
		}
		chunk = append(chunk, seg...)
		w, err := l.f.Write(chunk)
		l.size += int64(w)
		if err != nil {
			return n, err
		}
		n += orig
		p = p[orig:]
		l.lineStart = seg[len(seg)-1] == '\n'
	}
	return n, nil
}

func (l *logFile) follow(t time.Time) {
	if !l.window || (!l.folderAt.IsZero() && t.Sub(l.folderAt) < rotateRetry && !t.Before(l.folderAt)) {
		return
	}
	l.folderAt = t
	d, err := LoadLogFolder()
	if err != nil {
		return
	}
	path := localPath(windowLogName)
	if d != "" {
		if usableFolder(d) != nil {
			return
		}
		path = filepath.Join(d, windowLogName)
	}
	if strings.EqualFold(filepath.Clean(path), filepath.Clean(l.path)) {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	l.swap(path, f)
	setLogDir(d)
}

func (l *logFile) moveTo(path string, f *os.File) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		f.Close()
		return
	}
	l.swap(path, f)
}

func (l *logFile) swap(path string, f *os.File) {
	if l.f != nil {
		l.f.Close()
	}
	var size int64
	if fi, err := f.Stat(); err == nil {
		size = fi.Size()
	}
	l.path, l.f, l.size, l.retryAt = path, f, size, time.Time{}
}

// Close closes the log file.
func (l *logFile) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return os.ErrClosed
	}
	l.closed = true
	mainLog.CompareAndSwap(l, nil)
	if l.f == nil {
		return nil
	}
	err := l.f.Close()
	l.f = nil
	return err
}
