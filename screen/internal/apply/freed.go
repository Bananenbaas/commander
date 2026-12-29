// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
	"bytes"
	"context"
	"fmt"
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/ledger"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

func FactoryName(p byte) string { return fmt.Sprintf("DEFAULT %02d", int(p)+1) }

func used(cfg *layout.Config) map[byte]bool {
	out := map[byte]bool{}
	for _, p := range cfg.Profiles {
		out[p.Number] = true
	}
	if cfg.Desktop != nil && cfg.Desktop.KB7 != nil {
		out[*cfg.Desktop.KB7] = true
	}
	for _, g := range cfg.Games {
		if g.KB7 != nil {
			out[*g.KB7] = true
		}
	}
	return out
}

func freed(cfg *layout.Config, places []byte) []byte {
	in := used(cfg)
	var out []byte
	for _, p := range places {
		if !in[p] {
			out = append(out, p)
		}
	}
	return out
}

func unlit(cfg *layout.Config, places []byte) []byte {
	return slices.DeleteFunc(slices.Clone(places), func(p byte) bool {
		return slices.ContainsFunc(lit(cfg), func(one layout.Profile) bool { return one.Number == p })
	})
}

func hasStored(cfg *layout.Config, l *ledger.Ledger) bool {
	for _, p := range cfg.Profiles {
		if p.Name != "" {
			return true
		}
	}
	return len(lit(cfg)) > 0 || len(freed(cfg, l.Named())) > 0 || len(unlit(cfg, l.Lit())) > 0
}

func noteLit(l *ledger.Ledger, p byte, save func() error) error {
	if slices.Contains(l.Lit(), p) {
		return nil
	}
	l.Light(p)
	if err := saveLedger(save); err != nil {
		l.Unlight(p)
		return err
	}
	return nil
}

func freeLighting(ctx context.Context, s *session, cfg *layout.Config, l *ledger.Ledger, rep *Report) error {
	gone := unlit(cfg, l.Lit())
	if len(gone) == 0 {
		return nil
	}
	d, _, err := defaults.Resolve(cfg.Dir, !l.Untouched())
	if err != nil {
		for _, p := range gone {
			rep.Notes = append(rep.Notes, fmt.Sprintf("profile %d keeps its stored lighting because its default lighting can't be read; the next save tries again: %v", p, err))
		}
		return nil
	}
	for _, p := range gone {
		if err := stopped(ctx); err != nil {
			return err
		}
		sent, err := writeDefaultLighting(s, d.Lights[p])
		if err != nil {
			return err
		}
		if sent {
			rep.Lighting = append(rep.Lighting, p)
		}
		l.Unlight(p)
	}
	return nil
}

func writeDefaultLighting(s *session, want *proto.Table11) (sent bool, err error) {
	have, err := readStored(s, want.Profile())
	if err != nil {
		return false, err
	}
	if bytes.Equal(have.Bytes(), want.Bytes()) {
		return false, nil
	}
	return true, writeStored(s, want, func() error { return nil })
}
