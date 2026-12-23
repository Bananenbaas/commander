// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/BurntSushi/toml"
)

// fakeSealer seals by putting "mine:" in front; a seal without it is one
// "another user" made, which it refuses to open.
type fakeSealer struct{}

func (fakeSealer) seal(plain []byte) ([]byte, error) {
	return append([]byte("mine:"), plain...), nil
}

func (fakeSealer) open(sealed []byte) ([]byte, error) {
	rest, ok := bytes.CutPrefix(sealed, []byte("mine:"))
	if !ok {
		return nil, errors.New("sealed by another user")
	}
	return rest, nil
}

// consentSettings puts the settings of one test in a new temporary folder
// (setDirs points %APPDATA% and %LOCALAPPDATA% there) and seals with
// fakeSealer. It returns the settings file's path, and fails the test
// before anything is written if the path is not in that folder.
func consentSettings(t *testing.T) string {
	t.Helper()
	roaming, _ := setDirs(t)
	old := sealer
	sealer = fakeSealer{}
	t.Cleanup(func() { sealer = old })
	path, err := settingsPath()
	if want := filepath.Join(roaming, appName, "settings.toml"); err != nil || path != want {
		t.Fatalf("settings at %q (%v), want %q", path, err, want)
	}
	return path
}

// fakeSeal is the text of a record's seal as fakeSealer makes it, or with
// another prefix as "another user" would.
func fakeSeal(prefix, id, fingerprint string) string {
	return base64.StdEncoding.EncodeToString(append([]byte(prefix), consentText(id, fingerprint)...))
}

func loadConsents(t *testing.T) (map[string]string, int) {
	t.Helper()
	allowed, ignored, err := LoadPluginConsents()
	if err != nil {
		t.Fatalf("LoadPluginConsents: %v", err)
	}
	return allowed, ignored
}

