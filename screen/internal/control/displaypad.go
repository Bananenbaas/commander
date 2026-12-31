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
	"math"
	"os"
	"path/filepath"

	"github.com/Bananenbaas/commander/screen/internal/bridge"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
	"github.com/Bananenbaas/commander/screen/internal/store"
)

const devicePad = "displaypad"

const padChangedText = "This profile was changed outside Commander since you opened it."

type padInfo struct {
	Connected      bool     `json:"connected"`
	BaseCamp       bool     `json:"baseCamp"`
	PicturesFailed bool     `json:"picturesFailed"`
	Brightness     int      `json:"brightness"`
	LockPicture    string   `json:"lockPicture"`
	LockZoom       *float64 `json:"lockZoom"`
	LockX          *float64 `json:"lockX"`
	LockY          *float64 `json:"lockY"`
	LoadError      string   `json:"loadError"`
}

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

func (s *Service) padEntry(st displaypad.Status, seen bool) deviceInfo {
	known := st.Connected || seen || s.d.IsFolder(filepath.Join(s.d.Dir, layout.PadFolder))
	n := s.deviceNaming(devicePad, padProduct)
	e := deviceInfo{ID: devicePad, Name: n.Name, Renamed: n.Given, Known: known, Connected: st.Connected,
		Status: "not connected", Tone: "warm", Held: st.BaseCamp}
	if e.Connected {
		e.Status, e.Tone = "connected", "ok"
	}
	e.refuse(n, st.Refusal)
	return e
}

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

func (s *Service) padFileOf(id string) (string, error) {
	return s.deviceFileOf(id, func(g *layout.Game, _ *layout.Config) string { return layout.PadFileOf(g) })
}

func (s *Service) deviceFileOf(id string, name func(*layout.Game, *layout.Config) string) (string, error) {
	cfg, disk, err := s.configs()
	if err != nil {
		if id == desktopID || id == desktopRel {
			return layout.PadDesktopFile, nil
		}
		return "", err
	}
	return fileIn(cfg, disk, id, name)
}

func fileIn(cfg, disk *layout.Config, id string, name func(*layout.Game, *layout.Config) string) (string, error) {
	if isDefault(cfg, id) {
		return name(cfg.Desktop, disk), nil
	}
	for i, g := range cfg.Games {
		if gameID(cfg, g) == id {
			return name(&cfg.Games[i], disk), nil
		}
	}
	return "", fmt.Errorf("unknown game profile %q", id)
}

type padArgs struct {
	Device  string       `json:"device"`
	Profile string       `json:"profile"`
	Version string       `json:"version"`
	Buttons []buttonJSON `json:"buttons"`
}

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

func (s *Service) toPad(b buttonJSON) (layout.PadButton, error) {
	fb, err := toFile(b)
	pb := layout.PadButtonOf(fb)
	if err != nil || layout.CheckFiles(fb) != nil {
		return pb, err
	}
	return pb, layout.CheckPadButton(s.d.Dir, pb)
}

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
		pb, err := s.toPad(b)
		if err == nil {
			buttons = append(buttons, pb)
			continue
		}
		var fe *layout.FieldError
		if !errors.As(err, &fe) {
			return nil, fmt.Errorf("saveDeviceProfile: %w", err)
		}
		bad = append(bad, errorAt(b.Page, b.Position, fe))
	}
	if len(bad) > 0 {
		return map[string]any{"ok": false, "errors": bad}, nil
	}
	res, err := savePadButtons(s.d.Dir, file, a.Version, buttons)
	var be *store.ButtonError
	if errors.As(err, &be) {
		return map[string]any{"ok": false, "errors": []buttonErrorOut{errorAt(be.Page, be.Position, be.Err)}}, nil
	}
	return s.padAnswer("saveDeviceProfile", padChangedText, res, err), nil
}

