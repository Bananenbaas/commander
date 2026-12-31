// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/Bananenbaas/commander/screen/internal/access"
	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/runlock"
	"github.com/Bananenbaas/commander/screen/internal/sentence"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

var (
	version = "dev"
	devices = ""
)

const (
	appTitle     = "Commander"
	usageText    = "Start Commander once with your configuration folder: commander.exe <folder>"
	tipPrefix    = "Commander: "
	maxTip       = 127
	failedAdvice = "Fix the error, then right-click Commander's icon in the system tray and select Reload configuration."
	applyingText = "Keep the keyboard plugged in. You can't type while Commander is sending pictures."
	reloadedText = "Configuration reloaded"
)

func failedTitle(n module.DeviceName) string { return n.Bare() + " error" }

func unplugTitle(n module.DeviceName) string { return control.UnplugTextFor(n) }

func replugTitle(n module.DeviceName) string { return n.Bare() + " not responding" }

func replugText(n module.DeviceName) string {
	return "Close the menu on " + n.Possessive() + " screen. If that doesn't help, unplug " + n.InSentence() + " and plug it back in."
}

func applyingTitle(n module.DeviceName) string { return "Saving to " + n.InSentence() }

func savedTitle(n module.DeviceName) string { return control.SavedTitleFor(n) }

func saveLabel(n module.DeviceName) string { return "Save to " + n.InSentence() }

func changedTitle(n module.DeviceName) string { return n.Bare() + " changed" }

func changedText(n module.DeviceName, by string) string {
	text := n.AtStart() + " no longer has your Commander settings."
	switch by {
	case defaults.ChangedFound:
		text += " Other software changed it, or it was reset."
	case defaults.ChangedUnfinished:
		text += " Commander's last change to it didn't finish."
	}
	return text + " Open Commander to choose what to do."
}

var errNoExe = errors.New("Commander can't find its own program file")

var errNoFolder = errors.New("no configuration folder")

var errBadArgs = errors.New("unusable arguments")

const (
	restartedFlag = "--restarted"
	updatedFlag   = "--updated-from"
)

const tooManyArgsText = usageText + "\n\nPut a folder path that has spaces in quotes, for example:\n" +
	`commander.exe "D:\My KB7 config"`

type startArgs struct {
	dir         string
	fromArg     bool
	portable    bool
	updatedFrom string
	window      bool
	restarted   bool
	setup       *setupArgs
}

func parseStart(args []string, portable string, saved func() (string, error)) (startArgs, error) {
	if hasSetup(args) {
		sa, err := parseSetup(args)
		if err != nil {
			return startArgs{}, err
		}
		return startArgs{setup: &sa}, nil
	}
	var st startArgs
	folders := 0
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--window":
			if len(args) != 1 {
				return startArgs{}, errBadArgs
			}
			if portable != "" {
				return startArgs{window: true, dir: portable, portable: true}, nil
			}
			return startArgs{window: true}, nil
		case a == updatedFlag:
			if i+1 >= len(args) || st.updatedFrom != "" {
				return startArgs{}, errBadArgs
			}
			i++
			st.updatedFrom = args[i]
			if st.updatedFrom == "" {
				return startArgs{}, errBadArgs
			}
		case a == restartedFlag:
			if st.restarted {
				return startArgs{}, errBadArgs
			}
			st.restarted = true
		case strings.HasPrefix(a, "--"):
			return startArgs{}, errBadArgs
		default:
			folders++
			if folders > 1 {
				return startArgs{}, errBadArgs
			}
			if a == "" {
				return startArgs{}, errNoFolder
			}
			st.dir, st.fromArg = a, true
		}
	}
	if st.fromArg {
		if portable != "" && samePath(st.dir, portable) {
			st.dir, st.portable = portable, true
		}
		return st, nil
	}
	if portable != "" {
		st.dir, st.portable = portable, true
		return st, nil
	}
	dir, err := saved()
	if err != nil {
		return startArgs{}, err
	}
	if dir == "" {
		return startArgs{}, errNoFolder
	}
	st.dir = dir
	return st, nil
}

func withoutUpdatedFrom(args []string) []string {
	i := slices.Index(args, updatedFlag)
	if i < 0 {
		return args
	}
	return slices.Delete(slices.Clone(args), i, min(i+2, len(args)))
}

func heldMessage(err error) (msg string, ok bool) {
	switch {
	case errors.Is(err, runlock.ErrHeld):
		return "Commander is already running for this configuration folder.", true
	case errors.Is(err, runlock.ErrUserHeld):
		return "Commander is already running for another configuration folder. Only one Commander can run at a time.", true
	}
	return "", false
}

func tipFor(st supervisor.State, n module.DeviceName) string { return tipWith(st, n, "") }

func tipWith(st supervisor.State, n module.DeviceName, part string) string {
	status := control.StatusTextFor(st, n)
	room := maxTip - len(utf16.Encode([]rune(part)))
	if room < len(tipPrefix)+1 {
		return cutTip(tipPrefix + status + part)
	}
	return cutTipTo(tipPrefix+status, room) + part
}

