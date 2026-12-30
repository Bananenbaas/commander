// SPDX-License-Identifier: GPL-2.0-or-later

package keyboard

import (
	"errors"
	"fmt"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

var (
	ErrOpenerRefused = errors.New("keyboard: the keyboard did not accept the upload; nothing else was sent")

	ErrUploadLeftOpen = errors.New("keyboard: the picture upload was interrupted and the keyboard may be left in upload mode")

	ErrStreamStalled = errors.New("keyboard: the keyboard did not take the lighting frame")
	ErrStreamSilent  = errors.New("keyboard: no frame of the lighting set was answered")

	ErrSkipped error = skipped{device.ErrTimeout}
)

type skipped struct{ error }

func (s skipped) Unwrap() error { return s.error }

const (
	ackTimeout     = 5 * time.Second
	drainTimeout   = time.Millisecond
	maxDrain       = 64
	selectDelay    = 150 * time.Millisecond
	writeGap       = 200 * time.Millisecond
	profileTimeout = 3 * time.Second
	redrawTimeout  = 5 * time.Second
	redrawAll      = 0x20
	profiles       = 5

	namesID  = 0x16
	screenID = 0x0d
)

type KB struct {
	d     device.Device
	now   func() time.Time
	sleep func(time.Duration)

	wroteButtons bool
	lastButtons  time.Time
	uploadOpen   bool
	owed         lateBanks
	owedUntil    time.Time
	silentFrom   time.Time

	seen    byte
	hasSeen bool
}

func (k *KB) USBRelease() uint16 { return device.USBRelease(k.d) }

func New(d device.Device) *KB { return newKB(d, time.Now, time.Sleep) }

func newKB(d device.Device, now func() time.Time, sleep func(time.Duration)) *KB {
	return &KB{d: d, now: now, sleep: sleep}
}

func (k *KB) Close() error { return k.d.Close() }

func (k *KB) NextEvent(timeout time.Duration) (any, error) {
	deadline := k.now().Add(timeout)
	late := device.ErrTimeout
	for {
		remaining := deadline.Sub(k.now())
		if remaining <= 0 {
			return nil, late
		}
		r, err := k.d.ReadInput(remaining)
		if errors.Is(err, device.ErrTimeout) {
			return nil, late
		}
		if err != nil {
			return nil, err
		}
		if ev, ok := proto.ParseReport(r); ok {
			k.note(ev)
			return ev, nil
		}
		late = ErrSkipped
	}
}

func (k *KB) note(ev any) {
	if c, ok := ev.(proto.ProfileChanged); ok {
		k.seen, k.hasSeen = c.Profile, true
	}
}

func (k *KB) SeenProfile() (byte, bool) { return k.seen, k.hasSeen }

func (k *KB) drainInput() error {
	for i := 0; i < maxDrain; i++ {
		r, err := k.d.ReadInput(drainTimeout)
		if err != nil {
			if errors.Is(err, device.ErrTimeout) {
				return nil
			}
			return fmt.Errorf("keyboard: dropping old input: %w", err)
		}
		if ev, ok := proto.ParseReport(r); ok {
			k.note(ev)
		}
	}
	return errors.New("keyboard: input not quiet, nothing was sent")
}

func (k *KB) drainStream() error {
	for i := 0; i < maxDrain; i++ {
		if _, err := k.d.ReadStream(drainTimeout); err != nil {
			if errors.Is(err, device.ErrTimeout) {
				return nil
			}
			return fmt.Errorf("keyboard: dropping old frames: %w", err)
		}
	}
	return errors.New("keyboard: stream not quiet, upload not started")
}

func (k *KB) readAck() ([64]byte, error) {
	deadline := k.now().Add(ackTimeout)
	for {
		remaining := deadline.Sub(k.now())
		if remaining <= 0 {
			return [64]byte{}, device.ErrTimeout
		}
		fr, err := k.d.ReadStream(remaining)
		if err != nil {
			return fr, err
		}
		if isAck(fr) {
			return fr, nil
		}
	}
}

func isAck(fr [64]byte) bool {
	if fr[0] == 0xa5 {
		return true
	}
	for _, b := range fr {
		if b != 0xff {
			return false
		}
	}
	return true
}

func (k *KB) Upload(slot byte, data []byte) error {
	if k.uploadOpen {
		return fmt.Errorf("%w (an earlier upload was not completed; nothing was sent)", ErrUploadLeftOpen)
	}
	frames, err := proto.UploadFrames(slot, data)
	if err != nil {
		return fmt.Errorf("keyboard: upload: %w", err)
	}
	start := k.now()
	err = k.send(frames)
	k.wrote("a picture to picture slot %d", int(slot), start, true, err)
	return err
}

func (k *KB) wrote(what string, n int, start time.Time, acked bool, err error) {
	if !appdata.Detailed() {
		return
	}
	if n >= 0 {
		what = fmt.Sprintf(what, n)
	}
	ms := k.now().Sub(start).Milliseconds()
	switch {
	case err == nil && acked:
		appdata.Detailf("KB7: wrote %s in %dms, acknowledged", what, ms)
	case err == nil:
		appdata.Detailf("KB7: wrote %s in %dms (the KB7 does not acknowledge it)", what, ms)
	case errors.Is(err, device.ErrTimeout):
		appdata.Detailf("KB7: wrote %s; not acknowledged within %dms", what, ms)
	default:
		appdata.Detailf("KB7: writing %s failed after %dms", what, ms)
	}
}

func (k *KB) UploadBackground(full, thumb []byte) error {
	if k.uploadOpen {
		return fmt.Errorf("%w (an earlier upload was not completed; nothing was sent)", ErrUploadLeftOpen)
	}
	frames, err := proto.BackgroundFrames(full, thumb)
	if err != nil {
		return fmt.Errorf("keyboard: background: %w", err)
	}
	start := k.now()
	err = k.send(frames)
	k.wrote("the screen background", -1, start, true, err)
	return err
}

func (k *KB) send(frames []proto.UploadFrame) error {
	if err := k.drainStream(); err != nil {
		return err
	}
	for i, f := range frames {
		if err := k.d.WriteStream(f.Out); err != nil {
			if i == 0 && errors.Is(err, device.ErrDisconnected) {
				return fmt.Errorf("keyboard: starting the upload: %w", err)
			}
			return k.leftOpen(i, len(frames), err)
		}
		ack, err := k.readAck()
		switch {
		case err != nil:
			return k.leftOpen(i, len(frames), err)
		case ack != f.Ack && i == 0:
			return fmt.Errorf("%w (reply % x)", ErrOpenerRefused, ack[:8])
		case ack != f.Ack:
			return k.leftOpen(i, len(frames), fmt.Errorf("unexpected acknowledgement % x", ack[:8]))
		}
	}
	return nil
}

func (k *KB) leftOpen(i, n int, cause error) error {
	k.uploadOpen = true
	return fmt.Errorf("%w (frame %d of %d: %w)", ErrUploadLeftOpen, i+1, n, cause)
}

func (k *KB) selectTable(profile, selector byte) error {
	k.settle()
	if err := k.d.SetFeature(proto.Select(profile, selector)); err != nil {
		return fmt.Errorf("keyboard: selecting table: %w", err)
	}
	k.sleep(selectDelay)
	r, err := k.d.GetFeature(0x05, 4)
	if err != nil {
		return fmt.Errorf("keyboard: reading ready reply: %w", err)
	}
	if len(r) < 2 || r[0] != 0x05 || r[1] != 0x01 {
		n := min(len(r), 4)
		return fmt.Errorf("keyboard: ready reply % x, want 05 01", r[:n])
	}
	return nil
}

func (k *KB) ReadButtons(p byte) (*proto.Table29, error) {
	if err := k.selectTable(p, proto.SelButtons); err != nil {
		return nil, err
	}
	b, err := k.d.GetFeature(0x29, 584)
	if err != nil {
		return nil, fmt.Errorf("keyboard: reading button table: %w", err)
	}
	t, err := proto.ParseTable29(b)
	if err != nil {
		return nil, fmt.Errorf("keyboard: %w", err)
	}
	if t.Profile() != p {
		return nil, fmt.Errorf("keyboard: button table is for profile %d, asked for %d", t.Profile(), p)
	}
	return t, nil
}

func (k *KB) ReadTypes(p byte) (*proto.Table25, error) {
	if err := k.selectTable(p, proto.SelTypes); err != nil {
		return nil, err
	}
	b, err := k.d.GetFeature(0x25, 164)
	if err != nil {
		return nil, fmt.Errorf("keyboard: reading type table: %w", err)
	}
	t, err := proto.ParseTable25(b)
	if err != nil {
		return nil, fmt.Errorf("keyboard: %w", err)
	}
	if t.Profile() != p {
		return nil, fmt.Errorf("keyboard: type table is for profile %d, asked for %d", t.Profile(), p)
	}
	return t, nil
}

func (k *KB) ProfileNames() ([5]string, error) {
	var names [profiles]string
	t, err := k.ReadNamesTable()
	if err != nil {
		return names, err
	}
	for i := range names {
		names[i] = t.Name(i)
	}
	return names, nil
}

func (k *KB) ReadNamesTable() (*proto.Table16, error) {
	if err := k.selectTable(0, proto.SelNames); err != nil {
		return nil, err
	}
	b, err := k.d.GetFeature(namesID, proto.Len16)
	if err != nil {
		return nil, fmt.Errorf("keyboard: reading profile names: %w", err)
	}
	t, err := proto.ParseTable16(b)
	if err != nil {
		return nil, fmt.Errorf("keyboard: %w", err)
	}
	return t, nil
}

func (k *KB) WriteNamesTable(t *proto.Table16) (err error) {
	k.settle()
	start := k.now()
	defer func() { k.wrote("the profile names", -1, start, true, err) }()
	if err := k.d.SetFeature(t.Bytes()); err != nil {
		return fmt.Errorf("keyboard: writing profile names: %w", err)
	}
	return k.checkStatus("profile names")
}

func (k *KB) ReadScreen() (*proto.Table0d, error) {
	if err := k.selectTable(0, proto.SelNames); err != nil {
		return nil, err
	}
	b, err := k.d.GetFeature(screenID, proto.Len0d)
	if err != nil {
		return nil, fmt.Errorf("keyboard: reading screen settings: %w", err)
	}
	t, err := proto.ParseTable0d(b)
	if err != nil {
		return nil, fmt.Errorf("keyboard: %w", err)
	}
	return t, nil
}

func (k *KB) WriteScreen(t *proto.Table0d) (err error) {
	k.settle()
	start := k.now()
	defer func() { k.wrote("the screen settings", -1, start, true, err) }()
	if err := k.d.SetFeature(t.Bytes()); err != nil {
		return fmt.Errorf("keyboard: writing screen settings: %w", err)
	}
	return k.checkStatus("screen settings")
}

func (k *KB) SwitchProfile(p byte) (err error) {
	k.settle()
	start := k.now()
	defer func() { k.wrote("the switch to profile %d", int(p), start, true, err) }()
	if err := k.drainInput(); err != nil {
		return err
	}
	if err := k.d.SetFeature(proto.SwitchProfile(p)); err != nil {
		return fmt.Errorf("keyboard: switching profile: %w", err)
	}
	return k.waitFor(profileTimeout, "profile change", func(ev any) bool {
		c, ok := ev.(proto.ProfileChanged)
		return ok && c.Profile == p
	})
}

func (k *KB) SwitchProfileFresh(p byte) error {
	if p >= profiles {
		return fmt.Errorf("keyboard: profile %d: profiles are 0 to %d", p, profiles-1)
	}
	via := (p + 1) % profiles
	if err := k.SwitchProfile(via); err != nil {
		if !errors.Is(err, device.ErrTimeout) {
			return err
		}
		appdata.Detailf("KB7: the switch to profile %d, the step before the switch to profile %d, was not confirmed in time; the KB7 was most likely on it already, so the switch to profile %d is sent", via, p, p)
	}
	return k.SwitchProfile(p)
}

func (k *KB) EnableNotifications() (err error) {
	k.settle()
	start := k.now()
	defer func() { k.wrote("the touch notifications on", -1, start, true, err) }()
	if err := k.d.SetFeature(proto.Notifications(true)); err != nil {
		return fmt.Errorf("keyboard: enabling notifications: %w", err)
	}
	return k.WaitRedraw(redrawTimeout)
}

func (k *KB) WaitRedraw(timeout time.Duration) error {
	return k.waitFor(timeout, "redraw request", func(ev any) bool {
		r, ok := ev.(proto.Redraw)
		return ok && r.View == redrawAll
	})
}

func (k *KB) waitFor(timeout time.Duration, what string, match func(any) bool) error {
	deadline := k.now().Add(timeout)
	for {
		remaining := deadline.Sub(k.now())
		ev, err := k.NextEvent(remaining)
		if err != nil {
			return fmt.Errorf("keyboard: waiting for the %s: %w", what, err)
		}
		if match(ev) {
			return nil
		}
	}
}

func (k *KB) WriteButtons(t *proto.Table29) (err error) {
	k.settle()
	start := k.now()
	defer func() { k.wrote("the button table of profile %d", int(t.Profile()), start, false, err) }()
	if err := k.d.SetFeature(t.Bytes()); err != nil {
		return fmt.Errorf("keyboard: writing button table: %w", err)
	}
	k.wroteButtons = true
	k.lastButtons = k.now()
	return nil
}

func (k *KB) settle() {
	if !k.wroteButtons {
		return
	}
	if rest := writeGap - k.now().Sub(k.lastButtons); rest > 0 {
		k.sleep(rest)
	}
}

func (k *KB) WriteTypes(t *proto.Table25) (err error) {
	k.settle()
	start := k.now()
	defer func() { k.wrote("the type table of profile %d", int(t.Profile()), start, false, err) }()
	if err := k.drainInput(); err != nil {
		return err
	}
	if err := k.d.SetFeature(t.Bytes()); err != nil {
		return fmt.Errorf("keyboard: writing type table: %w", err)
	}
	return nil
}

const (
	lightAckTimeout = device.LightingDeadline
	lateAnswers     = 400 * time.Millisecond
	selLights       = 0xb0
	lightsID        = 0x11
)

func (k *KB) StreamLights(p *proto.LightPayload) error {
	trace, _ := k.d.(interface {
		LightDeadline()
		LightDrain()
		LightEnd()
	})
	if trace != nil {
		defer trace.LightEnd()
	}
	if k.owed.any() {
		k.dropLateAnswers()
		k.owed = lateBanks{}
	}
	var missed error
	answered := false
	start := k.now()
	for i, f := range proto.LightFrames(p) {
		bank := byte(i + 1)
		if err := k.d.WriteStream(f); err != nil {
			if errors.Is(err, device.ErrTimeout) {
				return fmt.Errorf("keyboard: lighting bank %d: %w", bank, ErrStreamStalled)
			}
			return fmt.Errorf("keyboard: lighting bank %d: %w", bank, err)
		}
		deadline := k.now().Add(lightAckTimeout)
		for {
			var fr [64]byte
			err := error(device.ErrTimeout)
			if remaining := deadline.Sub(k.now()); remaining > 0 {
				fr, err = k.d.ReadStream(remaining)
			} else if trace != nil {
				trace.LightDeadline()
			}
			if errors.Is(err, device.ErrTimeout) {
				if missed == nil {
					missed = fmt.Errorf("keyboard: lighting bank %d acknowledgement: %w", bank, device.ErrTimeout)
				}
				k.owed[bank] = true
				k.owedUntil = deadline.Add(lateAnswers - lightAckTimeout)
				break
			}
			if err != nil {
				return fmt.Errorf("keyboard: lighting bank %d acknowledgement: %w", bank, err)
			}
			if proto.IsLightAck(fr, bank) || missed != nil && proto.IsLightLate(fr) {
				answered = true
				break
			}
			if k.owed.came(fr) {
				answered = true
			}
		}
	}
	if missed == nil {
		k.silentFrom = time.Time{}
		return nil
	}
	if trace != nil {
		trace.LightDrain()
	}
	if k.dropLateAnswers() || answered {
		k.silentFrom = time.Time{}
		return missed
	}
	if k.silentFrom.IsZero() {
		k.silentFrom = start
	}
	return fmt.Errorf("%w (%w)", missed, ErrStreamSilent)
}

func (k *KB) ReadLights(p byte) (*proto.LightPayload, int, error) {
	if err := k.selectTable(p, selLights); err != nil {
		return nil, 0, err
	}
	b, err := k.d.GetFeature(lightsID, proto.Len11)
	if err != nil {
		return nil, 0, fmt.Errorf("keyboard: reading lighting report: %w", err)
	}
	stored, v, err := proto.Lights11(b)
	if err != nil {
		return nil, 0, fmt.Errorf("keyboard: %w", err)
	}
	if v > 100 {
		return nil, 0, fmt.Errorf("keyboard: brightness %d is out of range 0 to 100", v)
	}
	return stored, v, nil
}

func (k *KB) ReadLightsTable(p byte) (*proto.Table11, error) {
	if err := k.selectTable(p, selLights); err != nil {
		return nil, err
	}
	b, err := k.d.GetFeature(lightsID, proto.Len11)
	if err != nil {
		return nil, fmt.Errorf("keyboard: reading lighting report: %w", err)
	}
	t, err := proto.ParseTable11(b)
	if err != nil {
		return nil, fmt.Errorf("keyboard: %w", err)
	}
	if t.Profile() != p {
		return nil, fmt.Errorf("keyboard: lighting report is for profile %d, asked for %d", t.Profile(), p)
	}
	if v := t.Brightness(); v > 100 {
		return nil, fmt.Errorf("keyboard: brightness %d is out of range 0 to 100", v)
	}
	return t, nil
}

func (k *KB) WriteLightsTable(t *proto.Table11) (err error) {
	k.settle()
	start := k.now()
	defer func() { k.wrote("the stored lighting of profile %d", int(t.Profile()), start, true, err) }()
	if err := k.d.SetFeature(t.Bytes()); err != nil {
		return fmt.Errorf("keyboard: writing lighting report: %w", err)
	}
	return k.checkStatus("lighting report")
}

func (k *KB) checkStatus(what string) error {
	k.sleep(selectDelay)
	r, err := k.d.GetFeature(0x05, 4)
	if err != nil {
		return fmt.Errorf("keyboard: reading the status after the %s: %w", what, err)
	}
	if len(r) < 4 || r[0] != 0x05 || r[1] != 0x01 || r[2] != 0 || r[3] != 0 {
		return fmt.Errorf("keyboard: status % x after the %s, want 05 01 00 00", r[:min(len(r), 4)], what)
	}
	return nil
}

func (k *KB) FactoryReset() (err error) {
	k.settle()
	start := k.now()
	defer func() { k.wrote("the factory reset", -1, start, false, err) }()
	if err := k.d.SetFeature(proto.FactoryReset()); err != nil {
		return fmt.Errorf("keyboard: sending the factory reset: %w", err)
	}
	return nil
}

func (k *KB) WriteMixerList(b []byte) error {
	if len(b) != proto.Len28 || b[0] != 0x28 {
		return fmt.Errorf("keyboard: a mixer list is %d bytes starting 28, not %d bytes", proto.Len28, len(b))
	}
	if _, err := k.ReadNamesTable(); err != nil {
		return fmt.Errorf("keyboard: the read before the mixer list failed, nothing was written: %w", err)
	}
	k.settle()
	start := k.now()
	err := k.d.SetFeature(b)
	if err != nil {
		err = fmt.Errorf("keyboard: writing the mixer list: %w", err)
	} else {
		err = k.checkStatus("mixer list")
	}
	k.wrote("the mixer list", -1, start, true, err)
	return err
}

func (k *KB) SendFrame(f [64]byte) error {
	if f[0] != 0xa3 {
		return fmt.Errorf("keyboard: frame %02x refused, only a3 frames are sent this way", f[0])
	}
	if err := k.d.WriteStream(f); err != nil {
		if errors.Is(err, device.ErrTimeout) {
			return fmt.Errorf("keyboard: a3 frame: %w", ErrStreamStalled)
		}
		return fmt.Errorf("keyboard: a3 frame: %w", err)
	}
	return nil
}
