// SPDX-License-Identifier: GPL-2.0-or-later

package lighttest

import (
	"slices"
	"strings"
)

type Program struct {
	Name     string
	Exact    []string
	Prefixes []string
	Hint     string
}

var generalPrograms = []Program{
	{Name: "SignalRGB", Prefixes: []string{"signalrgb"}},
	{Name: "OpenRGB", Prefixes: []string{"openrgb"}},
	{Name: "iCUE", Exact: []string{"icue"}},
	{Name: "Artemis", Prefixes: []string{"artemis.ui"}},
	{Name: "Armoury Crate", Exact: []string{"armourycrate"}},
	{Name: "ASUS Aura", Exact: []string{"lightingservice"}},
	{Name: "Mystic Light", Exact: []string{"mysticlight", "ledkeeper2"}},
}

func programsIn(running []string, lists ...[]Program) []string {
	var found []string
	for _, list := range lists {
		for _, p := range list {
			if slices.ContainsFunc(running, p.is) && !slices.Contains(found, p.Name) {
				found = append(found, p.Name)
			}
		}
	}
	return found
}

func (p Program) is(file string) bool {
	name := strings.TrimSuffix(strings.ToLower(file), ".exe")
	name = strings.ReplaceAll(name, " ", "")
	return slices.Contains(p.Exact, name) ||
		slices.ContainsFunc(p.Prefixes, func(s string) bool { return strings.HasPrefix(name, s) })
}

type BlockedError struct {
	Programs []string
	Windows  bool
	Unset    bool
	Err      error
}

func (e *BlockedError) Error() string {
	if e.Windows && e.Err != nil {
		return "Dynamic Lighting in Windows couldn't be checked: " + e.Err.Error()
	}
	if e.Unset {
		return "Dynamic Lighting in Windows may be on, it isn't set"
	}
	if e.Windows {
		return "Dynamic Lighting in Windows is on"
	}
	if e.Err != nil {
		return "the running programs couldn't be listed: " + e.Err.Error()
	}
	return "running: " + strings.Join(e.Programs, ", ")
}

func (e *BlockedError) Unwrap() error { return e.Err }

func guardFor(running func() ([]string, error), makers []Program) func() error {
	return func() error {
		names, err := running()
		if err != nil {
			return &BlockedError{Err: err}
		}
		if found := programsIn(names, makers, generalPrograms); len(found) > 0 {
			return &BlockedError{Programs: found}
		}
		return nil
	}
}
