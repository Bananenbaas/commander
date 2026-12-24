// SPDX-License-Identifier: GPL-2.0-or-later

package gigabyte

import "fmt"

type Details struct {
	Name            string
	Version         string
	StripLEDs       [6]int
	StripOrder      [2]string
	BoardOrder      string
	DynamicLighting bool
}

func CheckInfo(answer []byte) error {
	if len(answer) < PacketLen {
		return ErrUnexpectedAnswer
	}
	_, err := parseInfo(packet(answer[:PacketLen]))
	return err
}

func ReadDetails(answer []byte) (Details, error) {
	if len(answer) < PacketLen || answer[0] != 0 && answer[0] != ReportID {
		return Details{}, ErrUnexpectedAnswer
	}
	d := Details{
		Name:            productName(answer[12:40]),
		Version:         fmt.Sprintf("%d.%d.%d.%d", answer[4], answer[5], answer[6], answer[7]),
		StripOrder:      [2]string{colorOrder(answer[44:48]), colorOrder(answer[48:52])},
		BoardOrder:      colorOrder(answer[52:56]),
		DynamicLighting: answer[11]&0x02 != 0,
	}
	if d.Name == "" {
		return Details{}, ErrUnexpectedAnswer
	}
	for i := range d.StripLEDs {
		d.StripLEDs[i] = ledCount(answer[8+i/2] >> (4 * (i % 2)) & 0x0f)
	}
	return d, nil
}

func ReadMoreOrders(answer []byte) ([4]string, error) {
	var out [4]string
	if len(answer) < PacketLen || answer[0] != 0 && answer[0] != ReportID {
		return out, ErrUnexpectedAnswer
	}
	for i := range out {
		out[i] = colorOrder(answer[4+4*i : 8+4*i])
	}
	return out, nil
}
