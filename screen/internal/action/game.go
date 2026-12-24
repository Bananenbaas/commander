// SPDX-License-Identifier: GPL-2.0-or-later

package action

import (
	"errors"
	"fmt"
	"strings"
)

type SwitchGame struct{ Name string }

var errNoGames = errors.New("switching game profiles is not available here")

func parseGame(arg string) (Step, error) {
	if arg == "" {
		return nil, fmt.Errorf("game needs the name of a game profile, like \"game Star Citizen\"")
	}
	return SwitchGame{Name: arg}, nil
}

func formatGame(g SwitchGame) (string, error) {
	if g.Name == "" || g.Name != strings.TrimSpace(g.Name) || strings.ContainsAny(g.Name, "\r\n") {
		return "", fmt.Errorf("game needs the name of a game profile without leading or trailing spaces, got %q", g.Name)
	}
	return "game " + g.Name, nil
}
