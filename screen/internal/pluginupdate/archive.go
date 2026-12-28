// SPDX-License-Identifier: GPL-2.0-or-later

package pluginupdate

import (
	"archive/zip"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Bananenbaas/commander/screen/internal/update"
)

const maxUnpacked = 256 << 20
const maxFiles = 2000

func validName(s string) bool {
	if s == "" || s == "." || s == ".." || !utf8.ValidString(s) || strings.ContainsAny(s, "<>:\"/\\|?*") || strings.HasSuffix(s, ".") || strings.HasSuffix(s, " ") || strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return false
	}
	base, _, _ := strings.Cut(strings.ToUpper(s), ".")
	base = strings.TrimRight(base, " ")
	switch base {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$", "CLOCK$":
		return false
	}
	return !(len([]rune(base)) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && strings.ContainsRune("0123456789¹²³", []rune(base)[3]))
}

func (s Store) Download(ctx context.Context, id, version string, e Entry) (string, error) {
	var release Release
	for _, r := range e.Releases {
		if r.Version == version {
			release = r
			break
		}
	}
	if !release.valid() || !repository.MatchString(e.Repo) {
		return "", errors.New("invalid plugin release")
	}
	dir, err := s.prepare(id)
	if err != nil {
		return "", err
	}
	dst := filepath.Join(dir, "download.zip")
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	s.Logf("plugin %s: downloading %s", id, version)
	err = s.fetch(ctx, f, e.Repo, release)
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return "", errors.Join(err, closeErr)
	}
	s.Logf("plugin %s: checked size and checksum, unpacking", id)
	if err := Unpack(dst, filepath.Join(dir, "incoming"), id); err != nil {
		return "", err
	}
	return filepath.Join(dir, "incoming", id), nil
}

func (s Store) fetch(ctx context.Context, f *os.File, repo string, r Release) error {
	body, err := s.Source(ctx, repo+"/releases/download/"+r.Version+"/"+r.Zip)
	if err != nil {
		return err
	}
	defer body.Close()
	sum, err := hex.DecodeString(r.SHA256)
	if err != nil {
		return err
	}
	return update.CopyChecked(body, f, [32]byte(sum), r.Size)
}

type names map[string]string

func fold(r rune) rune {
	for next := unicode.SimpleFold(r); next > r; next = unicode.SimpleFold(next) {
		r = next
	}
	return r
}

func (seen names) accept(name, id string) bool {
	parts := strings.Split(name, "/")
	if parts[0] != id || (len(parts) > 1 && strings.EqualFold(parts[1], "data")) {
		return false
	}
	if len(parts) > 256 || len(name) > 32767 {
		return false
	}
	for i, part := range parts {
		if !validName(part) {
			return false
		}
		path := strings.Join(parts[:i+1], "/")
		key := strings.Map(fold, path)
		if prev, ok := seen[key]; ok && prev != path {
			return false
		}
		seen[key] = path
	}
	return true
}

func Unpack(src, dst, id string) error {
	z, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer z.Close()
	if len(z.File) == 0 || len(z.File) > maxFiles*2 {
		return errors.New("invalid zip entry count")
	}
	if err := os.Mkdir(dst, 0700); err != nil {
		return err
	}
	root, err := os.OpenRoot(dst)
	if err != nil {
		return err
	}
	defer root.Close()
	seen := names{}
	explicit := map[string]bool{}
	remaining := int64(maxUnpacked)
	files := 0
	for _, file := range z.File {
		name := strings.TrimSuffix(file.Name, "/")
		if name == id+"/data" && !explicit[name] && file.Mode().Type() == fs.ModeDir && file.UncompressedSize64 == 0 {
			explicit[name] = true
			continue
		}
		if explicit[name] || !seen.accept(name, id) || file.NonUTF8 || file.Flags&1 != 0 {
			return fmt.Errorf("unsafe zip entry %q", file.Name)
		}
		explicit[name] = true
		if file.Mode().Type() == fs.ModeDir && file.UncompressedSize64 == 0 {
			if err := root.MkdirAll(name, 0755); err != nil {
				return err
			}
			continue
		}
		files++
		if !file.Mode().IsRegular() || name == id || files > maxFiles || file.UncompressedSize64 > uint64(remaining) {
			return fmt.Errorf("invalid or oversized entry %q", name)
		}
		remaining -= int64(file.UncompressedSize64)
		if err := extract(root, file); err != nil {
			return err
		}
	}
	if files == 0 {
		return errors.New("empty plugin archive")
	}
	return nil
}

func extract(root *os.Root, file *zip.File) error {
	if err := root.MkdirAll(filepath.Dir(file.Name), 0755); err != nil {
		return err
	}
	src, err := file.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := root.OpenFile(file.Name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644|file.Mode().Perm()&0111)
	if err != nil {
		return err
	}
	n, err := io.Copy(dst, io.LimitReader(src, int64(file.UncompressedSize64)+1))
	if closeErr := dst.Close(); closeErr != nil {
		return closeErr
	}
	if err != nil {
		return err
	}
	if uint64(n) != file.UncompressedSize64 {
		return errors.New("wrong unpacked size")
	}
	return nil
}
