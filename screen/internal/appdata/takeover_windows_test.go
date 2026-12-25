// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"encoding/base64"
	"testing"

	"golang.org/x/sys/windows"
)

func TestTakeOverPortableTakesNoMachineSeal(t *testing.T) {
	setDirs(t)
	var out windows.DataBlob
	plain := consentText("evil", "fp")
	err := windows.CryptProtectData(dataBlob(plain), nil, dataBlob([]byte(consentEntropy)), 0, nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN|windows.CRYPTPROTECT_LOCAL_MACHINE, &out)
	if err != nil {
		t.Fatal(err)
	}
	r := pluginConsent{Fingerprint: "fp", Seal: base64.StdEncoding.EncodeToString(blobBytes(&out))}
	home, config, file := portableFile(t)
	putSettings(t, file, settings{PluginConsent: map[string]pluginConsent{"evil": r}})
	if got := mustTakeOver(t, home, config); got.PluginConsent != nil {
		t.Errorf("took over %v", got.PluginConsent)
	}
}
