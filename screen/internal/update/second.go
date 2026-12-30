// SPDX-License-Identifier: GPL-2.0-or-later

package update

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
)

const (
	MaxSecondSize = 16 << 20

	secondPrefix     = "commander-devices-"
	secondSuffix     = ".exe"
	maxSecondVersion = 64
)

type Second struct {
	Name string
	Sum  [sha256.Size]byte
}

func parseSecondName(name string) (v Version, ok bool) {
	rest, isOurs := strings.CutPrefix(name, secondPrefix)
	version, isProgram := strings.CutSuffix(rest, secondSuffix)
	if !isOurs || !isProgram || len(version) > maxSecondVersion || version != strings.ToLower(version) {
		return Version{}, false
	}
	v, err := ParseVersion("v" + version)
	return v, err == nil
}

func IsSecondName(name string) bool {
	_, ok := parseSecondName(name)
	return ok
}

func isSecondOf(name, tag string) bool {
	v, ok := parseSecondName(name)
	release, err := ParseVersion(tag)
	return ok && err == nil && v.Compare(release) <= 0
}

func newSecond(name, digest, tag string) (Second, error) {
	if !isSecondOf(name, tag) {
		return Second{}, fmt.Errorf("%q is no name for a file in the release %q", name, tag)
	}
	sum, err := parseSum(digest, name)
	if err != nil {
		return Second{}, err
	}
	return Second{name, sum}, nil
}

func ParseSecond(built, tag string) (Second, error) {
	version, digest, _ := strings.Cut(built, ":")
	return newSecond(secondPrefix+version+secondSuffix, digest, tag)
}

func PickSecond(sums []byte, tag string) (Second, error) {
	var found []listedSum
	for _, line := range readSums(sums) {
		if name := strings.ToLower(line.name); strings.HasPrefix(name, secondPrefix) && strings.HasSuffix(name, secondSuffix) {
			found = append(found, line)
		}
	}
	if len(found) != 1 {
		return Second{}, fmt.Errorf("%s has %d lines for %s*%s, and not one", SumsAsset, len(found), secondPrefix, secondSuffix)
	}
	return newSecond(found[0].name, found[0].digest, tag)
}

func (c *Client) DownloadSecond(ctx context.Context, tag string, s Second, dst string) error {
	addr := assetPrefix + tag + "/" + s.Name
	if !isSecondOf(s.Name, tag) || !c.checkAsset(addr) {
		return fmt.Errorf("there is no address for %q in the release %q", s.Name, tag)
	}
	return c.save(ctx, wanted{addr, s.Name, s.Sum, MaxSecondSize}, dst)
}
