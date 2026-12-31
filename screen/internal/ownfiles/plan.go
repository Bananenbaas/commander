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
	IsUnknown     bool
	Spare         string
}

type Moment string

const (
	Swap   Moment = "swap"
	Failed Moment = "a swap that failed"
	Start  Moment = "start"
	Ready  Moment = "ready"
	Died   Moment = "died"
	Clean  Moment = "clean"
	Setup  Moment = "setup"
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
	if s.Journal == nil || s.Exe == Unread {
		return nil, GoOn
	}
	j := *s.Journal
	switch {
	case m == Swap:
		return []Step{writing(j, Made), makingRoom(s, exe, j.Old), {Do: Put, From: j.New, To: exe, Sum: j.NewSum}}, GoOn
	case m == Setup:
		return cleaning(j), GoOn
	case s.Exe == None:
		if s.Old == Old && (m == Died || m == Failed) {
			return puttingBack(s, exe), StartOld
		}
		return nil, GoOn
	case m == Ready:
		if s.Exe == New {
			return []Step{writing(j, Up)}, GoOn
		}
		return nil, GoOn
	case m == Died:
		if s.Exe == New && s.Old == Old && j.State != Up {
			return puttingBack(s, exe), StartOld
		}
		return nil, GoOn
	case s.Exe != New, j.State == Up, s.Old == None, s.Old == Other:
		return cleaning(j), GoOn
	case m == Clean:
		return nil, GoOn
	case m == Start && j.State == Made:
		return []Step{writing(j, Tried)}, OnTrial
	case s.Old == Unread:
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
	if s.Exe != None && s.New != New {
		steps = append(steps, makingRoom(s, exe, j.New))
	}
	steps = append(steps, Step{Do: Put, From: j.Old, To: exe, Sum: j.OldSum})
	if j.Adopted {
		steps = append(steps, Step{Do: Drop})
	}
	return steps
}

func makingRoom(s Seen, exe, name string) Step {
	if s.NoLinks {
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
