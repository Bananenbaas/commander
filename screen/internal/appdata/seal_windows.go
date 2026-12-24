// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"bytes"
	"unsafe"

	"golang.org/x/sys/windows"
)

const consentEntropy = "Commander plugin consent v1"

var sealer consentSealer = dpapiSealer{}

type dpapiSealer struct{}

func (dpapiSealer) seal(plain []byte) ([]byte, error) {
	return dpapiProtect(plain, []byte(consentEntropy))
}

func (dpapiSealer) open(sealed []byte) ([]byte, error) {
	return dpapiUnprotect(sealed, []byte(consentEntropy))
}

func dataBlob(b []byte) *windows.DataBlob {
	if len(b) == 0 {
		return &windows.DataBlob{}
	}
	return &windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
}

func blobBytes(out *windows.DataBlob) []byte {
	if out.Data == nil {
		return nil
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return bytes.Clone(unsafe.Slice(out.Data, out.Size))
}

func dpapiProtect(plain, entropy []byte) ([]byte, error) {
	var out windows.DataBlob
	err := windows.CryptProtectData(dataBlob(plain), nil, dataBlob(entropy), 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	if err != nil {
		return nil, err
	}
	return blobBytes(&out), nil
}

func dpapiUnprotect(sealed, entropy []byte) ([]byte, error) {
	var out windows.DataBlob
	err := windows.CryptUnprotectData(dataBlob(sealed), nil, dataBlob(entropy), 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	if err != nil {
		return nil, err
	}
	return blobBytes(&out), nil
}
