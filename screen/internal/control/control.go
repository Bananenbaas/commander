// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/audio"
	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/bridge"
	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/deviceupdate"
	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/gigabyte"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/plugin"
	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/store"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
	"github.com/Bananenbaas/commander/screen/internal/winsvc"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

func replugText(n module.DeviceName) string {
	return n.Bare() + " not responding"
}

func notInUseText(n module.DeviceName) string {
	return n.Bare() + " not in use by Commander"
}

const eventBuffer = 16

const HelpURL = "https://github.com/Bananenbaas/commander/issues/new/choose"

const ProjectURL = "https://github.com/Bananenbaas/commander"

type Deps struct {
	AutoPlugins     func() (bool, error)
	SetAutoPlugins  func(bool) error
	DeviceUpdates   *deviceupdate.Checker
	Stopping        context.Context
	Version         string
	Updated         bool
	Dir             string
	IsFolder        func(path string) bool
	Load            func(dir string) (*layout.Config, error)
	Autostart       func() (bool, error)
	SetAutostart    func(on bool) error
	CheckUpdates    func() (bool, error)
	SetCheckUpdates func(on bool) error
	Theme           func() (string, error)
	SetTheme        func(string) error
	CheckNow        func(ctx context.Context) error
	Offered         func() (tag, url string, ok bool)
	Install         func(ctx context.Context) error
	Open            func(path string) error
	Reload          func()
	Apply           func()
	LogPath         string
	LogErr          error
	Portable        bool
	Logf            func(format string, args ...any)

	Follow    func() (string, error)
	SetFollow func(string) error

	SideWidth    func() (int, error)
	SetSideWidth func(int) error

	ShowDisconnected    func() (bool, error)
	SetShowDisconnected func(bool) error

	ProfileOrder    func() ([]string, error)
	SetProfileOrder func([]string) error

	Mixer   func() (system audio.Session, programs []audio.Session, ok bool, err error)
	Running func() ([]procs.Proc, error)

	DefaultsInfo      func() (info defaults.Info, ok bool, err error)
	RestoreDefaults   func()
	PutProfilesBack   func()
	KeepAsIs          func()
	SaveDefaultsAgain func()
	FactoryReset      func()
	SaveToKB7         func()

	Mouse *mouse.Owner

	ServiceState  func(name string) (winsvc.State, error)
	SwitchService func(name string, on bool) error

	PadReload func()

	Modules *module.Registry

	Plugins Plugins

	BatteryTray       func() (string, error)
	SetBatteryTray    func(id string) error
	BatteryDevices    func() []BatteryDevice
	BatteryLevel      func(id string) battery.Level
	BatteryOwnIcon    func() (bool, error)
	SetBatteryOwnIcon func(own bool) error

	LogDetail     func() (string, error)
	SetLogDetail  func(level string) error
	LogLimit      func() (mb int, none bool, err error)
	SetLogLimit   func(mb int) error
	SetLogNoLimit func(none bool) error
	LogsSize      func() int64

	FolderHasSettings func(dir string) (bool, error)
	ChangeFolder      func(dir string) error
	SetLogFolder      func(dir string) (string, error)
}

type Service struct {
	d Deps

	logMu   sync.Mutex
	logPath string

	mu          sync.Mutex
	st          supervisor.State
	closed      bool
	defaultsErr string
	unplugOver  bool
	savedNote   string
	savedCount  int
	pending     supervisor.State
	hasPending  bool

	mouseConnected bool
	mouseSeen      bool
	mouseChecking  bool
	mouseChecked   *mouse.Owner
	mouseRefusal   device.Refusal
	mouseSwitches  int
	mouseAgain     *time.Timer

	serviceMu  sync.Mutex
	svcMu      sync.Mutex
	svcRunning map[string]bool
	svcUntil   map[string]time.Time
	svcStarts  map[string]bool
	now        func() time.Time

	pad     displaypad.Status
	padSeen bool

	board       gigabyte.Status
	boardSeen   bool
	everest     module.EverestStatus
	everestSeen bool

	kb7Seen bool

	pluginMark string
	pluginsCut string

	wake    chan struct{}
	done    chan struct{}
	stopped chan struct{}

	bmu        sync.Mutex
	batching   bool
	batched    store.Change
	batchTimer *time.Timer

	qmu    sync.Mutex
	events chan bridge.Message

	mixMu  sync.Mutex
	mixErr string

	work *workList

	profiles profileOrder
}

