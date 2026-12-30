// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestWeighTellsFailedFromGone(t *testing.T) {
	absent := errors.New("not there")
	for name, c := range map[string]struct {
		err  error
		want RefusalKind
	}{
		"works":                {nil, NotRefused},
		"not there":            {fmt.Errorf("opening: %w", absent), NotRefused},
		"pulled out":           {fmt.Errorf("writing: %w", ErrDisconnected), NotRefused},
		"no answer":            {fmt.Errorf("reading: %w", ErrTimeout), NotRefused},
		"another failure":      {errors.New("access is denied"), Failed},
		"layout, just plugged": {(&Layout{Name: "Board", Absent: absent}).Refuse("a part is missing", nil), NotRefused},
	} {
		t.Run(name, func(t *testing.T) {
			var j Judge
			if got := j.Weigh(c.err, absent); got.Kind != c.want || j.Refusal() != got {
				t.Errorf("%+v, then %+v; want kind %d", got, j.Refusal(), c.want)
			}
			if got := j.Weigh(nil, absent); got != (Refusal{}) || j.Refusal() != got {
				t.Errorf("once it works: %+v", got)
			}
		})
	}
}

func TestWeighWaitsOnlyForTheFirstAnswer(t *testing.T) {
	absent := errors.New("not there")
	var j Judge
	check := func(err error, want RefusalKind) {
		t.Helper()
		got := j.Weigh(err, absent)
		if got.Kind != want || j.Refusal() != got {
			t.Errorf("after %v: got %+v, stored %+v, want kind %d", err, got, j.Refusal(), want)
		}
	}
	check(ErrTimeout, NotRefused)
	check(ErrTimeout, Silent)
	check(ErrTimeout, Silent)
	check(nil, NotRefused)
	check(ErrTimeout, Silent)
	check(absent, NotRefused)
	check(ErrTimeout, NotRefused)
	check(ErrDisconnected, NotRefused)
	check(ErrTimeout, NotRefused)
	check(ErrTimeout, Silent)
}

func TestWeighAfterTheVerdictOnALayout(t *testing.T) {
	absent := errors.New("not there")
	now := time.Unix(1000, 0)
	j := Judge{Now: func() time.Time { return now }}
	refused := (&Layout{Name: "Board", Absent: absent}).Refuse("a part is missing", nil)
	for range 6 {
		j.Weigh(refused, absent)
		now = now.Add(2 * time.Second)
	}
	if got := j.Refusal().Kind; got != Firmware {
		t.Errorf("kind %d, want the firmware", got)
	}
	unread := (&Layout{Name: "Board", Absent: absent}).Refuse("a part can't be read", []HIDCollection{{Unread: true}})
	var le *LayoutError
	if !errors.As(unread, &le) || !le.Unread() {
		t.Fatalf("%v isn't about a part that can't be read", unread)
	}
	var kinds []RefusalKind
	for range 7 {
		kinds = append(kinds, j.Weigh(unread, absent).Kind)
		now = now.Add(2 * time.Second)
	}
	if kinds[0] != NotRefused || kinds[3] != NotRefused || kinds[6] != Failed {
		t.Errorf("kinds %v, want failed only after ten seconds", kinds)
	}
}
