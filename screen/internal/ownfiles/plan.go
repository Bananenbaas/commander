// SPDX-License-Identifier: GPL-2.0-or-later

package ownfiles

import "slices"

type Kind string

const (
	None   Kind = ""
	Old    Kind = "old"
	New    Kind = "new"
	Other  Kind = "other"
	Unread Kind = "can't be read"
)

type Seen struct {
	Journal       *Journal
	Exe, Old, New Kind
	NoLinks       bool
	IsNoted       bool
	IsStuck       bool
	IsUnknown     bool
	Trouble       error
	Spare         string
}

type Moment string

const (
	Swap      Moment = "swap"
	Failed    Moment = "a swap that failed"
	Start     Moment = "start"
	Postponed Moment = "a start that was postponed"
	Ready     Moment = "ready"
	Died      Moment = "died"
	Clean     Moment = "clean"
	Setup     Moment = "setup"
)

type Then string

const (
	GoOn     Then = "go on"
	OnTrial  Then = "on trial"
	StartOld Then = "start the old one"
)

type Action string

const (
	Write  Action = "write"
	Link   Action = "link"
	Aside  Action = "aside"
	Put    Action = "put"
	Delete Action = "delete"
	Drop   Action = "drop"
)

type Step struct {
	Do       Action
	From, To string
	Sum      string
	Journal  Journal
}

func Plan(m Moment, s Seen, exe string) ([]Step, Then) {
	if s.Journal == nil {
		return nil, GoOn
	}
	j := *s.Journal
	hasWayBack := s.Old == Old && s.IsNoted
	switch {
	case m == Swap:
		return []Step{writing(j, Made), makingRoom(s, exe, j.Old), {Do: Put, From: j.New, To: exe, Sum: j.NewSum}}, GoOn
	case m == Ready:
		if s.Exe == New || s.Exe == Unread {
			return []Step{writing(j, Up)}, GoOn
		}
		return nil, GoOn
	case m == Postponed:
		if (s.Exe == New || s.Exe == Unread) && j.State == Tried {
			return []Step{writing(j, Made)}, GoOn
		}
		return nil, GoOn
	case m == Died, m == Failed && (s.Exe == None || s.Exe == Unread):
		isGone := s.Exe == None || (s.Exe == New || s.Exe == Unread) && j.State != Up
		if isGone && hasWayBack {
			return puttingBack(s, exe), StartOld
		}
		return nil, GoOn
	case s.Exe == Unread:
		return nil, GoOn
	case m == Setup:
		return cleaning(j), GoOn
	case s.Exe == None:
		return nil, GoOn
	case s.Exe != New, j.State == Up, s.Old == None, s.Old == Other:
		return cleaning(j), GoOn
	case m == Clean:
		return nil, GoOn
	case m == Start && j.State == Made:
		return []Step{writing(j, Tried)}, OnTrial
	case !hasWayBack:
		return nil, OnTrial
	}
	return puttingBack(s, exe), StartOld
}

func puttingBack(s Seen, exe string) []Step {
	j := *s.Journal
	if s.Exe != None && slices.Contains([]Kind{Other, Unread}, s.New) {
		j.New = s.Spare
	}
	steps := []Step{writing(j, Undone)}
	if s.Exe == New && s.New != New || s.Exe == Unread && s.IsStuck {
		steps = append(steps, makingRoom(s, exe, j.New))
	}
	steps = append(steps, Step{Do: Put, From: j.Old, To: exe, Sum: j.OldSum})
	if j.Adopted {
		steps = append(steps, Step{Do: Drop})
	}
	return steps
}

func makingRoom(s Seen, exe, name string) Step {
	if s.NoLinks || s.IsStuck {
		return Step{Do: Aside, From: exe, To: name}
	}
	return Step{Do: Link, From: exe, To: name}
}

func writing(j Journal, to State) Step {
	j.State = to
	return Step{Do: Write, Journal: j}
}

func cleaning(j Journal) []Step {
	return []Step{{Do: Delete, From: j.Old, Sum: j.OldSum}, {Do: Delete, From: j.New, Sum: j.NewSum}, {Do: Drop}}
}
