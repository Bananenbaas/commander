// SPDX-License-Identifier: GPL-2.0-or-later

package ledger

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/Bananenbaas/commander/screen/internal/proto"
)

const MaxSlot = 15

const maxProfile = 4

var ErrNoSlot = errors.New("ledger: no free picture slot")

type Owner struct{ Profile, Page, Position int }

func (o Owner) String() string { return fmt.Sprintf("p%d/%d/%d", o.Profile, o.Page, o.Position) }

func parseOwner(s string) (Owner, error) {
	var o Owner
	if _, err := fmt.Sscanf(s, "p%d/%d/%d", &o.Profile, &o.Page, &o.Position); err != nil {
		return Owner{}, fmt.Errorf("ledger: bad owner %q", s)
	}
	return o, nil
}

type Original struct {
	Entry proto.Entry29
	Type  proto.TypeEntry
}

type slotState struct {
	hash  string
	users map[Owner]bool
}

type Ledger struct {
	slots     map[byte]*slotState
	originals map[Owner]Original
	named     map[byte]bool
	lit       map[byte]bool
	blocked   map[byte]bool
}

func (l *Ledger) Name(p byte) {
	if l.named == nil {
		l.named = map[byte]bool{}
	}
	l.named[p] = true
}

func (l *Ledger) Unname(p byte) { delete(l.named, p) }

func (l *Ledger) Named() []byte { return sortedPlaces(l.named) }

func (l *Ledger) Light(p byte) {
	if l.lit == nil {
		l.lit = map[byte]bool{}
	}
	l.lit[p] = true
}

func (l *Ledger) Unlight(p byte) { delete(l.lit, p) }

func (l *Ledger) Lit() []byte { return sortedPlaces(l.lit) }

