// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// TestLogSettingsRoundTrip: "Log detail", "Maximum log size" and "No
// limit" are the defaults without the calls to read them, go to Commander
// as chosen and come back; a value outside the range is refused before
// anything is saved; the counter is in whole MB.
func TestLogSettingsRoundTrip(t *testing.T) {
	f := &fake{theme: "light"}
	s := newService(t, f.deps(writeFolder(t)))
	m := call(t, s, "settings", "")
	if m["logDetail"] != "normal" || m["logLimitMB"] != float64(4) || m["logNoLimit"] != false || m["logUsedMB"] != float64(0) {
		t.Fatalf("without the settings: %v", m)
	}
	for _, args := range []string{`{"logDetail":"detailed"}`, `{"logLimitMB":8}`, `{"logNoLimit":true}`} {
		if _, err := s.Handle(context.Background(), "saveSettings", json.RawMessage(args)); err == nil {
			t.Errorf("%s was saved without a way to save it", args)
		}
	}

	detail, limit, none := "normal", 4, false
	var size int64 = 3<<20 + 1<<19 // 3.5 MB: 4
	d := f.deps(writeFolder(t))
	d.LogDetail = func() (string, error) { return detail, nil }
	d.SetLogDetail = func(v string) error { detail = v; f.sets = append(f.sets, "logDetail"); return nil }
	d.LogLimit = func() (int, bool, error) { return limit, none, nil }
	d.SetLogLimit = func(mb int) error { limit = mb; f.sets = append(f.sets, "logLimit"); return nil }
	d.SetLogNoLimit = func(v bool) error { none = v; f.sets = append(f.sets, "logNoLimit"); return nil }
	d.LogsSize = func() int64 { return size }
	s = newService(t, d)
	if m := call(t, s, "settings", ""); m["logUsedMB"] != float64(4) {
		t.Fatalf("3.5 MB used reads as %v", m["logUsedMB"])
	}
	m = call(t, s, "saveSettings", `{"logDetail":"detailed"}`)
	if detail != "detailed" || m["logDetail"] != "detailed" || len(f.sets) != 1 {
		t.Fatalf("saved %q, answered %v, sets %v", detail, m["logDetail"], f.sets)
	}
	size = 1<<20 - 1
	m = call(t, s, "saveSettings", `{"logLimitMB":2}`)
	if limit != 2 || m["logLimitMB"] != float64(2) || m["logUsedMB"] != float64(0) {
		t.Fatalf("limit %d, answered %v", limit, m)
	}
	m = call(t, s, "saveSettings", `{"logNoLimit":true}`)
	if !none || m["logNoLimit"] != true || m["logLimitMB"] != float64(2) {
		t.Fatalf("No limit: %v %v", none, m)
	}
	for _, bad := range []string{`{"logDetail":"verbose"}`, `{"logLimitMB":1}`, `{"logLimitMB":129}`, `{"theme":"dark","logLimitMB":0}`} {
		_, err := s.Handle(context.Background(), "saveSettings", json.RawMessage(bad))
		if err == nil || !strings.Contains(err.Error(), "saveSettings") {
			t.Errorf("%s: %v", bad, err)
		}
	}
	if detail != "detailed" || limit != 2 || f.theme != "light" || len(f.sets) != 3 {
		t.Fatalf("something changed: %q %d %q %v", detail, limit, f.theme, f.sets)
	}
	// A level Commander does not know reads as Normal.
	detail = "everything"
	if m := call(t, s, "settings", ""); m["logDetail"] != "normal" {
		t.Fatalf("an unknown level: %v", m["logDetail"])
	}
}
