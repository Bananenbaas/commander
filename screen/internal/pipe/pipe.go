// SPDX-License-Identifier: GPL-2.0-or-later

package pipe

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

const randomLen = 32

var ErrClosed = errors.New("pipe: listener closed")

var ErrNotOurs = errors.New("pipe: the pipe belongs to another user")

func Name() (string, error) {
	sid, err := userSID()
	if err != nil {
		return "", err
	}
	return `\\.\pipe\Commander-` + sid, nil
}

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
