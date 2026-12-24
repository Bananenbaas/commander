// SPDX-License-Identifier: GPL-2.0-or-later

package pcinfo

import (
	"fmt"
	"strings"

	"golang.org/x/sys/windows/registry"
)

func Board() (string, error) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\BIOS`, registry.QUERY_VALUE)
	if err != nil {
		return "", fmt.Errorf("pcinfo: %w", err)
	}
	defer k.Close()
	name, _, err := k.GetStringValue("BaseBoardProduct")
	if err != nil {
		return "", fmt.Errorf("pcinfo: the motherboard's name: %w", err)
	}
	return strings.TrimSpace(name), nil
}
