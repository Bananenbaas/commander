// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
	"image"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

func RenderButton(b layout.Button) (*image.NRGBA, error) {
	return renderButton(b, 1, picture.Render)
}

func RenderLargeButton(b layout.Button) (*image.NRGBA, error) {
	return renderButton(b, picture.Large, picture.RenderLarge)
}
