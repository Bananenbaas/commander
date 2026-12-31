// SPDX-License-Identifier: GPL-2.0-or-later

package deviceupdate

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

const sample = `{"Software":[{"Driver":[[
 {"name":"Keyboard","version":"0.0.0.9","release":"2026-10-10","releasetextnotes":[{"Text":["- Earlier.<br />- Twice."]}]},
 {"name":"Headset","version":"0.0.0.31"},
 {"name":"Keyboard","version":"0.0.0.26","release":"2026-11-26","releasetextnotes":[{"Text":["- <b>One</b> &amp; two.<BR/>- Twice.\n- &lt;literal&gt;"]}]}
]]}]}`

func TestList(t *testing.T) {
	entries, err := parse([]byte(sample), "Keyboard")
	if err != nil || len(entries) != 2 {
		t.Fatalf("entries %v, %v", entries, err)
	}
	h := History{Release: 0x0141, Entries: entries}
	got := h.notice(Source{Installed: map[uint16]string{0x0141: "0.0.0.8"}})
	if got.Firmware != "1.41" || got.Date != "November 26, 2026" || !slices.Equal(got.Changes, []string{"One & two.", "Twice.", "<literal>", "Earlier."}) {
		t.Fatal(got)
	}
	for _, bad := range []string{"", "{}", "null", sample + "{}", strings.Repeat(" ", maxAnswer) + sample,
		strings.ReplaceAll(sample, "Keyboard", "Mouse"), strings.ReplaceAll(sample, "2026-11-26", "2026-11-31"),
		strings.ReplaceAll(sample, "0.0.0.26", "0.0.0.-26"), strings.ReplaceAll(sample, "Text", "Other")} {
		if _, err := parse([]byte(bad), "Keyboard"); err == nil {
			t.Errorf("accepted a broken answer of %d bytes", len(bad))
		}
	}
}

func TestAnUpdateWithoutNotesCounts(t *testing.T) {
	list := `{"Software":[{"Driver":[[{"name":"Keyboard","release":"2026-11-26","version":"0.0.0.27","releasetextnotes":[]},{"name":"Keyboard","release":"2026-11-20","version":"0.0.0.26","releasetextnotes":[{"Text":["- One."]}]}]]}]}`
	entries, err := parse([]byte(list), "Keyboard")
	if err != nil || len(entries) != 2 {
		t.Fatalf("entries %v, %v", entries, err)
	}
	h := History{Release: 0x0141}
	source := Source{Installed: map[uint16]string{0x0139: "0.0.0.25", 0x0141: "0.0.0.26"}}
	h.accept(source, entries)
	if got := h.notice(source); got.Date != "November 26, 2026" || len(got.Changes) != 0 {
		t.Fatal(got)
	}
	h.accept(Source{Installed: map[uint16]string{0x0141: "0.0.0.26"}}, entries)
	if len(h.Entries) != 1 {
		t.Fatalf("kept %v", h.Entries)
	}
}

func TestNotesHaveLimits(t *testing.T) {
	text := strings.Repeat("w", 500)
	for _, letter := range "abcdefghijklmnop" {
		text += "<br>" + string(letter)
	}
	entries, err := parse([]byte(strings.Replace(sample, "Earlier.", text, 1)), "Keyboard")
	if err != nil {
		t.Fatal(err)
	}
	if got := entries[1].Lines; len(got) != 12 || len([]rune(got[0])) > 240 {
		t.Fatalf("%v", got)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestTheListIsFetchedByTheWayThatIsGiven(t *testing.T) {
	closed := errors.New("there is no internet here")
	asked := 0
	fetch := GetBy(roundTrip(func(*http.Request) (*http.Response, error) { asked++; return nil, closed }))
	_, err := fetch(t.Context(), "https://acpv.prod.turtlebeach.com/support/v3/details/en/450.json")
	if !errors.Is(err, closed) || asked != 1 {
		t.Errorf("%v, asked %d times", err, asked)
	}
}

func TestRequest(t *testing.T) {
	const address = "https://acpv.prod.turtlebeach.com/support/v3/details/en/450.json"
	for _, tc := range []struct {
		name, location, body string
		status               int
	}{
		{"other host", "https://elsewhere.example/", "", 302},
		{"query", "?id=1", "", 302},
		{"another file", "/install.exe", "", 302},
		{"server error", "", "", 500},
		{"too long", "", strings.Repeat("x", maxAnswer+1), 200},
		{"valid", "", sample, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			data, err := get(t.Context(), address, roundTrip(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.URL.String() != address || req.Method != "GET" || req.Header.Get("User-Agent") != "Commander" || len(req.Header) != 1 || req.Body != nil {
					t.Errorf("unexpected request %v", req.URL)
				}
				if calls > 1 {
					return nil, errors.New("followed redirect")
				}
				header := make(http.Header)
				if tc.location != "" {
					header.Set("Location", tc.location)
				}
				return &http.Response{StatusCode: tc.status, Header: header, Body: io.NopCloser(strings.NewReader(tc.body)), Request: req}, nil
			}))
			if calls != 1 || (err == nil) != (tc.name == "valid") || (err == nil && string(data) != sample) {
				t.Fatalf("requests %d, bytes %d, error %v", calls, len(data), err)
			}
		})
	}
}

func TestRedirect(t *testing.T) {
	for _, address := range []string{"http://acpv.prod.turtlebeach.com/", "https://another.example/", "https://acpv.prod.turtlebeach.com/?id=1", "https://me@acpv.prod.turtlebeach.com/"} {
		u, err := url.Parse(address)
		if err != nil || allowed(u) {
			t.Fatal(address)
		}
	}
}

