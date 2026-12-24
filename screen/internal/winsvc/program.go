// SPDX-License-Identifier: GPL-2.0-or-later

package winsvc

import (
	"strings"
	"time"
)

const endWait = 10 * time.Second

type program interface {
	open() ([]process, error)
	openStartup() (startup, error)
}

type startup interface {
	read() (Start, error)
	remove() error
	close()
}

type process interface {
	expected() (bool, error)
	hasWindow() (bool, error)
	end() error
	ended() (bool, error)
	close()
}

func endProgram(p program, c clock) error {
	list, err := p.open()
	defer func() {
		for _, r := range list {
			r.close()
		}
	}()
	if err != nil {
		return failed(StepFind, err)
	}
	for _, r := range list {
		if ok, err := r.expected(); err != nil {
			return failed(StepCheck, err)
		} else if !ok {
			return &SwitchError{Step: StepCheck}
		}
	}
	for _, r := range list {
		if err := noWindow(r); err != nil {
			return err
		}
	}
	if err := dropStartup(p); err != nil {
		return err
	}
	for _, r := range list {
		if err := noWindow(r); err != nil {
			return err
		}
		if err := r.end(); err != nil {
			if gone, _ := r.ended(); !gone {
				return failed(StepEnd, err)
			}
		}
	}
	until := c.now().Add(endWait)
	for _, r := range list {
		for {
			gone, err := r.ended()
			if err != nil {
				return failed(StepEndWait, err)
			}
			if gone {
				break
			}
			if c.now().After(until) {
				return &SwitchError{Step: StepEndWait, Timeout: true}
			}
			c.sleep(pollEvery)
		}
	}
	return dropStartup(p)
}

func noWindow(r process) error {
	if open, err := r.hasWindow(); err != nil {
		return failed(StepWindow, err)
	} else if open {
		return &SwitchError{Step: StepWindow}
	}
	return nil
}

func dropStartup(p program) error {
	entry, err := p.openStartup()
	if err != nil {
		return failed(StepReadStartup, err)
	}
	defer entry.close()
	switch st, err := entry.read(); {
	case err != nil:
		return failed(StepReadStartup, err)
	case st == StartManual:
		return nil
	case st != StartAuto:
		return &SwitchError{Step: StepReadStartup}
	}
	if err := entry.remove(); err != nil {
		return failed(StepRemoveStartup, err)
	}
	return nil
}

func starts(command, path string) bool {
	rest, quoted := strings.CutPrefix(strings.TrimSpace(command), `"`)
	if len(rest) < len(path) || !strings.EqualFold(rest[:len(path)], path) {
		return false
	}
	rest = rest[len(path):]
	if quoted {
		var closed bool
		if rest, closed = strings.CutPrefix(rest, `"`); !closed {
			return false
		}
	}
	return rest == "" || rest[0] == ' ' || rest[0] == '\t'
}
