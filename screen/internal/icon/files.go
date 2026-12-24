// SPDX-License-Identifier: GPL-2.0-or-later

package icon

import (
	"bytes"
	"image/png"
	"path"
)

const SysoName = "rsrc_windows_amd64.syso"

type Program struct {
	Dir      string
	Version  Version
	Icon     bool
	Manifest bool
}

func Programs(tag string) []Program {
	return []Program{
		{"cmd/commander", Version{tag, "Commander", "commander.exe"}, true, true},
		{"cmd/devicetest", Version{tag, "Commander device test", "commander-devicetest.exe"}, true, false},
		{"cmd/kb7screen", Version{tag, "kb7screen command line", "kb7screen.exe"}, false, false},
	}
}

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
