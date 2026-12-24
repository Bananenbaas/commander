// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
	"errors"
	"fmt"
	"strings"
)

type profileError struct {
	profile int
	err     error
}

func (e *profileError) Error() string { return fmt.Sprintf("profile %d: %v", e.profile, e.err) }

func (e *profileError) Unwrap() error { return e.err }

func profileErr[P ~byte | ~int](p P, err error) error {
	return &profileError{profile: int(p), err: err}
}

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
