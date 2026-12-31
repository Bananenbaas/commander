// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/answer"
)

const (
	numberLen = 1

	razerStepsMost = 5
	razerStepLen   = 7
	razerStepAt    = 3
)

var ErrRazerForeign = errors.New(answer.TextForeign)

type RazerSaid byte

func (s RazerSaid) Error() string { return "the device says: " + RazerStatus(byte(s)) }

func RazerStatus(status byte) string {
	switch status {
	case 0x00:
		return "nothing yet"
	case razerBusy:
		return "busy"
	case razerSuccess:
		return "done"
	case razerFailure:
		return "failed"
	case razerTimeout:
		return "timed out"
	case razerNotSupported:
		return "not supported"
	}
	return fmt.Sprintf("status %02x", status)
}

type razerArgs struct {
	need  int
	value answer.Span
	echo  int
}

var razerMeans = map[razerCmd]razerArgs{
	{0x00, 0x81}: {2, answer.Span{From: 0, To: 2}, 0},
	{0x00, 0x84}: {1, answer.Span{From: 0, To: 2}, 0},
	{0x00, 0x86}: {1, answer.Span{From: 0, To: 1}, 0},
	{0x00, 0x85}: {1, answer.Span{From: 0, To: 1}, 0},
	{0x00, 0xc0}: {2, answer.Span{From: 1, To: 2}, 0},
	{0x04, 0x85}: {5, answer.Span{From: 1, To: 5}, 0},
	{0x04, 0x86}: {3, answer.Span{From: 1, To: 3}, 0},
	{0x07, 0x80}: {2, answer.Span{From: 1, To: 2}, 0},
	{0x07, 0x84}: {2, answer.Span{From: 1, To: 2}, 0},
	{0x07, 0x83}: {2, answer.Span{From: 0, To: 2}, 0},
	{0x07, 0x81}: {1, answer.Span{From: 0, To: 1}, 0},
	{0x03, 0x83}: {3, answer.Span{From: 2, To: 3}, 2},
	{0x0f, 0x84}: {3, answer.Span{From: 2, To: 3}, 2},
}

func RazerRule(asked []byte, sizes ...byte) answer.Rule {
	const args, sum = numberLen + razerArgsAt, numberLen + razerCRCAt
	cmd := razerCmd{asked[numberLen+razerClassAt], asked[numberLen+razerIDAt]}
	means, isRead := razerMeans[cmd]
	return answer.Rule{
		Need: razerBufLen,
		Check: func(b []byte) error {
			if b[sum] != razerCRC(b[numberLen:]) {
				return errors.New("its checksum is wrong")
			}
			for _, at := range []int{razerTxAt, razerRemainingAt, razerRemainingAt + 1, razerRemainingAt + 2, razerClassAt, razerIDAt} {
				if b[numberLen+at] != asked[numberLen+at] {
					return ErrRazerForeign
				}
			}
			status := b[numberLen+razerStatusAt]
			echo := b[args : args+means.echo]
			if !slices.Equal(echo, asked[args:args+means.echo]) && (status == razerSuccess || slices.ContainsFunc(echo, func(v byte) bool { return v != 0 })) {
				return ErrRazerForeign
			}
			if status != razerSuccess {
				return RazerSaid(status)
			}
			size := b[numberLen+razerSizeAt]
			if len(sizes) > 0 && !slices.Contains(sizes, size) {
				return fmt.Errorf("it has %d bytes and not %d", size, sizes[0])
			}
			if isRead && size != asked[numberLen+razerSizeAt] && (int(size) < means.need || size > razerArgsLen) {
				return fmt.Errorf("it has %d bytes and not %d", size, means.need)
			}
			if cmd == (razerCmd{0x04, 0x86}) && (b[args+2] > razerStepsMost || int(size) < razerStepAt+int(b[args+2])*razerStepLen) {
				return errors.New("it has more DPI steps than the test knows")
			}
			return nil
		},
		Known: func(b []byte) []answer.Span {
			out := []answer.Span{{From: 0, To: args}}
			if !isRead {
				return withSum(b, append(out, answer.Same(b, asked, args, sum)...))
			}
			size := int(b[numberLen+razerSizeAt])
			out = append(out, answer.Same(b, asked, args, args+means.need)...)
			out = append(out, answer.Span{From: args + means.value.From, To: args + min(means.value.To, max(means.need, size))})
			if cmd == (razerCmd{0x04, 0x86}) {
				for step := range int(b[args+2]) {
					from := args + razerStepAt + step*razerStepLen
					out = append(out, answer.Span{From: from, To: from + 5})
				}
			}
			return withSum(b, out)
		},
	}
}

func withSum(b []byte, known []answer.Span) []answer.Span {
	const args, sum = numberLen + razerArgsAt, numberLen + razerCRCAt
	for i := args; i < sum; i++ {
		if b[i] != 0 && !slices.ContainsFunc(known, func(s answer.Span) bool { return i >= s.From && i < s.To }) {
			return known
		}
	}
	return append(known, answer.Span{From: sum, To: razerBufLen})
}
