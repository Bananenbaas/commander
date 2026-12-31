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

const (
	pathStart = `(?:\b[a-z]:[\\/]|\\\\[^\\/:*?"<>|\r\n]+\\|%\w+%[\\/]|/(?:home|users)/)`
	fileEnd   = `\.(?:7z|avi|bat|bmp|cfg|cmd|csv|dll|docx?|exe|gif|heic|html?|inf|ini|jpe?g|json|lnk|log|mkv|mov|mp[34]|msi|pdf|png|ps1|rar|sys|txt|url|wav|webp|xlsx?|xml|zip)\b`
)

var (
	devicePath  = regexp.MustCompile(`(?i)(\\\\[?.]\\\S*|\b(hid|usb|bth|bthle|bthledevice|swd)[\\#]\S*)`)
	quotedPath  = regexp.MustCompile(`(?i)"` + pathStart + `[^"\r\n]*"?`)
	filePath    = regexp.MustCompile(`(?i)` + pathStart + `(?:[^\\/:*?"<>|\r\n]+[\\/])*(?:[^\\/:*?"<>|\r\n]*` + fileEnd + `|[^\\/:*?"<>|\r\n]*(?::[\\/][^\r\n]*)?)`)
	serialLabel = regexp.MustCompile(`(?i)\b(s/n|sn|serial(?:\s*(?:number|no|nr))?|serienummer|seriennummer)([\s.:#=\x{2013}\x{2014}-]*(?:is\b[\s.:#=-]*)?)([a-z0-9][a-z0-9-]*)((?:\s+[a-z-]*[0-9][a-z0-9-]*)*)`)
	serialWord  = regexp.MustCompile(`(?i)[a-z0-9]+(?:[-:][a-z0-9]+)*`)
	razerModel  = regexp.MustCompile(`(?i)^rz\d\d-\d{8}-[a-z0-9]{4}$`)
	chipVersion = regexp.MustCompile(`(?i)^cyrm\d{2}p\d{4}h\d{2}e\dr\d{4}$`)
	hardware    = regexp.MustCompile(`(?i)^[0-9a-f]{2}(?:[-:][0-9a-f]{2}){5}$`)
)

func Scrub(s string) string {
	s = devicePath.ReplaceAllString(s, "(device path left out)")
	return filePath.ReplaceAllString(quotedPath.ReplaceAllString(s, PathLeftOut), PathLeftOut)
}

const (
	labeledLength = 4
	joinedLength  = 6
	joinedDigits  = 4
	serialLength  = 12
	serialDigits  = 5
	numberLength  = 9
)

func Serials(s string) string {
	s = serialLabel.ReplaceAllStringFunc(s, func(found string) string {
		m := serialLabel.FindStringSubmatch(found)
		label, between, first, more := m[1], m[2], m[3], m[4]
		digits, _ := count(first)
		if between == "" && !strings.Contains(label, "/") {
			if digits < joinedDigits || len(first) < joinedLength {
				return found
			}
			between = " "
		}
		if digits == 0 {
			if len(first) > labeledLength || first != strings.ToUpper(first) {
				return found
			}
			digits, _ = count(more)
		}
		if digits == 0 || len(first+more) < labeledLength {
			return found
		}
		return label + between + SerialLeftOut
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
	case razerModel.MatchString(word), chipVersion.MatchString(word):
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
