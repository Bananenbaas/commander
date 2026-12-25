// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestPluginConfirmsAreKept(t *testing.T) {
	path := consentSettings(t)
	var s PluginConfirmStore
	if got, err := s.LoadConfirms(); err != nil || len(got) != 0 {
		t.Fatalf("without settings %v, %v", got, err)
	}
	if err := SaveTheme("dark"); err != nil {
		t.Fatal(err)
	}
	for id, actions := range map[string][]string{"star-citizen": {"eject", "destruct"}, "other": {"stop"}} {
		if err := s.SaveConfirms(id, actions); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SaveConfirms("star-citizen", []string{"eject", "destruct", "exit"}); err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"star-citizen": {"eject", "destruct", "exit"}, "other": {"stop"}}
	if got, err := s.LoadConfirms(); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("kept %v, %v, want %v", got, err, want)
	}
	if theme, err := LoadTheme(); err != nil || theme != "dark" {
		t.Errorf("the theme is now %q, %v", theme, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "[plugin_confirm]") {
		t.Errorf("the settings file, %v:\n%s", err, data)
	}
	if err := os.WriteFile(path, []byte("this is no settings file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LoadConfirms(); err == nil {
		t.Error("an unreadable settings file gives no error")
	}
}
