// SPDX-License-Identifier: GPL-2.0-or-later

package startenv

import (
	"errors"
	"os"
)

var Names = []string{
	"WEBVIEW2_PIPE_FOR_SCRIPT_DEBUGGER",
	"WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS",
	"WEBVIEW2_RELEASE_CHANNEL_PREFERENCE",
	"WEBVIEW2_BROWSER_EXECUTABLE_FOLDER",
	"WEBVIEW2_USER_DATA_FOLDER",
}

type Value struct {
	Text string
	Set  bool
}

type Change struct {
	Name  string
	Text  string
	Unset bool
}

var lookup = os.LookupEnv

var start = record(Names, lookup)

func At(name string) (Value, bool) {
	v, ok := start[name]
	return v, ok
}

func Restore() error {
	var errs []error
	for _, c := range changes(Names, start, record(Names, lookup)) {
		if c.Unset {
			errs = append(errs, os.Unsetenv(c.Name))
		} else {
			errs = append(errs, os.Setenv(c.Name, c.Text))
		}
	}
	return errors.Join(errs...)
}

func record(names []string, look func(string) (string, bool)) map[string]Value {
	out := make(map[string]Value, len(names))
	for _, n := range names {
		t, ok := look(n)
		out[n] = Value{Text: t, Set: ok}
	}
	return out
}

func changes(names []string, before, now map[string]Value) []Change {
	var out []Change
	for _, n := range names {
		b, c := before[n], now[n]
		if b == c {
			continue
		}
		if !b.Set {
			out = append(out, Change{Name: n, Unset: true})
		} else {
			out = append(out, Change{Name: n, Text: b.Text})
		}
	}
	return out
}