func New(d Deps) *Service {
	if d.IsFolder == nil {
		d.IsFolder = isFolder
	}
	s := &Service{
		d:       d,
		logPath: d.LogPath,
		st:      supervisor.State{Run: run.Status{Profile: -1}},
		events:  make(chan bridge.Message, eventBuffer),
		wake:    make(chan struct{}, 1),
		done:    make(chan struct{}),
		stopped: make(chan struct{}),

		svcRunning: map[string]bool{},
		svcUntil:   map[string]time.Time{},
		svcStarts:  map[string]bool{},
		now:        time.Now,
	}
	s.work = newWorkList(s.push)
	s.readProfileOrder()
	panics.Go(s.worker)
	mark := folderMark(d.Dir)
	tick := time.NewTicker(watchEvery)
	go func() { defer panics.Log(); s.watch(mark, tick) }()
	return s
}

var watchEvery = 2 * time.Second

func (s *Service) watch(last string, t *time.Ticker) {
	defer t.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-t.C:
		}
		m := folderMark(s.d.Dir)
		if m == last {
			continue
		}
		last = m
		s.mu.Lock()
		if !s.closed {
			s.pending, s.hasPending = s.st, true
		}
		s.mu.Unlock()
		select {
		case s.wake <- struct{}{}:
		default:
		}
	}
}

func folderMark(dir string) string { return layout.FolderMark(dir) }

func (s *Service) Close() {
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		if s.mouseAgain != nil {
			s.mouseAgain.Stop()
		}
		close(s.done)
	}
	s.mu.Unlock()
	s.work.close()
}

func (s *Service) Events() chan bridge.Message { return s.events }

const batchLimit = time.Minute

func (s *Service) saveBegin() {
	s.saveEnd()
	s.bmu.Lock()
	defer s.bmu.Unlock()
	s.batching, s.batched = true, store.NoChange
	s.batchTimer = time.AfterFunc(batchLimit, func() { defer panics.Log(); s.saveEnd() })
}

func (s *Service) saveEnd() {
	s.bmu.Lock()
	change, was := s.batched, s.batching
	s.batching, s.batched = false, store.NoChange
	if s.batchTimer != nil {
		s.batchTimer.Stop()
		s.batchTimer = nil
	}
	s.bmu.Unlock()
	if was {
		s.act(change)
	}
}

func (s *Service) changed(c store.Change) {
	s.bmu.Lock()
	if s.batching {
		s.batched = max(s.batched, c)
		s.bmu.Unlock()
		return
	}
	s.bmu.Unlock()
	s.act(c)
}

func (s *Service) act(c store.Change) {
	switch s.noUpload(c) {
	case store.Reload:
		if s.d.Reload != nil {
			s.d.Reload()
		}
	case store.Apply:
		if s.d.Apply != nil {
			s.d.Apply()
		}
	}
}

func (s *Service) logf(format string, args ...any) {
	if s.d.Logf != nil {
		s.d.Logf(format, args...)
	}
}

func (s *Service) SetState(st supervisor.State) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.st = st
	if kb7Reached(st) || kb7Refused(st) {
		s.kb7Seen = true
	}
	switch {
	case st.Defaults && st.Err != "":
		s.defaultsErr = st.Err
	case st.Err != s.defaultsErr:
		s.defaultsErr = ""
	}
	s.noteUnplug(st)
	s.noteSaved(st)
	s.pending, s.hasPending = st, true
	s.mu.Unlock()
	if s.d.DeviceUpdates != nil {
		s.d.DeviceUpdates.Seen(st.Run.USBRelease)
	}
	s.work.setKB7(kb7Work(st))
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Service) errorFrom(st supervisor.State) string {
	if st.Err == "" {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if st.Defaults || st.Err == s.defaultsErr {
		return errorFromDefaults
	}
	return ""
}

func (s *Service) worker() {
	defer close(s.stopped)
	for {
		select {
		case <-s.done:
			return
		case <-s.wake:
		}
		s.mu.Lock()
		st, ok := s.pending, s.hasPending
		s.hasPending = false
		s.mu.Unlock()
		if !ok {
			continue
		}
		data, err := bridge.Encode(s.state(st))
		if err != nil {
			s.logf("control: state event: %v", err)
			continue
		}
		if len(data) > maxStateEvent {
			s.logf("control: a state event of %d bytes is too long for the window; it keeps the state it has", len(data))
		}
		select {
		case <-s.done:
			return
		default:
		}
		s.push(bridge.Message{Event: "state", Data: data})
	}
}

func (s *Service) Show() {
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if !closed {
		s.push(bridge.Message{Event: "show"})
	}
}

func (s *Service) UpdateFound() {
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return
	}
	data, err := bridge.Encode(s.update())
	if err != nil {
		s.logf("control: update event: %v", err)
		return
	}
	s.push(bridge.Message{Event: "update", Data: data})
}

func (s *Service) push(m bridge.Message) {
	s.qmu.Lock()
	defer s.qmu.Unlock()
	for {
		select {
		case s.events <- m:
			return
		default:
		}
		select {
		case <-s.events:
		default:
		}
	}
}

