// SPDX-License-Identifier: GPL-2.0-or-later

package mouse

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

const ID = "g703"

var (
	ErrNotFound           = errors.New("mouse: not found")
	ErrGHub               = errors.New("mouse: G HUB is in charge")
	ErrChanged            = errors.New("mouse: the mouse no longer holds what the edit started from")
	ErrUnreadable         = errors.New("mouse: the profile in the mouse cannot be read")
	ErrNotOffered         = errors.New("mouse: the mouse does not offer that value")
	ErrNoDefaults         = errors.New("mouse: no mouse defaults")
	ErrReadBack           = errors.New("mouse: the mouse did not take the change")
	ErrDefaultsNotSaved   = errors.New("mouse: the files of the mouse defaults could not be written")
	ErrDefaultsUnreadable = errors.New("mouse: the saved mouse defaults cannot be read")
	ErrNotLoaded          = errors.New("mouse: the mouse did not load its profile")
)

type Owner struct {
	Dir       string
	Version   string
	Open      func() (*hidpp.Device, error)
	Running   func(names []string) (map[string]bool, error)
	Now       func() time.Time
	Logf      func(format string, args ...any)
	OnBattery func(Battery)
	OnVerdict func(Verdict)

	mu          sync.Mutex
	otherLogged bool
	judge       device.Judge
}

type Verdict struct {
	Refusal   device.Refusal
	Undecided bool
}

type Reading struct {
	Found    bool
	Name     string
	Protocol string
	Mode     byte
	GHub     bool
	Sector   uint16
	Base     []byte
	Readable bool
	Profile  *g703.Profile
	Battery  int
	DPI      g703.DPIChoices
	Rates    []byte
	Defaults bool
	Info     Info
}

func (o *Owner) absent() Reading {
	return o.withDefaults(Reading{Battery: -1})
}

func (o *Owner) logf(format string, args ...any) {
	if o.Logf != nil {
		o.Logf(format, args...)
	}
}

func (o *Owner) now() time.Time {
	if o.Now != nil {
		return o.Now()
	}
	return time.Now()
}

func (o *Owner) version() string {
	if o.Version == "" {
		return "dev"
	}
	return o.Version
}

func (o *Owner) ghubRunning() bool {
	if o.Running == nil {
		return true
	}
	running, err := o.Running(procs.GHub)
	if err != nil {
		return true
	}
	for _, name := range procs.GHub {
		if running[name] {
			return true
		}
	}
	return false
}

func gone(err error) bool {
	if errors.Is(err, hidpp.ErrTimeout) || errors.Is(err, device.ErrDisconnected) {
		return true
	}
	var he *hidpp.Error
	return errors.As(err, &he) && he.Legacy
}

func notFound(err error) error {
	if err != nil && gone(err) {
		return fmt.Errorf("%w: %v", ErrNotFound, err)
	}
	return err
}

func missing(err error, found bool) error {
	if errors.Is(err, device.ErrDisconnected) || !found {
		return notFound(err)
	}
	return err
}

type conn struct {
	d        *hidpp.Device
	name     string
	protocol string
}

const measuredName = "G703 LIGHTSPEED Wireless Gaming Mouse w/ HERO"

func supported(name string, desc hidpp.Description) bool {
	return strings.HasPrefix(name, "G703") && asMeasured(desc)
}

func asMeasured(desc hidpp.Description) bool {
	return desc.MemoryModel == 1 && desc.ProfileFormat == 4 && desc.MacroFormat == 1 &&
		desc.Buttons == g703.Buttons && desc.SectorSize == g703.SectorSize
}

func (o *Owner) open() (*conn, error) {
	was := o.verdict()
	c, err := o.connect()
	var refused *device.LayoutError
	if errors.As(err, &refused) && o.ghubRunning() {
		err = fmt.Errorf("%w: %v", ErrGHub, err)
	}
	o.see(was, err)
	return c, err
}

func (o *Owner) see(was Verdict, err error) {
	if o.judge.Now == nil {
		o.judge.Now, o.judge.Logf = o.now, o.logf
	}
	if errors.Is(err, ErrGHub) {
		o.judge.See(nil)
	} else {
		o.judge.Weigh(err, ErrNotFound)
	}
	v := o.verdict()
	if v == was {
		return
	}
	if v.Refusal.Kind == device.Failed || v.Refusal.Kind == device.Silent {
		o.logf("%v", err)
	}
	if o.OnVerdict != nil {
		o.OnVerdict(v)
	}
}

func (o *Owner) verdict() Verdict { return Verdict{o.Refusal(), o.Undecided()} }

func (o *Owner) Refusal() device.Refusal { return o.judge.Refusal() }

func (o *Owner) Undecided() bool { return o.judge.Undecided() }

