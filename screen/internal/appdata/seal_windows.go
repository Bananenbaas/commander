// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"bytes"
	"unsafe"

	"golang.org/x/sys/windows"
)

// consentEntropy is Commander's own secondary entropy for the seals of
// plugin consents, so a seal made by another program for this user does
// not open as one of Commander's.
const consentEntropy = "Commander plugin consent v1"

// sealer seals consent records with DPAPI for the current Windows user:
// only that user on this PC can open them.
var sealer consentSealer = dpapiSealer{}

type dpapiSealer struct{}

func (dpapiSealer) seal(plain []byte) ([]byte, error) {
	return dpapiProtect(plain, []byte(consentEntropy))
}

func (dpapiSealer) open(sealed []byte) ([]byte, error) {
	return dpapiUnprotect(sealed, []byte(consentEntropy))
}

// dataBlob points a DataBlob at b, which must stay alive during the call.
func dataBlob(b []byte) *windows.DataBlob {
	if len(b) == 0 {
		return &windows.DataBlob{}
	}
	return &windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
}

// blobBytes copies what DPAPI returned in out and frees it.
func blobBytes(out *windows.DataBlob) []byte {
	if out.Data == nil {
		return nil
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return bytes.Clone(unsafe.Slice(out.Data, out.Size))
}

// dpapiProtect seals plain for the current user (not the whole machine),
// with entropy and without ever showing a prompt.
func dpapiProtect(plain, entropy []byte) ([]byte, error) {
	var out windows.DataBlob
	err := windows.CryptProtectData(dataBlob(plain), nil, dataBlob(entropy), 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	if err != nil {
		return nil, err
	}
	return blobBytes(&out), nil
}

// dpapiUnprotect opens what dpapiProtect sealed with the same entropy. It
// fails for another user, another PC, another entropy or a changed seal.
func dpapiUnprotect(sealed, entropy []byte) ([]byte, error) {
	var out windows.DataBlob
	err := windows.CryptUnprotectData(dataBlob(sealed), nil, dataBlob(entropy), 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	if err != nil {
		return nil, err
	}
	return blobBytes(&out), nil
}
