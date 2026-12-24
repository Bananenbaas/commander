// SPDX-License-Identifier: GPL-2.0-or-later

// Package mouse is the owner of the Logitech G703 in Commander's process.
// It opens the mouse on demand and closes it when the work is done, does
// one thing at a time and has no loop: the mouse needs nothing while nobody
// changes it. It reads the mouse into one value, writes a profile sector
// with a read back, keeps the mouse defaults in the configuration folder
// and writes them back. While G HUB is in charge nothing is written. The
// onboard mode is set only right after a save or a restore, to host and
// straight back, so the mouse loads its profile again. After the user
// switched the Logitech LampArray Service off, the mouse is put in control
// of its own lamps again (GiveLampsBack).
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

// ID is the mouse's device id in the window's calls.
const ID = "g703"

var (
	ErrNotFound   = errors.New("mouse: not found")
	ErrGHub       = errors.New("mouse: G HUB is in charge")
	ErrChanged    = errors.New("mouse: the mouse no longer holds what the edit started from")
	ErrUnreadable = errors.New("mouse: the profile in the mouse cannot be read")
	ErrNotOffered = errors.New("mouse: the mouse does not offer that value")
	ErrNoDefaults = errors.New("mouse: no mouse defaults")
	ErrReadBack   = errors.New("mouse: the mouse did not take the change")
	// ErrDefaultsNotSaved: the files of the mouse defaults could not be
	// written, so a first save wrote nothing to the mouse.
	ErrDefaultsNotSaved = errors.New("mouse: the files of the mouse defaults could not be written")
	// ErrDefaultsUnreadable: the saved mouse defaults are there but cannot
	// be read or are not whole.
	ErrDefaultsUnreadable = errors.New("mouse: the saved mouse defaults cannot be read")
	// ErrNotLoaded: what was written is in the mouse, but the mouse did not
	// take its profile when it was selected.
	ErrNotLoaded = errors.New("mouse: the mouse did not load its profile")
)

// Owner is Commander's G703.
type Owner struct {
	Dir     string // the configuration folder
	Version string // for defaults.toml; "dev" when empty
	Open    func() (*hidpp.Device, error)
	// Running reports which of the named processes run. nil, or an error,
	// counts as G HUB running: nothing is written then.
	Running func(names []string) (map[string]bool, error)
	Now     func() time.Time                 // nil: time.Now
	Logf    func(format string, args ...any) // nil discards
	// OnBattery, when set, gets the level each time a read of the mouse for
	// the window gave one, so the battery in the notification area knows
	// it too. It runs while the mouse is held and must not use the owner.
	OnBattery func(Battery)
	OnVerdict func(Verdict)

	mu          sync.Mutex // one piece of work at a time
	otherLogged bool       // another device was logged
	judge       device.Judge
}

type Verdict struct {
	Refusal   device.Refusal
	Undecided bool
}

// Reading is the mouse as read.
type Reading struct {
	Found    bool
	Name     string
	Protocol string // "4.2"
	Mode     byte
	// GHub: the mouse reads mode 02, a G HUB process runs, or the
	// processes could not be listed. Nothing is written then.
	GHub     bool
	Sector   uint16        // the profile sector shown
	Base     []byte        // its 255 bytes as read
	Readable bool          // the CRC of Base matches
	Profile  *g703.Profile // nil unless Readable
	// What the mouse offers and its battery, read after the profile; each
	// is "not known" when its feature is missing or does not answer.
	Battery  int             // percent; -1: not known
	DPI      g703.DPIChoices // zero value: not known
	Rates    []byte          // ms; nil: not known
	Defaults bool            // the mouse defaults exist
	Info     Info
}

// absent is a Reading of a mouse that was not read.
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

// ghubRunning reports whether a G HUB process runs, or whether that cannot
// be known.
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

// gone reports whether err means that the mouse cannot be reached: no
// answer, the receiver answering for it, or the receiver (or the mouse on
// its cable) pulled out while Commander talked to it.
func gone(err error) bool {
	if errors.Is(err, hidpp.ErrTimeout) || errors.Is(err, device.ErrDisconnected) {
		return true
	}
	var he *hidpp.Error
	return errors.As(err, &he) && he.Legacy
}