func tipShown(st supervisor.State, n module.DeviceName, shown bool, part string) string {
	if !shown {
		return cutTip(appTitle + part)
	}
	return tipWith(st, n, part)
}

func kb7Items(st supervisor.State, shown bool) (save, restore bool) {
	return shown, shown && st.Rest
}

func cutTip(s string) string { return cutTipTo(s, maxTip) }

func cutTipTo(s string, n int) string {
	if len(utf16.Encode([]rune(s))) <= n {
		return s
	}
	used := 0
	for i, r := range s {
		w := utf16.RuneLen(r)
		if w < 0 {
			w = 1
		}
		if used+w > n-1 {
			return s[:i] + "…"
		}
		used += w
	}
	return s
}

func notAnswering(st supervisor.State) bool {
	return st.Phase == supervisor.Running && (st.Run.Waiting == run.WaitReplug || st.Run.Waiting == run.WaitIncomplete)
}

type balloon struct{ title, text string }

func balloonsFor(n module.DeviceName, prev, st supervisor.State) []balloon {
	if st.Phase == supervisor.Stopped {
		return nil
	}
	out := outcomeBalloons(n, prev, st)
	if st.Changed && !prev.Changed && !st.Rest {
		out = append(out, balloon{changedTitle(n), changedText(n, st.ChangedBy)})
	}
	return out
}

func balloonsShown(n module.DeviceName, prev, st supervisor.State, shown bool) []balloon {
	if !shown || st.Phase == supervisor.Off {
		return nil
	}
	return balloonsFor(n, prev, st)
}

type refusalBalloon struct{ told bool }

func (r *refusalBalloon) next(n module.DeviceName, st supervisor.State, shown bool) []balloon {
	lines := module.RefusalLines(n, st.Run.Refusal)
	if r.told || !shown || st.Phase != supervisor.Running || len(lines) == 0 {
		return nil
	}
	r.told = true
	if st.Run.Refusal.Kind == device.Incomplete {
		lines = lines[1:]
	}
	return []balloon{{control.StatusTextFor(st, n), strings.Join(lines, " ")}}
}

func outcomeBalloons(n module.DeviceName, prev, st supervisor.State) []balloon {
	restarted := st.Phase == supervisor.Running && st.Run == (run.Status{Profile: -1}) && st.Err == "" && st.Note == ""
	if restarted && (prev.Phase == supervisor.Running || prev.Phase == supervisor.Failed) {
		return []balloon{{appTitle, reloadedText}}
	}
	if notAnswering(st) && st.Run.Waiting == run.WaitReplug && prev.Run.Waiting != run.WaitReplug {
		return []balloon{{replugTitle(n), replugText(n)}}
	}
	if st.Phase == supervisor.Applying && prev.Phase != supervisor.Applying {
		if st.Defaults {
			return nil
		}
		return []balloon{{applyingTitle(n), applyingText}}
	}
	statusOnly := st.Phase == prev.Phase && st.Err == prev.Err && st.Note == "" && st.Run != prev.Run
	if statusOnly {
		return nil
	}
	switch {
	case st.Err != "" && st.ErrUnplug:
		return []balloon{{unplugTitle(n), withNote(st.Err, st.Note)}}
	case st.Phase == supervisor.Failed:
		msg := st.Err
		if msg == "" {
			msg = "Commander is not using " + n.InSentence() + "."
		}
		return []balloon{{failedTitle(n), failedText(msg)}}
	case st.Err != "":
		return []balloon{{appTitle, withNote(st.Err, st.Note)}}
	case st.Note != "" && (st.Defaults || st.Phase == supervisor.Resting):
		return []balloon{{appTitle, st.Note}}
	case st.Note != "":
		return []balloon{{savedTitle(n), st.Note}}
	}
	return nil
}

func withoutSaved(n module.DeviceName, bs []balloon) []balloon {
	var out []balloon
	for _, b := range bs {
		switch {
		case b.title == applyingTitle(n), b.title == savedTitle(n):
		case b.title == appTitle && b.text == reloadedText:
		default:
			out = append(out, b)
		}
	}
	return out
}

func failedText(msg string) string {
	if s := sentence.One(msg); s != "" {
		return s + " " + failedAdvice
	}
	return failedAdvice
}

func withNote(msg, note string) string {
	if note == "" {
		return msg
	}
	return msg + " (" + strings.TrimSuffix(note, ".") + ")"
}

func defaultsOf(dir string) (info defaults.Info, ok bool, err error) {
	l, _, err := access.LoadLedger(dir)
	if err != nil {
		return defaults.Info{}, false, err
	}
	_, info, err = defaults.Resolve(dir, !l.Untouched())
	if errors.Is(err, defaults.ErrNone) {
		return defaults.Info{}, false, nil
	}
	if err != nil {
		return defaults.Info{}, false, err
	}
	return info, true, nil
}
