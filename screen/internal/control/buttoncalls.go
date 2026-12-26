// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
	"github.com/Bananenbaas/commander/screen/internal/store"
	"github.com/Bananenbaas/commander/screen/internal/symbols"
)

const maxUsed = 40

func (s *Service) buttonCall(call string, args json.RawMessage) (out any, known bool, err error) {
	switch call {
	case "symbols":
		out, err = s.symbolsCall(args)
	case "useSymbol":
		out, err = s.useSymbol(args)
	case "fitTitle":
		out, err = s.fitTitle(args)
	default:
		return nil, false, nil
	}
	return out, true, err
}

type symbolOut struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	PNG  string `json:"png"`
}

type symbolsOut struct {
	Symbols []symbolOut       `json:"symbols"`
	Of      map[string]string `json:"of"`
	Files   map[string]string `json:"files"`
	Errors  map[string]string `json:"errors,omitempty"`
}

func (s *Service) symbolsCall(args json.RawMessage) (any, error) {
	var a struct {
		Used []string `json:"used"`
	}
	if !noArgs(args) {
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("symbols: bad arguments: %w", err)
		}
	}
	if len(a.Used) > maxUsed {
		return nil, fmt.Errorf("symbols: bad arguments: at most %d files at once", maxUsed)
	}
	out := symbolsOut{Symbols: []symbolOut{}, Of: map[string]string{}, Files: map[string]string{}, Errors: map[string]string{}}
	for _, known := range symbols.All() {
		data, ok := symbols.Data(known.ID)
		if !ok {
			return nil, fmt.Errorf("symbols: %s has no picture", known.ID)
		}
		drawn, err := menuIcon(data)
		if err != nil {
			return nil, fmt.Errorf("symbols: %s: %w", known.ID, err)
		}
		out.Symbols = append(out.Symbols, symbolOut{known.ID, known.Name, drawn})
	}
	for _, path := range a.Used {
		if out.Files[path] != "" || out.Errors[path] != "" || !folder.IsInside(path) {
			continue
		}
		data, drawn, err := symbolIcon(s.d.Dir, path)
		if err != nil {
			out.Errors[path] = s.unreadable("symbol", path, err).Error()
			continue
		}
		out.Files[path] = drawn
		if id := symbols.Of(data); id != "" {
			out.Of[path] = id
		}
	}
	return out, nil
}

func symbolIcon(dir, path string) ([]byte, string, error) {
	data, err := readSymbol(folder.Find(dir, path))
	if errors.Is(err, os.ErrNotExist) {
		return nil, "", &layout.MissingFile{What: "symbol", Rel: path}
	}
	if err != nil {
		return nil, "", err
	}
	drawn, err := menuIcon(data)
	return data, drawn, err
}

func readSymbol(path string) ([]byte, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, errors.New("no picture file")
	}
	return picture.ReadFile(path, picture.MaxFileSize)
}

func menuIcon(data []byte) (string, error) {
	img, err := picture.DecodePNG(data)
	if err != nil {
		return "", err
	}
	drawn, err := pngAnswer(picture.FitInto(img, iconSide, iconSide))
	if err != nil {
		return "", err
	}
	return drawn["png"].(string), nil
}

func (s *Service) useSymbol(args json.RawMessage) (any, error) {
	var a struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("useSymbol: bad arguments: %w", err)
	}
	data, ok := symbols.Data(a.ID)
	if !ok {
		return nil, fmt.Errorf("useSymbol: there is no symbol %q", a.ID)
	}
	rel, err := store.ImportPictureData(s.d.Dir, a.ID+".png", "symbol", data)
	if err != nil {
		return nil, fmt.Errorf("useSymbol: %w", err)
	}
	return map[string]string{"path": rel}, nil
}

type titleAnswer struct {
	Title     string `json:"title"`
	TitleSize string `json:"titleSize"`
}

func (s *Service) fitTitle(args json.RawMessage) (any, error) {
	var a titleJSON
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("fitTitle: bad arguments: %w", err)
	}
	out := titleAnswer{TitleSize: a.TitleSize}
	var err error
	if a.Name {
		out.Title, out.TitleSize, err = s.fitName(a)
	} else {
		out.Title, err = s.cutTitle(a)
	}
	if err != nil {
		return nil, fmt.Errorf("fitTitle: %w", err)
	}
	return out, nil
}
