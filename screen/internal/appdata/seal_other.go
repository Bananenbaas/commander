// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package appdata

import "bytes"

// sealer on systems other than Windows does NOT bind a consent record to
// a user or a PC: the "seal" is the plain text of the record, so a copied
// settings file brings its consents along. It exists so that the package
// builds and its records round-trip; there is no protection here.
var sealer consentSealer = plainSealer{}

type plainSealer struct{}

func (plainSealer) seal(plain []byte) ([]byte, error) { return bytes.Clone(plain), nil }

func (plainSealer) open(sealed []byte) ([]byte, error) { return bytes.Clone(sealed), nil }
