// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import "testing"

// The fake keyboard for the tests of package apply_test, which may import
// packages that import apply.

// NewFake returns the fake keyboard of the tests.
func NewFake(t *testing.T) Keyboard { return newFake(t) }

// FakeNames returns the five profile names the fake keyboard holds.
func FakeNames(kb Keyboard) [5]string { return names(kb.(*fakeKB)) }
