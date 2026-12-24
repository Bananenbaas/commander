// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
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
	// LockZoom, LockX and LockY are the part of the lock picture that
	// shows; null: Fit, the center.
	LockZoom *float64 `json:"lockZoom"`
	LockX    *float64 `json:"lockX"`
	LockY    *float64 `json:"lockY"`
	// LoadError says why devices/displaypad/ does not load; "" when it does.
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
	if st.Connected || st.Refusal.Kind != device.NotRefused {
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
// reached it in this process or the folder has devices/displaypad/. The caller
// holds s.mu.
func (s *Service) padEntry() deviceInfo {
	known := s.pad.Connected || s.padSeen
	if !known {
		if fi, err := os.Stat(filepath.Join(s.d.Dir, layout.PadFolder)); err == nil && fi.IsDir() {
			known = true
		}
	}
	n := s.deviceNaming(devicePad, padProduct)
	e := deviceInfo{ID: devicePad, Name: n.Name, Renamed: n.Given, Known: known, Connected: s.pad.Connected,
		Status: "not connected", Tone: "warm", Held: s.pad.BaseCamp}
	if e.Connected {
		e.Status, e.Tone = "connected", "ok"
	}
	e.refuse(n, s.pad.Refusal)
	return e
}

// padState is the DisplayPad's part of the state: st, as the loop reported
// it, and the settings saved in dir.
func padState(dir string, st displaypad.Status) padInfo {
	out := padInfo{Connected: st.Connected, BaseCamp: st.BaseCamp, PicturesFailed: st.PicturesFailed, Brightness: -1}
	f, err := store.PadSettings(dir)
	if err == nil {
		if f.Brightness != nil {
			out.Brightness = int(*f.Brightness)
		}
		out.LockPicture = f.LockPicture
		out.LockZoom, out.LockX, out.LockY = f.LockPictureZoom, f.LockPictureX, f.LockPictureY
		_, err = layout.LoadPad(dir, nil)
	}
	if err != nil {
		out.LoadError = err.Error()
	}
	return out
}

// padFileOf is the file of devices/displaypad/profiles/ of the game profile
// with the window's id: "desktop" (the default profile), a file of profiles/
// or "layout:<program>".
func (s *Service) padFileOf(id string) (string, error) {
	cfg, err := s.load()
	if err != nil {
		if id == desktopID || id == desktopRel {
			// A folder that does not load names no other default profile.
			return layout.PadDesktopFile, nil
		}
		return "", err
	}
	if isDefault(cfg, id) {
		return layout.PadFileOf(cfg.Desktop), nil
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
		Device: devicePad, Profile: a.Profile, File: layout.PadProfilesFolder + "/" + file,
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
	if res.Written && s.padOn() {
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
// for none), with the part of it that shows (lockZoom, lockX and lockY;
// null or absent: Fit, the center).
func (s *Service) saveDisplayPad(args json.RawMessage) (any, error) {
	var a struct {
		Brightness  *int     `json:"brightness"`
		LockPicture *string  `json:"lockPicture"`
		LockZoom    *float64 `json:"lockZoom"`
		LockX       *float64 `json:"lockX"`
		LockY       *float64 `json:"lockY"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("saveDisplayPad: bad arguments: %w", err)
	}
	if a.Brightness == nil || *a.Brightness < 0 || *a.Brightness > 100 || a.LockPicture == nil {
		return nil, errors.New("saveDisplayPad: bad arguments: a brightness of 0 to 100 and a lock picture are needed")
	}
	res, err := savePadSettings(s.d.Dir, a.Brightness, store.PadLock{Picture: *a.LockPicture, Zoom: a.LockZoom, X: a.LockX, Y: a.LockY})
	return s.padAnswer("saveDisplayPad", "", res, err), nil
}

// renderPadButton draws a button as the DisplayPad's key shows it.
func (s *Service) renderPadButton(b layout.Button) (map[string]any, error) {
	img, err := displaypad.KeyPicture(&b)
	if err != nil {
		return nil, err
	}
	return pngAnswer(img)
}

// pngAnswer is the answer that carries img as a PNG data URL in "png".
func pngAnswer(img image.Image) (map[string]any, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return map[string]any{"png": "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())}, nil
}

// renderLockPicture draws the lock picture as the DisplayPad shows it,
// with the part of it that shows, for the Screen tab's preview: the
// picture relative to the folder, and its zoom, x and y (null: Fit, the
// center), checked as the settings file is. The answer has the picture
// in "png" and its frame in "picture".
func (s *Service) renderLockPicture(args json.RawMessage) (any, error) {
	var a struct {
		Picture string   `json:"picture"`
		Zoom    *float64 `json:"zoom"`
		X       *float64 `json:"x"`
		Y       *float64 `json:"y"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("renderLockPicture: bad arguments: %w", err)
	}
	if a.Picture == "" || !filepath.IsLocal(filepath.FromSlash(a.Picture)) {
		return nil, fmt.Errorf("renderLockPicture: bad arguments: a picture in the configuration folder is needed")
	}
	crop, err := layout.CheckCrop("lock_picture", a.Zoom, a.X, a.Y, true)
	if err != nil {
		return nil, fmt.Errorf("renderLockPicture: %w", err)
	}
	path := folder.Find(s.d.Dir, a.Picture)
	img, err := displaypad.LockPicture(path, crop)
	if err != nil {
		return nil, fmt.Errorf("renderLockPicture: the picture can't be read: %w", err)
	}
	out, err := pngAnswer(img)
	if err != nil {
		return nil, fmt.Errorf("renderLockPicture: %w", err)
	}
	if out["picture"], err = frameOf(path, displaypad.PanelW, displaypad.PanelH); err != nil {
		return nil, fmt.Errorf("renderLockPicture: the picture can't be read: %w", err)
	}
	return out, nil
}

// pictureFrame is what the window needs to crop an own picture in its
// space: the picture's size, the space's size, the zoom at which the
// picture just covers the space (Fill) and the largest zoom drawn
// (picture.MaxZoomFor).
type pictureFrame struct {
	W      int     `json:"w"`
	H      int     `json:"h"`
	SpaceW int     `json:"spaceW"`
	SpaceH int     `json:"spaceH"`
	Fill   float64 `json:"fill"`
	Max    float64 `json:"max"`
}

// frameOf reads the size of the PNG picture at path, cropped into a space
// of w x h.
func frameOf(path string, w, h int) (pictureFrame, error) {
	f, err := os.Open(path)
	if err != nil {
		return pictureFrame{}, err
	}
	defer f.Close()
	c, err := png.DecodeConfig(f)
	if err != nil {
		return pictureFrame{}, err
	}
	return pictureFrame{
		W: c.Width, H: c.Height, SpaceW: w, SpaceH: h,
		Fill: picture.FillZoom(c.Width, c.Height, w, h),
		Max:  picture.MaxZoomFor(c.Width, c.Height, w, h),
	}, nil
}

// savePadButtons and savePadSettings are the store's; tests replace them.
var (
	savePadButtons  = store.SavePadButtons
	savePadSettings = store.SavePadSettings
)

// padNotAvailable says that the DisplayPad, named as it is named now, is
// not available: "the DisplayPad is not available", "My pad is not
// available".
func (s *Service) padNotAvailable() string {
	return s.deviceNaming(devicePad, padProduct).InSentence() + " is not available"
}

// padCall runs a call on the DisplayPad, or refuses it when Commander has
// no DisplayPad loop or its module is off.
func (s *Service) padCall(call string, args json.RawMessage, fn func(json.RawMessage) (any, error)) (any, error) {
	if !s.padOn() {
		return nil, fmt.Errorf("%s: %s", call, s.padNotAvailable())
	}
	return fn(args)
}
