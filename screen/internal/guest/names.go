// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"fmt"
	"slices"
)

type (
	side      string
	about     string
	callName  string
	eventName string

	Code       string
	State      string
	ReasonName string
	PartName   string
	Why        string
	Outcome    string
	Level      string
	Thread     string
	Access     string
	Kind       string
	Scope      string
	EffectName string
	Control    string
)

const (
	fromGo   side = "go"
	fromRust side = "rust"

	aboutProgram about = "program"
	aboutUnit    about = "unit"
	aboutUse     about = "use"

	CodeHeld         Code = "held"
	CodeNotConnected Code = "not_connected"
	CodeNoAnswer     Code = "no_answer"
	CodeRefused      Code = "refused"
	CodeNotAllowed   Code = "not_allowed"
	CodeTooLate      Code = "too_late"
	CodeBusy         Code = "busy"
	CodeStopping     Code = "stopping"
	CodeBadArgs      Code = "bad_args"
	CodeFailed       Code = "failed"
	CodeProtocol     Code = "protocol"
	CodeOtherCopy    Code = "other_copy"

	StateOpening       State = "opening"
	StateReady         State = "ready"
	StateHeld          State = "held"
	StateSilent        State = "silent"
	StateRefused       State = "refused"
	StatePaused        State = "paused"
	StateFailed        State = "failed"
	StateStopping      State = "stopping"
	StateStillStopping State = "still_stopping"
	StateClosed        State = "closed"

	ReasonMakerSoftware   ReasonName = "maker_software"
	ReasonWindowsLighting ReasonName = "windows_lighting"
	ReasonTwoAlike        ReasonName = "two_alike"
	ReasonFirmware        ReasonName = "firmware"
	ReasonShape           ReasonName = "shape"
	ReasonNotIdentified   ReasonName = "not_identified"

	PartLighting PartName = "lighting"
	PartButtons  PartName = "buttons"
	PartScreen   PartName = "screen"
	PartBattery  PartName = "battery"
	PartDPI      PartName = "dpi"
	PartSoftware PartName = "software"

	WhyQuit       Why = "quit"
	WhyUpdate     Why = "update"
	WhySessionEnd Why = "session_end"

	OutcomeStored  Outcome = "stored"
	OutcomeChanged Outcome = "changed"
	OutcomePutBack Outcome = "put_back"
	OutcomeUnknown Outcome = "unknown"

	LevelError   Level = "error"
	LevelWarning Level = "warning"
	LevelInfo    Level = "info"
	LevelDebug   Level = "debug"

	ThreadReader Thread = "reader"
	ThreadWriter Thread = "writer"
	ThreadRouter Thread = "router"
	ThreadDevice Thread = "device"

	AccessRead  Access = "read"
	AccessWrite Access = "write"

	KindKeyboard           Kind = "keyboard"
	KindMouse              Kind = "mouse"
	KindKeypad             Kind = "keypad"
	KindLightingController Kind = "lighting_controller"

	ScopeProfile Scope = "profile"
	ScopeDevice  Scope = "device"

	EffectColor EffectName = "color"
	EffectOff   EffectName = "off"

	ControlKey Control = "key"
)

var (
	codes = []Code{
		CodeHeld, CodeNotConnected, CodeNoAnswer, CodeRefused, CodeNotAllowed, CodeTooLate,
		CodeBusy, CodeStopping, CodeBadArgs, CodeFailed, CodeProtocol, CodeOtherCopy,
	}
	states = []State{
		StateOpening, StateReady, StateHeld, StateSilent, StateRefused, StatePaused,
		StateFailed, StateStopping, StateStillStopping, StateClosed,
	}
	reasonNames = []ReasonName{
		ReasonMakerSoftware, ReasonWindowsLighting, ReasonTwoAlike, ReasonFirmware, ReasonShape, ReasonNotIdentified,
	}
	partNames   = []PartName{PartLighting, PartButtons, PartScreen, PartBattery, PartDPI, PartSoftware}
	whys        = []Why{WhyQuit, WhyUpdate, WhySessionEnd}
	outcomes    = []Outcome{OutcomeStored, OutcomeChanged, OutcomePutBack, OutcomeUnknown}
	levels      = []Level{LevelError, LevelWarning, LevelInfo, LevelDebug}
	threads     = []Thread{ThreadReader, ThreadWriter, ThreadRouter, ThreadDevice}
	accesses    = []Access{AccessRead, AccessWrite}
	kinds       = []Kind{KindKeyboard, KindMouse, KindKeypad, KindLightingController}
	scopes      = []Scope{ScopeProfile, ScopeDevice}
	effectNames = []EffectName{EffectColor, EffectOff}
	controls    = []Control{ControlKey}
)

func oneOf[T ~string](word T, list []T) error {
	if !slices.Contains(list, word) {
		return fmt.Errorf("no %T is called %.40q", word, string(word))
	}
	return nil
}

func (w Code) check() error       { return oneOf(w, codes) }
func (w State) check() error      { return oneOf(w, states) }
func (w ReasonName) check() error { return oneOf(w, reasonNames) }
func (w PartName) check() error   { return oneOf(w, partNames) }
func (w Why) check() error        { return oneOf(w, whys) }
func (w Outcome) check() error    { return oneOf(w, outcomes) }
func (w Level) check() error      { return oneOf(w, levels) }
func (w Thread) check() error     { return oneOf(w, threads) }
func (w Access) check() error     { return oneOf(w, accesses) }
func (w Kind) check() error       { return oneOf(w, kinds) }
func (w Scope) check() error      { return oneOf(w, scopes) }
func (w EffectName) check() error { return oneOf(w, effectNames) }
func (w Control) check() error    { return oneOf(w, controls) }