func (s *Service) DropEvents() {
	s.qmu.Lock()
	defer s.qmu.Unlock()
	for {
		select {
		case <-s.events:
		default:
			return
		}
	}
}

func ProgressText(p apply.Progress) string {
	return ProgressTextFor(p, kb7ProductName)
}

func ProgressTextFor(p apply.Progress, n module.DeviceName) string {
	at := min(p.Done+1, p.Total)
	switch p.Stage {
	case apply.StagePictures:
		return fmt.Sprintf("Sending pictures to %s: %d of %d", n.InSentence(), at, p.Total)
	case apply.StageButtons:
		return fmt.Sprintf("Saving buttons: profile %d of %d", at, p.Total)
	case apply.StageStored:
		return "Saving lighting and names"
	case apply.StageDefaults:
		return fmt.Sprintf("Restoring default settings: profile %d of %d", at, p.Total)
	case apply.StageFinishing:
		return "Finishing"
	}
	return ""
}

func StatusText(st supervisor.State) string {
	return StatusTextFor(st, kb7ProductName)
}

func StatusTextFor(st supervisor.State, n module.DeviceName) string {
	switch st.Phase {
	case supervisor.Starting:
		return "Starting"
	case supervisor.Running:
		switch {
		case st.Reloading:
			return "Working on " + n.InSentence()
		case st.Run.Waiting == "keyboard":
			return n.Bare() + " not connected"
		case st.Run.Waiting == "Swarm II":
			return "Waiting for Swarm II to close"
		case st.Run.Waiting == run.WaitReplug, st.Run.Waiting == run.WaitIncomplete:
			return replugText(n)
		case st.Run.Waiting == run.WaitFirmware:
			return notInUseText(n)
		case st.Run.Waiting != "":
			return "Waiting for " + st.Run.Waiting
		case st.Run.Name != "":
			return st.Run.Name
		case st.Run.Profile >= 0:
			return fmt.Sprintf("Profile %d", st.Run.Profile+1)
		}
		return "Starting"
	case supervisor.Applying:
		if text := ProgressTextFor(st.Progress, n); text != "" {
			return text
		}
		if st.Defaults {
			return "Working on " + n.InSentence()
		}
		return "Saving to " + n.InSentence()
	case supervisor.Failed:
		return n.Bare() + " error"
	case supervisor.Stopped:
		return "Stopped"
	case supervisor.Resting:
		switch st.RestKind {
		case defaults.RestAsIs:
			return notInUseText(n)
		case defaults.RestFactory:
			return n.Bare() + " on factory settings"
		}
		return n.Bare() + " on default settings"
	}
	return st.Phase.String()
}

type keyboardInfo struct {
	Connected    bool   `json:"connected"`
	Waiting      string `json:"waiting"`
	Profile      int    `json:"profile"`
	Name         string `json:"name"`
	Game         string `json:"game"`
	Rest         bool   `json:"rest"`
	RestKind     string `json:"restKind"`
	Changed      bool   `json:"changed"`
	ChangedBy    string `json:"changedBy"`
	Owed         bool   `json:"owed,omitempty"`
	SaveError    string `json:"saveError,omitempty"`
	NoAnswer     bool   `json:"noAnswer,omitempty"`
	NotConnected bool   `json:"notConnected,omitempty"`
	Unsupported  bool   `json:"unsupported,omitempty"`
	SaveFails    int    `json:"saveFails,omitempty"`
	Unplug       string `json:"unplug,omitempty"`
	Saved        string `json:"saved,omitempty"`
	SavedCount   int    `json:"savedCount,omitempty"`
	ScreenOff    int    `json:"screenOff"`
	ScreenFailed string `json:"screenFailed"`

	Names []string `json:"names,omitempty"`
}

type kb7Info struct {
	Update         *deviceupdate.Notice `json:"update,omitempty"`
	ScreenOffAfter int                  `json:"screenOffAfter"`
	Places         int                  `json:"places"`
	InUse          int                  `json:"inUse"`
	PlacesVersion  string               `json:"placesVersion"`
}

type profileInfo struct {
	Number  int    `json:"number"`
	Name    string `json:"name"`
	File    string `json:"file"`
	Buttons int    `json:"buttons"`
	Lit     bool   `json:"lit"`
}

type gameInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Program string `json:"program"`
	KB7     *int   `json:"kb7"`
	File    string `json:"file"`
}

type desktopInfo struct {
	Name string `json:"name"`
	KB7  int    `json:"kb7"`
}

