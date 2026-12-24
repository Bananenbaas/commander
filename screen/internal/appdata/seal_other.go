// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package appdata

import "bytes"

var sealer consentSealer = plainSealer{}

type plainSealer struct{}

func (plainSealer) seal(plain []byte) ([]byte, error) { return bytes.Clone(plain), nil }

func (plainSealer) open(sealed []byte) ([]byte, error) { return bytes.Clone(sealed), nil }