// notFound turns an error that means the mouse is gone into ErrNotFound.
func notFound(err error) error {
	if err != nil && gone(err) {
		return fmt.Errorf("%w: %v", ErrNotFound, err)
	}
	return err
}

// missing is notFound for an error in the middle of a save or a restore,
// after which the mouse was read again (found): a receiver pulled out
// means the mouse is gone, but a request without an answer only when the
// mouse is not found again after it. A mouse that answers again keeps err
// as it is.
func missing(err error, found bool) error {
	if errors.Is(err, device.ErrDisconnected) || !found {
		return notFound(err)
	}
	return err
}

// conn is an open connection to the supported mouse.
type conn struct {
	d        *hidpp.Device
	name     string
	protocol string
}

const measuredName = "G703 LIGHTSPEED Wireless Gaming Mouse w/ HERO"

// supported reports whether the description is the one of the measured
// G703.
func supported(name string, desc hidpp.Description) bool {
	return strings.HasPrefix(name, "G703") && asMeasured(desc)
}

func asMeasured(desc hidpp.Description) bool {
	return desc.MemoryModel == 1 && desc.ProfileFormat == 4 && desc.MacroFormat == 1 &&
		desc.Buttons == g703.Buttons && desc.SectorSize == g703.SectorSize
}

func (o *Owner) open() (*conn, error) {
	c, err := o.connect()
	var refused *device.LayoutError
	if errors.As(err, &refused) && o.ghubRunning() {
		err = fmt.Errorf("%w: %v", ErrGHub, err)
	}
	o.see(err)
	return c, err
}

func (o *Owner) see(err error) {
	if o.judge.Now == nil {
		o.judge.Now, o.judge.Logf = o.now, o.logf
	}
	was := o.verdict()
	o.judge.See(err)
	if v := o.verdict(); v != was && o.OnVerdict != nil {
		o.OnVerdict(v)
	}
}

func (o *Owner) verdict() Verdict { return Verdict{o.Refusal(), o.Undecided()} }

func (o *Owner) Refusal() device.Refusal { return o.judge.Refusal() }

func (o *Owner) Undecided() bool { return o.judge.Undecided() }

// connect opens the mouse and makes sure it is the supported one: one ping,
// its name and the onboard description. ErrNotFound (wrapped) when it is
// not there, is another device or has other firmware than Commander knows
// (a device.LayoutError); the connection is closed then.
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
		return nil, err
	}
	major, minor, err := d.Ping()
	if err != nil {
		return fail(notFound(err))
	}
	// A device without the name or the onboard profiles is another device.
	name, err := d.Name()
	if err != nil && !errors.Is(err, hidpp.ErrNoFeature) {
		return fail(notFound(err))
	}
	var desc hidpp.Description
	if err == nil {
		desc, err = d.OnboardDescription()
		if err != nil && !errors.Is(err, hidpp.ErrNoFeature) {
			return fail(notFound(err))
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

// readDirectory reads sector 0000. entries is nil when it cannot be
// parsed.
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

// enabled reports whether sector is an enabled profile of the directory.
// Sector 0000, the directory itself, never is.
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

// shown is the profile sector the page shows: the current one when it is
// enabled in the directory, else the first enabled entry; 0 for none.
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

// withDefaults sets whether the mouse defaults exist.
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

// readOn reads the mouse on an open connection: the mode, the current
// profile, the directory and the profile sector shown, then the battery,
// the DPI choices and the report rates.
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
	// None of the three is an error. When the mouse stops answering, the
	// rest is not asked, so a mouse switched off now costs one wait.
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

// battery reads the level in percent; -1 when it is not known: the
// feature is missing or does not answer, the battery charges, or the
// voltage is not believable. err is the request's error.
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

// dpiChoices reads the DPI values the first sensor offers. The zero value,
// with or without an error, means they are not known.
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

// rates reads the report intervals the mouse offers, in ms. nil, with or
// without an error, means they are not known.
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

// fresh reads the mouse again on c for an outcome; a failure gives a
// Reading that is not Found.
func (o *Owner) fresh(c *conn, ghub bool) Reading {
	r, err := o.readOn(c, ghub)
	if err != nil {
		return o.absent()
	}
	return r
}

// Check reports whether Read finds the mouse, by the same test.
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

// Read reads the mouse into one value. A mouse that is not there is a
// Reading with Found false and no error.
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
