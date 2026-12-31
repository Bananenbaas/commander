// SPDX-License-Identifier: GPL-2.0-or-later

package update

import (
	"encoding/hex"
	"fmt"
	"strings"
)

const (
	ExeAsset  = "commander-windows-amd64.exe"
	SumsAsset = "SHA256SUMS.txt"
)

type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

type Release struct {
	Tag        string  `json:"tag_name"`
	Draft      bool    `json:"draft"`
	Prerelease bool    `json:"prerelease"`
	Page       string  `json:"html_url"`
	Assets     []Asset `json:"assets"`
}

func (r Release) Asset(name string) (Asset, bool) {
	for _, a := range r.Assets {
		if a.Name == name {
			return a, true
		}
	}
	return Asset{}, false
}

func Pick(current string, releases []Release) (rel Release, ok bool, err error) {
	cur, err := ParseVersion(current)
	if err != nil {
		return Release{}, false, err
	}
	var best Version
	for _, r := range releases {
		if r.Draft {
			continue
		}
		v, perr := ParseVersion(r.Tag)
		if perr != nil || v.Compare(cur) <= 0 {
			continue
		}
		if _, has := r.Asset(ExeAsset); !has {
			continue
		}
		if _, has := r.Asset(SumsAsset); !has {
			continue
		}
		if !ok || v.Compare(best) > 0 {
			rel, best, ok = r, v, true
		}
	}
	return rel, ok, nil
}

type listedSum struct{ digest, name string }

func readSums(sums []byte) []listedSum {
	var lines []listedSum
	for _, line := range strings.Split(string(sums), "\n") {
		digest, name, found := strings.Cut(strings.TrimRight(line, "\r"), " ")
		if found {
			lines = append(lines, listedSum{digest, strings.TrimPrefix(strings.TrimLeft(name, " "), "*")})
		}
	}
	return lines
}

func parseSum(digest, name string) (sum [32]byte, err error) {
	if len(digest) != 64 {
		return sum, fmt.Errorf("checksum line for %s is not 64 hex digits", name)
	}
	b, err := hex.DecodeString(digest)
	if err != nil {
		return sum, fmt.Errorf("checksum line for %s is not hex: %w", name, err)
	}
	return [32]byte(b), nil
}

func SumFor(sums []byte, name string) ([32]byte, error) {
	for _, line := range readSums(sums) {
		if line.name == name {
			return parseSum(line.digest, name)
		}
	}
	return [32]byte{}, fmt.Errorf("no checksum for %s in %s", name, SumsAsset)
}
