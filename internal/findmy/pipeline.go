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
	target = strings.ToLower(strings.TrimSpace(target))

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

	var match *Person
	for i := range people {
		if strings.EqualFold(strings.TrimSpace(people[i].Name), target) {
			match = &people[i]
			break
		}
	}
	if match == nil {
		for i := range people {
			if strings.Contains(strings.ToLower(people[i].Name), target) {
				match = &people[i]
				break
			}
		}
	}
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
