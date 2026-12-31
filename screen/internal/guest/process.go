// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/child"
	"github.com/Bananenbaas/commander/screen/internal/plugin"
)

const devVersion = "dev"

var errDropped = errors.New("a stop came first")

type process struct {
	in   io.WriteCloser
	out  io.Reader
	err  io.Reader
	over func() <-chan struct{}
	end  func(wait time.Duration) bool
	exit func() error
	free func()
}

type starter func(child.Options) (*process, error)

type notStarted struct {
	cause Cause
	err   error
}

func (n *notStarted) Error() string { return n.err.Error() }

func dropped() *notStarted { return &notStarted{CauseNotStarted, errDropped} }

type untilTheStop struct {
	from io.Reader
	is   func() bool
}

func (u untilTheStop) Read(p []byte) (int, error) {
	if u.is() {
		return 0, errDropped
	}
	return u.from.Read(p)
}

func startChild(o child.Options) (*process, error) {
	c, err := child.Start(o)
	if err != nil {
		return nil, err
	}
	return &process{in: c.Stdin, out: c.Stdout, err: c.Stderr, over: c.Over, end: c.End, exit: c.Wait, free: c.Close}, nil
}

func (s *shell) tends(n runNo, orders <-chan deed) {
	of := inRun{n}
	held, not := s.o.holds(func() bool { return len(orders) > 0 })
	if not != nil {
		s.p.tell(startFailed{of, not})
		return
	}
	s.p.tell(fileChecked{of})
	if _, starts := (<-orders).(startProcess); !starts {
		held.Close()
		s.p.tell(startFailed{of, dropped()})
		return
	}
	proc, not := s.o.launch(held)
	held.Close()
	if not != nil {
		s.p.tell(startFailed{of, not})
		return
	}
	s.p.tell(startedUp{of, proc})
	var over <-chan struct{}
	for {
		select {
		case d := <-orders:
			switch d.(type) {
			case watchExit:
				over = proc.over()
			case endProcess:
				proc.end(0)
			case freeProcess:
				proc.in.Close()
				proc.free()
				s.p.tell(processFreed{of})
				return
			}
		case <-over:
			over = nil
			if proc.end(0) {
				s.p.tell(processEnded{of, proc.exit()})
			}
		}
	}
}

func (o Options) holds(isStopped func() bool) (*os.File, *notStarted) {
	path, err := filepath.Abs(o.Path)
	if err != nil {
		return nil, whyNot(err)
	}
	held, err := plugin.OpenHeld(path)
	if err != nil {
		return nil, whyNot(err)
	}
	if o.SHA256 == "" && o.Version == devVersion {
		return held, nil
	}
	sum := sha256.New()
	if _, err := io.Copy(sum, untilTheStop{held, isStopped}); err != nil {
		held.Close()
		return nil, whyNot(err)
	}
	if got := hex.EncodeToString(sum.Sum(nil)); !strings.EqualFold(got, o.SHA256) {
		held.Close()
		return nil, &notStarted{CauseChanged, fmt.Errorf("%s has the SHA-256 %s, and not %q", path, got, o.SHA256)}
	}
	return held, nil
}

func (o Options) launch(held *os.File) (*process, *notStarted) {
	path := held.Name()
	p, err := o.start(child.Options{Program: path, Args: o.Args, Dir: filepath.Dir(path), Alone: true, Image: held})
	if err != nil {
		return nil, whyNot(err)
	}
	return p, nil
}

func whyNot(err error) *notStarted {
	cause := CauseNotStarted
	switch {
	case errors.Is(err, fs.ErrNotExist):
		cause = CauseMissing
	case errors.Is(err, child.ErrOtherFile):
		cause = CauseChanged
	case child.Refused(err):
		cause = CauseRefused
	}
	return &notStarted{cause, err}
}

func (s *shell) readsLines(n runNo, out io.Reader) {
	of := inRun{n}
	for l := newLines(out); ; {
		text, err := l.next()
		switch {
		case errors.Is(err, errLineTooLong):
			s.p.tell(lineRead{of, nil, &refused{fail: failure(CodeBadArgs, err.Error())}})
		case err != nil:
			s.p.tell(outputEnded{of, err})
			io.Copy(io.Discard, out)
			return
		default:
			m, wrong := read(text, fromRust)
			s.p.tell(lineRead{of, m, wrong})
		}
	}
}

func (s *shell) readsErrors(n runNo, errs io.Reader) {
	of := inRun{n}
	for sc := bufio.NewScanner(errs); sc.Scan(); {
		s.p.tell(errorLine{of, sc.Text()})
	}
	io.Copy(io.Discard, errs)
	s.p.tell(errorsEnded{of})
}

func (s *shell) writesLines(n runNo, in io.WriteCloser, lines <-chan deed) {
	for d := range lines {
		switch d := d.(type) {
		case writeLine:
			_, err := in.Write(d.line)
			s.p.tell(lineWritten{inRun{n}, err})
		case closeInput:
			in.Close()
		}
	}
}
