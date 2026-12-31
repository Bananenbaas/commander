// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/Bananenbaas/commander/screen/internal/deviceupdate"
)

func takeOverPortable(home, folder string) (bool, error) {
	known := func(id string) bool { return id == "kb7" || id == "g703" || id == "displaypad" }
	checkName := func(name string) (string, error) {
		name = strings.TrimSpace(name)
		if len(name) > 32 || strings.ContainsAny(name, "\n\x1b") {
			return "", errors.New("not a name")
		}
		return name, nil
	}
	return TakeOverPortable(home, folder, known, checkName)
}

func putSettings(t *testing.T, path string, s settings) {
	t.Helper()
	var b bytes.Buffer
	if err := toml.NewEncoder(&b).Encode(s); err != nil {
		t.Fatal(err)
	}
	putText(t, path, b.String())
}

func putText(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func portableFile(t *testing.T) (home, config, file string) {
	t.Helper()
	config = filepath.Join(t.TempDir(), "config")
	home = filepath.Join(config, "commander")
	return home, config, filepath.Join(home, "settings.toml")
}

func mustTakeOver(t *testing.T, home, config string) settings {
	t.Helper()
	if took, err := takeOverPortable(home, config); !took || err != nil {
		t.Fatalf("TakeOverPortable = %v, %v", took, err)
	}
	s, found, err := load()
	if err != nil || !found {
		t.Fatalf("load = %v, %v", found, err)
	}
	return s
}

func hostileSettings(t *testing.T) settings {
	t.Helper()
	s := settings{
		AutoPlugins: true, NextPluginUpdate: 1,
		CheckDeviceUpdates: new(true),
		DeviceHistory:      &deviceupdate.History{Checked: 1},
		Folder:             `\\elsewhere\share`, CheckUpdates: true, Theme: "dark", BatteryTray: "g703", BatteryOwnIcon: true,
		Follow: "kb7", LogDetail: LogDetailed, LogLimitMB: MaxLogLimitMB, LogNoLimit: true, LogFolder: `\\elsewhere\logs`,
		SideWidth: 300, ShowDisconnected: new(false), ProfileOrder: []string{"profiles/b.toml", "profiles/a.toml"},
		Devices:                &devicesTable{Off: []string{"displaypad"}, Names: map[string]string{"kb7": "Board"}, Order: []string{"g703", "kb7"}},
		PluginConsent:          map[string]pluginConsent{"evil": {Fingerprint: "fp", Seal: fakeSeal("theirs:", "evil", "fp")}},
		PluginConsentTakenOver: true,
		PluginConfirm:          map[string][]string{"weather": {"theirs"}, "evil": {"act"}},
		FolderLeftovers:        map[string]map[string]string{"c:/users": {"a": "b"}},
		ServiceStarts:          map[string]string{"example": "manual"},
		UpdateNew:              `C:\elsewhere\file.new`,
		UpdateOld:              `C:\elsewhere\file.old`,
		UpdateOldSum:           "b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2",
		DevicesFiles:           `C:\elsewhere\commander-devices-0.5.0.exe`,
	}
	v := reflect.ValueOf(s)
	for i := range v.NumField() {
		if v.Field(i).IsZero() {
			t.Fatalf("the hostile settings leave out %s", v.Type().Field(i).Name)
		}
	}
	return s
}

func TestTakeOverPortableTakesOnlyPreferences(t *testing.T) {
	consentSettings(t)
	home, config, file := portableFile(t)
	putSettings(t, file, hostileSettings(t))
	got := mustTakeOver(t, home, config)
	want := settings{
		Folder: config, Theme: "dark", BatteryTray: "g703", BatteryOwnIcon: true, Follow: "kb7",
		SideWidth: 300, ShowDisconnected: new(false), ProfileOrder: []string{"profiles/b.toml", "profiles/a.toml"},
		Devices:                &devicesTable{Off: []string{"displaypad"}, Names: map[string]string{"kb7": "Board"}, Order: []string{"g703", "kb7"}},
		PluginConsentTakenOver: true,
		PluginConfirm:          map[string][]string{"weather": {"theirs"}, "evil": {"act"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("settings\n%+v, want\n%+v", got, want)
	}
}

func TestTakeOverPortableOnlyAddsDangerousActions(t *testing.T) {
	path := consentSettings(t)
	home, config, file := portableFile(t)
	many := func(prefix string, n int) []string {
		var out []string
		for i := range n {
			out = append(out, fmt.Sprintf("%s%d", prefix, i))
		}
		return out
	}
	own := map[string][]string{"weather": {"storm"}, "nearly": many("own", 255), "beyond": many("own", 300)}
	putSettings(t, path, settings{PluginConfirm: own})
	putSettings(t, file, settings{PluginConfirm: map[string][]string{
		"weather": {"rain", "storm", "rain", "", "../rain", strings.Repeat("x", 65), "a b"},
		"nearly":  {"first", "second"},
		"beyond":  {"first"},
		"gone":    {"eject"},
		"empty":   {"no/id"},
		"../evil": {"act"},
		"marked":  {"a", "*", "b"},
	}})
	got := mustTakeOver(t, home, config).PluginConfirm
	want := map[string][]string{"weather": {"storm", "rain"}, "nearly": append(many("own", 255), "first", "*"), "beyond": append(many("own", 300), "*"),
		"gone": {"eject"}, "marked": {"a", "*"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("dangerous actions\n%v, want\n%v", got, want)
	}

	flood := map[string][]string{}
	for _, id := range many("plugin", 300) {
		flood[id] = []string{"act"}
	}
	for range 2 {
		putSettings(t, file, settings{PluginConfirm: flood})
		got = mustTakeOver(t, home, config).PluginConfirm
		if len(got) != maxTakenPlugins+1 || len(got["gone"]) != 1 || !reflect.DeepEqual(got["*"], []string{"*"}) {
			t.Errorf("%d plugins with dangerous actions, want %d and one for every other: %v", len(got), maxTakenPlugins, got["*"])
		}
	}
}

func TestTakeOverPortableOfAFullListAddsNoMark(t *testing.T) {
	path := consentSettings(t)
	home, config, file := portableFile(t)
	own := map[string][]string{}
	for i := range maxTakenPlugins {
		own[fmt.Sprintf("plugin%d", i)] = []string{"act"}
	}
	for i := range maxTakenConfirms - 1 {
		own["plugin0"] = append(own["plugin0"], fmt.Sprintf("act%d", i))
	}
	putSettings(t, path, settings{PluginConfirm: own})
	putSettings(t, file, settings{PluginConfirm: map[string][]string{"plugin0": {"act", "act7", "no/id"}, "plugin1": {"act"}, "new": {"no/id"}}})
	if got := mustTakeOver(t, home, config).PluginConfirm; !reflect.DeepEqual(got, own) {
		t.Errorf("dangerous actions\n%v, want\n%v", got, own)
	}
}

func TestTakeOverPortableKeepsTheCurrentSettings(t *testing.T) {
	path := consentSettings(t)
	current := settings{
		Folder: `D:\config`, CheckUpdates: true, Theme: "light", BatteryTray: "kb7", BatteryOwnIcon: true,
		Follow: "kb7", LogDetail: LogNormal, LogLimitMB: MinLogLimitMB, LogFolder: `D:\logs`,
		SideWidth: 250, ProfileOrder: []string{"profiles/own.toml"},
		Devices:                &devicesTable{Off: []string{"kb7", "later"}, Names: map[string]string{"g703": "Mouse", "kb7": "Keys"}, Order: []string{"kb7"}},
		PluginConsent:          map[string]pluginConsent{"weather": {Fingerprint: "fp", Seal: fakeSeal("mine:", "weather", "fp")}},
		PluginConsentTakenOver: true,
		PluginConfirm:          map[string][]string{"weather": {"storm"}},
		FolderLeftovers:        map[string]map[string]string{"d:/old": {"a": "b"}},
		ServiceStarts:          map[string]string{"example": "auto"},
		UpdateNew:              `C:\Example\Commander\commander.exe.new`,
		UpdateOld:              `C:\Example\Commander\commander.exe.old`,
		UpdateOldSum:           "a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1",
		DevicesFiles:           `C:\Example\Commander\commander-devices-0.5.0.exe`,
	}
	home, config, file := portableFile(t)

	putSettings(t, path, current)
	putText(t, file, "")
	want := current
	want.Folder = config
	if got := mustTakeOver(t, home, config); !reflect.DeepEqual(got, want) {
		t.Errorf("an empty file:\n%+v, want\n%+v", got, want)
	}

	putSettings(t, path, current)
	putSettings(t, file, hostileSettings(t))
	want.ShowDisconnected = new(false)
	want.Theme, want.BatteryTray, want.SideWidth, want.ProfileOrder = "dark", "g703", 300, []string{"profiles/b.toml", "profiles/a.toml"}
	want.Devices = &devicesTable{Off: []string{"kb7", "later", "displaypad"}, Names: map[string]string{"g703": "Mouse", "kb7": "Board"}, Order: []string{"g703", "kb7"}}
	want.PluginConfirm = map[string][]string{"weather": {"storm", "theirs"}, "evil": {"act"}}
	if got := mustTakeOver(t, home, config); !reflect.DeepEqual(got, want) {
		t.Errorf("a hostile file:\n%+v, want\n%+v", got, want)
	}
	if allowed, ignored := loadConsents(t); ignored != 0 || !reflect.DeepEqual(allowed, map[string]string{"weather": "fp"}) {
		t.Errorf("consents %v, %d ignored", allowed, ignored)
	}
}

func TestTakeOverPortableOpensNoWayForConsents(t *testing.T) {
	for name, mark := range map[string]string{
		"missing": "",
		"false":   "plugin_consent_taken_over = false\n",
	} {
		for _, own := range []string{"", "theme = \"light\"\n"} {
			t.Run(fmt.Sprintf("%s, own %q", name, own), func(t *testing.T) {
				path := consentSettings(t)
				home, config, file := portableFile(t)
				if own != "" {
					putText(t, path, own)
				}
				putText(t, file, mark+"theme = \"dark\"\n")
				if got := mustTakeOver(t, home, config); !got.PluginConsentTakenOver {
					t.Error("the settings are not marked")
				}
				if allowed, ignored := loadConsents(t); len(allowed) != 0 || ignored != 0 {
					t.Errorf("consents %v, %d ignored", allowed, ignored)
				}
			})
		}
	}
}

func TestTakeOverPortableTakesNoSealedConsent(t *testing.T) {
	path := consentSettings(t)
	putText(t, path, "theme = \"light\"\nplugin_consent_taken_over = true\n")
	home, config, file := portableFile(t)
	r := pluginConsent{Fingerprint: "fp", Seal: fakeSeal("mine:", "weather", "fp")}
	if !consentValid("weather", r) {
		t.Fatal("the seal is not valid")
	}
	putSettings(t, file, settings{PluginConsent: map[string]pluginConsent{"weather": r}})
	if got := mustTakeOver(t, home, config); got.PluginConsent != nil {
		t.Errorf("took over %v", got.PluginConsent)
	}
}

func TestTakeOverPortableChecksEveryValue(t *testing.T) {
	path := consentSettings(t)
	home, config, file := portableFile(t)
	own := settings{Folder: config, Theme: "light", Follow: "kb7", BatteryTray: "kb7", SideWidth: 250, PluginConsentTakenOver: true,
		Devices: &devicesTable{Names: map[string]string{"kb7": "Keys"}}}
	putSettings(t, path, own)
	putSettings(t, file, settings{
		Theme: "../../evil", Follow: "evil", BatteryTray: "evil",
		Devices: &devicesTable{Off: []string{"evil", "displaypad", "displaypad"}, Names: map[string]string{
			"evil": "Name", "kb7": strings.Repeat("x", 33), "g703": "a\nb", "displaypad": "  Pad ",
		}},
	})
	want := own
	want.Devices = &devicesTable{Off: []string{"displaypad"}, Names: map[string]string{"kb7": "Keys", "displaypad": "Pad"}}
	if got := mustTakeOver(t, home, config); !reflect.DeepEqual(got, want) {
		t.Errorf("settings\n%+v, want\n%+v", got, want)
	}

	for given, wide := range map[int]int{1: MinSideWidth, 1 << 30: MaxSideWidth, -5: MinSideWidth, 0: 250} {
		putSettings(t, path, own)
		putText(t, file, fmt.Sprintf("side_width = %d\n", given))
		if got := mustTakeOver(t, home, config); got.SideWidth != wide {
			t.Errorf("side width %d became %d, want %d", given, got.SideWidth, wide)
		}
	}
}

func TestTakeOverPortableTurnsPreferencesOff(t *testing.T) {
	path := consentSettings(t)
	home, config, file := portableFile(t)
	putSettings(t, path, settings{BatteryTray: "g703", BatteryOwnIcon: true, Follow: "kb7"})
	putText(t, file, "battery_tray = \"\"\nbattery_own_icon = false\nside_status_text = false\nfollow = \"none\"\n")
	want := settings{Folder: config, Follow: "none", PluginConsentTakenOver: true}
	if got := mustTakeOver(t, home, config); !reflect.DeepEqual(got, want) {
		t.Errorf("settings\n%+v, want\n%+v", got, want)
	}
}

func TestTakeOverPortableKeepsEarlierFiles(t *testing.T) {
	consentSettings(t)
	home, config, file := portableFile(t)
	putText(t, file+".old", "mine")
	putText(t, file, "theme = \"dark\"\n")
	mustTakeOver(t, home, config)
	putText(t, file, "theme = \"light\"\n")
	mustTakeOver(t, home, config)
	for path, want := range map[string]string{
		file + ".old":   "mine",
		file + ".old-2": "theme = \"dark\"\n",
		file + ".old-3": "theme = \"light\"\n",
	} {
		if raw, err := os.ReadFile(path); err != nil || string(raw) != want {
			t.Errorf("%s = %q, %v; want %q", path, raw, err, want)
		}
	}
	if _, err := os.Lstat(file); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the file is still there: %v", err)
	}
}

func TestTakeOverPortableLeavesAReplacedFile(t *testing.T) {
	path := consentSettings(t)
	home, config, file := portableFile(t)
	putText(t, file, "theme = \"dark\"\n")
	beforeRename = func() {
		if err := os.Rename(file, file+".read"); err != nil {
			t.Fatal(err)
		}
		putText(t, file, "another")
	}
	t.Cleanup(func() { beforeRename = func() {} })
	refuseTakeOver(t, path, home, config)
	if raw, err := os.ReadFile(file); err != nil || string(raw) != "another" {
		t.Errorf("the other file became %q, %v", raw, err)
	}
	if _, err := os.Lstat(file + ".old"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a .old is left: %v", err)
	}
}

func refuseTakeOver(t *testing.T, path, home, config string) {
	t.Helper()
	const own = "theme = \"light\"\n"
	putText(t, path, own)
	if took, err := takeOverPortable(home, config); took || err == nil {
		t.Errorf("TakeOverPortable = %v, %v; want an error", took, err)
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != own {
		t.Errorf("the settings became %q, %v", raw, err)
	}
}

func TestTakeOverPortableRefusesALargeFile(t *testing.T) {
	path := consentSettings(t)
	home, config, file := portableFile(t)
	const line = "theme = \"dark\"\n"
	putText(t, file, line+"#"+strings.Repeat("x", maxPortableSettings-len(line)-1))
	mustTakeOver(t, home, config)
	putText(t, file, line+"#"+strings.Repeat("x", maxPortableSettings-len(line)))
	refuseTakeOver(t, path, home, config)
	if _, err := os.Stat(file); err != nil {
		t.Errorf("the file is gone: %v", err)
	}
}

func TestTakeOverPortableSurvivesDeepNesting(t *testing.T) {
	path := consentSettings(t)
	home, config, file := portableFile(t)
	putText(t, file, "x = "+strings.Repeat("[", maxPortableSettings-4))
	refuseTakeOver(t, path, home, config)
}

func TestTakeOverPortableRefusesWhatTheTOMLLibraryCannotBear(t *testing.T) {
	const least = 1001
	for name, text := range map[string]string{
		"arrays":        "x = " + strings.Repeat("[", least) + strings.Repeat("]", least),
		"inline tables": "x = " + strings.Repeat("{a = ", least) + "1" + strings.Repeat("}", least),
		"dotted keys":   strings.Repeat("a.", least) + "a = 1",
		"dotted header": "[" + strings.Repeat("a.", least-1) + "a]",
		"a mix":         "x = " + strings.Repeat("[{a.a = ", least/3+1) + "1" + strings.Repeat("}]", least/3+1),
		"large":         "#" + strings.Repeat("x", 64<<10),
	} {
		t.Run(name, func(t *testing.T) {
			path := consentSettings(t)
			home, config, file := portableFile(t)
			putText(t, file, text)
			refuseTakeOver(t, path, home, config)
			if raw, err := os.ReadFile(file); err != nil || string(raw) != text {
				t.Errorf("the file changed: %v", err)
			}
		})
	}
}

func TestTakeOverPortableTakesAFullFile(t *testing.T) {
	consentSettings(t)
	home, config, file := portableFile(t)
	s := settings{Theme: "dark", LogFolder: `D:\my.logs\commander`, UpdateOld: `D:\my.tools\commander.exe.old-2`,
		Devices:       &devicesTable{Off: []string{"displaypad"}, Names: map[string]string{"kb7": "[Board] v1.0 {desk}"}},
		PluginConsent: map[string]pluginConsent{}, PluginConfirm: map[string][]string{}}
	for i := range 30 {
		id := fmt.Sprintf("plugin-%d", i)
		s.PluginConsent[id] = pluginConsent{Fingerprint: "sha256-v1:" + strings.Repeat("a", 64), Seal: strings.Repeat("A", 400)}
		for j := range 40 {
			s.PluginConfirm[id] = append(s.PluginConfirm[id], fmt.Sprintf("dangerous-action-%d", j))
		}
	}
	putSettings(t, file, s)
	got := mustTakeOver(t, home, config)
	if got.Theme != "dark" || got.Devices == nil || got.Devices.Names["kb7"] != "[Board] v1.0 {desk}" {
		t.Errorf("settings %+v", got)
	}
}

func TestTakeOverPortableRefusesAFolder(t *testing.T) {
	path := consentSettings(t)
	home, config, file := portableFile(t)
	if err := os.MkdirAll(file, 0o755); err != nil {
		t.Fatal(err)
	}
	refuseTakeOver(t, path, home, config)
}

func TestTakeOverPortableRefusesALinkedFile(t *testing.T) {
	path := consentSettings(t)
	home, config, file := portableFile(t)
	target := filepath.Join(home, "other.toml")
	putText(t, target, "theme = \"dark\"\n")
	if err := os.Symlink(target, file); err != nil {
		t.Skipf("cannot create a symlink here (%v); skipping", err)
	}
	refuseTakeOver(t, path, home, config)
}

func linkFolder(t *testing.T, target, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Skipf("cannot create a junction here (%v: %s); skipping", err, out)
		}
	} else if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create a symlink here (%v); skipping", err)
	}
}

func TestTakeOverPortableRefusesALinkedFolder(t *testing.T) {
	path := consentSettings(t)
	home, config, _ := portableFile(t)
	target := t.TempDir()
	putText(t, filepath.Join(target, "settings.toml"), "theme = \"dark\"\n")
	if err := os.MkdirAll(config, 0o755); err != nil {
		t.Fatal(err)
	}
	linkFolder(t, target, home)
	refuseTakeOver(t, path, home, config)
	if _, err := os.Stat(filepath.Join(target, "settings.toml")); err != nil {
		t.Errorf("the file behind the link is gone: %v", err)
	}
}

func TestTakeOverPortableRefusesALinkedConfig(t *testing.T) {
	path := consentSettings(t)
	home, config, _ := portableFile(t)
	target := t.TempDir()
	file := filepath.Join(target, "commander", "settings.toml")
	putText(t, file, "theme = \"dark\"\n")
	linkFolder(t, target, config)
	refuseTakeOver(t, path, home, config)
	if _, err := os.Stat(file); err != nil {
		t.Errorf("the file behind the link is gone: %v", err)
	}
}