func (o *Owner) connect() (*conn, error) {
	if o.Open == nil {
		return nil, ErrNotFound
	}
	d, err := o.Open()
	if errors.Is(err, hidpp.ErrNotFound) || errors.Is(err, hidpp.ErrUnsupported) {
		return nil, fmt.Errorf("%w: %w", ErrNotFound, err)
	}
	if err != nil {
		return nil, fmt.Errorf("mouse: %w", err)
	}
	fail := func(err error) (*conn, error) {
		d.Close()
		if d.Wired() && errors.Is(err, hidpp.ErrTimeout) {
			return nil, fmt.Errorf("%w: %w", device.ErrTimeout, err)
		}
		return nil, notFound(err)
	}
	major, minor, err := d.Ping()
	if err != nil {
		return fail(err)
	}
	o.judge.Answered()
	name, err := d.Name()
	if err != nil && !errors.Is(err, hidpp.ErrNoFeature) {
		return fail(err)
	}
	var desc hidpp.Description
	if err == nil {
		desc, err = d.OnboardDescription()
		if err != nil && !errors.Is(err, hidpp.ErrNoFeature) {
			return fail(err)
		}
	}
	if name == measuredName && (err != nil || !asMeasured(desc)) {
		problem := "no onboard profiles"
		if err == nil {
			problem = fmt.Sprintf("an onboard memory of model %d, profile format %d, macro format %d, %d buttons and sectors of %d bytes",
				desc.MemoryModel, desc.ProfileFormat, desc.MacroFormat, desc.Buttons, desc.SectorSize)
		}
		return fail(fmt.Errorf("%w: %w", ErrNotFound, hidpp.WiredLayout.Refuse(problem, nil)))
	}
	if err != nil || !supported(name, desc) {
		if !o.otherLogged {
			o.otherLogged = true
			o.logf("mouse: another device answers in place of the G703: %q", name)
		}
		return fail(fmt.Errorf("%w: another device answers in place of the G703", ErrNotFound))
	}
	return &conn{d: d, name: name, protocol: fmt.Sprintf("%d.%d", major, minor)}, nil
}

func readDirectory(d *hidpp.Device) (raw []byte, entries []g703.Entry, err error) {
	raw, err = d.ReadSector(0x0000, g703.SectorSize)
	if err != nil {
		return nil, nil, err
	}
	entries, err = g703.ParseDirectory(raw)
	if err != nil {
		return raw, nil, nil
	}
	return raw, entries, nil
}

func enabled(entries []g703.Entry, sector uint16) bool {
	if sector == 0 {
		return false
	}
	for _, e := range entries {
		if e.Sector == sector && e.Enabled {
			return true
		}
	}
	return false
}

func shown(entries []g703.Entry, current uint16) uint16 {
	if enabled(entries, current) {
		return current
	}
	for _, e := range entries {
		if enabled(entries, e.Sector) {
			return e.Sector
		}
	}
	return 0
}

func (o *Owner) withDefaults(r Reading) Reading {
	if o.Dir == "" {
		return r
	}
	have, err := haveDefaults(o.Dir)
	r.Defaults = have && err == nil
	if r.Defaults {
		r.Info, _ = ReadDefaultsInfo(o.Dir)
	}
	return r
}

func (o *Owner) readOn(c *conn, ghub bool) (Reading, error) {
	r := o.withDefaults(Reading{Found: true, Name: c.name, Protocol: c.protocol, Battery: -1})
	mode, err := c.d.OnboardMode()
	if err != nil {
		return Reading{}, err
	}
	r.Mode = mode
	r.GHub = ghub || mode != hidpp.ModeOnboard
	current, err := c.d.CurrentProfile()
	if err != nil {
		return Reading{}, err
	}
	_, entries, err := readDirectory(c.d)
	if err != nil {
		return Reading{}, err
	}
	r.Sector = shown(entries, current)
	if r.Sector != 0 {
		r.Base, err = c.d.ReadSector(r.Sector, g703.SectorSize)
		if err != nil {
			return Reading{}, err
		}
		if p, err := g703.Parse(r.Base); err == nil {
			r.Profile, r.Readable = p, true
		}
	}
	if r.Battery, err = battery(c.d); !gone(err) {
		if r.Battery >= 0 && o.OnBattery != nil {
			o.OnBattery(Battery{Percent: r.Battery})
		}
		if r.DPI, err = dpiChoices(c.d); !gone(err) {
			r.Rates, _ = rates(c.d)
		}
	}
	o.logf("mouse: read sector %04x, mode %02x", r.Sector, mode)
	return r, nil
}

func battery(d *hidpp.Device) (int, error) {
	mv, flags, err := d.BatteryVoltage()
	if err != nil || g703.Charging(flags) {
		return -1, err
	}
	percent, ok := g703.BatteryPercent(mv)
	if !ok {
		return -1, nil
	}
	return percent, nil
}

func dpiChoices(d *hidpp.Device) (g703.DPIChoices, error) {
	n, err := d.SensorCount()
	if err != nil {
		return g703.DPIChoices{}, err
	}
	if n == 0 {
		return g703.DPIChoices{}, errors.New("mouse: the mouse has no DPI sensor")
	}
	words, err := d.DPIList(0)
	if err != nil {
		return g703.DPIChoices{}, err
	}
	return g703.ParseDPIList(words)
}

func rates(d *hidpp.Device) ([]byte, error) {
	flags, err := d.ReportRates()
	if err != nil {
		return nil, err
	}
	ms := g703.RatesMillis(flags)
	if ms == nil {
		return nil, errors.New("mouse: the mouse offers no report rate")
	}
	return ms, nil
}

func (o *Owner) fresh(c *conn, ghub bool) Reading {
	r, err := o.readOn(c, ghub)
	if err != nil {
		return o.absent()
	}
	return r
}

func (o *Owner) WaitIdle() {
	o.mu.Lock()
	o.mu.Unlock()
}

func (o *Owner) Check() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	c, err := o.open()
	if err != nil {
		return errors.Is(err, ErrGHub)
	}
	c.d.Close()
	return true
}

func (o *Owner) Read() (Reading, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	ghub := o.ghubRunning()
	c, err := o.open()
	if errors.Is(err, ErrNotFound) {
		return o.absent(), nil
	}
	if errors.Is(err, ErrGHub) {
		r := o.absent()
		r.Found, r.GHub = true, true
		return r, nil
	}
	if err != nil {
		return Reading{}, err
	}
	defer c.d.Close()
	r, err := o.readOn(c, ghub)
	if err != nil && gone(err) {
		return o.absent(), nil
	}
	if err != nil {
		return Reading{}, fmt.Errorf("mouse: %w", err)
	}
	return r, nil
}
