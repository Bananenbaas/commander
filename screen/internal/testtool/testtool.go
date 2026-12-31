// SPDX-License-Identifier: GPL-2.0-or-later

package testtool

import (
	"errors"
	"io/fs"
	"net/url"
	"os"
	"regexp"
	"strings"
	"unicode"
)

const (
	IssuePage = "https://github.com/Bananenbaas/commander/issues/new"

	PathLeftOut   = "(path left out)"
	SerialLeftOut = "(serial number left out)"
)

func IssueAddress(title, body string) string {
	v := url.Values{}
	v.Set("title", title)
	v.Set("body", body)
	return IssuePage + "?" + strings.ReplaceAll(v.Encode(), "+", "%20")
}

var (
	devicePath = regexp.MustCompile(`(?i)(\\\\[?.]\\\S*|\b(hid|usb|bth|bthle|bthledevice|swd)[\\#]\S*)`)
	filePath   = regexp.MustCompile(`(?i)(?:\b[a-z]:[\\/]|\\\\[^\\/\s]+\\|%\w+%[\\/]|/(?:home|users)/)` +
		`(?:[^\\/:*?"<>|\r\n]+[\\/])*(?:[^\\/:*?"<>|\r\n]*?\.[a-z][a-z0-9]{0,4}\b|[^\\/:*?"<>|\s]*)`)
	serialLabel = regexp.MustCompile(`(?i)\b(s/n|sn|serial(?:\s+(?:number|no|nr))?|serienummer|seriennummer)\b([\s.:#=]*(?:is\s+)?)([a-z0-9][a-z0-9-]*)`)
	serialWord  = regexp.MustCompile(`(?i)[a-z0-9]+(?:[-:][a-z0-9]+)*`)
	razerModel  = regexp.MustCompile(`(?i)^rz\d\d-\d{8}-[a-z0-9]{4}$`)
	hardware    = regexp.MustCompile(`(?i)^[0-9a-f]{2}(?:[-:][0-9a-f]{2}){5}$`)
)

func Scrub(s string) string {
	return filePath.ReplaceAllString(devicePath.ReplaceAllString(s, "(device path left out)"), PathLeftOut)
}

const (
	labeledLength = 4
	serialLength  = 12
	serialDigits  = 5
	numberLength  = 9
)

func Serials(s string) string {
	s = serialLabel.ReplaceAllStringFunc(s, func(found string) string {
		m := serialLabel.FindStringSubmatch(found)
		if digits, _ := count(m[3]); digits == 0 || len(m[3]) < labeledLength {
			return found
		}
		return m[1] + m[2] + SerialLeftOut
	})
	return serialWord.ReplaceAllStringFunc(s, func(word string) string {
		if looksLikeASerial(word) {
			return SerialLeftOut
		}
		return word
	})
}

func looksLikeASerial(word string) bool {
	digits, letters := count(word)
	switch {
	case razerModel.MatchString(word):
		return false
	case hardware.MatchString(word):
		return true
	case digits == len(word):
		return digits >= numberLength
	}
	return letters > 0 && digits >= serialDigits && len(word) >= serialLength
}

func count(s string) (digits, letters int) {
	for _, r := range s {
		if unicode.IsDigit(r) {
			digits++
		} else if unicode.IsLetter(r) {
			letters++
		}
	}
	return digits, letters
}

func Typed(s string) string { return Serials(Scrub(s)) }

func Name(s string) string {
	for _, mark := range []string{PathLeftOut, SerialLeftOut} {
		s = strings.ReplaceAll(s, mark, "")
	}
	return strings.Trim(strings.Join(strings.Fields(s), " "), " ,;:-")
}

func Plain(err error) string {
	var path *fs.PathError
	var link *os.LinkError
	switch {
	case errors.As(err, &path):
		return Scrub(path.Op + ": " + path.Err.Error())
	case errors.As(err, &link):
		return Scrub(link.Op + ": " + link.Err.Error())
	}
	return Scrub(err.Error())
}
