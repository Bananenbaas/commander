// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"errors"
	"path"
	"path/filepath"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

var (
	errBadIcon    = errors.New("The icon can't be read. Choose another one.")
	errBadPicture = errors.New("The picture can't be read. Choose another one.")
)

func (s *Service) unreadable(field, rel string, err error) error {
	var gone *layout.MissingFile
	if errors.As(err, &gone) {
		return errors.New(path.Base(filepath.ToSlash(gone.Rel)) + " is missing. Put the file back or choose another one.")
	}
	for _, known := range []error{picture.ErrBadFont, picture.ErrFileTooLarge, picture.ErrTooLarge} {
		if errors.Is(err, known) {
			return known
		}
	}
	s.logf("control: the %s %s can't be read: %v", field, rel, err)
	if field == "symbol" {
		return errBadIcon
	}
	return errBadPicture
}
