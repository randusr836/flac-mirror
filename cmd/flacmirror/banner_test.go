package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func renderer(profile termenv.Profile) *lipgloss.Renderer {
	r := lipgloss.NewRenderer(&bytes.Buffer{})
	r.SetColorProfile(profile)
	return r
}

func TestBannerVersion(t *testing.T) {
	for in, want := range map[string]string{
		"0.4.0":  "v0.4.0",
		"v0.4.0": "v0.4.0",
		"dev":    "dev",
		"":       "dev",
	} {
		if got := bannerVersion(in); got != want {
			t.Errorf("bannerVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPrintBannerShowsArtAndVersion(t *testing.T) {
	var buf bytes.Buffer
	printBanner(&buf, true, 80, "0.4.0", renderer(termenv.Ascii))

	want := strings.Join(bannerArt, "\n") + "\nv0.4.0\n\n"
	if got := buf.String(); got != want {
		t.Errorf("banner =\n%q\nwant\n%q", got, want)
	}
}

func TestPrintBannerSkippedWhenNotATerminal(t *testing.T) {
	var buf bytes.Buffer
	printBanner(&buf, false, 80, "0.4.0", renderer(termenv.TrueColor))
	if buf.Len() != 0 {
		t.Errorf("banner written when not a terminal: %q", buf.String())
	}
}

func TestBannerWidthFallback(t *testing.T) {
	r := renderer(termenv.Ascii)
	art := strings.Join(bannerArt, "\n")
	for _, tc := range []struct {
		width   int
		wantArt bool
	}{
		{width: 0, wantArt: true}, // unknown width
		{width: bannerWidth, wantArt: true},
		{width: 80, wantArt: true},
		{width: bannerWidth - 1, wantArt: false},
		{width: 20, wantArt: false},
	} {
		got := renderBanner(tc.width, "dev", r)
		if hasArt := strings.Contains(got, art); hasArt != tc.wantArt {
			t.Errorf("width %d: art shown = %v, want %v:\n%s", tc.width, hasArt, tc.wantArt, got)
		}
		if !tc.wantArt && got != "flac-mirror\ndev" {
			t.Errorf("width %d: fallback = %q, want %q", tc.width, got, "flac-mirror\ndev")
		}
	}
}

func TestBannerArtWidth(t *testing.T) {
	if bannerWidth != 42 {
		t.Errorf("bannerWidth = %d, want 42", bannerWidth)
	}
}

func TestBannerColour(t *testing.T) {
	plain := renderBanner(80, "dev", renderer(termenv.Ascii))
	if strings.Contains(plain, "\x1b[") {
		t.Errorf("colourless banner has escape codes: %q", plain)
	}

	for _, profile := range []termenv.Profile{termenv.TrueColor, termenv.ANSI256} {
		coloured := renderBanner(80, "dev", renderer(profile))
		if !strings.Contains(coloured, "\x1b[") {
			t.Errorf("profile %v: banner has no colour", profile)
		}
		if got := ansi.Strip(coloured); got != plain {
			t.Errorf("profile %v: text differs from colourless banner:\n%s", profile, got)
		}
	}
}
