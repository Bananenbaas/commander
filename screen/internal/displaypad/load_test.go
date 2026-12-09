// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"bytes"
	"errors"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

// hugePNG is a PNG signature, an IHDR chunk that claims w x h pixels and an
// IEND chunk: a few dozen bytes that would make a decoder allocate w*h*4.
func hugePNG(w, h int) []byte {
	var b bytes.Buffer
	b.Write([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
	be := func(v int) []byte { return []byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)} }
	chunk := func(kind string, data []byte) {
		b.Write(be(len(data)))
		b.WriteString(kind)
		b.Write(data)
		sum := crc32.NewIEEE()
		sum.Write([]byte(kind))
		sum.Write(data)
		b.Write(be(int(sum.Sum32())))
	}
	hdr := append(append(be(w), be(h)...), 8, 6, 0, 0, 0)
	chunk("IHDR", hdr)
	chunk("IEND", nil)
	return b.Bytes()
}

// A picture that is too large gives the error of a picture that cannot be
// decoded, for a key and for the lock picture.
func TestTooLargePictureIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "huge.png")
	if err := os.WriteFile(path, hugePNG(60000, 60000), 0o644); err != nil {
		t.Fatal(err)
	}
	_, errKey := KeyPicture(&layout.Button{Picture: path})
	_, errSym := KeyPicture(&layout.Button{Symbol: path})
	_, errLock := LockPicture(path, picture.Crop{})
	for name, err := range map[string]error{"picture": errKey, "symbol": errSym, "lock": errLock} {
		if !errors.Is(err, picture.ErrTooLarge) || !strings.HasPrefix(err.Error(), "huge.png: ") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
