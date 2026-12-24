// SPDX-License-Identifier: GPL-2.0-or-later

package gigabyte

import "bytes"

type Fake struct {
	Answer  []byte
	Sent    [][]byte
	Reads   int
	Closed  bool
	FailSet int
	SetErr  error
	GetErr  error
}

func ExampleAnswer() []byte {
	a := make([]byte, PacketLen)
	copy(a[4:], []byte{1, 2, 3, 4})
	copy(a[12:], "IT8297BX-GBX")
	return a
}

func (f *Fake) SetFeature(report []byte) error {
	f.Sent = append(f.Sent, bytes.Clone(report))
	if f.SetErr != nil && len(f.Sent) == f.FailSet {
		return f.SetErr
	}
	return nil
}

func (f *Fake) GetFeature(report []byte) error {
	f.Reads++
	if f.GetErr != nil {
		return f.GetErr
	}
	copy(report, f.Answer)
	return nil
}

func (f *Fake) Close() error {
	f.Closed = true
	return nil
}
