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

type pluginConsent struct {
	Fingerprint string `toml:"fingerprint"`
	Seal        string `toml:"seal"`
}

type consentSealer interface {
	seal(plain []byte) ([]byte, error)
	open(sealed []byte) ([]byte, error)
}

var errBadConsent = errors.New("not a plugin consent")

func consentText(id, fingerprint string) []byte {
	return []byte("v1\n" + id + "\n" + fingerprint)
}

func LoadPluginConsents() (allowed map[string]string, ignored int, err error) {
	allowed, ids, err := loadPluginConsents()
	return allowed, len(ids), err
}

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

func PluginConsentsTakenOver() (bool, error) {
	s, _, err := load()
	if err != nil {
		return false, err
	}
	return s.PluginConsentTakenOver, nil
}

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

type PluginConsentStore struct{}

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

func (PluginConsentStore) Save(id, fingerprint string) error {
	return SavePluginConsent(id, fingerprint)
}

func (PluginConsentStore) TakeOver(consents map[string]string) (bool, error) {
	return TakeOverPluginConsents(consents)
}
