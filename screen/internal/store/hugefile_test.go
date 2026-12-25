// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestAHugeFileInTheWayIsNotRead(t *testing.T) {
	const huge = 200 << 20
	for _, there := range []string{"media/symbols/mic.png", "symbols/mic.png"} {
		dir := folder(t, map[string]string{there: "x"})
		if err := os.Truncate(filepath.Join(dir, filepath.FromSlash(there)), huge); err != nil {
			t.Fatal(err)
		}
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		rel, err := ImportPictureData(dir, "mic.png", "symbol", pngBytes(t, color.NRGBA{A: 255}))
		runtime.ReadMemStats(&after)
		if err != nil || rel != "media/symbols/mic-2.png" {
			t.Errorf("beside %s: %q, %v", there, rel, err)
		}
		if mb := (after.TotalAlloc - before.TotalAlloc) >> 20; mb > 20 {
			t.Errorf("beside %s: %d MB for a file of a few bytes", there, mb)
		}
	}
}

func TestAnImportBesideAFileOfTheSameSize(t *testing.T) {
	data := pngBytes(t, color.NRGBA{A: 255})
	other := append([]byte{}, data...)
	other[len(other)-1]++
	dir := folder(t, map[string]string{"media/symbols/mic.png": string(other), "media/symbols/mic-2.png": string(data)})
	if rel, err := ImportPictureData(dir, "mic.png", "symbol", data); err != nil || rel != "media/symbols/mic-2.png" {
		t.Errorf("%q, %v", rel, err)
	}
}
