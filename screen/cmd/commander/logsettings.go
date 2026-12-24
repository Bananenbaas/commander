// SPDX-License-Identifier: GPL-2.0-or-later

package main

import "github.com/Bananenbaas/commander/screen/internal/appdata"

func startLogSettings(logf func(string, ...any)) {
	appdata.SetDetailLog(logf)
	level, err := appdata.LoadLogDetail()
	if err != nil {
		level = appdata.LogNormal
	}
	appdata.SetLogDetail(level)
	if level == appdata.LogDetailed {
		logf("log detail: %s", level)
	}
	mb, none, err := appdata.LoadLogLimit()
	if err != nil {
		mb, none = appdata.DefaultLogLimitMB, false
	}
	appdata.SetLogLimit(mb, none)
}

func setLogDetail(level string, logf func(string, ...any)) error {
	if err := appdata.SaveLogDetail(level); err != nil {
		return err
	}
	appdata.SetLogDetail(level)
	logf("log detail: %s", level)
	return nil
}

func setLogLimit(mb int, logf func(string, ...any)) error {
	if err := appdata.SaveLogLimit(mb); err != nil {
		return err
	}
	_, none, err := appdata.LoadLogLimit()
	if err != nil {
		return err
	}
	appdata.SetLogLimit(mb, none)
	logf("maximum log size: %d MB", mb)
	return nil
}

func setLogFolder(dir string, logf func(string, ...any)) (string, error) {
	path, err := appdata.ChangeLogFolder(dir)
	if err != nil {
		logf("the log stays where it is, not moved to %s: %v", dir, err)
		return "", err
	}
	logf("log: %s", path)
	return path, nil
}

func setLogNoLimit(none bool, logf func(string, ...any)) error {
	if err := appdata.SaveLogNoLimit(none); err != nil {
		return err
	}
	mb, _, err := appdata.LoadLogLimit()
	if err != nil {
		return err
	}
	appdata.SetLogLimit(mb, none)
	if none {
		logf("maximum log size: no limit")
	} else {
		logf("maximum log size: %d MB", mb)
	}
	return nil
}
