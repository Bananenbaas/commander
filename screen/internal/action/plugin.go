// SPDX-License-Identifier: GPL-2.0-or-later

package action

import (
	"errors"
	"fmt"
)

// Plugin asks a plugin to carry out one of its actions: the step
// "plugin <plugin> <action>".
type Plugin struct {
	Plugin string // the plugin's id: the name of its folder in plugins/
	Action string // the id of the action, as the plugin's hello lists it
}

// MaxIDLen is the longest id of a plugin, or of a value, action or signal
// of one.
const MaxIDLen = 64

// ValidID reports whether s can be the id of a plugin (its folder's name)
// or of one of its values, actions and signals: 1 to MaxIDLen letters a to
// z and A to Z, digits, '-' and '_'.
func ValidID(s string) bool {
	if s == "" || len(s) > MaxIDLen {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
		default:
			return false
		}
	}
	return true
}

// errNoPlugins is the error of a Plugin step for an Executor without
// plugins.
var errNoPlugins = errors.New("plugins are not available here")

func parsePlugin(arg string) (Step, error) {
	fields, err := splitArgs(arg)
	if err != nil {
		return nil, err
	}
	if len(fields) != 2 {
		return nil, fmt.Errorf("plugin needs a plugin and an action, like \"plugin star-citizen gear\", got %q", arg)
	}
	p := Plugin{Plugin: fields[0], Action: fields[1]}
	if err := checkPlugin(p); err != nil {
		return nil, err
	}
	return p, nil
}

func checkPlugin(p Plugin) error {
	if !ValidID(p.Plugin) {
		return fmt.Errorf("plugin %q: a plugin is named by its folder: letters, digits, - and _", p.Plugin)
	}
	if !ValidID(p.Action) {
		return fmt.Errorf("action %q: an action id is letters, digits, - and _", p.Action)
	}
	return nil
}

func formatPlugin(p Plugin) (string, error) {
	if err := checkPlugin(p); err != nil {
		return "", err
	}
	return "plugin " + p.Plugin + " " + p.Action, nil
}
