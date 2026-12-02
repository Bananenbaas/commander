// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"

	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/store"
)

// devicePad is the DisplayPad's id in the calls and in the devices.
const devicePad = "displaypad"

// padChangedText answers a save of DisplayPad buttons changed on disk: the
// KB7 Buttons tab's sentence.
const padChangedText = "This profile was changed outside Commander since you opened it."

// padInfo is the DisplayPad in the state.
type padInfo struct {
	// Connected: Commander uses the DisplayPad now.
	Connected bool `json:"connected"`
	// BaseCamp: Base Camp runs and has the DisplayPad.
	BaseCamp bool `json:"baseCamp"`
	// PicturesFailed: the DisplayPad did not take the pictures last sent.
	PicturesFailed bool `json:"picturesFailed"`
	// Brightness is the saved brightness in percent; -1 when none is.
	Brightness int `json:"brightness"`
	// LockPicture is the saved lock picture, relative to the folder; "" for
	// none.
	LockPicture string `json:"lockPicture"`
	// LoadError says why displaypad/ does not load; "" when it does.
	LoadError string `json:"loadError"`
}

// SetPad records what the DisplayPad's loop reports and has the worker
// queue a "state" event for the window.
func (s *Service) SetPad(st displaypad.Status) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.pad = st
	if st.Connected {
		s.padSeen = true
	}
	s.pending, s.hasPending = s.st, true
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// padEntry is the DisplayPad's entry of the devices: known once Commander
// reached it in this process or the folder has displaypad/. The caller
// holds s.mu.
func (s *Service) padEntry() deviceInfo {
	known := s.pad.Connected || s.padSeen
	if !known {
		if fi, err := os.Stat(filepath.Join(s.d.Dir, layout.PadFolder)); err == nil && fi.IsDir() {
			known = true
		}
	}
	return deviceInfo{ID: devicePad, Name: "DisplayPad", Known: known, Connected: s.pad.Connected}
}

// padState is the DisplayPad's part of the state: st, as the loop reported
// it, and the settings saved in dir.
func padState(dir string, st displaypad.Status) padInfo {
	out := padInfo{Connected: st.Connected, BaseCamp: st.BaseCamp, PicturesFailed: st.PicturesFailed, Brightness: -1}
	f, err := store.PadFile(dir, layout.PadSettings)
	if err == nil {
		if f.Brightness != nil {
			out.Brightness = int(*f.Brightness)
		}
		out.LockPicture = f.LockPicture
		_, err = layout.LoadPad(dir, nil)
	}
	if err != nil {
		out.LoadError = err.Error()
	}
	return out
}

// padFileOf is the file of displaypad/ of the game profile with the
// window's id: "desktop", a file of games/ or "layout:<program>".
func (s *Service) padFileOf(id string) (string, error) {
	if id == desktopID || id == desktopRel {
		return layout.PadDesktopFile, nil
	}
	cfg, err := s.d.Load(s.d.Dir)
	if err != nil {
		return "", err
	}
	for i, g := range cfg.Games {
		if gameID(cfg, g) == id {
			return layout.PadFileOf(&cfg.Games[i]), nil
		}
	}
	return "", fmt.Errorf("unknown game profile %q", id)
}

// padArgs reads the arguments of a call on the DisplayPad's buttons: the
// game profile in "profile".
type padArgs struct {
	Device  string       `json:"device"`
	Profile string       `json:"profile"`
	Version string       `json:"version"`
	Buttons []buttonJSON `json:"buttons"`
}

// isPad reports whether the call's device is the DisplayPad.
func isPad(args json.RawMessage) bool {
	var a struct {
		Device string `json:"device"`
	}
	return json.Unmarshal(args, &a) == nil && a.Device == devicePad
}

type padProfileOut struct {
	Device  string       `json:"device"`
	Profile string       `json:"profile"`
	File    string       `json:"file"`
	Version string       `json:"version"`
	Buttons []buttonJSON `json:"buttons"`
	States  []string     `json:"states"`
}

