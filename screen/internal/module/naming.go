// SPDX-License-Identifier: GPL-2.0-or-later

package module

import (
	"unicode"
	"unicode/utf8"
)

func capitalFirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError || !unicode.IsLower(r) {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

type DeviceName struct {
	Name  string
	Given bool
}

func (n DeviceName) Bare() string {
	return n.Name
}

func (n DeviceName) InSentence() string {
	if n.Given {
		return n.Name
	}
	return "the " + n.Name
}

func (n DeviceName) AtStart() string {
	if n.Given {
		return capitalFirst(n.Name)
	}
	return "The " + n.Name
}

func (n DeviceName) Possessive() string {
	return n.InSentence() + "'s"
}

func (n DeviceName) PossessiveAtStart() string {
	return n.AtStart() + "'s"
}

func (r *Registry) DeviceName(id ID) DeviceName {
	m, ok := r.module(id)
	if !ok {
		return DeviceName{}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if n := r.set.Names[string(id)]; n != "" {
		return DeviceName{Name: n, Given: true}
	}
	return DeviceName{Name: m.Info().Name}
}