func (s *Service) padAnswer(call, changed string, res store.Result, err error) map[string]any {
	if res.Written && s.padOn() {
		s.d.PadReload()
	}
	if errors.Is(err, store.ErrChanged) {
		return map[string]any{"ok": false, "changed": true, "error": changed}
	}
	if err != nil {
		s.logf("control: %s: %v", call, err)
		return map[string]any{"ok": false, "error": s.storeErrorText(err)}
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
	if a.Brightness == nil && a.LockPicture == nil || a.Brightness != nil && (*a.Brightness < 0 || *a.Brightness > 100) {
		return nil, errors.New("saveDisplayPad: bad arguments: a brightness of 0 to 100 or a lock picture is needed")
	}
	var lock *store.PadLock
	if a.LockPicture != nil {
		lock = &store.PadLock{Picture: *a.LockPicture, Zoom: a.LockZoom, X: a.LockX, Y: a.LockY}
	}
	res, err := savePadSettings(s.d.Dir, a.Brightness, lock)
	return s.padAnswer("saveDisplayPad", "", res, err), nil
}

func (s *Service) renderPadButton(b layout.Button, large bool) (map[string]any, error) {
	render := displaypad.KeyPicture
	if large {
		render = displaypad.LargeKeyPicture
	}
	img, err := render(&b)
	if err != nil {
		return nil, err
	}
	out, err := pngAnswer(img)
	if err == nil && large {
		if at, ok := displaypad.TextPlace(&b); ok {
			out["text"] = previewText(at)
		}
	}
	return out, err
}

func thousandths(v float64) float64 { return math.Round(v*1000) / 1000 }

const maxPNG = bridge.MaxLine - 4<<10

func pngAnswer(img image.Image) (map[string]any, error) {
	for {
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return nil, err
		}
		data := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
		if len(data) <= maxPNG {
			return map[string]any{"png": data}, nil
		}
		size := img.Bounds().Size()
		img = picture.FitInto(img, size.X*3/4, size.Y*3/4)
	}
}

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
	if a.Picture == "" || !folder.IsInside(a.Picture) {
		return nil, fmt.Errorf("renderLockPicture: bad arguments: a picture in the configuration folder is needed")
	}
	crop, err := layout.CheckCrop("lock_picture", a.Zoom, a.X, a.Y, true)
	if err != nil {
		return nil, fmt.Errorf("renderLockPicture: %w", err)
	}
	path := folder.Find(s.d.Dir, a.Picture)
	img, err := displaypad.LockPicture(path, crop)
	if errors.Is(err, os.ErrNotExist) {
		err = &layout.MissingFile{What: "picture", Rel: a.Picture}
	}
	if err != nil {
		return nil, fmt.Errorf("renderLockPicture: %w", s.unreadable("picture", a.Picture, err))
	}
	out, err := pngAnswer(img)
	if err != nil {
		return nil, fmt.Errorf("renderLockPicture: %w", err)
	}
	if out["picture"], err = frameOf(path, displaypad.PanelW, displaypad.PanelH); err != nil {
		return nil, fmt.Errorf("renderLockPicture: %w", s.unreadable("picture", a.Picture, err))
	}
	return out, nil
}

type pictureFrame struct {
	W      int     `json:"w"`
	H      int     `json:"h"`
	SpaceW int     `json:"spaceW"`
	SpaceH int     `json:"spaceH"`
	Fill   float64 `json:"fill"`
	Max    float64 `json:"max"`
}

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

var (
	savePadButtons  = store.SavePadButtons
	savePadSettings = store.SavePadSettings
)

func (s *Service) padNotAvailable() string {
	return s.deviceNaming(devicePad, padProduct).InSentence() + " is not available"
}

func (s *Service) padCall(call string, args json.RawMessage, fn func(json.RawMessage) (any, error)) (any, error) {
	if !s.padOn() {
		return nil, fmt.Errorf("%s: %s", call, s.padNotAvailable())
	}
	return fn(args)
}
