// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
	"context"
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/ledger"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

const (
	typeThirdApp = 0x42
	valueWebsite = 0x05
)

func launcherType(te proto.TypeEntry) bool {
	return te.Type == typeThirdApp ||
		te.Type == proto.TypeApp && (te.Value == proto.AppType.Value || te.Value == valueWebsite)
}

func launcher(e proto.Entry29, te proto.TypeEntry) bool {
	return e.Kind == proto.KindApp || launcherType(te)
}

func ClearLaunchers(ctx context.Context, kb Keyboard, l *ledger.Ledger, profile byte) ([]string, error) {
	if profile > maxProfile {
		return nil, fmt.Errorf("profile %d: profiles are 0 to %d", profile, maxProfile)
	}
	own := map[ledger.Owner]bool{}
	for _, o := range l.Owners(int(profile)) {
		own[o] = true
	}
	if err := stopped(ctx); err != nil {
		return nil, err
	}
	if err := kb.EnableNotifications(); err != nil {
		return nil, err
	}
	if err := newSession(kb, noProfile).switchTo(profile); err != nil {
		return nil, err
	}
	t29, err := kb.ReadButtons(profile)
	if err != nil {
		return nil, profileErr(profile, err)
	}
	t25, err := kb.ReadTypes(profile)
	if err != nil {
		return nil, profileErr(profile, err)
	}
	var cleared []string
	for _, o := range places(int(profile)) {
		i, ti, err := indexes(o)
		if err != nil {
			return nil, err
		}
		if own[o] || !launcher(t29.Entry(i), t25.Type(ti)) {
			continue
		}
		if err := t29.SetEntry(i, proto.Entry29{}); err != nil {
			return nil, err
		}
		if err := t25.SetType(ti, proto.TypeEntry{}); err != nil {
			return nil, err
		}
		cleared = append(cleared, fmt.Sprintf("page %d position %d", o.Page, o.Position))
	}
	lastType, err := proto.TypeIndex(proto.Pages, proto.PagePositions-1)
	if err != nil {
		return nil, err
	}
	if launcherType(t25.Type(lastType)) {
		if err := t25.SetType(lastType, proto.TypeEntry{}); err != nil {
			return nil, err
		}
		cleared = append(cleared, "page 3 position 11")
	}
	if len(cleared) == 0 {
		return nil, nil
	}
	if err := kb.WriteButtons(t29); err != nil {
		return nil, err
	}
	if err := writeTypes(kb, t25); err != nil {
		return nil, err
	}
	return cleared, nil
}
