// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
	"errors"
	"fmt"
	"strings"
)

// profileError is an error of the work on one profile. Its text counts the
// profile from 0, as kb7screen's --profile does: "profile 2: ...".
// ForUser counts it from 1, as the window and the tray do.
type profileError struct {
	profile int
	err     error
}

func (e *profileError) Error() string { return fmt.Sprintf("profile %d: %v", e.profile, e.err) }

func (e *profileError) Unwrap() error { return e.err }

// profileErr names profile p (0 to 4) in err.
func profileErr[P ~byte | ~int](p P, err error) error {
	return &profileError{profile: int(p), err: err}
}

// ForUser returns the text of err with every profile that apply names in
// it counted from 1 to 5, as the user sees the profiles; the rest of the
// text is err.Error() unchanged. kb7screen prints err.Error(), with the
// profiles counted from 0 like its --profile.
func ForUser(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	var pe *profileError
	if errors.As(err, &pe) {
		user := fmt.Sprintf("profile %d: %s", pe.profile+1, ForUser(pe.err))
		msg = strings.Replace(msg, pe.Error(), user, 1)
	}
	return msg
}
