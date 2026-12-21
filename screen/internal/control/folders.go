// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
)

func (s *Service) currentLogPath() string {
	s.logMu.Lock()
	defer s.logMu.Unlock()
	return s.logPath
}

func folderArg(call string, args json.RawMessage) (string, error) {
	var a struct {
		Dir string `json:"dir"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return "", fmt.Errorf("%s: bad arguments: %w", call, err)
	}
	if a.Dir == "" || !filepath.IsAbs(a.Dir) {
		return "", fmt.Errorf("%s: %w", call, errors.New("no full path of a folder"))
	}
	return a.Dir, nil
}

func (s *Service) folderInfo(args json.RawMessage) (any, error) {
	if s.d.FolderHasSettings == nil {
		return nil, errors.New("folderInfo: changing the folder is not available")
	}
	dir, err := folderArg("folderInfo", args)
	if err != nil {
		return nil, err
	}
	has, err := s.d.FolderHasSettings(dir)
	if err != nil {
		return nil, fmt.Errorf("folderInfo: %w", err)
	}
	return map[string]any{"dir": dir, "hasSettings": has}, nil
}

func (s *Service) changeFolder(args json.RawMessage) (any, error) {
	if s.d.ChangeFolder == nil {
		return nil, errors.New("changeFolder: changing the folder is not available")
	}
	dir, err := folderArg("changeFolder", args)
	if err != nil {
		return nil, err
	}
	if err := s.d.ChangeFolder(dir); err != nil {
		return nil, fmt.Errorf("changeFolder: %w", err)
	}
	return map[string]any{"ok": true}, nil
}

func (s *Service) changeLogFolder(args json.RawMessage) (any, error) {
	if s.d.SetLogFolder == nil {
		return nil, errors.New("changeLogFolder: changing the log's folder is not available")
	}
	dir, err := folderArg("changeLogFolder", args)
	if err != nil {
		return nil, err
	}
	path, err := s.d.SetLogFolder(dir)
	if err != nil {
		return nil, fmt.Errorf("changeLogFolder: %w", err)
	}
	s.logMu.Lock()
	s.logPath = path
	s.logMu.Unlock()
	return s.settings()
}
