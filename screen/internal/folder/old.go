// SPDX-License-Identifier: GPL-2.0-or-later

package folder

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

const OldProfiles = "games"

var oldMedia = map[string]string{
	"pictures": Pictures, "symbols": Symbols, "backgrounds": Backgrounds, "fonts": Fonts,
	"displaypad": Pictures,
}

var oldFolders = []string{OldProfiles, "kept", "kb7", "g703", "displaypad", "defaults"}

func NewMedia(rel string) string {
	clean := path.Clean(strings.ReplaceAll(rel, `\`, "/"))
	first, rest, ok := strings.Cut(clean, "/")
	if to, known := oldMedia[strings.ToLower(first)]; ok && known {
		return to + "/" + rest
	}
	return rel
}

func OldMedia(rel string) []string {
	var out []string
	for from, to := range oldMedia {
		if rest, ok := strings.CutPrefix(rel, to+"/"); ok {
			out = append(out, from+"/"+rest)
		}
	}
	slices.Sort(out)
	return out
}

func Find(dir, rel string) string {
	now := NewMedia(rel)
	for _, r := range []string{now, rel, strings.TrimPrefix(now, Media+"/")} {
		if fi, err := os.Stat(Path(dir, r)); err == nil && !fi.IsDir() {
			return Path(dir, r)
		}
	}
	return Path(dir, now)
}

func IsInside(rel string) bool {
	return filepath.IsLocal(filepath.FromSlash(strings.ReplaceAll(rel, `\`, "/")))
}

func IsOldPath(rel string) bool {
	clean := strings.ToLower(path.Clean(strings.ReplaceAll(rel, `\`, "/")))
	first, _, inside := strings.Cut(clean, "/")
	return clean == "profiles/settings.toml" || inside && slices.Contains(oldFolders, first)
}
