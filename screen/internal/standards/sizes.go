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
	out := dataMistakes(t)
	for _, f := range t.files {
		if !slices.Contains([]string{".go", ".js", ".css", ".html"}, f.ext()) {
			continue
		}
		if slices.Contains(t.data, f.rel) {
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
			out = append(out, longFunctions(f, f.functions())...)
		}
	}
	return out
}

func dataMistakes(t *tree) []Finding {
	var out []Finding
	for _, name := range t.data {
		i := slices.IndexFunc(t.files, func(f *file) bool { return f.rel == name })
		says, fix := "", "Take it off the data files in standards.toml."
		switch {
		case i < 0:
			says, fix = "is not there", "Correct the name in standards.toml, or take it off."
		case t.files[i].ext() != ".go" && t.files[i].ext() != ".js":
			says = "is no Go file or script"
		case len(t.files[i].functions()) > 0:
			says, fix = "has functions", "Move them to another file, or take it off the data files in standards.toml."
		default:
			continue
		}
		out = append(out, Finding{Rule: 3, Place: name, What: "data file", Number: 1, Always: true, Says: "it is listed as data and " + says, Fix: fix})
	}
	return out
}

func longFunctions(f *file, functions []function) []Finding {
	most, fix := goFuncLines, "Move a part of it to a function of its own."
	if f.ext() == ".js" {
		most, fix = scriptFuncLines, "Move a part of it out of the function; the functions inside it count too."
	}
	var out []Finding
	at := map[string]int{}
	for _, fn := range functions {
		found := Finding{
			Rule: 3, Place: f.rel, What: "function " + fn.name, Number: float64(fn.lines), Limit: float64(most), Step: sizeStep, At: fmt.Sprintf("%s:%d", f.rel, fn.line),
			Says: fmt.Sprintf("function %s has %d lines", fn.name, fn.lines), Fix: fix,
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
