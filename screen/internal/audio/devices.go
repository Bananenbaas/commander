// SPDX-License-Identifier: GPL-2.0-or-later

package audio

import (
	"errors"
	"fmt"
	"slices"
)

type endpoint interface {
	read() ([]rawSession, error)
	setProgram(pid uint32, level int) (found bool, err error)
	close()
}

var errDeviceLost = errors.New("the output device is gone")

type deviceSet struct {
	ids  []string
	devs map[string]endpoint
	lost bool
}

func (s *deviceSet) update(ids []string, defaultID string, open func(id string) (endpoint, error)) error {
	if i := slices.Index(ids, defaultID); i > 0 {
		ids = append([]string{defaultID}, slices.Delete(slices.Clone(ids), i, i+1)...)
	}
	if s.devs == nil {
		s.devs = map[string]endpoint{}
	}
	for id, d := range s.devs {
		if !slices.Contains(ids, id) {
			d.close()
			delete(s.devs, id)
		}
	}
	var errs []error
	s.ids = s.ids[:0]
	for _, id := range ids {
		if _, ok := s.devs[id]; !ok {
			d, err := open(id)
			if err != nil {
				errs = append(errs, fmt.Errorf("output device %s: %w", id, err))
				continue
			}
			s.devs[id] = d
		}
		if !slices.Contains(s.ids, id) {
			s.ids = append(s.ids, id)
		}
	}
	return errors.Join(errs...)
}

func (s *deviceSet) read(logf func(string, ...any)) (raw []rawSession, lost bool) {
	for _, id := range slices.Clone(s.ids) {
		r, err := s.devs[id].read()
		if err != nil {
			logf("audio: output device %s: %v", id, err)
			s.remove(id)
			lost = true
			continue
		}
		raw = append(raw, r...)
	}
	return raw, lost
}

func (s *deviceSet) setProgram(pid uint32, level int) (found bool, err error) {
	for _, id := range slices.Clone(s.ids) {
		f, e := s.devs[id].setProgram(pid, level)
		found = found || f
		if err == nil {
			err = e
		}
		if errors.Is(e, errDeviceLost) {
			s.remove(id)
			s.lost = true
		}
	}
	return found, err
}

func (s *deviceSet) len() int { return len(s.ids) }

func (s *deviceSet) closeAll() {
	for _, id := range slices.Clone(s.ids) {
		s.remove(id)
	}
}

func (s *deviceSet) remove(id string) {
	if d, ok := s.devs[id]; ok {
		d.close()
		delete(s.devs, id)
	}
	s.ids = slices.DeleteFunc(s.ids, func(x string) bool { return x == id })
}
