package findmy

import "testing"

// "Cedric" with an accented e, in the forms a name can reach the matcher in.
// Written with backslash-u escapes (pure ASCII in this file) so the compiler
// produces the exact runes — NFC and NFD are guaranteed distinct on disk.
const (
	cedricNFC      = "Cédric"  // precomposed e-acute (U+00E9) — typed / NFC
	cedricNFD      = "Cédric" // e + combining acute (U+0301) — NFD (macOS OCR)
	cedricNoAccent = "Cedric"  // plain ASCII — user is lazy
)

func TestFoldNameNormalizesAccentForms(t *testing.T) {
	// Sanity: the two encodings really are different byte sequences.
	if cedricNFC == cedricNFD {
		t.Fatal("test bug: NFC and NFD literals are identical")
	}
	want := foldName(cedricNoAccent)
	for _, in := range []string{cedricNFC, cedricNFD, "CÉDRIC", "  cédric  "} {
		if got := foldName(in); got != want {
			t.Errorf("foldName(%q) = %q, want %q", in, got, want)
		}
	}
	if foldName("Dover") == foldName(cedricNFC) {
		t.Error("distinct names must not fold to the same key")
	}
}

func TestFindPersonAccentAndCaseTolerant(t *testing.T) {
	people := []Person{
		{Name: cedricNFD}, // sidebar reading is NFD-decomposed
		{Name: "Christel"},
	}
	cases := []struct {
		target string
		want   string
	}{
		{cedricNFC, cedricNFD}, // NFC query vs NFD sidebar — the core fork bug
		{cedricNoAccent, cedricNFD},
		{"chris", "Christel"},    // substring fallback
		{"CHRISTEL", "Christel"}, // case-insensitive exact
	}
	for _, c := range cases {
		got := findPerson(people, c.target)
		if got == nil {
			t.Errorf("findPerson(%q) = nil, want %q", c.target, c.want)
			continue
		}
		if got.Name != c.want {
			t.Errorf("findPerson(%q) = %q, want %q", c.target, got.Name, c.want)
		}
	}
	if findPerson(people, "nobody") != nil {
		t.Error("findPerson with no match should return nil")
	}
	if findPerson(people, "") != nil {
		t.Error("findPerson with empty target should return nil")
	}
}