func (s *Service) padProfile(args json.RawMessage) (any, error) {
	var a padArgs
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("deviceProfile: bad arguments: %w", err)
	}
	file, err := s.padFileOf(a.Profile)
	if err != nil {
		return nil, fmt.Errorf("deviceProfile: %w", err)
	}
	f, err := store.PadFile(s.d.Dir, file)
	if err != nil {
		return nil, fmt.Errorf("deviceProfile: %w", err)
	}
	out := padProfileOut{
		Device: devicePad, Profile: a.Profile, File: layout.PadFolder + "/" + file,
		Version: store.PadButtonsVersion(f), Buttons: []buttonJSON{}, States: []string{},
	}
	for _, pb := range f.Buttons {
		b, err := fromFile(pb.File())
		if err != nil {
			return nil, fmt.Errorf("deviceProfile: position %d: %w", pb.Position, err)
		}
		out.Buttons = append(out.Buttons, b)
	}
	return out, nil
}

// savePadProfile saves the buttons of one game profile of the DisplayPad.
// The answer says whether the DisplayPad is connected, so the window can
// say where the save goes.
func (s *Service) savePadProfile(args json.RawMessage) (any, error) {
	var a padArgs
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("saveDeviceProfile: bad arguments: %w", err)
	}
	file, err := s.padFileOf(a.Profile)
	if err != nil {
		return nil, fmt.Errorf("saveDeviceProfile: %w", err)
	}
	var buttons []layout.PadButton
	var bad []buttonErrorOut
	for _, b := range a.Buttons {
		fb, err := toFile(b)
		if err == nil {
			pb := layout.PadButtonOf(fb)
			if err = layout.CheckPadButton(s.d.Dir, pb); err == nil {
				buttons = append(buttons, pb)
				continue
			}
		}
		var fe *layout.FieldError
		if !errors.As(err, &fe) {
			return nil, fmt.Errorf("saveDeviceProfile: %w", err)
		}
		bad = append(bad, buttonErrorOut{b.Page, b.Position, fe.Field, fe.Step, fe.Error()})
	}
	if len(bad) > 0 {
		return map[string]any{"ok": false, "errors": bad}, nil
	}
	res, err := savePadButtons(s.d.Dir, file, a.Version, buttons)
	return s.padAnswer("saveDeviceProfile", padChangedText, res, err), nil
}

// padAnswer turns the outcome of a save of the DisplayPad into the
// window's answer and has the DisplayPad's loop load it.
func (s *Service) padAnswer(call, changed string, res store.Result, err error) map[string]any {
	if errors.Is(err, store.ErrChanged) {
		return map[string]any{"ok": false, "changed": true, "error": changed}
	}
	if res.Written && s.d.PadReload != nil {
		s.d.PadReload()
	}
	if err != nil {
		s.logf("control: %s: %v", call, err)
		return map[string]any{"ok": false, "error": err.Error()}
	}
	backups := res.Backups
	if backups == nil {
		backups = []string{}
	}
	s.mu.Lock()
	connected := s.pad.Connected
	s.mu.Unlock()
	return map[string]any{"ok": true, "version": res.Version, "change": res.Change.String(), "backups": backups, "connected": connected}
}

// saveDisplayPad saves the DisplayPad's settings: the brightness in
// percent, 0 to 100, and the lock picture, relative to the folder (""
// for none).
func (s *Service) saveDisplayPad(args json.RawMessage) (any, error) {
	var a struct {
		Brightness  *int    `json:"brightness"`
		LockPicture *string `json:"lockPicture"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("saveDisplayPad: bad arguments: %w", err)
	}
	if a.Brightness == nil || *a.Brightness < 0 || *a.Brightness > 100 || a.LockPicture == nil {
		return nil, errors.New("saveDisplayPad: bad arguments: a brightness of 0 to 100 and a lock picture are needed")
	}
	res, err := savePadSettings(s.d.Dir, a.Brightness, *a.LockPicture)
	return s.padAnswer("saveDisplayPad", "", res, err), nil
}

// renderPadButton draws a button as the DisplayPad's key shows it.
func (s *Service) renderPadButton(b layout.Button) (any, error) {
	img, err := displaypad.KeyPicture(&b)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return map[string]string{"png": "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())}, nil
}

// savePadButtons and savePadSettings are the store's; tests replace them.
var (
	savePadButtons  = store.SavePadButtons
	savePadSettings = store.SavePadSettings
)

// padCall runs a call on the DisplayPad, or refuses it when Commander has
// no DisplayPad loop.
func (s *Service) padCall(call string, args json.RawMessage, fn func(json.RawMessage) (any, error)) (any, error) {
	if s.d.PadReload == nil {
		return nil, fmt.Errorf("%s: the DisplayPad is not available", call)
	}
	return fn(args)
}
