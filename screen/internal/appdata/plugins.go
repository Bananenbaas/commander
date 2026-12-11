// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// pluginConsent is one record of the [plugin_consent] table of the
// settings: the plugin the user allowed to start, by the fingerprint of its
// files, and the seal that ties the record to the Windows user who allowed
// it. The key is the plugin's id, quoted by the encoder when it needs to be.
//
//	[plugin_consent.weather]
//	fingerprint = "sha256-v1:0123...cdef"
//	seal = "AQAAANCMnd8BFdERjHoAwE/Cl+s..."
type pluginConsent struct {
	Fingerprint string `toml:"fingerprint"`
	// Seal is the sealed consentText of the record, in standard base64.
	Seal string `toml:"seal"`
}

// consentSealer seals the text of a consent record for the current user
// and opens it again. open fails for a seal made by another user, on
// another PC or changed since.
type consentSealer interface {
	seal(plain []byte) ([]byte, error)
	open(sealed []byte) ([]byte, error)
}

// errBadConsent is the error of SavePluginConsent for an id or a
// fingerprint it cannot store.
var errBadConsent = errors.New("not a plugin consent")

// consentText is what the seal of a record covers.
func consentText(id, fingerprint string) []byte {
	return []byte("v1\n" + id + "\n" + fingerprint)
}

// LoadPluginConsents returns the plugins the user allowed to start, as
// their id and the fingerprint of the files allowed. A record whose seal
// does not open for this user on this PC, or opens to another id or
// fingerprint than the record's own, is left out and counted in ignored.
// Without settings or without the table both are empty; only a settings
// file that cannot be read is an error.
func LoadPluginConsents() (allowed map[string]string, ignored int, err error) {
	allowed, ids, err := loadPluginConsents()
	return allowed, len(ids), err
}

// loadPluginConsents is LoadPluginConsents with the ids of the records
// left out, sorted.
func loadPluginConsents() (allowed map[string]string, ignored []string, err error) {
	s, _, err := load()
	if err != nil {
		return nil, nil, err
	}
	allowed = map[string]string{}
	for id, r := range s.PluginConsent {
		if consentValid(id, r) {
			allowed[id] = r.Fingerprint
		} else {
			ignored = append(ignored, id)
		}
	}
	sort.Strings(ignored)
	return allowed, ignored, nil
}

// consentValid reports whether the record of id is one this user sealed
// for exactly this id and fingerprint.
func consentValid(id string, r pluginConsent) bool {
	if checkConsent(id, r.Fingerprint) != nil || r.Fingerprint == "" {
		return false
	}
	sealed, err := base64.StdEncoding.DecodeString(r.Seal)
	if err != nil || len(sealed) == 0 {
		return false
	}
	plain, err := sealer.open(sealed)
	if err != nil {
		return false
	}
	return bytes.Equal(plain, consentText(id, r.Fingerprint))
}

// checkConsent refuses what would make the sealed text of a record
// ambiguous: an empty id, or a newline in the id or the fingerprint.
func checkConsent(id, fingerprint string) error {
	switch {
	case id == "":
		return fmt.Errorf("%w: the plugin id is empty", errBadConsent)
	case strings.Contains(id, "\n"):
		return fmt.Errorf("%w: the plugin id %q holds a newline", errBadConsent, id)
	case strings.Contains(fingerprint, "\n"):
		return fmt.Errorf("%w: the fingerprint of plugin %q holds a newline", errBadConsent, id)
	}
	return nil
}