type progressInfo struct {
	Stage string `json:"stage"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
	Text  string `json:"text"`
}

const errorFromDefaults = "defaults"

type deviceInfo struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Known      bool     `json:"known"`
	Connected  bool     `json:"connected"`
	Renamed    bool     `json:"renamed,omitempty"`
	Status     string   `json:"status,omitempty"`
	Tone       string   `json:"tone,omitempty"`
	Held       bool     `json:"held,omitempty"`
	Refused    []string `json:"refused,omitempty"`
	Unanswered bool     `json:"unanswered,omitempty"`
	Failed     bool     `json:"failed,omitempty"`
	Battery    string   `json:"battery,omitempty"`
}

type moduleInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Product string `json:"product"`
	Lead    string `json:"lead"`
	On      bool   `json:"on"`
	Renamed bool   `json:"renamed"`
	Buttons bool   `json:"buttons"`
}

type stateInfo struct {
	Version       string          `json:"version"`
	Phase         string          `json:"phase"`
	Status        string          `json:"status"`
	Failed        bool            `json:"failed"`
	Error         string          `json:"error"`
	ErrorFrom     string          `json:"errorFrom"`
	Progress      *progressInfo   `json:"progress,omitempty"`
	Reloading     bool            `json:"reloading,omitempty"`
	Keyboard      keyboardInfo    `json:"keyboard"`
	Devices       []deviceInfo    `json:"devices"`
	Folder        string          `json:"folder"`
	LoadError     string          `json:"loadError"`
	Profiles      []profileInfo   `json:"profiles"`
	Games         []gameInfo      `json:"games"`
	Desktop       desktopInfo     `json:"desktop"`
	KB7           kb7Info         `json:"kb7"`
	DisplayPad    *padInfo        `json:"displaypad,omitempty"`
	Everest       *everestInfo    `json:"everest,omitempty"`
	Motherboard   *boardInfo      `json:"motherboard,omitempty"`
	Modules       []moduleInfo    `json:"modules,omitempty"`
	Plugins       []plugin.Info   `json:"plugins"`
	PluginUpdates *plugin.Updates `json:"pluginUpdates,omitempty"`
	ActiveGame    *activeGameInfo `json:"activeGame"`
}

func (s *Service) state(st supervisor.State) stateInfo {
	kb7 := s.kb7Listed(st)
	out := stateInfo{
		Version:       s.d.Version,
		Keyboard:      keyboardInfo{Profile: -1},
		Devices:       []deviceInfo{},
		Folder:        s.d.Dir,
		Profiles:      []profileInfo{},
		Games:         []gameInfo{},
		Desktop:       desktopInfo{Name: "Desktop"},
		Plugins:       s.pluginList(),
		PluginUpdates: s.pluginUpdates(),
	}
	if kb7 {
		if s.d.DeviceUpdates != nil {
			n := s.d.DeviceUpdates.Status()
			out.KB7.Update = &n
		}
		out.Phase = kb7Phase(st).String()
		name := s.kb7Naming()
		out.Status = StatusTextFor(st, name)
		out.Failed = st.Phase == supervisor.Failed
		out.Reloading = st.Phase == supervisor.Running && st.Reloading
		out.Error = st.Err
		out.Keyboard = keyboardInfo{
			Connected: kb7Reached(st),
			Waiting:   st.Run.Waiting,
			Profile:   st.Run.Profile,
			Name:      st.Run.Name,
			Game:      st.Run.Game,
			Rest:      st.Rest,
			RestKind:  st.RestKind,
			Changed:   st.Changed,
			ChangedBy: st.ChangedBy,
			SaveFails: st.SaveFails,
			Unplug:    s.unplugAdvice(st, name),
		}
		out.Keyboard.Saved, out.Keyboard.SavedCount = s.savedLine(name)
		if !st.Rest {
			out.Keyboard.Owed, out.Keyboard.SaveError, out.Keyboard.NoAnswer, out.Keyboard.NotConnected, out.Keyboard.Unsupported = st.Owed, st.SaveErr, st.NoAnswer, st.NotConnected, st.Unsupported
		}
		out.ErrorFrom = s.errorFrom(st)
		if out.Keyboard.Connected {
			out.Keyboard.ScreenOff, out.Keyboard.ScreenFailed, out.Keyboard.Names = st.Run.ScreenOff, st.Run.ScreenFailed, namesOn(st.Run)
		}
		entry := deviceInfo{ID: deviceKB7, Name: name.Name, Renamed: name.Given, Known: true, Connected: out.Keyboard.Connected}
		if kb7Refused(st) {
			entry.refuse(name, st.Run.Refusal)
		}
		out.Devices = append(out.Devices, entry)
		if text := ProgressTextFor(st.Progress, name); text != "" && st.Phase == supervisor.Applying {
			out.Progress = &progressInfo{Stage: st.Progress.Stage, Done: st.Progress.Done, Total: st.Progress.Total, Text: text}
		}
	}
	if s.mouseOwner() != nil {
		out.Devices = append(out.Devices, s.mouseEntry(s.mouseNow()))
	}
	var pad displaypad.Status
	padOn := s.padOn()
	if padOn {
		s.mu.Lock()
		ps, seen := s.pad, s.padSeen
		s.mu.Unlock()
		out.Devices = append(out.Devices, s.padEntry(ps, seen))
		pi := padState(s.d.Dir, ps)
		out.DisplayPad = &pi
		pad = ps
	}
	out.ActiveGame = activeGame(out.Keyboard, kb7, pad, padOn)
	s.addEverest(&out)
	if _, m, ok := s.boardOwner(); ok {
		s.mu.Lock()
		st, seen := s.board, s.boardSeen
		s.mu.Unlock()
		out.Devices = append(out.Devices, s.boardEntry(m, st, seen))
		bi := boardState(s.d.Dir, st, m)
		out.Motherboard = &bi
	}
	out.Devices = s.devicesInOrder(out.Devices)
	s.addBatteries(out.Devices)
	out.Modules = s.modules()
	cfg, disk, err := s.configs()
	if err != nil {
		out.LoadError = err.Error()
		return out
	}
	s.everestProfiles(&out, cfg, disk)
	if kb7 {
		for _, p := range cfg.Profiles {
			out.Profiles = append(out.Profiles, profileInfo{
				Number: int(p.Number), Name: profileNameOf(cfg, p.Number), File: p.File,
				Buttons: len(p.Buttons), Lit: p.Light != nil,
			})
		}
		sort.SliceStable(out.Profiles, func(i, j int) bool { return out.Profiles[i].Number < out.Profiles[j].Number })
		out.KB7.ScreenOffAfter = cfg.KB7.ScreenOffAfter
		p := s.kb7PlacesOf(cfg, nil)
		out.KB7.Places, out.KB7.InUse, out.KB7.PlacesVersion = p.Max, len(p.Taken), store.PlacesVersion(cfg)
	}
	for _, g := range cfg.Games {
		gi := gameInfo{ID: gameID(cfg, g), Name: g.Name, Program: g.Program, File: g.File}
		if g.KB7 != nil {
			n := int(*g.KB7)
			gi.KB7 = &n
		}
		out.Games = append(out.Games, gi)
	}
	out.Games = s.gamesInOrder(out.Games)
	out.Desktop.KB7 = int(cfg.DesktopProfile())
	if cfg.Desktop != nil && cfg.Desktop.Name != "" {
		out.Desktop.Name = cfg.Desktop.Name
	}
	return out
}

func LogFailedText(err error) string { return "The log can't be written: " + err.Error() }

type updateInfo struct {
	Current   string `json:"current"`
	Available string `json:"available"`
	URL       string `json:"url"`
	Updated   string `json:"updated,omitempty"`
}

func UpdatedText(v string) string { return "Commander updated to " + v }

func validTheme(t string) bool { return t == "system" || t == "light" || t == "dark" }

func (s *Service) settings() (settingsInfo, error) {
	auto, err := s.d.Autostart()
	if err != nil {
		return settingsInfo{}, fmt.Errorf("settings: %w", err)
	}
	upd, err := s.d.CheckUpdates()
	if err != nil {
		return settingsInfo{}, fmt.Errorf("settings: %w", err)
	}
	autoPlugins := false
	if s.d.AutoPlugins != nil {
		autoPlugins, err = s.d.AutoPlugins()
		if err != nil {
			return settingsInfo{}, fmt.Errorf("settings: %w", err)
		}
	}
	devicesOn := upd
	if c := s.d.DeviceUpdates; c != nil {
		devicesOn, err = c.Enabled()
		if err != nil {
			return settingsInfo{}, fmt.Errorf("settings: %w", err)
		}
	}

	theme, err := s.d.Theme()
	if err != nil {
		return settingsInfo{}, fmt.Errorf("settings: %w", err)
	}
	if !validTheme(theme) {
		theme = "system"
	}
	battery, devices, err := s.batterySetting()
	if err != nil {
		return settingsInfo{}, fmt.Errorf("settings: %w", err)
	}
	own := false
	if s.d.BatteryOwnIcon != nil {
		if own, err = s.d.BatteryOwnIcon(); err != nil {
			return settingsInfo{}, fmt.Errorf("settings: %w", err)
		}
	}
	follow := gameswitch.LeadNone
	if s.d.Follow != nil {
		if follow, err = s.d.Follow(); err != nil {
			return settingsInfo{}, fmt.Errorf("settings: %w", err)
		}
		if !gameswitch.ValidLead(follow) {
			follow = gameswitch.LeadNone
		}
	}
	detail := appdata.LogNormal
	if s.d.LogDetail != nil {
		if detail, err = s.d.LogDetail(); err != nil {
			return settingsInfo{}, fmt.Errorf("settings: %w", err)
		}
		if detail != appdata.LogDetailed {
			detail = appdata.LogNormal
		}
	}
	limit, none := appdata.DefaultLogLimitMB, false
	if s.d.LogLimit != nil {
		if limit, none, err = s.d.LogLimit(); err != nil {
			return settingsInfo{}, fmt.Errorf("settings: %w", err)
		}
	}
	used := 0
	if s.d.LogsSize != nil {
		used = appdata.RoundMB(s.d.LogsSize())
	}
	side := appdata.DefaultSideWidth
	if s.d.SideWidth != nil {
		if side, err = s.d.SideWidth(); err != nil {
			return settingsInfo{}, fmt.Errorf("settings: %w", err)
		}
		side = appdata.ClampSideWidth(side)
	}
	disconnected, err := s.showDisconnected()
	if err != nil {
		return settingsInfo{}, fmt.Errorf("settings: %w", err)
	}
	logError := ""
	if s.d.LogErr != nil {
		logError = LogFailedText(s.d.LogErr)
	}
	return settingsInfo{LogError: logError, StartWithWindows: auto, CheckUpdates: upd, CheckDeviceUpdates: devicesOn, AutoPlugins: autoPlugins, Theme: theme, Follow: s.followed(follow), FollowDevices: s.followDevices(), Folder: s.d.Dir, LogPath: s.currentLogPath(),
		Portable: s.d.Portable, BatteryTray: battery, BatteryDevices: devices, BatteryOwnIcon: own,
		LogDetail: detail, LogLimitMB: limit, LogNoLimit: none, LogUsedMB: used, ShowDisconnected: disconnected,
		SideWidth: side, SideWidthMin: appdata.MinSideWidth, SideWidthMax: appdata.MaxSideWidth, SideWidthDefault: appdata.DefaultSideWidth}, nil
}

func validLogDetail(l string) bool { return l == appdata.LogNormal || l == appdata.LogDetailed }

func (s *Service) update() updateInfo {
	u := updateInfo{Current: s.d.Version}
	if tag, url, ok := s.d.Offered(); ok {
		u.Available, u.URL = tag, url
	}
	if s.d.Updated {
		u.Updated = UpdatedText(s.d.Version)
	}
	return u
}

func noArgs(args json.RawMessage) bool {
	a := bytes.TrimSpace(args)
	return len(a) == 0 || string(a) == "null" || string(a) == "{}"
}

var kb7Calls = map[string]bool{
	"deviceProfile": true, "saveDeviceProfile": true,
	"deviceLight": true, "saveDeviceLight": true, "lightFrames": true,
	"mixer":      true,
	"newProfile": true,
	"saveScreen": true,
	"defaults":   true, "restoreDefaults": true, "putProfilesBack": true, "keepAsIs": true, "saveDefaultsAgain": true, "factoryReset": true,
	"saveToKB7": true,
}

func (s *Service) Handle(ctx context.Context, call string, args json.RawMessage) (out any, err error) {
	end := s.work.begin(deviceArg(args), call)
	defer end()
	return s.logged(call, args, func() (any, error) {
		if kb7Calls[call] && !isPad(args) {
			return s.kb7Call(call, func() (any, error) { return s.handle(ctx, call, args) })
		}
		return s.handle(ctx, call, args)
	})
}

func (s *Service) logged(call string, args json.RawMessage, run func() (any, error)) (out any, err error) {
	began := time.Now()
	returned := false
	defer func() {
		if !returned {
			s.logPanic(call, time.Since(began))
			return
		}
		s.logCall(call, time.Since(began), out, err)
	}()
	detailAsked(call, args)
	defer func() {
		if returned {
			detailAnswered(call, out, err)
		}
	}()
	out, err = run()
	returned = true
	return out, err
}

func (s *Service) handle(ctx context.Context, call string, args json.RawMessage) (any, error) {
	switch call {
	case "alive":
		return nil, nil
	case "state":
		s.mu.Lock()
		st := s.st
		s.mu.Unlock()
		s.checkMouse()
		if s.d.Plugins != nil {
			s.d.Plugins.Refresh()
		}
		return s.state(st), nil
	case "settings":
		return s.settings()
	case "saveSettings":
		var a settingsChanges
		if !noArgs(args) {
			if err := json.Unmarshal(args, &a); err != nil {
				return nil, fmt.Errorf("saveSettings: bad arguments: %w", err)
			}
		}
		if a.Theme != nil && !validTheme(*a.Theme) {
			return nil, fmt.Errorf("saveSettings: unknown theme %q", *a.Theme)
		}
		if a.BatteryTray != nil {
			if err := s.checkBatteryTray(*a.BatteryTray); err != nil {
				return nil, fmt.Errorf("saveSettings: %w", err)
			}
		}
		if a.Follow != nil && !gameswitch.ValidLead(*a.Follow) {
			return nil, fmt.Errorf("saveSettings: unknown device to follow %q", *a.Follow)
		}
		if a.Follow != nil && s.d.SetFollow == nil {
			return nil, fmt.Errorf("saveSettings: following a device is not available")
		}
		if a.BatteryOwnIcon != nil && s.d.SetBatteryOwnIcon == nil {
			return nil, fmt.Errorf("saveSettings: the battery icon is not available")
		}
		if a.LogDetail != nil && !validLogDetail(*a.LogDetail) {
			return nil, fmt.Errorf("saveSettings: unknown log detail %q", *a.LogDetail)
		}
		if a.LogDetail != nil && s.d.SetLogDetail == nil {
			return nil, fmt.Errorf("saveSettings: the log detail is not available")
		}
		if a.LogLimitMB != nil && !appdata.ValidLogLimit(*a.LogLimitMB) {
			return nil, fmt.Errorf("saveSettings: a log limit of %d MB is outside %d to %d MB", *a.LogLimitMB, appdata.MinLogLimitMB, appdata.MaxLogLimitMB)
		}
		if (a.LogLimitMB != nil && s.d.SetLogLimit == nil) || (a.LogNoLimit != nil && s.d.SetLogNoLimit == nil) {
			return nil, fmt.Errorf("saveSettings: the log limit is not available")
		}
		if a.SideWidth != nil && s.d.SetSideWidth == nil {
			return nil, fmt.Errorf("saveSettings: the sidebar's width is not available")
		}
		if a.StartWithWindows != nil {
			if err := s.d.SetAutostart(*a.StartWithWindows); err != nil {
				return nil, fmt.Errorf("saveSettings: %w", err)
			}
		}
		if err := s.setAutoPlugins(a.AutoPlugins); err != nil {
			return nil, fmt.Errorf("saveSettings: %w", err)
		}
		if err := s.setDeviceChecks(a.CheckDeviceUpdates); err != nil {
			return nil, fmt.Errorf("saveSettings: %w", err)
		}
		if err := s.setShowDisconnected(a.ShowDisconnected); err != nil {
			return nil, fmt.Errorf("saveSettings: %w", err)
		}
		if a.CheckUpdates != nil {
			if err := s.d.SetCheckUpdates(*a.CheckUpdates); err != nil {
				return nil, fmt.Errorf("saveSettings: %w", err)
			}
		}
		if c := s.d.DeviceUpdates; c != nil && (a.CheckDeviceUpdates != nil || a.CheckUpdates != nil) {
			c.Wake()
		}
		if a.Theme != nil {
			if err := s.d.SetTheme(*a.Theme); err != nil {
				return nil, fmt.Errorf("saveSettings: %w", err)
			}
		}
		if a.BatteryTray != nil {
			if err := s.saveBatteryTray(*a.BatteryTray); err != nil {
				return nil, fmt.Errorf("saveSettings: %w", err)
			}
		}
		if a.BatteryOwnIcon != nil {
			if err := s.d.SetBatteryOwnIcon(*a.BatteryOwnIcon); err != nil {
				return nil, fmt.Errorf("saveSettings: %w", err)
			}
		}
		if a.Follow != nil {
			if err := s.d.SetFollow(*a.Follow); err != nil {
				return nil, fmt.Errorf("saveSettings: %w", err)
			}
		}
		if a.LogDetail != nil {
			if err := s.d.SetLogDetail(*a.LogDetail); err != nil {
				return nil, fmt.Errorf("saveSettings: %w", err)
			}
		}
		if a.LogLimitMB != nil {
			if err := s.d.SetLogLimit(*a.LogLimitMB); err != nil {
				return nil, fmt.Errorf("saveSettings: %w", err)
			}
		}
		if a.LogNoLimit != nil {
			if err := s.d.SetLogNoLimit(*a.LogNoLimit); err != nil {
				return nil, fmt.Errorf("saveSettings: %w", err)
			}
		}
		if a.SideWidth != nil {
			if err := s.d.SetSideWidth(appdata.ClampSideWidth(*a.SideWidth)); err != nil {
				return nil, fmt.Errorf("saveSettings: %w", err)
			}
		}
		return s.settings()
	case "checkDeviceUpdate", "hideDeviceUpdate":
		return s.deviceUpdate(ctx, call, args)
	case "update":
		return s.update(), nil
	case "checkUpdate":
		if err := s.d.CheckNow(ctx); err != nil {
			return nil, fmt.Errorf("checkUpdate: %w", err)
		}
		return s.update(), nil
	case "installUpdate":
		if err := s.d.Install(ctx); err != nil {
			return nil, fmt.Errorf("installUpdate: %w", err)
		}
		return s.update(), nil
	case "deviceProfile":
		if isPad(args) {
			return s.padCall(call, args, s.padProfile)
		}
		return s.deviceProfile(args)
	case "saveDeviceProfile":
		if isPad(args) {
			return s.padCall(call, args, s.savePadProfile)
		}
		return s.saveDeviceProfile(args)
	case "saveDisplayPad":
		return s.padCall(call, args, s.saveDisplayPad)
	case "saveEverest":
		return s.saveEverest(ctx, args)
	case "saveEverestDock":
		return s.saveEverestDock(ctx, args)
	case "saveMotherboard":
		return s.saveMotherboard(ctx, args)
	case "renderLockPicture":
		return s.renderLockPicture(args)
	case "placeButton":
		return s.placeButton(args)
	case "saveDeviceProfiles":
		return s.saveDeviceProfiles(args)
	case "renderButton":
		return s.renderButton(args)
	case "importPicture":
		return s.importPicture(args)
	case "importFont":
		return s.importFont(args)
	case "lightingInfo":
		return lightingInfo(), nil
	case "deviceLight":
		return s.deviceLight(args)
	case "saveDeviceLight":
		return s.saveDeviceLight(args)
	case "lightFrames":
		return s.lightFrames(args)
	case "gameProfile":
		return s.gameProfile(args)
	case "saveBegin":
		s.saveBegin()
		return map[string]any{"ok": true}, nil
	case "saveEnd":
		s.saveEnd()
		return map[string]any{"ok": true}, nil
	case "saveGameProfile":
		return s.saveGameProfile(args)
	case "duplicateGameProfile":
		return s.duplicateGameProfile(args)
	case "deleteGameProfile":
		return s.deleteGameProfile(args)
	case "setDefaultProfile":
		return s.setDefaultProfile(args)
	case "keptGameProfiles":
		return s.keptGameProfiles()
	case "loadGameProfile":
		return s.loadGameProfile(args)
	case "runningPrograms":
		return s.runningPrograms()
	case "mixer":
		return s.mixer(), nil
	case "newProfile":
		return s.newProfile(args)
	case "saveProfilePlaces":
		return s.saveProfilePlaces(args)
	case "saveScreen":
		return s.saveScreen(args)
	case "defaults":
		return s.defaultsInfo(args)
	case "restoreDefaults":
		return s.defaultsRequest(call, args, s.d.RestoreDefaults)
	case "putProfilesBack":
		return s.defaultsRequest(call, args, s.d.PutProfilesBack)
	case "keepAsIs":
		return s.defaultsRequest(call, args, s.d.KeepAsIs)
	case "saveDefaultsAgain":
		return s.defaultsRequest(call, args, s.d.SaveDefaultsAgain)
	case "factoryReset":
		if err := defaultsDevice(call, args); err != nil {
			return nil, err
		}
		if err := confirmedReset(args); err != nil {
			return nil, err
		}
		return s.defaultsRequest(call, args, s.d.FactoryReset)
	case "saveToKB7":
		return s.defaultsRequest(call, args, s.d.SaveToKB7)
	case "mouse":
		return s.mouseCall(args)
	case "saveMouse":
		return s.saveMouse(args)
	case "restoreMouseDefaults":
		return s.restoreMouseDefaults(args)
	case "service":
		return s.serviceCall(args)
	case "switchService":
		return s.switchService(args)
	case "serviceHelp":
		return s.serviceHelp(args)
	case "setDevice":
		return s.setDevice(args)
	case "renameDevice":
		return s.renameDevice(args)
	case "saveOrder":
		return s.saveOrder(args)
	case "pluginUpdates", "checkPluginUpdates", "updatePlugin", "installPlugin", "removePlugin", "restorePlugin", "pluginIcons":
		return s.pluginUpdate(call, args)
	case "plugins":
		return s.pluginsCall(args)
	case "setPlugin":
		return s.setPlugin(args)
	case "pluginSeen":
		return s.pluginSeen(args)
	case "openFolder":
		if err := s.d.Open(s.d.Dir); err != nil {
			return nil, fmt.Errorf("openFolder: %w", err)
		}
		return nil, nil
	case "openLog":
		if err := s.d.Open(s.currentLogPath()); err != nil {
			return nil, fmt.Errorf("openLog: %w", err)
		}
		return nil, nil
	case "folderInfo":
		return s.folderInfo(args)
	case "changeFolder":
		return s.changeFolder(args)
	case "changeLogFolder":
		return s.changeLogFolder(args)
	case "openHelp":
		if err := s.d.Open(HelpURL); err != nil {
			return nil, fmt.Errorf("openHelp: %w", err)
		}
		return nil, nil
	case "openProject":
		if err := s.d.Open(ProjectURL); err != nil {
			return nil, fmt.Errorf("openProject: %w", err)
		}
		return nil, nil
	}
	if out, known, err := s.buttonCall(call, args); known {
		return out, err
	}
	return nil, fmt.Errorf("unknown call %q", call)
}
