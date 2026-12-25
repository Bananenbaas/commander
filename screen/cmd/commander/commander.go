// SPDX-License-Identifier: GPL-2.0-or-later

// Command commander runs the loop of kb7screen run for one configuration
// folder with an icon in the Windows notification area, whose menu opens
// Commander's window, reloads the configuration, applies the buttons,
// switches starting with Windows, offers and installs updates from the
// project's releases and quits cleanly. commander.exe --window is that
// window, a process of its own that connects to the running Commander.
// It is built only for Windows, as a program without a console window:
//
//	go build -ldflags=-H=windowsgui ./cmd/commander
//
// This file holds the parts that do not need Windows.
package main

import (
	"errors"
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

// version is set at release builds with -ldflags "-X main.version=...".
var version = "dev"

const (
	// appTitle is the title of Commander's message boxes.
	appTitle = "Commander"
	// usageText says how to give Commander its folder.
	usageText = "Start Commander once with your configuration folder: commander.exe <folder>"
	// tipPrefix starts every tooltip.
	tipPrefix = "Commander: "
	// maxTip is the tooltip limit of the notification area, in UTF-16
	// units without the terminating zero.
	maxTip = 127
	// failedAdvice is the sentence after the message of the balloon shown
	// when no loop runs (failedTitle).
	failedAdvice = "Fix the configuration, then choose Reload configuration."
	// applyingText is the text of the balloon shown when Save to the KB7
	// starts (applyingTitle).
	applyingText = "Keep the keyboard plugged in. It does not type while pictures are sent."
	// reloadedText is the text of the balloon after a reload that worked.
	reloadedText = "Configuration reloaded"
)

// The balloon titles and texts that name the KB7 are made from its name as
// the user reads it (module.DeviceName), each time a balloon is made, so a
// rename shows in the next one.

// failedTitle is the balloon title when no loop runs.
func failedTitle(n module.DeviceName) string { return n.Bare() + " error" }

// unplugTitle is the balloon title after an interrupted upload: the advice
// the window shows for it too.
func unplugTitle(n module.DeviceName) string { return control.UnplugTextFor(n) }

// replugTitle and replugText make the balloon shown when the keyboard
// stops responding.
func replugTitle(n module.DeviceName) string { return n.Bare() + " not responding" }

func replugText(n module.DeviceName) string {
	return "Close the menu on " + n.Possessive() + " screen. If that doesn't help, unplug " + n.InSentence() + " and plug it back in."
}

// applyingTitle is the title of the balloon shown when Save to the KB7
// starts.
func applyingTitle(n module.DeviceName) string { return "Saving to " + n.InSentence() }

// savedTitle is the title of the balloon after a save that worked: the start
// of the line the window shows for it.
func savedTitle(n module.DeviceName) string { return control.SavedTitleFor(n) }

// saveLabel is the tray menu item that saves to the KB7: "Save to the KB7",
// "Save to My board".
func saveLabel(n module.DeviceName) string { return "Save to " + n.InSentence() }

// changedTitle is the title of the balloon shown when the keyboard does
// not hold Commander's layout; changedText makes its text. The choice
// is made in the window.
func changedTitle(n module.DeviceName) string { return n.Bare() + " changed" }

// changedText is the text of the balloon for a keyboard that does not hold
// Commander's layout: that it does not, why (the second sentence of the
// window's notice, left out when the reason is not known) and where to
// choose what to do.
func changedText(n module.DeviceName, by string) string {
	text := n.AtStart() + " no longer has your Commander settings."
	switch by {
	case defaults.ChangedFound:
		text += " Other software changed it, or it was reset."
	case defaults.ChangedUnfinished:
		text += " Commander's last change to it did not finish."
	}
	return text + " Open Commander to choose what to do."
}

// errNoExe means os.Executable failed, so nothing that needs the program's
// own path can be done.
var errNoExe = errors.New("Commander can't find its own program file")

// errNoFolder means Commander was not told which folder to use.
var errNoFolder = errors.New("no configuration folder")

// errBadArgs means the arguments are not a folder with an optional
// --updated-from version: a second folder, an unknown flag or a flag without
// its value.
var errBadArgs = errors.New("unusable arguments")

const restartedFlag = "--restarted"

// tooManyArgsText is the message box text for errBadArgs: most likely a
// folder path with spaces was given without quotes.
const tooManyArgsText = usageText + "\n\nPut a folder path that has spaces in quotes, for example:\n" +
	`commander.exe "D:\My KB7 config"`

// startArgs is what the command line says.
type startArgs struct {
	// dir is the configuration folder; fromArg tells whether it came from
	// the arguments rather than from the settings or the folder next to the
	// program.
	dir     string
	fromArg bool
	// portable is set when dir is the folder config next to a program that
	// is not installed: Commander is then portable and keeps its own files in
	// config\commander (portableHome). The window process gets it too, with
	// dir, so that it finds its own files there.
	portable bool
	// updatedFrom is the version this Commander replaced, set only by an
	// update's restart (--updated-from).
	updatedFrom string
	// window is set by --window: run Commander's window, which connects to
	// the Commander already running. It takes no other argument.
	window    bool
	restarted bool
	// setup is set by the installer's --setup (see setup.go); nothing else
	// is then set.
	setup *setupArgs
}

// parseStart reads the arguments: an optional folder and an optional
// --updated-from <version>, in either order, or --window on its own.
//
// portable is the folder config next to the program when there is one and
// the program is not installed (portableStart), else "". The configuration folder is, in this order: the
// folder argument; portable; the one the settings remember (read with saved
// only then, and never for --window). A folder argument that names portable
// itself, as the restart after an update does, keeps Commander portable; one
// that names another folder makes it not portable at all.
//
// A second folder, an unknown flag, --updated-from without a value or
// --window with anything else gives errBadArgs; no folder from any of them
// gives errNoFolder. Arguments with --setup are the installer's (parseSetup),
// with neither the folder next to the program nor the settings.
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
		case a == "--updated-from":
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

// heldMessage is the message box text when supervisor.New found the keyboard
// taken by another Commander or kb7screen run; ok is false for other errors.
func heldMessage(err error) (msg string, ok bool) {
	switch {
	case errors.Is(err, runlock.ErrHeld):
		return "Commander is already running for this configuration folder.", true
	case errors.Is(err, runlock.ErrUserHeld):
		return "Commander is already running for another configuration folder. Only one Commander can run at a time.", true
	}
	return "", false
}

// tipFor is the tooltip for st, with the KB7 named as n (the name the user
// reads now), cut to the tooltip limit.
func tipFor(st supervisor.State, n module.DeviceName) string { return tipWith(st, n, "") }

// tipWith is the tooltip for st with the batteries' part after it (see
// battery.TipPart), the KB7 named as n in its status. The status is cut so
// that the part stays whole and the whole stays within the tooltip limit.
func tipWith(st supervisor.State, n module.DeviceName, part string) string {
	status := control.StatusTextFor(st, n)
	room := maxTip - len(utf16.Encode([]rune(part)))
	if room < len(tipPrefix)+1 {
		return cutTip(tipPrefix + status + part)
	}
	return cutTipTo(tipPrefix+status, room) + part
}

// tipShown is the tooltip for st with the batteries' part after it. shown
// says whether the tray shows the KB7 (control.Service.KB7Listed): switched
// off, or never seen, the tooltip is "Commander" and what the other devices
// add, and nothing of the keyboard. n is the KB7 as the user reads it now.
func tipShown(st supervisor.State, n module.DeviceName, shown bool, part string) string {
	if !shown {
		return cutTip(appTitle + part)
	}
	return tipWith(st, n, part)
}

// kb7Items says which of the tray menu's two items of the KB7 show: "Save
// to the KB7" while the tray shows the KB7, and "Restore Commander settings"
// while it does and Commander is at rest for it. The rest stays in the state
// while the KB7 is switched off, so it alone does not show the item.
func kb7Items(st supervisor.State, shown bool) (save, restore bool) {
	return shown, shown && st.Rest
}

// cutTip cuts s to maxTip UTF-16 units, ending it with an ellipsis when it
// was cut. A character is never split.
func cutTip(s string) string { return cutTipTo(s, maxTip) }

// cutTipTo cuts s to n UTF-16 units as cutTip does.
func cutTipTo(s string, n int) string {
	if len(utf16.Encode([]rune(s))) <= n {
		return s
	}
	used := 0
	for i, r := range s {
		w := utf16.RuneLen(r)
		if w < 0 {
			w = 1 // invalid runes become U+FFFD, one unit
		}
		if used+w > n-1 {
			return s[:i] + "…"
		}
		used += w
	}
	return s
}

// notAnswering reports whether the loop runs and the KB7 does not answer, or
// not all of it is there, so
// it has to be unplugged and plugged back in: the antenna of the tray icon
// blinks red meanwhile.
func notAnswering(st supervisor.State) bool {
	return st.Phase == supervisor.Running && (st.Run.Waiting == run.WaitReplug || st.Run.Waiting == run.WaitIncomplete)
}

// balloon is a notification next to the tray icon.
type balloon struct{ title, text string }

// balloonsFor returns the balloons to show for the change from prev to st:
// an error when no loop runs, a reload or Apply that went wrong, the outcome
// of an Apply or of work for the defaults, and the keyboard no longer
// answering, once each time the loop starts to report it. Any other report
// that only carries the loop's new status shows nothing, nor does one that
// only carries how far the work on the keyboard is (State.Progress), nor
// Stopped: Commander is ending.
//
// After those comes the notice that the keyboard no longer holds Commander's
// layout, once when State.Changed turns true. At rest it is left out: the
// window offers no choice then.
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

// balloonsShown is balloonsFor while the tray shows the KB7 (shown), and
// nothing otherwise: a KB7 that is switched off or was never seen has no
// balloons, and neither has the switch itself, into Off or out of it.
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

// outcomeBalloons is balloonsFor without the notice of a changed keyboard.
func outcomeBalloons(n module.DeviceName, prev, st supervisor.State) []balloon {
	// The loop is started anew, without an outcome to report, only by the
	// first start (from Starting), after an Apply (from Applying) and by a
	// reload that worked: from Running, or from Failed once fixed. Only
	// the supervisor reports a Run of {Profile: -1} without waiting.
	restarted := st.Phase == supervisor.Running && st.Run == (run.Status{Profile: -1}) && st.Err == "" && st.Note == ""
	if restarted && (prev.Phase == supervisor.Running || prev.Phase == supervisor.Failed) {
		return []balloon{{appTitle, reloadedText}}
	}
	if notAnswering(st) && st.Run.Waiting == run.WaitReplug && prev.Run.Waiting != run.WaitReplug {
		return []balloon{{replugTitle(n), replugText(n)}}
	}
	if st.Phase == supervisor.Applying && prev.Phase != supervisor.Applying {
		if st.Defaults {
			// Work for the defaults: no buttons or lighting are applied.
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
		// Nothing was applied: the note is that of the defaults restored,
		// the keyboard kept as it is or the defaults saved again, or of an
		// Apply asked at rest.
		return []balloon{{appTitle, st.Note}}
	case st.Note != "":
		return []balloon{{savedTitle(n), st.Note}}
	}
	return nil
}

// withoutSaved is bs without the balloons that only say a save or a reload
// went as asked: saving to the KB7, saved to it, and the configuration
// reloaded. With the window open they are left out: the window shows the
// work and its outcome itself, as it does for every other device. Balloons
// about something that went wrong stay.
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

// failedText is the text of the failed balloon: the message as a sentence,
// then what to do.
func failedText(msg string) string {
	if s := sentence.One(msg); s != "" {
		return s + " " + failedAdvice
	}
	return failedAdvice
}

// withNote adds the outcome of an Apply to an error, in brackets, without
// the note's full stop.
func withNote(msg, note string) string {
	if note == "" {
		return msg
	}
	return msg + " (" + strings.TrimSuffix(note, ".") + ")"
}

// defaultsOf says what the defaults of the keyboard of the configuration
// folder dir is, for the window: the snapshot in the folder, or the builtin
// factory layout when there is no snapshot and the ledger is not untouched
// (Commander changed the keyboard before it could take one, also when every
// position was given back since). ok is false when there are no defaults yet.
// It reads the folder and never the keyboard.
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
