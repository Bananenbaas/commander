// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import (
	"fmt"
	"slices"
)

const (
	fileLines       = 600
	testLines       = 1000
	goFuncLines     = 100
	scriptFuncLines = 300
	sizeStep        = 50
	smallFix        = 10
)

func checkSizes(t *tree) []Finding {
	var out []Finding
	for _, f := range t.files {
		if !slices.Contains([]string{".go", ".js", ".css", ".html"}, f.ext()) {
			continue
		}
		functions := f.functions()
		if slices.Contains(t.data, f.rel) {
			if len(functions) > 0 {
				out = append(out, Finding{
					Rule: 3, Place: f.rel, What: "functions in a data file", Number: float64(len(functions)),
					Says: "it is listed as data and has functions", Fix: "Move them to another file, or take it off the data files in standards.toml.",
				})
			}
			continue
		}
		most := fileLines
		if f.isTest() {
			most = testLines
		}
		n := f.lines()
		out = append(out, Finding{
			Rule: 3, Place: f.rel, What: "lines", Number: float64(n), Limit: float64(most), Step: sizeStep,
			Says: fmt.Sprintf("%d lines without comments", n), Fix: "Move one subject to a file of its own.",
		})
		if !f.isTest() {
			out = append(out, longFunctions(f, functions)...)
		}
	}
	return out
}

func longFunctions(f *file, functions []function) []Finding {
	most := goFuncLines
	if f.ext() == ".js" {
		most = scriptFuncLines
	}
	var out []Finding
	at := map[string]int{}
	for _, fn := range functions {
		found := Finding{
			Rule: 3, Place: f.rel, What: "function " + fn.name, Number: float64(fn.lines), Limit: float64(most), Step: sizeStep, At: fmt.Sprintf("%s:%d", f.rel, fn.line),
			Says: fmt.Sprintf("function %s has %d lines", fn.name, fn.lines), Fix: "Move a part of it to a function of its own.",
		}
		if i, twice := at[fn.name]; !twice {
			at[fn.name] = len(out)
			out = append(out, found)
		} else if out[i].Number < found.Number {
			out[i] = found
		}
	}
	return out
}
