package findmy

import (
	"fmt"
	"image"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
)

// FetchPeople runs the full people pipeline: prepare → capture → OCR → parse.
// The temporary screenshot is removed unless keepShot is true.
func FetchPeople(tmpDir string, keepShot bool) ([]Person, error) {
	w, err := PreparePeople()
	if err != nil {
		return nil, err
	}
	shot := filepath.Join(tmpDir, "people.png")
	if err := Capture(w, shot); err != nil {
		return nil, err
	}
	RestoreUserSpace()
	if !keepShot {
		defer os.Remove(shot)
	}

	lines, err := OCR(shot)
	if err != nil {
		return nil, err
	}

	sidebarRightPx, textColMinPx, topMarginPx := PixelLayout(w, shot)
	return ParsePeople(lines, sidebarRightPx, textColMinPx, topMarginPx), nil
}

// FetchPerson fetches a specific person by name (exact then substring match),
// optionally fetching the precise street address via UI zoom.
func FetchPerson(target string, zoom bool, tmpDir string, keepShot bool) (*Person, error) {
	w, err := PreparePeople()
	if err != nil {
		return nil, err
	}
	shot := filepath.Join(tmpDir, "people.png")
	if err := Capture(w, shot); err != nil {
		return nil, err
	}
	if !zoom {
		RestoreUserSpace()
	}
	if !keepShot {
		defer os.Remove(shot)
	}

	lines, err := OCR(shot)
	if err != nil {
		return nil, err
	}

	sidebarRightPx, textColMinPx, topMarginPx := PixelLayout(w, shot)
	people := ParsePeople(lines, sidebarRightPx, textColMinPx, topMarginPx)

	match := findPerson(people, target)
	if match == nil {
		return nil, fmt.Errorf("no person matching %q in sidebar", target)
	}

	if zoom {
		detailShot := filepath.Join(tmpDir, "detail.png")
		if !keepShot {
			defer os.Remove(detailShot)
		}
		addr, err := DetailAddress(w, match, shot, detailShot)
		if err == nil && addr != "" {
			match.Address = addr
		}
	}

	return match, nil
}

// FetchDevices runs the full devices pipeline.
func FetchDevices(tmpDir string) ([]Device, error) {
	w, err := PrepareDevices()
	if err != nil {
		return nil, err
	}
	defer RestoreUserSpace()
	devices, err := ScanDevices(w, tmpDir)
	_ = SwitchTab(GetAppStrings().PeopleTab)
	return devices, err
}

// PixelLayout computes sidebar pixel boundaries from window geometry and image.
// The sidebar is ~340pt wide; avatar column is ~100pt so 80pt threshold
// drops avatar OCR noise while keeping text starting at ~90pt.
func PixelLayout(w *Window, imagePath string) (sidebarRightPx, textColMinPx, topMarginPx int) {
	scale := ImageScale(w, imagePath)
	return int(340 * scale), int(80 * scale), int(120 * scale)
}

// ImageScale returns the pixel-per-point ratio for a screenshot.
func ImageScale(w *Window, imagePath string) float64 {
	scale := 2.0
	f, err := os.Open(imagePath)
	if err != nil {
		return scale
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil || w.Width == 0 {
		return scale
	}
	if s := float64(cfg.Width) / float64(w.Width); s >= 1 {
		scale = s
	}
	return scale
}

// findPerson selects the best match for target among people: an accent- and
// case-tolerant exact match first, then a substring match. Returns nil if none.
func findPerson(people []Person, target string) *Person {
	key := foldName(target)
	if key == "" {
		return nil
	}
	for i := range people {
		if foldName(people[i].Name) == key {
			return &people[i]
		}
	}
	for i := range people {
		if strings.Contains(foldName(people[i].Name), key) {
			return &people[i]
		}
	}
	return nil
}

// accentFold maps lowercase precomposed Latin letters to their ASCII base so
// names compare equal regardless of accents and ligatures.
var accentFold = map[rune]string{
	'à': "a", 'á': "a", 'â': "a", 'ä': "a", 'ã': "a", 'å': "a",
	'ç': "c",
	'è': "e", 'é': "e", 'ê': "e", 'ë': "e",
	'ì': "i", 'í': "i", 'î': "i", 'ï': "i",
	'ñ': "n",
	'ò': "o", 'ó': "o", 'ô': "o", 'ö': "o", 'õ': "o",
	'ù': "u", 'ú': "u", 'û': "u", 'ü': "u",
	'ý': "y", 'ÿ': "y",
	'æ': "ae", 'œ': "oe", 'ß': "ss",
}

// foldName produces an accent/case/whitespace-tolerant comparison key. It
// lowercases, strips Unicode combining marks (so NFD "Cébdric" with a combining
// accent folds the same as precomposed "Cédric"), and folds precomposed
// French/Latin accented letters and ligatures to ASCII. This honours the
// project's NFC-at-the-boundary rule so e.g. "Cédric", "cedric" and an
// NFD-decomposed OCR reading all match.
func foldName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r >= 0x0300 && r <= 0x036F {
			continue // combining diacritical mark (NFD accents)
		}
		if base, ok := accentFold[r]; ok {
			b.WriteString(base)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
