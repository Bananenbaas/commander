// SPDX-License-Identifier: GPL-2.0-or-later

// Package pipe is the named pipe between Commander and its window. Commander
// listens on it; the window process dials it. Only the signed-in user can
// open the pipe, and remote clients are rejected.
package pipe

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// randomLen is the number of hex digits NewName puts after the user's name.
const randomLen = 32

// ErrClosed is returned by Accept after the listener is closed.
var ErrClosed = errors.New("pipe: listener closed")

// ErrNotOurs is returned by Dial when the pipe is owned by another user.
var ErrNotOurs = errors.New("pipe: the pipe belongs to another user")

// Name is the pipe of the signed-in user: \\.\pipe\Commander-<SID>.
func Name() (string, error) {
	sid, err := userSID()
	if err != nil {
		return "", err
	}
	return `\\.\pipe\Commander-` + sid, nil
}

// NewName is a pipe of the signed-in user that no other account can foresee:
// Name, a hyphen and 32 random hex digits, new for each call. Commander
// listens on one of these and hands it to the window process it starts, so
// another account cannot take the name first.
func NewName() (string, error) {
	base, err := Name()
	if err != nil {
		return "", err
	}
	b := make([]byte, randomLen/2)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("pipe: make a name: %w", err)
	}
	return base + "-" + hex.EncodeToString(b), nil
}

// IsNewName reports whether name has the form NewName gives the signed-in
// user.
func IsNewName(name string) bool {
	base, err := Name()
	if err != nil {
		return false
	}
	rest, ok := strings.CutPrefix(name, base+"-")
	if !ok || len(rest) != randomLen {
		return false
	}
	for _, r := range rest {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}