func sortedPlaces(m map[byte]bool) []byte {
	out := make([]byte, 0, len(m))
	for p := range m {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (l *Ledger) Clone() *Ledger {
	c := &Ledger{}
	for n, s := range l.slots {
		for o := range s.users {
			c.join(n, o, s.hash)
		}
		if len(s.users) == 0 {
			c.keep(n, s.hash)
		}
	}
	for o, orig := range l.originals {
		c.RecordOriginal(o, orig)
	}
	for p := range l.named {
		c.Name(p)
	}
	for p := range l.lit {
		c.Light(p)
	}
	for n := range l.blocked {
		if c.blocked == nil {
			c.blocked = map[byte]bool{}
		}
		c.blocked[n] = true
	}
	return c
}

func (l *Ledger) SlotOf(o Owner) (byte, bool) {
	for n, s := range l.slots {
		if s.users[o] {
			return n, true
		}
	}
	return 0, false
}

func (l *Ledger) leave(o Owner) {
	n, ok := l.SlotOf(o)
	if !ok {
		return
	}
	s := l.slots[n]
	delete(s.users, o)
	l.drop(n)
}

func (l *Ledger) drop(n byte) {
	if s := l.slots[n]; s != nil && len(s.users) == 0 && s.hash == "" {
		delete(l.slots, n)
	}
}

func (l *Ledger) join(n byte, o Owner, hash string) {
	if l.slots == nil {
		l.slots = map[byte]*slotState{}
	}
	s := l.slots[n]
	if s == nil {
		s = &slotState{users: map[Owner]bool{}}
		l.slots[n] = s
	}
	s.hash = hash
	s.users[o] = true
}

func (l *Ledger) keep(n byte, hash string) {
	if l.slots == nil {
		l.slots = map[byte]*slotState{}
	}
	l.slots[n] = &slotState{hash: hash, users: map[Owner]bool{}}
}

func (l *Ledger) Assign(o Owner, hash string) (slot byte, upload bool, err error) {
	cur, owns := l.SlotOf(o)
	if owns && l.blocked[cur] {
		owns = false
	}
	if owns && hash != "" && l.slots[cur].hash == hash {
		return cur, false, nil
	}
	if hash != "" {
		for n := byte(1); n <= MaxSlot; n++ {
			if s := l.slots[n]; s != nil && s.hash == hash && !l.blocked[n] {
				l.leave(o)
				l.join(n, o, hash)
				return n, false, nil
			}
		}
	}
	if owns && (len(l.slots[cur].users) == 1 || l.slots[cur].hash == "") {
		l.slots[cur].hash = hash
		return cur, true, nil
	}
	for _, free := range []func(*slotState) bool{
		func(s *slotState) bool { return s == nil },
		func(s *slotState) bool { return s != nil && len(s.users) == 0 },
	} {
		for n := byte(1); n <= MaxSlot; n++ {
			if free(l.slots[n]) && !l.blocked[n] {
				l.leave(o)
				l.join(n, o, hash)
				return n, true, nil
			}
		}
	}
	return 0, false, ErrNoSlot
}

func (l *Ledger) Release(o Owner) { l.leave(o) }

func (l *Ledger) ReleaseProfile(profile int) {
	l.release(func(o Owner) bool { return o.Profile == profile })
}

func (l *Ledger) ReleaseAll() {
	l.release(func(Owner) bool { return true })
	l.named, l.lit = nil, nil
}

func (l *Ledger) release(gone func(Owner) bool) {
	for n, s := range l.slots {
		for o := range s.users {
			if gone(o) {
				delete(s.users, o)
			}
		}
		l.drop(n)
	}
	for o := range l.originals {
		if gone(o) {
			delete(l.originals, o)
		}
	}
}

func (l *Ledger) Block(n byte) {
	if l.blocked == nil {
		l.blocked = map[byte]bool{}
	}
	l.blocked[n] = true
	l.ForgetSlot(n)
}

func (l *Ledger) Blocked(n byte) bool { return l.blocked[n] }

func (l *Ledger) RecordOriginal(o Owner, orig Original) {
	if _, ok := l.originals[o]; ok {
		return
	}
	if l.originals == nil {
		l.originals = map[Owner]Original{}
	}
	l.originals[o] = orig
}

func (l *Ledger) ForgetOriginal(o Owner) { delete(l.originals, o) }

func (l *Ledger) Original(o Owner) (Original, bool) {
	orig, ok := l.originals[o]
	return orig, ok
}

func (l *Ledger) Forget() {
	for n := range l.slots {
		l.ForgetSlot(n)
	}
}

func (l *Ledger) ForgetSlot(n byte) {
	if s := l.slots[n]; s != nil {
		s.hash = ""
		l.drop(n)
	}
}

func (l *Ledger) Owners(profile int) []Owner {
	m := map[Owner]bool{}
	for _, s := range l.slots {
		for o := range s.users {
			if o.Profile == profile {
				m[o] = true
			}
		}
	}
	return sortedOwners(m)
}

func (l *Ledger) Positions() int {
	n := 0
	for _, s := range l.slots {
		n += len(s.users)
	}
	return n
}

func (l *Ledger) Untouched() bool {
	for _, s := range l.slots {
		if len(s.users) > 0 || s.hash != "" {
			return false
		}
	}
	return len(l.originals) == 0 && len(l.named) == 0 && len(l.lit) == 0
}

type fileSlot struct {
	Slot  byte     `json:"slot"`
	Hash  string   `json:"hash"`
	Users []string `json:"users"`
}

type fileOriginal struct {
	Owner string          `json:"owner"`
	Entry proto.Entry29   `json:"entry"`
	Type  proto.TypeEntry `json:"type"`
}

type fileFormat struct {
	Slots     []fileSlot     `json:"slots"`
	Originals []fileOriginal `json:"originals"`
	Named     []int          `json:"named,omitempty"`
	Lit       []int          `json:"lit,omitempty"`
}

func Load(path string) (*Ledger, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &Ledger{}, nil
	}
	if err != nil {
		return nil, err
	}
	var f fileFormat
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("ledger: %s: %w", path, err)
	}
	l := &Ledger{}
	for _, fs := range f.Slots {
		if fs.Slot < 1 || fs.Slot > MaxSlot {
			return nil, fmt.Errorf("ledger: %s: slot %d out of range", path, fs.Slot)
		}
		if len(fs.Users) == 0 && fs.Hash != "" {
			l.keep(fs.Slot, fs.Hash)
		}
		for _, u := range fs.Users {
			o, err := parseOwner(u)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			l.join(fs.Slot, o, fs.Hash)
		}
	}
	for _, fo := range f.Originals {
		o, err := parseOwner(fo.Owner)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		l.RecordOriginal(o, Original{Entry: fo.Entry, Type: fo.Type})
	}
	for _, p := range f.Named {
		if p < 0 || p > maxProfile {
			return nil, fmt.Errorf("ledger: %s: named profile %d out of range", path, p)
		}
		l.Name(byte(p))
	}
	for _, p := range f.Lit {
		if p < 0 || p > maxProfile {
			return nil, fmt.Errorf("ledger: %s: lit profile %d out of range", path, p)
		}
		l.Light(byte(p))
	}
	return l, nil
}

func (l *Ledger) Save(path string) error {
	f := fileFormat{Slots: []fileSlot{}, Originals: []fileOriginal{}}
	nums := make([]int, 0, len(l.slots))
	for n := range l.slots {
		nums = append(nums, int(n))
	}
	sort.Ints(nums)
	for _, n := range nums {
		s := l.slots[byte(n)]
		fs := fileSlot{Slot: byte(n), Hash: s.hash, Users: []string{}}
		for _, o := range sortedOwners(s.users) {
			fs.Users = append(fs.Users, o.String())
		}
		f.Slots = append(f.Slots, fs)
	}
	keys := make(map[Owner]bool, len(l.originals))
	for o := range l.originals {
		keys[o] = true
	}
	for _, o := range sortedOwners(keys) {
		orig := l.originals[o]
		f.Originals = append(f.Originals, fileOriginal{Owner: o.String(), Entry: orig.Entry, Type: orig.Type})
	}
	for _, p := range l.Named() {
		f.Named = append(f.Named, int(p))
	}
	for _, p := range l.Lit() {
		f.Lit = append(f.Lit, int(p))
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(filepath.Dir(path), ".ledger-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

func sortedOwners(m map[Owner]bool) []Owner {
	out := make([]Owner, 0, len(m))
	for o := range m {
		out = append(out, o)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Profile != b.Profile {
			return a.Profile < b.Profile
		}
		if a.Page != b.Page {
			return a.Page < b.Page
		}
		return a.Position < b.Position
	})
	return out
}
