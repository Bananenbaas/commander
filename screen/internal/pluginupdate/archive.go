// SPDX-License-Identifier: GPL-2.0-or-later

package pluginupdate

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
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

var limitUnpacked int64 = maxUnpacked
var syncFile = (*os.File).Sync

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

type Archive struct {
	sum  string
	data []byte
}

var ErrRejected = errors.New("invalid plugin package")

func (s Store) Download(ctx context.Context, id, version string, e Entry) (dir string, same func() error, err error) {
	var release Release
	for _, r := range e.Releases {
		if r.Version == version {
			release = r
			break
		}
	}
	if !release.valid() || !repository.MatchString(e.Repo) {
		return "", nil, errors.New("invalid plugin release")
	}
	base, err := s.prepare(id)
	if err != nil {
		return "", nil, err
	}
	var got bytes.Buffer
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if err := s.fetch(ctx, &got, e.Repo, release); err != nil {
		if errors.Is(err, update.ErrInvalidDownload) {
			return "", nil, errors.Join(ErrRejected, err)
		}
		return "", nil, err
	}
	if s.Archive != nil {
		*s.Archive = Archive{sum: release.SHA256, data: got.Bytes()}
	}
	s.Logf("plugin %s: checked size and checksum, unpacking", id)
	dst := filepath.Join(base, "incoming")
	if err := Unpack(got.Bytes(), dst, id); err != nil {
		return "", nil, err
	}
	return filepath.Join(dst, id), func() error { return sameFiles(got.Bytes(), dst, id) }, nil
}

func (s Store) fetch(ctx context.Context, f io.Writer, repo string, r Release) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var body io.ReadCloser
	if s.Archive != nil && s.Archive.sum == r.SHA256 && int64(len(s.Archive.data)) == r.Size {
		body = io.NopCloser(bytes.NewReader(s.Archive.data))
		*s.Archive = Archive{}
	} else {
		s.Logf("plugins: downloading %s", r.Version)
		var err error
		body, err = s.Source(ctx, repo+"/releases/download/"+r.Version+"/"+r.Zip)
		if err != nil {
			return err
		}
	}
	defer body.Close()
	sum, err := hex.DecodeString(r.SHA256)
	if err != nil {
		return err
	}
	return update.CopyChecked(body, f, [32]byte(sum), r.Size)
}

type entryName struct {
	path string
	file bool
}

type names map[string]entryName

func fold(r rune) rune {
	for next := unicode.SimpleFold(r); next > r; next = unicode.SimpleFold(next) {
		r = next
	}
	return r
}

func (seen names) accept(name, id string, dir bool) bool {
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
		file := i == len(parts)-1 && !dir
		if prev, ok := seen[key]; ok && (prev.path != path || prev.file || file) {
			return false
		}
		seen[key] = entryName{path: path, file: file}
	}
	return true
}

func Unpack(data []byte, dst, id string) error {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return errors.Join(ErrRejected, err)
	}
	if len(z.File) == 0 || len(z.File) > maxFiles*2 {
		return fmt.Errorf("%w: invalid zip entry count", ErrRejected)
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
	remaining := limitUnpacked
	files := 0
	for _, file := range z.File {
		name := strings.TrimSuffix(file.Name, "/")
		dir := file.Mode().Type() == fs.ModeDir && file.UncompressedSize64 == 0
		if name == id+"/data" && !explicit[name] && dir {
			explicit[name] = true
			continue
		}
		if explicit[name] || !seen.accept(name, id, dir) || file.NonUTF8 || file.Flags&1 != 0 {
			return fmt.Errorf("%w: unsafe zip entry %q", ErrRejected, file.Name)
		}
		explicit[name] = true
		if dir {
			if err := root.MkdirAll(name, 0755); err != nil {
				return err
			}
			continue
		}
		files++
		if !file.Mode().IsRegular() || name == id || files > maxFiles || file.UncompressedSize64 > uint64(remaining) {
			return fmt.Errorf("%w: invalid or oversized entry %q", ErrRejected, name)
		}
		remaining -= int64(file.UncompressedSize64)
		if err := extract(root, file); err != nil {
			return err
		}
	}
	if files == 0 {
		return fmt.Errorf("%w: empty plugin archive", ErrRejected)
	}
	return nil
}

type archiveSource struct{ io.Reader }

func (s archiveSource) Read(b []byte) (int, error) {
	n, err := s.Reader.Read(b)
	if err != nil && err != io.EOF {
		return n, errors.Join(ErrRejected, err)
	}
	return n, err
}

func extract(root *os.Root, file *zip.File) error {
	if err := root.MkdirAll(filepath.Dir(file.Name), 0755); err != nil {
		return err
	}
	src, err := file.Open()
	if err != nil {
		return errors.Join(ErrRejected, err)
	}
	defer src.Close()
	dst, err := root.OpenFile(file.Name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644|file.Mode().Perm()&0111)
	if err != nil {
		return err
	}
	n, err := io.Copy(dst, io.LimitReader(archiveSource{src}, int64(file.UncompressedSize64)+1))
	if err == nil {
		err = syncFile(dst)
	}
	if closeErr := dst.Close(); closeErr != nil {
		return closeErr
	}
	if err != nil {
		return err
	}
	if uint64(n) != file.UncompressedSize64 {
		return fmt.Errorf("%w: wrong unpacked size", ErrRejected)
	}
	return nil
}

func sameFiles(data []byte, dst, id string) error {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return errors.Join(ErrRejected, err)
	}
	root, err := os.OpenRoot(dst)
	if err != nil {
		return err
	}
	defer root.Close()
	left := 0
	for _, file := range z.File {
		if file.Mode().IsDir() {
			continue
		}
		left++
		if err := sameFile(root, file); err != nil {
			return fmt.Errorf("%s: %w", file.Name, err)
		}
	}
	err = fs.WalkDir(root.FS(), id, func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			left--
		}
		return err
	})
	if err == nil && left != 0 {
		err = errors.New("the unpacked folder has other files than the zip")
	}
	return err
}

func sameFile(root *os.Root, file *zip.File) error {
	src, err := file.Open()
	if err != nil {
		return errors.Join(ErrRejected, err)
	}
	defer src.Close()
	want, got := sha256.New(), sha256.New()
	if _, err := io.Copy(want, io.LimitReader(src, maxUnpacked)); err != nil {
		return errors.Join(ErrRejected, err)
	}
	f, err := root.Open(file.Name)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := io.Copy(got, io.LimitReader(f, maxUnpacked)); err != nil {
		return err
	}
	if !bytes.Equal(want.Sum(nil), got.Sum(nil)) {
		return errors.New("differs from the zip")
	}
	return nil
}
