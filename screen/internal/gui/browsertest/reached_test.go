// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode/utf16"

	"github.com/Bananenbaas/commander/screen/internal/gui"
)

type span struct{ from, to int }

type function struct {
	name string
	ran  bool
}

type reached struct {
	mu    sync.Mutex
	files map[string]map[span]function
}

func (p *page) watchReached() {
	p.t.Helper()
	p.do("Profiler.enable", object{})
	p.do("Profiler.startPreciseCoverage", object{"callCount": true, "detailed": false})
}

func (p *page) takeReached() {
	p.t.Helper()
	var got struct {
		Result []struct {
			URL       string
			Functions []struct {
				FunctionName string
				Ranges       []struct{ StartOffset, EndOffset, Count int }
			}
		}
	}
	if err := p.pipe.call(p.session, "Profiler.takePreciseCoverage", object{}, &got); err != nil {
		p.t.Fatal(err)
	}
	r := p.track.of.reached
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, script := range got.Result {
		file, ours := strings.CutPrefix(script.URL, gui.AppOrigin+"/")
		if !ours {
			continue
		}
		if r.files[file] == nil {
			r.files[file] = map[span]function{}
		}
		for _, f := range script.Functions {
			at := span{f.Ranges[0].StartOffset, f.Ranges[0].EndOffset}
			r.files[file][at] = function{f.FunctionName, r.files[file][at].ran || f.Ranges[0].Count > 0}
		}
	}
}

func (r *reached) missing(from web) (list []string, missed, all int, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, file := range slices.Sorted(maps.Keys(r.files)) {
		status, _, body := from.resource(gui.AppOrigin + "/" + file)
		if status != 200 {
			return nil, 0, 0, fmt.Errorf("%s ran, but is not in the web folder", file)
		}
		units := utf16.Encode([]rune(string(body)))
		functions := r.files[file]
		all += len(functions)
		var names []string
		for _, at := range slices.SortedFunc(maps.Keys(functions), func(a, b span) int { return cmp.Compare(a.from, b.from) }) {
			if functions[at].ran {
				continue
			}
			if at.from > len(units) {
				return nil, 0, 0, fmt.Errorf("%s ran with more text than it has", file)
			}
			line := 1
			for _, u := range units[:at.from] {
				if u == '\n' {
					line++
				}
			}
			names = append(names, fmt.Sprintf("%d %s", line, cmp.Or(functions[at].name, "(no name)")))
		}
		if len(names) > 0 {
			list = append(list, fmt.Sprintf("%s: %s", file, strings.Join(names, ", ")))
		}
		missed += len(names)
	}
	return list, missed, all, nil
}

func TestFunctionsNotReachedAreListed(t *testing.T) {
	const script = "// \u00e9 \U0001F600\nfunction ran() {}\nfunction never() {\n  return [].map(function () {});\n}\nran();\n"
	version := working(t).with(map[string]func(string) string{"service.js": func(s string) string { return script + s }})
	c := newComparison(t, version, version)
	c.run(t, func(t *testing.T) { open(t, screen{}) })
	list, missed, all, err := c.reached.missing(version)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Join(list, "\n")
	if !strings.Contains(lines, "service.js: 3 never") || strings.Contains(lines, " ran,") || missed == 0 || missed >= all {
		t.Errorf("%d of %d functions were not reached:\n%s", missed, all, lines)
	}
}