func TestPluginConsentsWithoutSettings(t *testing.T) {
	path := consentSettings(t)
	allowed, ignored, err := LoadPluginConsents()
	if err != nil || allowed == nil || len(allowed) != 0 || ignored != 0 {
		t.Fatalf("LoadPluginConsents = %v, %d, %v; want empty, not nil", allowed, ignored, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("theme = \"dark\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if allowed, ignored := loadConsents(t); len(allowed) != 0 || ignored != 0 {
		t.Fatalf("without the table: %v, %d", allowed, ignored)
	}
}

// Saved consents load back; a save replaces the record of its id, "" takes
// it out, and taking out an id that is not there is no error.
func TestPluginConsentRoundTrip(t *testing.T) {
	path := consentSettings(t)
	for id, fp := range map[string]string{"weather": "sha256-v1:aa", "clock": "sha256-v1:bb"} {
		if err := SavePluginConsent(id, fp); err != nil {
			t.Fatal(err)
		}
	}
	if allowed, ignored := loadConsents(t); ignored != 0 ||
		!reflect.DeepEqual(allowed, map[string]string{"weather": "sha256-v1:aa", "clock": "sha256-v1:bb"}) {
		t.Fatalf("after saving: %v, %d", allowed, ignored)
	}
	if err := SavePluginConsent("weather", "sha256-v1:cc"); err != nil {
		t.Fatal(err)
	}
	if err := SavePluginConsent("clock", ""); err != nil {
		t.Fatal(err)
	}
	if err := SavePluginConsent("never-saved", ""); err != nil {
		t.Fatalf("taking out an id that is not there: %v", err)
	}
	if allowed, ignored := loadConsents(t); ignored != 0 || !reflect.DeepEqual(allowed, map[string]string{"weather": "sha256-v1:cc"}) {
		t.Fatalf("after replacing and taking out: %v, %d", allowed, ignored)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "[plugin_consent.weather]") || strings.Contains(string(raw), "clock") {
		t.Fatalf("settings.toml:\n%s", raw)
	}
	if err := SavePluginConsent("weather", ""); err != nil {
		t.Fatal(err)
	}
	raw, _ = os.ReadFile(path)
	if strings.Contains(string(raw), "[plugin_consent") {
		t.Fatalf("settings.toml without consents still has the table:\n%s", raw)
	}
}

// An empty id and a newline in the id or the fingerprint are refused, and
// nothing is written.
func TestPluginConsentRefused(t *testing.T) {
	path := consentSettings(t)
	for _, c := range [][2]string{{"", "fp"}, {"", ""}, {"a\nb", "fp"}, {"a", "f\np"}} {
		if err := SavePluginConsent(c[0], c[1]); !errors.Is(err, errBadConsent) {
			t.Errorf("SavePluginConsent(%q, %q) = %v", c[0], c[1], err)
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("a refused consent wrote the settings: %v", err)
	}
}

// Ids with every kind of character a plugin id may hold (action.ValidID),
// and some it may not, are written as keys that read back the same.
func TestPluginConsentAwkwardIDs(t *testing.T) {
	consentSettings(t)
	want := map[string]string{}
	for i, id := range []string{
		"-", "_", "0", "123", "1e5", "a-b_C9", "true", "inf", "nan", "--x--", strings.Repeat("Z", 64),
		"dotted.id", "with space", `quote"d`, "back\\slash", "[table]", "#hash", "\u00fcn\u00efcode",
	} {
		fp := fmt.Sprintf("sha256-v1:%064x", i)
		if err := SavePluginConsent(id, fp); err != nil {
			t.Fatalf("SavePluginConsent(%q): %v", id, err)
		}
		want[id] = fp
	}
	if allowed, ignored := loadConsents(t); ignored != 0 || !reflect.DeepEqual(allowed, want) {
		t.Fatalf("LoadPluginConsents = %v, %d\nwant %v", allowed, ignored, want)
	}
}

// Records whose seal does not open, or opens to another record's text, are
// left out and counted; valid records beside them still load.
func TestPluginConsentIgnored(t *testing.T) {
	path := consentSettings(t)
	if err := SavePluginConsent("edited", "fp-old"); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	raw = bytes.Replace(raw, []byte(`"fp-old"`), []byte(`"fp-new"`), 1)
	var b strings.Builder
	b.Write(raw)
	for _, r := range []struct{ id, fp, seal string }{
		{"good", "fp-good", fakeSeal("mine:", "good", "fp-good")},
		{"other-user", "fp", fakeSeal("theirs:", "other-user", "fp")},
		{"other-id", "fp", fakeSeal("mine:", "good", "fp")},
		{"damaged", "fp", "!!not base64"},
		{"empty-seal", "fp", ""},
		{"empty-fingerprint", "", fakeSeal("mine:", "empty-fingerprint", "")},
		// Sealed over their own text: only the newline check stops them.
		{"new\nline", "fp", fakeSeal("mine:", "new\nline", "fp")},
		{"fp-newline", "f\np", fakeSeal("mine:", "fp-newline", "f\np")},
	} {
		fmt.Fprintf(&b, "\n[plugin_consent.%q]\nfingerprint = %q\nseal = %q\n", r.id, r.fp, r.seal)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	allowed, ignored := loadConsents(t)
	if !reflect.DeepEqual(allowed, map[string]string{"good": "fp-good"}) || ignored != 8 {
		t.Fatalf("LoadPluginConsents = %v, %d; want only good, 8 ignored\n%s", allowed, ignored, b.String())
	}
}

// A record typed by hand with a newline in its id is ignored, and
// SavePluginConsent with "" takes it out and keeps the other settings.
func TestPluginConsentRemoveHandTyped(t *testing.T) {
	path := consentSettings(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := fmt.Sprintf("theme = \"dark\"\n\n[devices]\noff = [\"g703\"]\n\n[plugin_consent.%q]\nfingerprint = \"fp\"\nseal = %q\n",
		"bad\nid", fakeSeal("mine:", "bad\nid", "fp"))
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	if allowed, ignored := loadConsents(t); len(allowed) != 0 || ignored != 1 {
		t.Fatalf("before: %v, %d; want 1 ignored\n%s", allowed, ignored, raw)
	}
	if err := SavePluginConsent("bad\nid", ""); err != nil {
		t.Fatalf("taking out the hand-typed record: %v", err)
	}
	if allowed, ignored := loadConsents(t); len(allowed) != 0 || ignored != 0 {
		t.Fatalf("after: %v, %d; want none", allowed, ignored)
	}
	if theme, err := LoadTheme(); err != nil || theme != "dark" {
		t.Fatalf("LoadTheme = %q, %v", theme, err)
	}
	if off, _, err := LoadDevices(); err != nil || !reflect.DeepEqual(off, []string{"g703"}) {
		t.Fatalf("LoadDevices = %v, %v", off, err)
	}
}

// A consent save keeps every other setting, and a save of another setting
// keeps the consents.
func TestPluginConsentKeepsOtherSettings(t *testing.T) {
	consentSettings(t)
	for _, err := range []error{
		SaveFolder(`D:\my config`),
		SaveCheckUpdates(true),
		SaveTheme("dark"),
		SaveBatteryTray("g703"),
		SaveBatteryOwnIcon(true),
		SaveFollow("kb7"),
		SaveLogDetail(LogDetailed),
		SaveLogLimit(MinLogLimitMB + 1),
		SaveLogNoLimit(true),
		SaveDevices([]string{"displaypad"}, map[string]string{"g703": "Mouse"}),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	before, _, err := load()
	if err != nil {
		t.Fatal(err)
	}
	if err := SavePluginConsent("weather", "sha256-v1:aa"); err != nil {
		t.Fatal(err)
	}
	after, _, err := load()
	if err != nil {
		t.Fatal(err)
	}
	if len(after.PluginConsent) != 1 {
		t.Fatalf("the consent was not saved: %v", after.PluginConsent)
	}
	after.PluginConsent = nil
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("a consent save changed the other settings:\nbefore %+v\nafter  %+v", before, after)
	}
	if theme, err := LoadTheme(); err != nil || theme != "dark" {
		t.Fatalf("LoadTheme = %q, %v", theme, err)
	}
	if off, names, err := LoadDevices(); err != nil || !reflect.DeepEqual(off, []string{"displaypad"}) || names["g703"] != "Mouse" {
		t.Fatalf("LoadDevices = %v, %v, %v", off, names, err)
	}
	if err := SaveTheme("light"); err != nil {
		t.Fatal(err)
	}
	if err := SaveDevices(nil, nil); err != nil {
		t.Fatal(err)
	}
	if allowed, ignored := loadConsents(t); ignored != 0 || allowed["weather"] != "sha256-v1:aa" {
		t.Fatalf("the consents after other saves: %v, %d", allowed, ignored)
	}
}

// A portable Commander keeps the consents in its own settings file and
// writes nothing to %APPDATA%.
func TestPluginConsentPortable(t *testing.T) {
	path := consentSettings(t)
	dir := setPortable(t)
	if err := SavePluginConsent("weather", "sha256-v1:aa"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "settings.toml"))
	if err != nil || !strings.Contains(string(raw), "[plugin_consent.weather]") {
		t.Fatalf("portable settings.toml: %s, %v", raw, err)
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatalf("a portable Commander wrote to %%APPDATA%%: %v", err)
	}
	if allowed, _ := loadConsents(t); allowed["weather"] != "sha256-v1:aa" {
		t.Fatalf("LoadPluginConsents = %v", allowed)
	}
}

// writeOldSettings writes a settings file as an older Commander leaves it:
// without the take-over mark.
func writeOldSettings(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("theme = \"dark\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The take-over of settings an older Commander wrote records its consents
// and the mark in one save, once: a second take-over records nothing and
// keeps the first one's records.
func TestTakeOverOnce(t *testing.T) {
	path := consentSettings(t)
	writeOldSettings(t, path)
	if over, err := PluginConsentsTakenOver(); err != nil || over {
		t.Fatalf("before: %v, %v", over, err)
	}
	taken, err := TakeOverPluginConsents(map[string]string{"weather": "sha256-v1:aa"})
	if err != nil || !taken {
		t.Fatalf("first take-over: %v, %v", taken, err)
	}
	taken, err = TakeOverPluginConsents(map[string]string{"weather": "sha256-v1:bb", "copied": "sha256-v1:cc"})
	if err != nil || taken {
		t.Fatalf("second take-over: %v, %v", taken, err)
	}
	allowed, ignored, over, err := PluginConsentStore{}.Load()
	if err != nil || !over || len(ignored) != 0 || !reflect.DeepEqual(allowed, map[string]string{"weather": "sha256-v1:aa"}) {
		t.Fatalf("Load = %v, %v, %v, %v", allowed, ignored, over, err)
	}
	if theme, err := LoadTheme(); err != nil || theme != "dark" {
		t.Fatalf("LoadTheme = %q, %v", theme, err)
	}
}

// Without a settings file (a new installation, or the file was deleted)
// nothing is taken over and only the mark is saved, each time.
func TestTakeOverWithoutSettings(t *testing.T) {
	path := consentSettings(t)
	for round := range 2 {
		if taken, err := TakeOverPluginConsents(map[string]string{"copied": "sha256-v1:aa"}); err != nil || taken {
			t.Fatalf("round %d: take-over %v, %v", round, taken, err)
		}
		raw, _ := os.ReadFile(path)
		if !strings.Contains(string(raw), "plugin_consent_taken_over = true") || strings.Contains(string(raw), "[plugin_consent") {
			t.Fatalf("round %d: settings.toml:\n%s", round, raw)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
}

// Any settings file this version makes carries the mark, so a later
// take-over records nothing.
func TestNewSettingsAreMarked(t *testing.T) {
	consentSettings(t)
	if err := SaveTheme("dark"); err != nil {
		t.Fatal(err)
	}
	if over, err := PluginConsentsTakenOver(); err != nil || !over {
		t.Fatalf("PluginConsentsTakenOver = %v, %v", over, err)
	}
	if taken, err := TakeOverPluginConsents(map[string]string{"copied": "sha256-v1:aa"}); err != nil || taken {
		t.Fatalf("take-over: %v, %v", taken, err)
	}
	if allowed, _ := loadConsents(t); len(allowed) != 0 {
		t.Fatalf("recorded %v", allowed)
	}
}

// The ids of the records left out come with Load, sorted.
func TestIgnoredIDs(t *testing.T) {
	path := consentSettings(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := fmt.Sprintf("[plugin_consent.b]\nfingerprint = \"fp\"\nseal = %q\n\n[plugin_consent.a]\nfingerprint = \"fp\"\nseal = %q\n",
		fakeSeal("theirs:", "b", "fp"), fakeSeal("theirs:", "a", "fp"))
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ignored, _, err := (PluginConsentStore{}).Load(); err != nil || !reflect.DeepEqual(ignored, []string{"a", "b"}) {
		t.Fatalf("ignored %v, %v", ignored, err)
	}
}

// failSealer cannot seal.
type failSealer struct{ fakeSealer }

func (failSealer) seal([]byte) ([]byte, error) { return nil, errors.New("no key") }

// A take-over whose consent cannot be sealed saves nothing, so it is tried
// again; a settings file that cannot be read is an error and stays as it is.
func TestTakeOverFails(t *testing.T) {
	path := consentSettings(t)
	writeOldSettings(t, path)
	sealer = failSealer{}
	if taken, err := TakeOverPluginConsents(map[string]string{"weather": "sha256-v1:aa"}); err == nil || taken {
		t.Fatalf("take-over without a seal: %v, %v", taken, err)
	}
	if raw, _ := os.ReadFile(path); string(raw) != "theme = \"dark\"\n" {
		t.Fatalf("a failed take-over wrote the settings:\n%s", raw)
	}
	sealer = fakeSealer{}
	if err := os.WriteFile(path, []byte("not = = toml"), 0o600); err != nil {
		t.Fatal(err)
	}
	if taken, err := TakeOverPluginConsents(nil); err == nil || taken {
		t.Fatalf("take-over with unreadable settings: %v, %v", taken, err)
	}
	if _, _, _, err := (PluginConsentStore{}).Load(); err == nil {
		t.Fatal("Load of unreadable settings gave no error")
	}
	if raw, _ := os.ReadFile(path); string(raw) != "not = = toml" {
		t.Fatalf("unreadable settings were changed: %s", raw)
	}
}

// oldSettings is the settings struct of a Commander from before the
// consent table.
type oldSettings struct {
	Folder         string        `toml:"folder,omitempty"`
	CheckUpdates   bool          `toml:"check_updates"`
	Theme          string        `toml:"theme"`
	BatteryTray    string        `toml:"battery_tray,omitempty"`
	BatteryOwnIcon bool          `toml:"battery_own_icon,omitempty"`
	Follow         string        `toml:"follow,omitempty"`
	LogDetail      string        `toml:"log_detail,omitempty"`
	LogLimitMB     int           `toml:"log_limit_mb,omitempty"`
	LogNoLimit     bool          `toml:"log_no_limit,omitempty"`
	Devices        *devicesTable `toml:"devices,omitempty"`
}

// An older Commander reads a file with the consent table without an error
// and keeps its own values; its save drops the table, so every plugin asks
// again after going back to this version.
func TestPluginConsentOldShape(t *testing.T) {
	path := consentSettings(t)
	if err := SaveTheme("dark"); err != nil {
		t.Fatal(err)
	}
	if err := SaveDevices([]string{"displaypad"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := SavePluginConsent("weather", "sha256-v1:aa"); err != nil {
		t.Fatal(err)
	}
	if err := SaveLogLimit(MinLogLimitMB + 2); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var old oldSettings
	if err := toml.Unmarshal(raw, &old); err != nil {
		t.Fatalf("the old shape cannot read the new file: %v\n%s", err, raw)
	}
	want := oldSettings{Theme: "dark", LogLimitMB: MinLogLimitMB + 2, Devices: &devicesTable{Off: []string{"displaypad"}}}
	if !reflect.DeepEqual(old, want) {
		t.Fatalf("the old shape read %+v, want %+v", old, want)
	}
	var b bytes.Buffer
	if err := toml.NewEncoder(&b).Encode(old); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if allowed, ignored := loadConsents(t); len(allowed) != 0 || ignored != 0 {
		t.Fatalf("after an old save: %v, %d", allowed, ignored)
	}
	if theme, err := LoadTheme(); err != nil || theme != "dark" {
		t.Fatalf("LoadTheme after an old save = %q, %v", theme, err)
	}
}

// Saves of different settings and consents at the same time, with reads
// between them, lose nothing.
func TestConcurrentSaves(t *testing.T) {
	const rounds, consents = 5, 40
	for round := range rounds {
		consentSettings(t)
		savers := []func() error{
			func() error { return SaveFolder(`D:\config`) },
			func() error { return SaveCheckUpdates(true) },
			func() error { return SaveTheme("dark") },
			func() error { return SaveBatteryTray("g703") },
			func() error { return SaveBatteryOwnIcon(true) },
			func() error { return SaveFollow("kb7") },
			func() error { return SaveLogDetail(LogDetailed) },
			func() error { return SaveLogLimit(MinLogLimitMB + 3) },
			func() error { return SaveLogNoLimit(true) },
			func() error { return SaveDevices([]string{"displaypad"}, nil) },
		}
		want := map[string]string{}
		for i := range consents {
			id, fp := fmt.Sprintf("p%d", i), fmt.Sprintf("sha256-v1:%d", i)
			want[id] = fp
			savers = append(savers, func() error { return SavePluginConsent(id, fp) })
			savers = append(savers, func() error { _, err := LoadTheme(); return err })
		}
		var wg sync.WaitGroup
		errs := make(chan error, len(savers))
		for _, save := range savers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				errs <- save()
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatalf("round %d: %v", round, err)
			}
		}
		got, _, err := load()
		if err != nil {
			t.Fatal(err)
		}
		consentsGot := map[string]string{}
		for id, r := range got.PluginConsent {
			consentsGot[id] = r.Fingerprint
		}
		got.PluginConsent = nil
		wantS := settings{
			Folder: `D:\config`, CheckUpdates: true, Theme: "dark", BatteryTray: "g703", BatteryOwnIcon: true,
			Follow: "kb7", LogDetail: LogDetailed, LogLimitMB: MinLogLimitMB + 3, LogNoLimit: true,
			Devices:                &devicesTable{Off: []string{"displaypad"}},
			PluginConsentTakenOver: true,
		}
		if !reflect.DeepEqual(got, wantS) || !maps.Equal(consentsGot, want) {
			t.Fatalf("round %d lost a save:\nsettings %+v\nconsents %d of %d", round, got, len(consentsGot), len(want))
		}
	}
}
