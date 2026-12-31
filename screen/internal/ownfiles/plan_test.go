// SPDX-License-Identifier: GPL-2.0-or-later

package ownfiles

import (
	"strings"
	"testing"
)

func told(steps []Step) string {
	var all []string
	for _, s := range steps {
		switch s.Do {
		case Write:
			all = append(all, "write "+string(s.Journal.State))
		case Delete:
			all = append(all, "delete "+s.From)
		case Drop:
			all = append(all, "drop")
		default:
			all = append(all, string(s.Do)+" "+s.From+" "+s.To)
		}
	}
	return strings.Join(all, ", ")
}

func TestPlan(t *testing.T) {
	const (
		cleans   = "delete O, delete N, drop"
		putsBack = "write undone, link exe N, put O exe"
	)
	for _, c := range []struct {
		moment Moment
		state  State
		seen   Seen
		does   string
		then   Then
	}{
		{Swap, Made, Seen{Exe: Old, New: New}, "write made, link exe O, put N exe", GoOn},
		{Swap, Made, Seen{Exe: Old, New: New, NoLinks: true}, "write made, aside exe O, put N exe", GoOn},

		{Start, Made, Seen{Exe: Old, New: New}, cleans, GoOn},
		{Start, Made, Seen{Exe: Old, Old: Old, New: New}, cleans, GoOn},
		{Start, Undone, Seen{Exe: Old, New: New}, cleans, GoOn},
		{Start, Made, Seen{Exe: New, Old: Old}, "write tried", OnTrial},
		{Start, Made, Seen{Exe: New, Old: Unread}, "write tried", OnTrial},
		{Start, Tried, Seen{Exe: New, Old: Old}, putsBack, StartOld},
		{Start, Undone, Seen{Exe: New, Old: Old}, putsBack, StartOld},
		{Start, Undone, Seen{Exe: New, Old: Old, New: New}, "write undone, put O exe", StartOld},
		{Start, Tried, Seen{Exe: New, Old: Old, New: Other, Spare: "S"}, "write undone, link exe S, put O exe", StartOld},
		{Start, Tried, Seen{Exe: New, Old: Old, New: Unread, Spare: "S"}, "write undone, link exe S, put O exe", StartOld},
		{Start, Tried, Seen{Exe: New, Old: Old, NoLinks: true}, "write undone, aside exe N, put O exe", StartOld},
		{Start, Tried, Seen{Exe: New, Old: Unread}, "", OnTrial},
		{Start, Made, Seen{Exe: New}, cleans, GoOn},
		{Start, Tried, Seen{Exe: New}, cleans, GoOn},
		{Start, Undone, Seen{Exe: New, Old: Other}, cleans, GoOn},
		{Start, Up, Seen{Exe: New, Old: Old}, cleans, GoOn},
		{Start, Up, Seen{Exe: New}, cleans, GoOn},
		{Start, Tried, Seen{Exe: Other, Old: Old}, cleans, GoOn},
		{Start, Tried, Seen{Exe: Unread, Old: Old}, "", GoOn},
		{Clean, Tried, Seen{Exe: Unread, Old: Old}, "", GoOn},
		{Setup, Tried, Seen{Exe: Unread, Old: Old}, "", GoOn},
		{Start, Tried, Seen{Old: Old}, "", GoOn},

		{Ready, Tried, Seen{Exe: New, Old: Old}, "write up", GoOn},
		{Ready, Undone, Seen{Exe: New, Old: Old}, "write up", GoOn},
		{Ready, Tried, Seen{Exe: Old}, "", GoOn},
		{Ready, Tried, Seen{Exe: Unread, Old: Old}, "write up", GoOn},

		{Postponed, Tried, Seen{Exe: New, Old: Old}, "write made", GoOn},
		{Postponed, Tried, Seen{Exe: Unread, Old: Old}, "write made", GoOn},
		{Postponed, Undone, Seen{Exe: New, Old: Old}, "", GoOn},
		{Postponed, Tried, Seen{Exe: Other, Old: Old}, "", GoOn},

		{Died, Made, Seen{Exe: New, Old: Old}, putsBack, StartOld},
		{Died, Tried, Seen{Exe: New, Old: Old}, putsBack, StartOld},
		{Died, Undone, Seen{Exe: New, Old: Old}, putsBack, StartOld},
		{Died, Up, Seen{Exe: New, Old: Old}, "", GoOn},
		{Died, Undone, Seen{Exe: Old}, "", GoOn},
		{Died, Tried, Seen{Exe: Other, Old: Old}, "", GoOn},
		{Died, Tried, Seen{Exe: New}, "", GoOn},
		{Died, Tried, Seen{Exe: New, Old: Unread}, "", GoOn},
		{Died, Undone, Seen{Old: Old, New: New}, "write undone, put O exe", StartOld},
		{Died, Made, Seen{Exe: Unread, Old: Old}, "write undone, put O exe", StartOld},
		{Died, Tried, Seen{Exe: Unread, Old: Old, IsStuck: true}, "write undone, aside exe N, put O exe", StartOld},
		{Died, Tried, Seen{Exe: Unread, Old: Old, New: Other, Spare: "S", IsStuck: true}, "write undone, aside exe S, put O exe", StartOld},
		{Died, Up, Seen{Exe: Unread, Old: Old}, "", GoOn},
		{Died, Tried, Seen{Exe: Unread}, "", GoOn},

		{Failed, Made, Seen{Exe: Old, Old: Old, New: New}, cleans, GoOn},
		{Failed, Made, Seen{Old: Old, New: New}, "write undone, put O exe", StartOld},
		{Failed, Made, Seen{Exe: Unread, Old: Old}, "write undone, put O exe", StartOld},

		{Clean, Up, Seen{Exe: New, Old: Old}, cleans, GoOn},
		{Clean, Undone, Seen{Exe: Old, New: New}, cleans, GoOn},
		{Clean, Tried, Seen{Exe: Other, Old: Old}, cleans, GoOn},
		{Clean, Tried, Seen{Exe: New}, cleans, GoOn},
		{Clean, Made, Seen{Exe: New, Old: Old}, "", GoOn},
		{Clean, Tried, Seen{Exe: New, Old: Old}, "", GoOn},
		{Clean, Undone, Seen{Exe: New, Old: Unread}, "", GoOn},

		{Setup, Made, Seen{Exe: New, Old: Old}, cleans, GoOn},
		{Setup, Tried, Seen{Exe: Other, Old: Old, New: New}, cleans, GoOn},
	} {
		c.seen.Journal, c.seen.IsNoted = &Journal{State: c.state, Old: "O", New: "N"}, true
		steps, then := Plan(c.moment, c.seen, "exe")
		if got := told(steps); got != c.does || then != c.then {
			t.Errorf("%s, %s, %+v: %q, then %s; want %q, then %s", c.moment, c.state, c.seen, got, then, c.does, c.then)
		}
	}
	for _, m := range []Moment{Swap, Start, Ready, Died, Failed, Clean, Setup} {
		if steps, then := Plan(m, Seen{Exe: New, Old: Old}, "exe"); steps != nil || then != GoOn {
			t.Errorf("%s without a journal: %q, then %s", m, told(steps), then)
		}
	}
}

func TestAProgramThatTheSettingsDoNotNameIsNeverPutBack(t *testing.T) {
	for _, m := range []Moment{Start, Died, Failed, Clean} {
		for _, state := range []State{Made, Tried, Up, Undone} {
			for _, exe := range []Kind{None, Old, New, Other, Unread} {
				s := Seen{Journal: &Journal{State: state, Old: "O", New: "N"}, Exe: exe, Old: Old}
				if steps, then := Plan(m, s, "exe"); then == StartOld || strings.Contains(told(steps), "put") {
					t.Errorf("%s, %s, commander.exe is %q: %q, then %s", m, state, exe, told(steps), then)
				}
			}
		}
	}
}

func TestTheNoteOfAnOlderUpdaterGoesBeforeTheOldOneStarts(t *testing.T) {
	j := &Journal{State: Tried, Old: "O", New: "N", Adopted: true}
	steps, then := Plan(Start, Seen{Journal: j, Exe: New, Old: Old, IsNoted: true}, "exe")
	if got, want := told(steps), "write undone, link exe N, put O exe, drop"; got != want || then != StartOld {
		t.Errorf("%q, then %s; want %q", got, then, want)
	}
}
