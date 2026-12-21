// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
)

var (
	ErrSameFolder   = errors.New("this is the configuration folder in use")
	ErrInsideFolder = errors.New("this folder is inside the configuration folder in use")
	ErrRestart      = errors.New("the new Commander did not start")
)

const (
	ReasonDenied     = "denied"
	ReasonGone       = "gone"
	ReasonFull       = "full"
	ReasonExists     = "exists"
	ReasonInside     = "inside"
	ReasonSame       = "same"
	ReasonInUse      = "inUse"
	ReasonRestart    = "restart"
	ReasonUnexpected = "unexpected"
)

func FolderReason(err error) string {
	switch {
	case errors.Is(err, ErrRestart):
		return ReasonRestart
	case errors.Is(err, ErrSameFolder):
		return ReasonSame
	case errors.Is(err, ErrInsideFolder):
		return ReasonInside
	case isAny(err, diskFull):
		return ReasonFull
	case isAny(err, inUse):
		return ReasonInUse
	case errors.Is(err, fs.ErrPermission):
		return ReasonDenied
	case errors.Is(err, fs.ErrNotExist):
		return ReasonGone
	case errors.Is(err, fs.ErrExist):
		return ReasonExists
	}
	return ReasonUnexpected
}

func isAny(err error, targets []error) bool {
	for _, t := range targets {
		if errors.Is(err, t) {
			return true
		}
	}
	return false
}

type folderError struct {
	reason string
	err    error
}

func (e *folderError) Error() string { return e.reason }
func (e *folderError) Unwrap() error { return e.err }

func (s *Service) folderFailed(call string, err error) error {
	reason := FolderReason(err)
	if reason == ReasonUnexpected {
		s.logf("%s: %v", call, err)
	}
	return fmt.Errorf("%s: %w", call, &folderError{reason: reason, err: err})
}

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
		return nil, s.folderFailed("folderInfo", err)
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
		return nil, s.folderFailed("changeFolder", err)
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
	old := s.currentLogPath()
	path, err := s.d.SetLogFolder(dir)
	if err != nil {
		return nil, s.folderFailed("changeLogFolder", err)
	}
	s.setLogPath(path)
	info, err := s.settings()
	if err != nil {
		if back, berr := s.d.SetLogFolder(filepath.Dir(old)); berr != nil {
			s.logf("changeLogFolder: the log stays in %s: %v", filepath.Dir(path), berr)
		} else {
			s.setLogPath(back)
		}
		return nil, s.folderFailed("changeLogFolder", err)
	}
	return info, nil
}

func (s *Service) setLogPath(path string) {
	s.logMu.Lock()
	s.logPath = path
	s.logMu.Unlock()
}
