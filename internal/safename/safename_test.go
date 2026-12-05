package safename

import (
	"strings"
	"testing"
)

func TestName(t *testing.T) {
	cases := map[string]string{
		"Don't Stop Me Now":         "Dont Stop Me Now",
		"Don’t Look Back":           "Dont Look Back", // curly apostrophe
		"Beyoncé":                   "Beyonce",
		"Motörhead":                 "Motorhead",
		"Sigur Rós – Ágætis byrjun": "Sigur Ros - Agaetis byrjun",
		"Straße":                    "Strasse",
		"What's Going On?":          "Whats Going On",
		"AC/DC":                     "AC-DC",
		"Re: Stacks":                "Re- Stacks",
		`"Heroes"`:                  "Heroes",
		"Guns N' Roses":             "Guns N Roses",
		"Vol. 2":                    "Vol. 2",
		"01 Track (Live) & More":    "01 Track (Live) & More",
		"Trailing dots...":          "Trailing dots",
		"  lots   of   space  ":     "lots of space",
	}
	for in, want := range cases {
		if got := Name(in); got != want {
			t.Errorf("Name(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNameFallsBackToHash(t *testing.T) {
	a, b := Name("東京"), Name("大阪")
	if !strings.HasPrefix(a, "_") || a == b {
		t.Errorf("expected distinct hash fallbacks, got %q and %q", a, b)
	}
	if Name("東京") != a {
		t.Error("hash fallback is not deterministic")
	}
}

func TestFile(t *testing.T) {
	cases := map[string]string{
		"01 Don't Stop.mp3":  "01 Dont Stop.mp3",
		"Mr. Brightside.mp3": "Mr. Brightside.mp3",
		"noext":              "noext",
	}
	for in, want := range cases {
		if got := File(in); got != want {
			t.Errorf("File(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPath(t *testing.T) {
	cases := map[string]string{
		"Guns N' Roses/Appetite/01 Welcome.mp3":        "Guns N Roses/Appetite/01 Welcome.mp3",
		`..\Beyoncé\Lemonade\01 Pray You Catch Me.mp3`: `..\Beyonce\Lemonade\01 Pray You Catch Me.mp3`,
		"./Don't.mp3": "./Dont.mp3",
	}
	for in, want := range cases {
		if got := Path(in); got != want {
			t.Errorf("Path(%q) = %q, want %q", in, got, want)
		}
	}
}
