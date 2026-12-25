// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import "fmt"

type MissingFile struct {
	What, Rel string
}

func (e *MissingFile) Error() string {
	return fmt.Sprintf("%s file %q does not exist", e.What, e.Rel)
}
