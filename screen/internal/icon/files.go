// SPDX-License-Identifier: GPL-2.0-or-later

package icon

import (
	"bytes"
	"image/png"
	"path"
)

// SysoName is the name of the resource object in a program's folder; the Go
// linker takes it into a windows/amd64 build of that program only.
const SysoName = "rsrc_windows_amd64.syso"

// Program is one program whose Windows resources the generator writes.
type Program struct {
	Dir      string // the program's folder in the module, with slashes
	Version  Version
	Icon     bool // the helmet with its tile, as the program file's icon
	Manifest bool // the application manifest (Manifest)
}

// Programs are the programs with resources, for the release tag (or "dev"):
// Commander with its icon, manifest and version; the device test and the
// write test with the helmet and their version; kb7screen with its version
// only, so that its behaviour does not change.
func Programs(tag string) []Program {
	return []Program{
		{"cmd/commander", Version{tag, "Commander", "commander.exe"}, true, true},
		{"cmd/devicetest", Version{tag, "Commander device test", "commander-devicetest.exe"}, true, false},
		{"cmd/writetest", Version{tag, "Commander write test", "commander-writetest.exe"}, true, false},
		{"cmd/kb7screen", Version{tag, "kb7screen command line", "kb7screen.exe"}, false, false},
	}
}

// Files returns what the generator writes for the release tag, by path in
// the module with slashes: each program's resource object, Commander's ICO
// file and the reference render of the helmet.
func Files(tag string) (map[string][]byte, error) {
	ico, err := ICO(Sizes, false)
	if err != nil {
		return nil, err
	}
	var ref bytes.Buffer
	if err := png.Encode(&ref, Draw(256, false)); err != nil {
		return nil, err
	}
	files := map[string][]byte{
		"cmd/commander/commander.ico":  ico,
		"internal/icon/helmet-256.png": ref.Bytes(),
	}
	for _, p := range Programs(tag) {
		var pi, pm []byte
		if p.Icon {
			pi = ico
		}
		if p.Manifest {
			pm = []byte(Manifest)
		}
		v := p.Version
		syso, err := Resources(pi, pm, &v)
		if err != nil {
			return nil, err
		}
		files[path.Join(p.Dir, SysoName)] = syso
	}
	return files, nil
}
