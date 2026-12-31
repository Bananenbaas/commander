// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

var readFile = os.ReadFile

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := readFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func memUpdateFiles() updateFiles {
	var newFile, oldFile string
	return updateFiles{
		load: func() (string, string, error) { return newFile, oldFile, nil },
		save: func(n, o string) error { newFile, oldFile = n, o; return nil },
	}
}

func TestCheckWritable(t *testing.T) {
	dir := t.TempDir()
	if err := checkWritable(dir); err != nil {
		t.Errorf("temp dir: %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("checkWritable left %d files", len(entries))
	}
	file := filepath.Join(dir, "file")
	write(t, file, "x")
	if err := checkWritable(file); err == nil {
		t.Error("a path that is a file was writable")
	}
}