func TestChecks(t *testing.T) {
	var saved History
	var calls, notifications int
	answer := sample
	source := Source{Name: "Keyboard", Address: "example", Installed: map[uint16]string{0x0139: "0.0.0.22", 0x0141: "0.0.0.25"}, Fetch: func(ctx context.Context, address string) ([]byte, error) {
		if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 15*time.Second || address != "example" {
			t.Fatal("request")
		}
		calls++
		return []byte(answer), nil
	}}
	restart := func() *Checker {
		c := New(source, saved)
		c.Changed = func() {}
		c.Save = func(h History) error { saved = h; return nil }
		c.Notify = func() { notifications++ }
		c.Logf = t.Logf
		return c
	}
	c := restart()
	now := time.Now()
	check := func(manual bool) {
		t.Helper()
		if err := c.Check(t.Context(), manual, now); err != nil {
			t.Fatal(err)
		}
	}
	check(false)
	if calls != 0 {
		t.Fatal("checked without a release")
	}
	if err := c.Check(t.Context(), true, now); err == nil || calls != 0 || saved.Checked != 0 {
		t.Fatal("a check without a release", err, calls)
	}
	c.Seen(0x0139)
	check(false)
	c = restart()
	check(false)
	if calls != 1 || notifications != 1 || c.Status().Date == "" {
		t.Fatal(calls, notifications, c.Status())
	}
	c.Seen(0x0141)
	if c.Status().Firmware != "1.41" {
		t.Fatal(c.Status())
	}
	if err := c.Hide("November 25, 2026"); err == nil {
		t.Fatal("hid another update than the one shown")
	}
	if err := c.Hide(c.Status().Date); err != nil {
		t.Fatal(err)
	}
	c = restart()
	if c.Status().Date != "" {
		t.Fatal("hidden update returned")
	}
	answer = strings.Replace(sample, "0.0.0.26", "0.0.0.27", 1)
	check(true)
	if c.Status().Date == "" || notifications != 1 {
		t.Fatal("manual check", c.Status(), notifications)
	}
	now = now.Add(24 * time.Hour)
	check(false)
	now = now.Add(24 * time.Hour)
	check(false)
	if notifications != 2 {
		t.Fatal(notifications)
	}
	c.Seen(0x0150)
	if c.Status().Date != "" {
		t.Fatal("offered an update to an unknown release")
	}
	before := calls
	check(false)
	if calls != before+1 {
		t.Fatal("an unknown release waits for the next day")
	}
	c = restart()
	if c.Status().Date != "" {
		t.Fatal("first check for this release")
	}
	answer = strings.Replace(sample, "0.0.0.26", "0.0.0.28", 1)
	check(true)
	if c.Status().Date == "" {
		t.Fatal("newer update missing")
	}
	c.Seen(0x0151)
	check(true)
	if c.Status().Date != "" {
		t.Fatal("reused a learned version for another release")
	}
	c.Seen(0x0150)
	if c.Status().Date == "" {
		t.Fatal("lost the learned version")
	}
}

func TestInvalidCheckKeepsTheOffer(t *testing.T) {
	h := History{Release: 0x0141, Entries: []Entry{{Version: "0.0.0.26", Date: "2026-11-26", Lines: []string{"New."}}}}
	c := New(Source{Name: "Keyboard", Installed: map[uint16]string{0x0141: "0.0.0.25"}, Fetch: func(context.Context, string) ([]byte, error) { return []byte("{}"), nil }}, h)
	c.Changed = func() {}
	c.Save = func(saved History) error { h = saved; return nil }
	c.Logf = t.Logf
	now := time.Now()
	if err := c.Check(t.Context(), true, now); err == nil || c.Status().Date == "" {
		t.Fatal(err, h)
	}
	if next := time.UnixMilli(h.Checked).Add(checkEvery).Sub(now).Round(time.Minute); next != retryAfter {
		t.Fatalf("the next check comes after %v", next)
	}
}

func TestScheduleWakesWhenEnabled(t *testing.T) {
	var enabled, used bool
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var saved History
	var calls int
	c := New(Source{Name: "Keyboard", Fetch: func(ctx context.Context, _ string) ([]byte, error) {
		calls++
		return []byte(sample), nil
	}}, History{Release: 0x0142})
	c.Save = func(h History) error { saved = h; return nil }
	c.Changed = func() {}
	c.Logf = t.Logf
	c.Enabled = func() (bool, error) {
		if !enabled {
			enabled = true
			c.Wake()
			return false, nil
		}
		return true, nil
	}
	gate := func() bool {
		if !used {
			used = true
			c.Wake()
			return false
		}
		if saved.Checked != 0 {
			cancel()
		}
		return true
	}
	c.Changed = func() {
		if !c.Status().Checking {
			c.Wake()
		}
	}
	c.Wake()
	c.Schedule(ctx, time.Hour, gate)
	if calls != 1 || !enabled || !used || saved.Checked == 0 {
		t.Fatal(calls, saved)
	}
}

func TestBusyAndStop(t *testing.T) {
	started := make(chan struct{})
	c := New(Source{Fetch: func(ctx context.Context, _ string) ([]byte, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}}, History{Release: 0x0141})
	c.Changed = func() {}
	c.Logf = t.Logf
	c.Save = func(History) error { return nil }
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- c.Check(ctx, true, time.Now()) }()
	<-started
	if !c.Status().Checking || c.Check(ctx, true, time.Now()) == nil {
		t.Fatal("two checks at once")
	}
	cancel()
	if err := <-done; err == nil || c.Status().Checking {
		t.Fatal("check was not canceled")
	}
}
