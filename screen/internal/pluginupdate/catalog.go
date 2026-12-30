// SPDX-License-Identifier: GPL-2.0-or-later

package pluginupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/update"
)

const ListURL = "https://raw.githubusercontent.com/Bananenbaas/commander-plugins/main/plugins.json"
const maxList = 1 << 20

type Source func(context.Context, string) (io.ReadCloser, error)

type Release struct {
	Version string   `json:"version"`
	Minimum string   `json:"min_commander"`
	Date    string   `json:"date"`
	Zip     string   `json:"zip"`
	Size    int64    `json:"size"`
	SHA256  string   `json:"sha256"`
	Changes []string `json:"changes"`
}

type Plugin struct {
	ID          string
	Name        string
	Repo        string
	Description string
	Releases    []json.RawMessage
}

type Catalog struct {
	Stamp   string
	Checked time.Time
	Entries map[string]Entry
}

type Entry struct {
	Name, Description string
	Repo              string
	Releases          []Release
}

var repository = regexp.MustCompile(`^https://github\.com/[a-zA-Z0-9][a-zA-Z0-9-]*/[a-zA-Z0-9_.-]+$`)
var asset = regexp.MustCompile(`^[a-zA-Z0-9_.-]+\.zip$`)

func (r *Release) valid() bool {
	_, err := update.ParseVersion(r.Version)
	_, minErr := update.ParseVersion(r.Minimum)
	_, dateErr := time.Parse(time.DateOnly, r.Date)
	sum, sumErr := hex.DecodeString(r.SHA256)
	if err != nil || minErr != nil || dateErr != nil || sumErr != nil || len(sum) != 32 || r.Size <= 0 || r.Size > update.MaxSize || !asset.MatchString(r.Zip) || !validName(r.Zip) {
		return false
	}
	if len(r.Changes) > 12 {
		r.Changes = r.Changes[:12]
	}
	for i, s := range r.Changes {
		r.Changes[i] = displayText(s, 240)
	}
	return true
}

func displayText(s string, limit int) string {
	line := []rune(strings.Map(func(c rune) rune {
		if unicode.IsControl(c) || unicode.Is(unicode.Cf, c) || c == '\u2028' || c == '\u2029' {
			return -1
		}
		return c
	}, s))
	return string(line[:min(len(line), limit)])
}

func Parse(data []byte, logf func(string, ...any)) (map[string]Entry, error) {
	var rows []json.RawMessage
	if len(data) > maxList || !utf8.Valid(data) || json.Unmarshal(data, &rows) != nil || rows == nil {
		return nil, errors.New("invalid plugin list")
	}
	entries := map[string]Entry{}
	for i, row := range rows {
		var p Plugin
		if json.Unmarshal(row, &p) != nil || !action.ValidID(p.ID) || !validName(p.ID) || strings.TrimSpace(p.Name) == "" || !repository.MatchString(p.Repo) || !validName(p.Repo[strings.LastIndex(p.Repo, "/")+1:]) || entries[p.ID].Repo != "" {
			logf("plugin list: skipping invalid plugin at position %d", i+1)
			continue
		}
		e := Entry{Repo: p.Repo, Name: displayText(p.Name, 64), Description: displayText(p.Description, 200)}
		if strings.TrimSpace(e.Name) == "" {
			e.Name = p.ID
		}
		seen := map[string]bool{}
		for j, b := range p.Releases {
			var r Release
			if json.Unmarshal(b, &r) != nil || !r.valid() || seen[r.Version] {
				logf("plugin %s: skipping invalid release at position %d", p.ID, j+1)
				continue
			}
			seen[r.Version] = true
			e.Releases = append(e.Releases, r)
		}
		entries[p.ID] = e
	}
	return entries, nil
}

func Newer(a, b string) bool {
	x, err := update.ParseVersion(a)
	y, otherErr := update.ParseVersion(b)
	return err == nil && otherErr == nil && x.Compare(y) > 0
}

func (e Entry) Choose(installed, commander string) (Release, bool) {
	old, _ := update.ParseVersion(installed)
	current, err := update.ParseVersion(commander)
	needs := false
	best := Release{}
	var newest update.Version
	for _, r := range e.Releases {
		v, _ := update.ParseVersion(r.Version)
		if installed != "" && v.Compare(old) <= 0 {
			continue
		}
		minimum, _ := update.ParseVersion(r.Minimum)
		if err != nil || minimum.Compare(current) > 0 {
			needs = true
			continue
		}
		if best.Version == "" || v.Compare(newest) > 0 {
			best, newest = r, v
		}
	}
	return best, needs && best.Version == ""
}

func Installed(dir, id string) string {
	version, _ := ReadRelease(dir, id)
	return version
}

func ReadRelease(dir, id string) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	const name = "plugin-release.json"
	info, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > maxList {
		return "", nil
	}
	data, err := root.ReadFile(name)
	if err != nil {
		return "", err
	}
	var record struct{ ID, Version string }
	if json.Unmarshal(data, &record) != nil || record.ID != id {
		return "", nil
	}
	if _, err := update.ParseVersion(record.Version); err != nil {
		return "", nil
	}
	return record.Version, nil
}

func (s Store) Check(ctx context.Context) (Catalog, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	body, err := s.Source(ctx, ListURL)
	if err != nil {
		return Catalog{}, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, maxList+1))
	if err != nil {
		return Catalog{}, err
	}
	return s.catalog(data, s.Now(), true)
}

func (s Store) catalog(data []byte, at time.Time, save bool) (Catalog, error) {
	entries, err := Parse(data, s.Logf)
	if err != nil {
		return Catalog{}, err
	}
	if save {
		b, err := json.Marshal(cache{at, data})
		if err != nil {
			return Catalog{}, err
		}
		if err = s.write("list.json", b); err != nil {
			s.Logf("plugin list: not saved, so Commander has it only until it ends: %v", err)
		}
	}
	return Catalog{Checked: at, Entries: entries, Stamp: fmt.Sprintf("%x", sha256.Sum256(data))}, nil
}

type cache struct {
	Checked time.Time
	List    []byte
}

func (s Store) Cached() Catalog {
	var c cache
	if err := s.read("list.json", &c); err == nil {
		if out, err := s.catalog(c.List, c.Checked, false); err == nil {
			return out
		}
	}
	return Catalog{}
}
