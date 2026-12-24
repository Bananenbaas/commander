// SPDX-License-Identifier: GPL-2.0-or-later

package icon

import (
	"encoding/binary"
	"errors"
)

const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtManifest  = 24
	langUS      = 0x0409
	subdirFlag  = 0x80000000
)

var le = binary.LittleEndian

type iconEntry struct {
	width, height, colors, reserved byte
	planes, bits                    uint16
	data                            []byte
}

func parseICO(ico []byte) ([]iconEntry, error) {
	if len(ico) < 6 || le.Uint16(ico[0:]) != 0 || le.Uint16(ico[2:]) != 1 {
		return nil, errors.New("icon: not an ICO file")
	}
	n := int(le.Uint16(ico[4:]))
	if n == 0 || len(ico) < 6+16*n {
		return nil, errors.New("icon: truncated ICO directory")
	}
	var out []iconEntry
	for i := 0; i < n; i++ {
		e := ico[6+16*i:]
		size, off := int(le.Uint32(e[8:])), int(le.Uint32(e[12:]))
		if off < 0 || size < 0 || off+size > len(ico) {
			return nil, errors.New("icon: ICO entry outside the file")
		}
		out = append(out, iconEntry{e[0], e[1], e[2], e[3], le.Uint16(e[4:]), le.Uint16(e[6:]), ico[off : off+size]})
	}
	return out, nil
}

func Syso(ico, manifest []byte) ([]byte, error) {
	return Resources(ico, manifest, nil)
}

func Resources(ico, manifest []byte, ver *Version) ([]byte, error) {
	var icons []iconEntry
	if len(ico) > 0 {
		var err error
		if icons, err = parseICO(ico); err != nil {
			return nil, err
		}
	}
	if len(icons) == 0 && len(manifest) == 0 && ver == nil {
		return nil, errors.New("icon: no resources")
	}
	n := len(icons)

	grp := make([]byte, 6+14*n)
	le.PutUint16(grp[2:], 1)
	le.PutUint16(grp[4:], uint16(n))
	for i, ic := range icons {
		e := grp[6+14*i:]
		e[0], e[1], e[2], e[3] = ic.width, ic.height, ic.colors, ic.reserved
		le.PutUint16(e[4:], ic.planes)
		le.PutUint16(e[6:], ic.bits)
		le.PutUint32(e[8:], uint32(len(ic.data)))
		le.PutUint16(e[12:], uint16(i+1))
	}

	type resource struct {
		typ, id uint32
		data    []byte
	}
	var res []resource
	for i, ic := range icons {
		res = append(res, resource{rtIcon, uint32(i + 1), ic.data})
	}
	if n > 0 {
		res = append(res, resource{rtGroupIcon, 1, grp})
	}
	if ver != nil {
		res = append(res, resource{rtVersion, 1, versionBlock(*ver)})
	}
	if len(manifest) > 0 {
		res = append(res, resource{rtManifest, 1, manifest})
	}
	type typeDir struct {
		typ   uint32
		count int
	}
	var types []typeDir
	for _, r := range res {
		if len(types) == 0 || types[len(types)-1].typ != r.typ {
			types = append(types, typeDir{r.typ, 0})
		}
		types[len(types)-1].count++
	}

	dirSize := func(entries int) int { return 16 + 8*entries }
	typeOff := make([]int, len(types))
	off := dirSize(len(types))
	for i, td := range types {
		typeOff[i] = off
		off += dirSize(td.count)
	}
	langOff := off
	dataEntOff := langOff + len(res)*dirSize(1)
	dataOff := dataEntOff + len(res)*16

	var sec []byte
	put32 := func(v uint32) { sec = le.AppendUint32(sec, v) }
	put16 := func(v uint16) { sec = le.AppendUint16(sec, v) }
	dirHeader := func(ids int) {
		put32(0)
		put32(0)
		put16(0)
		put16(0)
		put16(0)
		put16(uint16(ids))
	}
	entry := func(id, target uint32) { put32(id); put32(target) }

	dirHeader(len(types))
	for i, td := range types {
		entry(td.typ, subdirFlag|uint32(typeOff[i]))
	}
	k := 0
	for _, td := range types {
		dirHeader(td.count)
		for j := 0; j < td.count; j++ {
			entry(res[k+j].id, subdirFlag|uint32(langOff+(k+j)*dirSize(1)))
		}
		k += td.count
	}
	for i := range res {
		dirHeader(1)
		entry(langUS, uint32(dataEntOff+i*16))
	}

	var relocs []uint32
	datas := make([][]byte, 0, len(res))
	for _, r := range res {
		datas = append(datas, r.data)
	}
	off = dataOff
	for _, d := range datas {
		relocs = append(relocs, uint32(len(sec)))
		put32(uint32(off))
		put32(uint32(len(d)))
		put32(0)
		put32(0)
		off += (len(d) + 3) &^ 3
	}
	for _, d := range datas {
		sec = append(sec, d...)
		for len(sec)%4 != 0 {
			sec = append(sec, 0)
		}
	}

	const (
		fileHdr   = 20
		secHdr    = 40
		relocSize = 10
	)
	rawOff := fileHdr + secHdr
	relOff := rawOff + len(sec)
	symOff := relOff + relocSize*len(relocs)
	name := []byte{'.', 'r', 's', 'r', 'c', 0, 0, 0}

	var out []byte
	a16 := func(v uint16) { out = le.AppendUint16(out, v) }
	a32 := func(v uint32) { out = le.AppendUint32(out, v) }
	a16(0x8664)
	a16(1)
	a32(0)
	a32(uint32(symOff))
	a32(2)
	a16(0)
	a16(0)
	out = append(out, name...)
	a32(0)
	a32(0)
	a32(uint32(len(sec)))
	a32(uint32(rawOff))
	a32(uint32(relOff))
	a32(0)
	a16(uint16(len(relocs)))
	a16(0)
	a32(0xC0300040)
	out = append(out, sec...)
	for _, r := range relocs {
		a32(r)
		a32(0)
		a16(3)
	}
	out = append(out, name...)
	a32(0)
	a16(1)
	a16(0)
	out = append(out, 3, 1)
	a32(uint32(len(sec)))
	a16(uint16(len(relocs)))
	a16(0)
	a32(0)
	a16(0)
	out = append(out, 0, 0, 0, 0)
	a32(4)
	return out, nil
}
