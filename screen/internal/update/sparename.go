// SPDX-License-Identifier: GPL-2.0-or-later

package update

import (
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
)

const (
	spareTries     = 1000
	firstSpareName = 2
	lastSpareName  = 65535
)

func SpareName(base string) (string, error) {
	for range spareTries {
		name := fmt.Sprintf("%s-%d", base, firstSpareName+rand.IntN(lastSpareName-firstSpareName+1))
		_, err := os.Lstat(name)
		if errors.Is(err, fs.ErrNotExist) {
			return name, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("every name like %s is taken", base)
}

func IsSpareName(name, base string) bool {
	rest, ok := strings.CutPrefix(name, base)
	if !ok || rest == "" {
		return ok
	}
	number, ok := strings.CutPrefix(rest, "-")
	_, err := strconv.ParseUint(number, 10, 16)
	return ok && err == nil
}
