// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"errors"
	"fmt"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/answer"
)

func outcome(a answer.Answer, err error) string {
	var refused *answer.Refused
	switch {
	case errors.As(err, &refused):
		return refused.Line()
	case err != nil:
		return fmt.Sprintf("error %v", err)
	}
	return "answer " + a.String()
}

func since(clock func() time.Time, start time.Time) float64 {
	return float64(clock().Sub(start).Microseconds()) / 1000
}
