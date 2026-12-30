// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/child"
	"github.com/Bananenbaas/commander/screen/internal/plugin"
)

const devVersion = "dev"

type process struct {
	in   io.WriteCloser
	out  io.Reader
	err  io.Reader
	end  func(wait time.Duration) bool
	exit func() error
	free func()
}

type starter func(path string, args []string) (*process, error)

type notStarted struct {
	cause Cause
	err   error
}

func (n *notStarted) Error() string { return n.err.Error() }

func startChild(path string, args []string) (*process, error) {
	c, err := child.Start(child.Options{Program: path, Args: args, Dir: filepath.Dir(path), Alone: true})
	if err != nil {
		return nil, err
	}
	return &process{in: c.Stdin, out: c.Stdout, err: c.Stderr, end: c.End, exit: c.Wait, free: c.Close}, nil
}

func (o Options) launch() (*process, *notStarted) {
	path, err := filepath.Abs(o.Path)
	if err != nil {
		return nil, whyNot(err)
	}
	held, err := plugin.OpenHeld(path)
	if err != nil {
		return nil, whyNot(err)
	}
	defer held.Close()
	if o.SHA256 != "" || o.Version != devVersion {
		sum := sha256.New()
		if _, err := io.Copy(sum, held); err != nil {
			return nil, whyNot(err)
		}
		if got := hex.EncodeToString(sum.Sum(nil)); !strings.EqualFold(got, o.SHA256) {
			return nil, &notStarted{CauseChanged, fmt.Errorf("%s has the SHA-256 %s, and not %q", path, got, o.SHA256)}
		}
	}
	p, err := o.start(path, o.args)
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
	case child.Refused(err):
		cause = CauseRefused
	}
	return &notStarted{cause, err}
}