// SavePluginConsent remembers that the user allowed plugin id to start
// with the files of fingerprint, sealed for the current user, and keeps the
// other settings; it replaces an earlier record of id. An empty fingerprint
// takes the record of id out, whatever id holds, so a record typed by hand
// with a newline in its id can be taken out too. A settings file that
// cannot be read is an error and is left alone.
func SavePluginConsent(id, fingerprint string) error {
	if fingerprint == "" {
		if id == "" {
			return fmt.Errorf("%w: the plugin id is empty", errBadConsent)
		}
		return update(func(s *settings) {
			delete(s.PluginConsent, id)
			if len(s.PluginConsent) == 0 {
				s.PluginConsent = nil
			}
		})
	}
	if err := checkConsent(id, fingerprint); err != nil {
		return err
	}
	sealed, err := sealer.seal(consentText(id, fingerprint))
	if err != nil {
		return fmt.Errorf("sealing the consent of plugin %q: %w", id, err)
	}
	r := pluginConsent{Fingerprint: fingerprint, Seal: base64.StdEncoding.EncodeToString(sealed)}
	return update(func(s *settings) {
		if s.PluginConsent == nil {
			s.PluginConsent = map[string]pluginConsent{}
		}
		s.PluginConsent[id] = r
	})
}

// PluginConsentsTakenOver reports whether TakeOverPluginConsents was done
// for these settings. Without settings it is false; only a settings file
// that cannot be read is an error.
func PluginConsentsTakenOver() (bool, error) {
	s, _, err := load()
	if err != nil {
		return false, err
	}
	return s.PluginConsentTakenOver, nil
}

// TakeOverPluginConsents takes over the consents an older Commander kept in
// the configuration folder, once. Every settings file this version makes
// starts with the take-over mark (update), so only a settings file that
// exists without it shows such an upgrade: then a consent is recorded
// for each plugin of consents (id to fingerprint) and the mark is set, in
// one save, so it is done whole or not at all, and taken is true. Without
// a settings file (a new installation, or the file was deleted) only the
// mark is saved and nothing is recorded; with the mark set nothing
// changes. In both cases taken is false. A consent that cannot be sealed,
// or settings that cannot be read or saved, fail the whole take-over and
// nothing is saved.
//
// What it cannot tell apart: a mark taken out of the file by hand, or
// dropped by a save of an older version, runs the take-over again, and a
// portable Commander copied whole from someone else, with settings an
// older version wrote, brings that person's consents along once.
func TakeOverPluginConsents(consents map[string]string) (taken bool, err error) {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	s, found, err := loadUnlocked()
	if err != nil {
		return false, err
	}
	if s.PluginConsentTakenOver {
		return false, nil
	}
	s.PluginConsentTakenOver = true
	if found {
		for id, fp := range consents {
			if err := checkConsent(id, fp); err != nil {
				return false, err
			}
			if fp == "" {
				return false, fmt.Errorf("%w: the fingerprint of plugin %q is empty", errBadConsent, id)
			}
			sealed, err := sealer.seal(consentText(id, fp))
			if err != nil {
				return false, fmt.Errorf("sealing the consent of plugin %q: %w", id, err)
			}
			if s.PluginConsent == nil {
				s.PluginConsent = map[string]pluginConsent{}
			}
			s.PluginConsent[id] = pluginConsent{Fingerprint: fp, Seal: base64.StdEncoding.EncodeToString(sealed)}
		}
	}
	if err := save(s); err != nil {
		return false, err
	}
	return found, nil
}

// PluginConsentStore is the consent store of package plugin, kept in these
// settings: it satisfies plugin.ConsentStore.
type PluginConsentStore struct{}

// Load returns the consents (LoadPluginConsents, with the ids of the
// records left out) and whether the take-over was done
// (PluginConsentsTakenOver).
func (PluginConsentStore) Load() (allowed map[string]string, ignored []string, takenOver bool, err error) {
	allowed, ignored, err = loadPluginConsents()
	if err != nil {
		return nil, nil, false, err
	}
	takenOver, err = PluginConsentsTakenOver()
	if err != nil {
		return nil, nil, false, err
	}
	return allowed, ignored, takenOver, nil
}

// Save is SavePluginConsent.
func (PluginConsentStore) Save(id, fingerprint string) error {
	return SavePluginConsent(id, fingerprint)
}

// TakeOver is TakeOverPluginConsents.
func (PluginConsentStore) TakeOver(consents map[string]string) (bool, error) {
	return TakeOverPluginConsents(consents)
}
