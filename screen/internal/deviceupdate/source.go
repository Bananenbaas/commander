// SPDX-License-Identifier: GPL-2.0-or-later

package deviceupdate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const maxAnswer = 1 << 20

type Fetch func(context.Context, string) ([]byte, error)

func allowed(u *url.URL) bool {
	return u.Scheme == "https" && u.Host == "acpv.prod.turtlebeach.com" && u.User == nil && u.RawQuery == "" && !u.ForceQuery && u.Fragment == ""
}

func GetBy(way http.RoundTripper) Fetch {
	return func(ctx context.Context, address string) ([]byte, error) { return get(ctx, address, way) }
}

func get(ctx context.Context, address string, transport http.RoundTripper) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil || !allowed(req.URL) {
		return nil, errors.New("unexpected update address")
	}
	req.Header.Set("User-Agent", "Commander")
	client := http.Client{Transport: transport, Timeout: 15 * time.Second, CheckRedirect: func(next *http.Request, via []*http.Request) error {
		if len(via) > 3 || !allowed(next.URL) || next.URL.EscapedPath() != req.URL.EscapedPath() {
			return errors.New("unexpected redirect")
		}
		next.Header.Del("Referer")
		return nil
	}}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if len(data) > maxAnswer {
		return nil, errors.New("update list exceeds 1 MB")
	}
	return data, err
}

type driver struct {
	Name             string
	Release          string
	Version          string
	ReleaseTextNotes []struct{ Text []string }
}

type Entry struct {
	Version string
	Date    string
	Lines   []string
}

func parse(data []byte, name string) ([]Entry, error) {
	if len(data) > maxAnswer {
		return nil, errors.New("update list exceeds 1 MB")
	}
	var answer struct{ Software []struct{ Driver [][]driver } }
	if !utf8.Valid(data) || json.Unmarshal(data, &answer) != nil {
		return nil, errors.New("invalid update list")
	}
	var entries []Entry
	for _, software := range answer.Software {
		for _, group := range software.Driver {
			for _, d := range group {
				if d.Name != name {
					continue
				}
				e, err := entry(d)
				if err != nil {
					return nil, err
				}
				entries = append(entries, e)
			}
		}
	}
	if len(entries) == 0 {
		return nil, errors.New("no matching drivers")
	}
	if !slices.ContainsFunc(entries, func(e Entry) bool { return len(e.Lines) > 0 }) {
		return nil, errors.New("no release notes")
	}
	slices.SortStableFunc(entries, func(a, b Entry) int { return compare(b.Version, a.Version) })
	return entries, nil
}

func entry(d driver) (Entry, error) {
	if _, ok := numbers(d.Version); !ok || len(d.Version) > 43 {
		return Entry{}, errors.New("invalid driver version")
	}
	if _, err := time.Parse(time.DateOnly, d.Release); err != nil {
		return Entry{}, errors.New("invalid release date")
	}
	e := Entry{Version: d.Version, Date: d.Release}
	for _, notes := range d.ReleaseTextNotes {
		for _, text := range notes.Text {
			for _, line := range strings.Split(breaks.ReplaceAllString(text, "\n"), "\n") {
				e.Lines = add(e.Lines, clean(line))
				if len(e.Lines) == 12 {
					return e, nil
				}
			}
		}
	}
	return e, nil
}

var breaks = regexp.MustCompile("(?i)<br\\s*/?\\s*>")
var tags = regexp.MustCompile("<[^>]*>")

func clean(line string) string {
	text := html.UnescapeString(tags.ReplaceAllString(line, ""))
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, text)
	text = strings.TrimSpace(strings.TrimPrefix(strings.Join(strings.Fields(text), " "), "- "))
	if r := []rune(text); len(r) > 240 {
		return string(r[:239]) + "…"
	}
	return text
}

func add(lines []string, line string) []string {
	if line != "" && len(lines) < 12 && !slices.Contains(lines, line) {
		return append(lines, line)
	}
	return lines
}

func numbers(version string) ([4]uint32, bool) {
	var out [4]uint32
	parts := strings.Split(version, ".")
	if len(parts) != 4 {
		return out, false
	}
	for i, s := range parts {
		n, err := strconv.ParseUint(s, 10, 32)
		if err != nil {
			return out, false
		}
		out[i] = uint32(n)
	}
	return out, out != [4]uint32{}
}

func compare(a, b string) int {
	x, _ := numbers(a)
	y, _ := numbers(b)
	return slices.Compare(x[:], y[:])
}
