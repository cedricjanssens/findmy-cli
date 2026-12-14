package findmy

import (
	"strings"
	"testing"
)

// Real OCR lines captured from the People sidebar (scale 2 → sidebarRightPx 680,
// textColMinPx 160, topMarginPx 240). Baptiste's long address wrapped onto a
// second line ("...@gma" + "ILCOm") with the distance ("0-1 km", right-aligned)
// interleaved between them — the case mergeWrappedEmails must handle.
func TestParsePeopleReattachesWrappedEmail(t *testing.T) {
	lines := []TextLine{
		{Text: "Moi", X: 202, Y: 265, Width: 52, Height: 22},
		{Text: "Bièvres, Île-de-France", X: 196, Y: 294, Width: 248, Height: 22},
		{Text: "cedric.janssens@gmail.com 0km", X: 196, Y: 374, Width: 444, Height: 22},
		{Text: "Rievres • Maintenant", X: 196, Y: 409, Width: 225, Height: 22},
		{Text: "eliott15.janssens@icloud.com", X: 202, Y: 478, Width: 392, Height: 22},
		{Text: "Aucune position trouvée", X: 196, Y: 518, Width: 260, Height: 22},
		{Text: "baptiste15.janssens@gma", X: 202, Y: 588, Width: 352, Height: 22},
		{Text: "0-1 km", X: 549, Y: 599, Width: 86, Height: 18}, // interleaved distance
		{Text: "ILCOm", X: 202, Y: 628, Width: 80, Height: 22},   // wrapped email tail
	}

	people := ParsePeople(lines, 680, 160, 240)

	// All four people must be found by name despite the wrap.
	for _, name := range []string{"moi", "cedric", "eliott", "baptiste"} {
		if findPerson(people, name) == nil {
			t.Errorf("expected to find %q, got people: %+v", name, people)
		}
	}

	b := findPerson(people, "baptiste")
	if b == nil {
		t.Fatal("baptiste not found")
	}
	// The wrapped tail must land in the name, not pollute the location.
	if b.Location == "ILCOm" || b.Location == "il.com" {
		t.Errorf("wrapped email tail leaked into Location: %q", b.Location)
	}
	if b.Distance != "0-1 km" {
		t.Errorf("distance not attached to baptiste: got %q", b.Distance)
	}

	// No regression: the non-wrapped rows still parse cleanly.
	if m := findPerson(people, "moi"); m == nil || m.Location != "Bièvres, Île-de-France" {
		t.Errorf("Moi row regressed: %+v", m)
	}
}

// When OCR drops the wrapped tail, the email domain still looks incomplete, but
// the next line is the location (carries "•") — it must NOT be merged into the
// name (regression observed live: "...@gmai 0,9kmRiévrec • Maintenant").
func TestParsePeopleDoesNotMergeLocationAsEmailTail(t *testing.T) {
	lines := []TextLine{
		{Text: "baptiste15.janssens@gmai 0,9km", X: 242, Y: 613, Width: 443, Height: 22},
		{Text: "Bièvres • Maintenant", X: 242, Y: 684, Width: 224, Height: 22},
		{Text: "mme.cjanssens@gmail.com", X: 242, Y: 743, Width: 372, Height: 22},
		{Text: "Antony • Il y a 7 min", X: 242, Y: 772, Width: 218, Height: 22},
	}
	people := ParsePeople(lines, 680, 160, 240)

	b := findPerson(people, "baptiste")
	if b == nil {
		t.Fatal("baptiste not found")
	}
	if strings.Contains(b.Name, "Maintenant") || strings.Contains(b.Name, "Bièvres") {
		t.Errorf("location wrongly merged into name: %q", b.Name)
	}
	if b.Location == "" {
		t.Errorf("baptiste location should be set, got empty (name=%q)", b.Name)
	}
}

// Real OCR lines (14/12/2026, Localiser on a 1x virtual display, scale ≈1.05 →
// sidebarRightPx 357, textColMinPx 84, topMarginPx 126). The sidebar wrapped
// two addresses AFTER the domain dot and drew a hyphen: "…@icloud.-" + "com".
// The domain already holds a dot, so the old check saw a complete address,
// read "com" as the location and lost the real one on the next line.
func TestParsePeopleReattachesEmailWrappedAfterDot(t *testing.T) {
	lines := []TextLine{
		{Text: "Moi", X: 101, Y: 134, Width: 26, Height: 12},
		{Text: "Localisation...", X: 100, Y: 148, Width: 74, Height: 11},
		{Text: "Baptiste JANSSENS", X: 101, Y: 188, Width: 130, Height: 13},
		{Text: "Domicile • Il y a 2 min", X: 102, Y: 203, Width: 113, Height: 12},
		{Text: "0,1 km", X: 283, Y: 195, Width: 34, Height: 10},
		{Text: "cedric.janssens@gmail.com", X: 102, Y: 241, Width: 181, Height: 13},
		{Text: "Bièvres • Maintenant", X: 101, Y: 255, Width: 112, Height: 12},
		{Text: "0 km", X: 289, Y: 249, Width: 30, Height: 10},
		{Text: "eliott15.janssens@icloud.-", X: 102, Y: 295, Width: 174, Height: 12},
		{Text: "0,1 km", X: 279, Y: 303, Width: 38, Height: 10},
		{Text: "com", X: 102, Y: 313, Width: 30, Height: 10},
		{Text: "Bièvres, France • II y a 2 min", X: 102, Y: 325, Width: 150, Height: 13},
		{Text: "mme.cjanssens@gmail.-", X: 99, Y: 362, Width: 162, Height: 13},
		{Text: "0,1 km", X: 283, Y: 369, Width: 36, Height: 10},
		{Text: "com", X: 101, Y: 379, Width: 28, Height: 9},
		{Text: "Bièvres, France • Maintenant", X: 102, Y: 391, Width: 154, Height: 13},
		{Text: "abigaelle.janssens@gmail.com", X: 102, Y: 427, Width: 199, Height: 13},
		{Text: "Peut voir votre position", X: 102, Y: 443, Width: 123, Height: 9},
	}
	people := ParsePeople(lines, 357, 84, 126)

	for name, loc := range map[string]string{
		"eliott15.janssens@icloud.com": "Bièvres, France",
		"mme.cjanssens@gmail.com":      "Bièvres, France",
		"cedric.janssens@gmail.com":    "Bièvres",
		"Baptiste JANSSENS":            "Domicile",
	} {
		p := findPerson(people, name)
		if p == nil {
			t.Errorf("%q not found, got people: %+v", name, people)
			continue
		}
		if p.Name != name {
			t.Errorf("name = %q, want %q", p.Name, name)
		}
		if p.Location != loc {
			t.Errorf("%s: location = %q, want %q", name, p.Location, loc)
		}
	}
	if e := findPerson(people, "eliott15"); e != nil && e.Staleness == "" {
		t.Errorf("eliott staleness lost: %+v", e)
	}
}

func TestEmailDomainIncomplete(t *testing.T) {
	for s, want := range map[string]bool{
		"baptiste15.janssens@gma":    true,
		"eliott15.janssens@icloud.-": true,
		"eliott15.janssens@icloud.":  true,
		"x@gmail-":                   true,
		"cedric.janssens@gmail.com":  false,
		"Baptiste JANSSENS":          false,
	} {
		if got := emailDomainIncomplete(s); got != want {
			t.Errorf("emailDomainIncomplete(%q) = %v, want %v", s, got, want)
		}
	}
}
