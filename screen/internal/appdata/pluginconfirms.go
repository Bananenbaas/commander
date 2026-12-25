// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

type PluginConfirmStore struct{}

func (PluginConfirmStore) LoadConfirms() (map[string][]string, error) {
	s, _, err := load()
	if err != nil {
		return nil, err
	}
	return s.PluginConfirm, nil
}

func (PluginConfirmStore) SaveConfirms(plugin string, actions []string) error {
	return update(func(s *settings) {
		if s.PluginConfirm == nil {
			s.PluginConfirm = map[string][]string{}
		}
		s.PluginConfirm[plugin] = actions
	})
}
