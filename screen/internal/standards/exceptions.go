// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import (
	"bytes"
	"cmp"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

type Finding struct {
	Rule   int
	Place  string
	What   string
	Number float64
	Limit  float64
	Step   float64
	At     string
	Times  bool
	Says   string
	Fix    string
}

type Exception struct {
	Rule   int     `toml:"rule"`
	Place  string  `toml:"place"`
	What   string  `toml:"what"`
	Number float64 `toml:"number"`
	Reason string  `toml:"reason"`
	Date   string  `toml:"date"`
}

type Data struct {
	File   string `toml:"file"`
	Reason string `toml:"reason"`
	Date   string `toml:"date"`
}

type List struct {
	Data       []Data      `toml:"data"`
	Exceptions []Exception `toml:"exception"`
}

type key struct {
	rule        int
	place, what string
}

func (f Finding) key() key   { return key{f.Rule, f.Place, f.What} }
func (e Exception) key() key { return key{e.Rule, e.Place, e.What} }

func (f Finding) entry() float64 {
	if f.Step == 0 {
		return f.Number
	}
	return math.Ceil((f.Number+smallFix)/f.Step) * f.Step
}

func number(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }

func byKey(entries []Exception) map[key]Exception {
	m := make(map[key]Exception, len(entries))
	for _, e := range entries {
		m[e.key()] = e
	}
	return m
}

func sorted(entries []Exception) []Exception {
	return slices.SortedFunc(slices.Values(entries), func(a, b Exception) int {
		return cmp.Or(cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Place, b.Place), cmp.Compare(a.What, b.What))
	})
}

func sameEntries(a, b []Exception) bool { return slices.Equal(sorted(a), sorted(b)) }

func worse(entries []Exception, findings []Finding) []string {
	allowed := byKey(entries)
	var out []string
	for _, f := range findings {
		if f.Number <= f.Limit {
			continue
		}
		e, listed := allowed[f.key()]
		if listed && f.Number <= e.Number {
			continue
		}
		most, place := "", f.Place
		if f.Times && f.Number > 1 {
			most = " " + number(f.Number) + " times"
		}
		if f.At != "" && (!listed || !f.Times) {
			place = f.At
		}
		if listed {
			most += ", and its entry in standards.toml allows " + number(e.Number)
		} else if f.Limit > 0 {
			most += ", and " + number(f.Limit) + " is the most"
		}
		out = append(out, fmt.Sprintf("%s: %s%s (rule %d). %s", place, f.Says, most, f.Rule, f.Fix))
	}
	return out
}

func tighten(entries []Exception, findings []Finding) []Exception {
	found := map[key]Finding{}
	for _, f := range findings {
		found[f.key()] = f
	}
	var out []Exception
	for _, e := range entries {
		f, ok := found[e.key()]
		if !ok || f.Number <= f.Limit {
			continue
		}
		e.Number = min(e.Number, f.entry())
		out = append(out, e)
	}
	return sorted(out)
}

func take(entries []Exception, findings []Finding, reason, date string) []Exception {
	out := tighten(entries, findings)
	listed := byKey(out)
	for _, f := range findings {
		e, ok := listed[f.key()]
		if f.Number <= f.Limit || ok && f.Number <= e.Number {
			continue
		}
		listed[f.key()] = Exception{Rule: f.Rule, Place: f.Place, What: f.What, Number: f.entry(), Reason: reason, Date: date}
	}
	out = out[:0]
	for _, e := range listed {
		out = append(out, e)
	}
	return sorted(out)
}

func changes(before, now []Exception) []string {
	old := byKey(before)
	var out []string
	for _, e := range now {
		was, listed := old[e.key()]
		if listed && e.Number <= was.Number {
			continue
		}
		how := "new, " + number(e.Number)
		if listed {
			how = "raised from " + number(was.Number) + " to " + number(e.Number)
		}
		out = append(out, fmt.Sprintf("%s: rule %d, %s, %s (%s: %s)", how, e.Rule, e.Place, e.What, e.Date, e.Reason))
	}
	return out
}

func isDate(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

func (l List) problems() []string {
	var out []string
	seen := map[key]bool{}
	for _, e := range l.Exceptions {
		name := fmt.Sprintf("standards.toml: the exception of rule %d for %q, %q", e.Rule, e.Place, e.What)
		for problem, is := range map[string]bool{
			"has no place; name the file or package":              strings.TrimSpace(e.Place) == "",
			"has no reason; write why it stands":                  strings.TrimSpace(e.Reason) == "",
			"has no date; write it as 2026-12-24":                 !isDate(e.Date),
			"has no number above 0; take it off":                  e.Number <= 0,
			"stands twice; take one off":                          seen[e.key()],
			fmt.Sprintf("is wrong: rule %d has no check", e.Rule): !hasCheck(e.Rule),
		} {
			if is {
				out = append(out, name+" "+problem)
			}
		}
		seen[e.key()] = true
	}
	for _, d := range l.Data {
		if strings.TrimSpace(d.Reason) == "" || !isDate(d.Date) {
			out = append(out, fmt.Sprintf("standards.toml: the data file %s has no reason or no date; write both", d.File))
		}
	}
	slices.Sort(out)
	return out
}

func parseList(text string) (List, error) {
	var l List
	meta, err := toml.Decode(text, &l)
	if err != nil {
		return List{}, fmt.Errorf("standards.toml: %w", err)
	}
	if u := meta.Undecoded(); len(u) > 0 {
		return List{}, fmt.Errorf("standards.toml: %v is no key of the list; correct it", u)
	}
	return l, nil
}

func loadList(path string) (List, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return List{}, err
	}
	return parseList(string(b))
}

func (l List) save(path string) error {
	b := bytes.NewBufferString(licenseTOML + "\n")
	for _, d := range l.Data {
		fmt.Fprintf(b, "\n[[data]]\nfile = %s\nreason = %s\ndate = %s\n", quoted(d.File), quoted(d.Reason), quoted(d.Date))
	}
	for _, e := range sorted(l.Exceptions) {
		fmt.Fprintf(b, "\n[[exception]]\nrule = %d\nplace = %s\nwhat = %s\nnumber = %s\nreason = %s\ndate = %s\n",
			e.Rule, quoted(e.Place), quoted(e.What), number(e.Number), quoted(e.Reason), quoted(e.Date))
	}
	out := b.Bytes()
	if old, err := os.ReadFile(path); err == nil && bytes.Contains(old, []byte("\r\n")) {
		out = bytes.ReplaceAll(out, []byte("\n"), []byte("\r\n"))
	}
	return os.WriteFile(path, out, 0o644)
}

func quoted(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", " ", "\r", " ").Replace(s) + `"`
}
