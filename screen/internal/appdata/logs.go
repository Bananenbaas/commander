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

var now = time.Now

const (
	DefaultLogLimitMB = 4
	MinLogLimitMB     = 2
	MaxLogLimitMB     = 128
)

var mib int64 = 1 << 20

const (
	windowPartMB = 1
	mainPartMB   = 8
)

func windowPart(limit int64) int64  { return min(limit/4, windowPartMB*mib) }
func windowShare(limit int64) int64 { return 2 * windowPart(limit) }

func mainShare(limit int64) int64 { return limit - windowShare(limit) }
func mainPart(limit int64) int64  { return min(mainShare(limit)/2, mainPartMB*mib) }

type logLimits struct {
	bytes     int64
	unlimited bool
}

var pushed struct {
	set  atomic.Bool
	mb   atomic.Int64
	none atomic.Bool
}

var mainLog atomic.Pointer[logFile]

func clampLogLimit(mb int) int {
	if mb == 0 {
		return DefaultLogLimitMB
	}
	return max(MinLogLimitMB, min(mb, MaxLogLimitMB))
}

func ValidLogLimit(mb int) bool { return mb >= MinLogLimitMB && mb <= MaxLogLimitMB }

func LoadLogLimit() (mb int, none bool, err error) {
	s, _, err := load()
	if err != nil {
		return 0, false, err
	}
	return clampLogLimit(s.LogLimitMB), s.LogNoLimit, nil
}

func SaveLogLimit(mb int) error {
	if !ValidLogLimit(mb) {
		return fmt.Errorf("a log limit of %d MB is outside %d to %d MB", mb, MinLogLimitMB, MaxLogLimitMB)
	}
	return update(func(s *settings) { s.LogLimitMB = mb })
}

func SaveLogNoLimit(none bool) error {
	return update(func(s *settings) { s.LogNoLimit = none })
}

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

func WindowLogPath() string {
	if d := currentLogDir(); d != "" {
		return filepath.Join(d, windowLogName)
	}
	return localPath(windowLogName)
}

func OpenWindowLog() (io.WriteCloser, error) {
	l, err := openIn(windowLogName, true)
	if err != nil {
		return nil, err
	}
	l.folderAt = now()
	return l, nil
}

func WebView2Dir() string {
	return localPath("WebView2")
}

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

func RoundMB(n int64) int {
	if n < mib {
		return 0
	}
	return int((n + mib/2) / mib)
}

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

type part struct {
	n    int
	size int64
}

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

func fileSize(path string) int64 {
	fi, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return fi.Size()
}

func shiftParts(path string) error {
	ps := parts(path)
	for i := len(ps) - 1; i >= 0; i-- {
		if err := os.Rename(partPath(path, ps[i].n), partPath(path, ps[i].n+1)); err != nil {
			return err
		}
	}
	return os.Rename(path, partPath(path, 1))
}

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

const rotateRetry = time.Minute

type logFile struct {
	mu        sync.Mutex
	path      string
	window    bool
	f         *os.File
	size      int64
	lineStart bool
	retryAt   time.Time
	closed    bool

	read   logLimits
	readAt time.Time

	folderAt time.Time
}

func (l *logFile) limits(t time.Time) logLimits {
	if pushed.set.Load() {
		return logLimits{bytes: pushed.mb.Load() * mib, unlimited: pushed.none.Load()}
	}
	if l.readAt.IsZero() || t.Sub(l.readAt) >= rotateRetry || t.Before(l.readAt) {
		l.read, l.readAt = settingsLimits(), t
	}
	return l.read
}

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

func (l *logFile) enforce(lim logLimits) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return
	}
	if l.lineStart && l.size > l.part(lim) && !now().Before(l.retryAt) {
		l.rotate(lim)
		return
	}
	pruneParts(l.path, l.share(lim)-max(l.size, l.part(lim)), false)
}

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
