// SPDX-License-Identifier: GPL-2.0-or-later

package child

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

var ErrOtherFile = errors.New("the program that would run is another file")

type Options struct {
	Program string
	Args    []string
	Dir     string
	Alone   bool
	Image   *os.File
}

type Child struct {
	Stdin  io.WriteCloser
	Stdout io.ReadCloser
	Stderr io.ReadCloser

	cmd   *exec.Cmd
	group *group

	waiting sync.Once
	waited  chan struct{}
	err     error
}

var (
	newPipe = os.Pipe
	startIn = (*Child).start
)

func Start(o Options) (*Child, error) {
	cmd := exec.Command(o.Program, o.Args...)
	cmd.Dir = o.Dir
	c := &Child{cmd: cmd, waited: make(chan struct{})}
	var ours, theirs []*os.File
	defer func() { closeAll(theirs) }()
	for range 3 {
		r, w, err := newPipe()
		if err != nil {
			closeAll(ours)
			return nil, err
		}
		if ours == nil {
			r, w = w, r
		}
		ours, theirs = append(ours, r), append(theirs, w)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = theirs[0], theirs[1], theirs[2]
	c.Stdin, c.Stdout, c.Stderr = ours[0], ours[1], ours[2]
	if err := startIn(c, o); err != nil {
		closeAll(ours)
		return nil, err
	}
	return c, nil
}

func closeAll(files []*os.File) {
	for _, f := range files {
		f.Close()
	}
}

func (c *Child) start(o Options) (err error) {
	c.group, err = startGroup(c.cmd, o)
	return err
}

func (c *Child) Kill() { c.cmd.Process.Kill() }

func (c *Child) Wait() error {
	<-c.Over()
	return c.err
}

func (c *Child) Over() <-chan struct{} {
	c.waiting.Do(func() {
		panics.Go(func() {
			c.err = c.cmd.Wait()
			c.Stdin.Close()
			c.Stdout.Close()
			c.Stderr.Close()
			close(c.waited)
		})
	})
	return c.waited
}

func (c *Child) End(wait time.Duration) bool {
	c.group.terminate()
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-c.Over():
	case <-t.C:
	}
	return c.Ended()
}

func (c *Child) Ended() bool {
	select {
	case <-c.waited:
		return c.cmd.ProcessState != nil
	default:
		return false
	}
}

func (c *Child) Close() { c.group.close() }
