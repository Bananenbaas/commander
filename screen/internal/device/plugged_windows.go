// SPDX-License-Identifier: GPL-2.0-or-later

package device

import "fmt"

func PluggedIn(vendors []uint16) ([]Plugged, error) {
	if err := find(
		procHidDGetHidGuid, procSetupDiGetClassDevsW, procSetupDiEnumDeviceInterfaces,
		procSetupDiGetDeviceInterfaceDetailW, procSetupDiDestroyDeviceInfoList,
	); err != nil {
		return nil, err
	}
	paths, err := hidPaths()
	if err != nil {
		return nil, fmt.Errorf("device: list what is plugged in: %w", err)
	}
	return pluggedIn(paths, vendors), nil
}
