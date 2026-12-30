// SPDX-License-Identifier: GPL-2.0-or-later

package child

import (
	"io"
	"os/exec"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

type Options struct {
	Program string
	Args    []string
	Dir     string
	Alone   bool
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

func Start(o Options) (*Child, error) {
	cmd := exec.Command(o.Program, o.Args...)
	cmd.Dir = o.Dir
	c := &Child{cmd: cmd, waited: make(chan struct{})}
	var err error
	if c.Stdin, err = cmd.StdinPipe(); err != nil {
		return nil, err
	}
	if c.Stdout, err = cmd.StdoutPipe(); err != nil {
		return nil, err
	}
	if c.Stderr, err = cmd.StderrPipe(); err != nil {
		return nil, err
	}
	if c.group, err = startGroup(cmd, o.Alone); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Child) Kill() { c.cmd.Process.Kill() }

func (c *Child) Wait() error {
	<-c.waitOnce()
	return c.err
}

func (c *Child) waitOnce() <-chan struct{} {
	c.waiting.Do(func() {
		panics.Go(func() {
			c.err = c.cmd.Wait()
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
	case <-c.waitOnce():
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
