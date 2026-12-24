// SPDX-License-Identifier: GPL-2.0-or-later

package icon

import (
	"strconv"
	"strings"
	"unicode/utf16"
)

const (
	CompanyName    = "Bananenbaas"
	ProductName    = "Commander"
	LegalCopyright = "Copyright 2026 Bananenbaas. GPL-2.0-or-later."
)

const (
	rtVersion    = 16
	langCodePage = "040904B0"
	codePage     = 0x04B0
)

type Version struct {
	Tag              string
	Description      string
	OriginalFilename string
}

func (v Version) Text() string {
	if _, ok := v.numbers(); ok {
		return strings.TrimPrefix(v.Tag, "v")
	}
	return v.Tag
}

func (v Version) Numbers() [4]uint16 {
	n, _ := v.numbers()
	return n
}

func (v Version) numbers() ([4]uint16, bool) {
	var n [4]uint16
	core, _, _ := strings.Cut(strings.TrimPrefix(v.Tag, "v"), "-")
	if !strings.HasPrefix(v.Tag, "v") {
		return n, false
	}
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return n, false
	}
	for i, p := range parts {
		x, err := strconv.ParseUint(p, 10, 16)
		if err != nil {
			return [4]uint16{}, false
		}
		n[i] = uint16(x)
	}
	return n, true
}

func (v Version) fields() [][2]string {
	return [][2]string{
		{"CompanyName", CompanyName},
		{"FileDescription", v.Description},
		{"FileVersion", v.Text()},
		{"LegalCopyright", LegalCopyright},
		{"OriginalFilename", v.OriginalFilename},
		{"ProductName", ProductName},
		{"ProductVersion", v.Text()},
	}
}

func versionBlock(v Version) []byte {
	n := v.Numbers()
	ms := uint32(n[0])<<16 | uint32(n[1])
	ls := uint32(n[2])<<16 | uint32(n[3])
	var fixed []byte
	for _, x := range []uint32{
		0xFEEF04BD,
		0x00010000,
		ms,
		ls,
		ms,
		ls,
		0x3F,
		0,
		0x00040004,
		1,
		0,
		0,
		0,
	} {
		fixed = le.AppendUint32(fixed, x)
	}
	var table [][]byte
	for _, s := range v.fields() {
		value := utf16z(s[1])
		table = append(table, verNode(s[0], 1, value, uint16(len(value)/2)))
	}
	stringInfo := verNode("StringFileInfo", 1, nil, 0, verNode(langCodePage, 1, nil, 0, table...))
	translation := le.AppendUint16(le.AppendUint16(nil, langUS), codePage)
	varInfo := verNode("VarFileInfo", 1, nil, 0, verNode("Translation", 0, translation, uint16(len(translation))))
	return verNode("VS_VERSION_INFO", 0, fixed, uint16(len(fixed)), stringInfo, varInfo)
}

func verNode(key string, typ uint16, value []byte, valueLen uint16, children ...[]byte) []byte {
	b := make([]byte, 6)
	b = append(b, utf16z(key)...)
	b = pad4(b)
	b = append(b, value...)
	for _, c := range children {
		b = pad4(b)
		b = append(b, c...)
	}
	le.PutUint16(b[0:], uint16(len(b)))
	le.PutUint16(b[2:], valueLen)
	le.PutUint16(b[4:], typ)
	return b
}

func utf16z(s string) []byte {
	var b []byte
	for _, u := range utf16.Encode([]rune(s)) {
		b = le.AppendUint16(b, u)
	}
	return le.AppendUint16(b, 0)
}

func pad4(b []byte) []byte {
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}
