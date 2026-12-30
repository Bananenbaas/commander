// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/pluginupdate"
)

func idle() bool { return true }

func recordInstallation(t *testing.T, dir, id string) {
	t.Helper()
	fp, err := Fingerprint(filepath.Join(dir, Folder, id))
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "backup", "plugin-icons", id)
	if err := os.MkdirAll(dst, 0700); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(pluginupdate.History{Files: fp})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "choice.json"), b, 0600); err != nil {
		t.Fatal(err)
	}
}

func installedUpdate(t *testing.T, on, consent bool, mode string) (*Manager, *memStore) {
	t.Helper()
	m, db := fakeUpdate(t, on, consent, mode)
	recordInstallation(t, m.o.Dir, "fake")
	return m, db
}

func TestAutomaticSkipsAPluginAddedByHand(t *testing.T) {
	m, _ := fakeUpdate(t, true, true, "normal")
	n := downloads(m)
	if err := m.AutoUpdate(t.Context(), idle, nil); err != nil || *n != 0 || m.updateStore().Version("fake") != "v1.0.0" {
		t.Fatal(err, *n)
	}
	if err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0"); err != nil {
		t.Fatal(err)
	}
}

func TestAutomaticSkipsChangesEvenAfterApproval(t *testing.T) {
	m, _ := installedUpdate(t, false, false, "normal")
	if err := os.WriteFile(filepath.Join(pluginDir(m.o.Dir), "extra"), []byte("mine"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := setOn(m, true, true); err != nil {
		t.Fatal(err)
	}
	n := downloads(m)
	if err := m.AutoUpdate(t.Context(), idle, nil); err != nil || *n != 0 {
		t.Fatal(err, *n)
	}
}

func TestAutomaticRetriesAfterAReadError(t *testing.T) {
	for _, folder := range []string{"backup/.plugin-update/incoming/fake", "plugins/fake"} {
		t.Run(folder, func(t *testing.T) {
			m, _ := installedUpdate(t, true, true, "normal")
			waitUntil(t, func() bool { return info(m, "fake").Status == StatusRunning })
			source := m.o.UpdateSource
			dir := filepath.Join(m.o.Dir, filepath.FromSlash(folder))
			duringDownload(m, func() {
				m.o.UpdateSource = source
				beforeOpen = func() {
					if pluginupdate.Installed(dir, "fake") != "v1.1.0" {
						return
					}
					beforeOpen = nil
					if err := os.Remove(filepath.Join(dir, ManifestFile)); err != nil {
						t.Fatal(err)
					}
				}
			})
			t.Cleanup(func() { beforeOpen = nil })
			if err := m.AutoUpdate(t.Context(), idle, nil); err == nil {
				t.Fatal("wanted a read error")
			}
			if beforeOpen != nil {
				t.Fatal("never took the file away")
			}
			if h := m.updateStore().History("fake"); h.Failed != "" {
				t.Fatal(h)
			}
			if err := m.AutoUpdate(t.Context(), idle, nil); err != nil || m.updateStore().Version("fake") != "v1.1.0" {
				t.Fatal(err)
			}
		})
	}
}

func downloads(m *Manager) *int {
	count := 0
	source := m.o.UpdateSource
	m.o.UpdateSource = func(ctx context.Context, url string) (io.ReadCloser, error) {
		if url != pluginupdate.ListURL {
			count++
		}
		return source(ctx, url)
	}
	return &count
}

func TestAutomaticNeedsOnAndCurrentConsent(t *testing.T) {
	for _, state := range []string{"off", "asks", "changed", "game", "broken"} {
		t.Run(state, func(t *testing.T) {
			m, _ := installedUpdate(t, state != "off", state != "asks", "normal")
			n := downloads(m)
			if state == "changed" {
				if err := os.WriteFile(filepath.Join(pluginDir(m.o.Dir), "extra"), nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if state == "broken" {
				m.mu.Lock()
				m.updates.blocked = true
				m.mu.Unlock()
			}
			m.AutoUpdate(t.Context(), func() bool { return state != "game" }, nil)
			if *n != 0 || m.updateStore().Version("fake") != "v1.0.0" {
				t.Fatal(state, *n)
			}
		})
	}
}

func TestGameBetweenDownloadAndStop(t *testing.T) {
	m, store := installedUpdate(t, true, true, "normal")
	n := downloads(m)
	fp := store.get("fake")
	if err := m.AutoUpdate(t.Context(), func() bool { return *n == 0 }, nil); !errors.Is(err, ErrDeferred) {
		t.Fatal(err)
	}
	if *n != 1 || store.get("fake") != fp || m.updateStore().Version("fake") != "v1.0.0" {
		t.Fatal(*n)
	}
	if err := m.AutoUpdate(t.Context(), idle, nil); err != nil {
		t.Fatal(err)
	}
	if *n != 1 || store.get("fake") != fingerprintOf(t, m.o.Dir) || m.updateStore().Version("fake") != "v1.1.0" {
		t.Fatal(*n)
	}
	dataKept(t, m)
}

func TestAutomaticRemembersReleases(t *testing.T) {
	for _, mode := range []string{"nohello", "normal", "checksum"} {
		t.Run(mode, func(t *testing.T) {
			m, db := installedUpdate(t, true, true, mode)
			if mode == "checksum" {
				source := m.o.UpdateSource
				m.o.UpdateSource = func(ctx context.Context, url string) (io.ReadCloser, error) {
					if url != pluginupdate.ListURL {
						body, err := source(ctx, url)
						if err != nil {
							return nil, err
						}
						defer body.Close()
						data, err := io.ReadAll(body)
						if err != nil {
							return nil, err
						}
						data[0] ^= 1
						return io.NopCloser(bytes.NewReader(data)), nil
					}
					return source(ctx, url)
				}
			}
			err := m.AutoUpdate(t.Context(), idle, nil)
			if mode == "normal" {
				if err != nil {
					t.Fatal(err)
				}
				if err := m.RestorePlugin(t.Context(), "fake"); err != nil {
					t.Fatal(err)
				}
			} else if err == nil {
				t.Fatal("wanted a failure")
			}
			m.Close()
			next := New(Options{Dir: m.o.Dir, Version: m.o.Version, Consent: db, UpdateSource: m.o.UpdateSource})
			next.Start()
			t.Cleanup(next.Close)
			n := downloads(next)
			if err := next.AutoUpdate(t.Context(), idle, nil); err != nil || *n != 0 {
				t.Fatal(err, *n)
			}
			offerVersion(t, next, "v1.1.0")
			if err := next.UpdatePlugin(t.Context(), "fake", "v1.1.0"); err != nil {
				t.Fatal(err)
			}
			if err := next.RestorePlugin(t.Context(), "fake"); err != nil {
				t.Fatal(err)
			}
			offerVersion(t, next, "v1.2.0")
			if err := next.AutoUpdate(t.Context(), idle, nil); err != nil || next.updateStore().Version("fake") != "v1.2.0" {
				t.Fatal(err)
			}
		})
	}
}

func TestAutomaticNoticeAndCard(t *testing.T) {
	for _, mode := range []string{"normal", "nohello"} {
		t.Run(mode, func(t *testing.T) {
			m, _ := installedUpdate(t, true, true, mode)
			var notices []string
			notify := func(text string) { notices = append(notices, text) }
			err := m.AutoUpdate(t.Context(), idle, notify)
			card := m.PluginUpdates().Plugins["fake"]
			if mode == "normal" {
				if err != nil || len(notices) != 1 || notices[0] != "Game was updated to version 1.1.0." ||
					card.Previous != "v1.0.0" || card.UpdatedFrom != "v1.0.0" {
					t.Fatal(err, notices, card)
				}
			} else {
				if err == nil || len(notices) != 0 || card.Error != "Could not update. Version 1.1.0 didn't start, so Commander put version 1.0.0 back." {
					t.Fatal(err, notices, card)
				}
			}
			if err := m.AutoUpdate(t.Context(), idle, notify); err != nil || len(notices) > 1 || m.PluginUpdates().Plugins["fake"].Error != card.Error {
				t.Fatal(err, notices)
			}
		})
	}
}

func TestManualFailureAlsoWaitsForANewerVersion(t *testing.T) {
	m, _ := installedUpdate(t, true, true, "nohello")
	if err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0"); err == nil {
		t.Fatal("wanted a failure")
	}
	n := downloads(m)
	if err := m.AutoUpdate(t.Context(), idle, nil); err != nil || *n != 0 {
		t.Fatal(err, *n)
	}
}

func TestAutomaticRetriesATemporaryFailure(t *testing.T) {
	m, _ := installedUpdate(t, true, true, "normal")
	source := m.o.UpdateSource
	m.o.UpdateSource = func(ctx context.Context, url string) (io.ReadCloser, error) {
		if url != pluginupdate.ListURL {
			return nil, errors.New("offline")
		}
		return source(ctx, url)
	}
	if err := m.AutoUpdate(t.Context(), idle, nil); err == nil {
		t.Fatal("wanted a download failure")
	}
	m.o.UpdateSource = source
	if err := m.AutoUpdate(t.Context(), idle, nil); err != nil || m.updateStore().Version("fake") != "v1.1.0" {
		t.Fatal(err)
	}
}

func TestSecondListMustHaveTheSameRelease(t *testing.T) {
	m, _ := installedUpdate(t, true, true, "normal")
	source := m.o.UpdateSource
	lists := 0
	m.o.UpdateSource = func(ctx context.Context, url string) (io.ReadCloser, error) {
		if url != pluginupdate.ListURL {
			t.Fatal("downloaded a changed offer")
		}
		lists++
		body, err := source(ctx, url)
		if err != nil || lists == 1 {
			return body, err
		}
		defer body.Close()
		data, err := io.ReadAll(body)
		if err != nil {
			t.Fatal(err)
		}
		var entries []pluginupdate.Plugin
		if err := json.Unmarshal(data, &entries); err != nil {
			t.Fatal(err)
		}
		var release pluginupdate.Release
		if err := json.Unmarshal(entries[0].Releases[0], &release); err != nil {
			t.Fatal(err)
		}
		return io.NopCloser(strings.NewReader(strings.Replace(string(data), release.SHA256, strings.Repeat("0", 64), 1))), nil
	}
	err := m.AutoUpdate(t.Context(), idle, nil)
	if !errors.Is(err, ErrDeferred) || lists != 2 || m.updateStore().Version("fake") != "v1.0.0" {
		t.Fatal(err, lists)
	}
}

func TestAutomaticSwitchOffThenOnDuringDownload(t *testing.T) {
	m, _ := installedUpdate(t, true, true, "normal")
	duringDownload(m, func() {
		for _, on := range []bool{false, true} {
			if err := setOn(m, on, false); err != nil {
				t.Fatal(err)
			}
		}
	})
	if err := m.AutoUpdate(t.Context(), idle, nil); err != nil || m.updateStore().Version("fake") != "v1.0.0" {
		t.Fatal(err)
	}
}

func TestAutomaticKeepsTheFirstOfferForEveryPlugin(t *testing.T) {
	m, _ := installedUpdate(t, true, true, "normal")
	dir := filepath.Join(m.o.Dir, Folder, "lamp")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"fake.exe", ManifestFile} {
		if err := os.Link(filepath.Join(pluginDir(m.o.Dir), name), filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	recordInstallation(t, m.o.Dir, "lamp")
	m.Refresh()
	q, err := m.SetOn("lamp", true, "")
	if err != nil || q == nil {
		t.Fatal(err)
	}
	if _, err := m.SetOn("lamp", true, q.Files); err != nil {
		t.Fatal(err)
	}
	source := m.o.UpdateSource
	lists := 0
	m.o.UpdateSource = func(ctx context.Context, url string) (io.ReadCloser, error) {
		if url != pluginupdate.ListURL {
			if lists != 2 {
				t.Fatal("downloaded the second plugin after the offer changed")
			}
			return source(ctx, url)
		}
		lists++
		body, err := source(ctx, url)
		if err != nil {
			t.Fatal(err)
		}
		defer body.Close()
		data, err := io.ReadAll(body)
		if err != nil {
			t.Fatal(err)
		}
		game := strings.Trim(string(data), "[]")
		lamp := strings.Replace(game, "fake", "lamp", 1)
		if lists > 1 {
			lamp = strings.ReplaceAll(lamp, "game.zip", "other.zip")
		}
		return io.NopCloser(strings.NewReader("[" + game + "," + lamp + "]")), nil
	}
	var notices []string
	err = m.AutoUpdate(t.Context(), idle, func(text string) { notices = append(notices, text) })
	if !errors.Is(err, ErrDeferred) || lists != 3 || len(notices) != 1 || m.updateStore().Version("fake") != "v1.1.0" {
		t.Fatal(err, lists, notices)
	}
}
