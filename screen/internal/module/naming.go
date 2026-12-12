// SPDX-License-Identifier: GPL-2.0-or-later

package module

// How a text names a device (docs/UI-TEXT.md, "A device's name in a
// text"). The product's name keeps its article: "The KB7 isn't
// responding.", "Saved to the KB7.", "the KB7's screen". A name the user
// gave stands bare, exactly as typed: "My board isn't responding.", "Saved
// to My board.", "My board's screen". Every text that names a device takes
// the name from here, so the rule lives in one place; the window has the
// same functions in app.js.

// DeviceName is a device's name as a text needs it: the name, and whether
// the user gave it (Registry.Renamed). Its zero value names nothing.
type DeviceName struct {
	Name  string // "KB7", or the name the user gave it
	Given bool   // the user gave the name; it stands without "the"
}

// Bare is the name alone, for a heading or a label without an article:
// "KB7", "KB7 not responding", "My board not responding".
func (n DeviceName) Bare() string {
	return n.Name
}

// InSentence is the name inside a sentence: "the KB7", "My board".
func (n DeviceName) InSentence() string {
	if n.Given {
		return n.Name
	}
	return "the " + n.Name
}

// AtStart is the name at the start of a sentence: "The KB7", "My board".
// A given name keeps its case.
func (n DeviceName) AtStart() string {
	if n.Given {
		return n.Name
	}
	return "The " + n.Name
}

// Possessive is the name owning something inside a sentence: "the KB7's",
// "My board's". It is always "'s", also after an s ("Keys's"), as for
// any singular name.
func (n DeviceName) Possessive() string {
	return n.InSentence() + "'s"
}

// PossessiveAtStart is Possessive at the start of a sentence: "The KB7's",
// "My board's".
func (n DeviceName) PossessiveAtStart() string {
	return n.AtStart() + "'s"
}

// DeviceName is module id's device as texts name it: the name the user
// gave it, else the product's. A module not built in has the zero value.
// Both are read under one hold of the lock, so a rename at the same time
// never gives a name with the wrong Given.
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
