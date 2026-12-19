package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/lucasb-eyer/go-colorful"
)

// bannerArt spells the app's name in a compact block font.
var bannerArt = []string{
	"█▀▀ █   ▄▀█ █▀▀ ▄▄ █▀▄▀█ █ █▀█ █▀█ █▀█ █▀█",
	"█▀  █▄▄ █▀█ █▄▄    █ ▀ █ █ █▀▄ █▀▄ █▄█ █▀▄",
}

// bannerWidth is how many columns the art needs; narrower terminals get a
// plain title, as wrapped art is unreadable.
var bannerWidth = lipgloss.Width(strings.Join(bannerArt, "\n"))

// The gradient runs between the blue and green the sync TUI uses (ANSI 256
// colours 110 and 114), so the banner matches what's shown next.
var (
	gradientFrom = mustHex("#87afd7")
	gradientTo   = mustHex("#87d787")
)

func mustHex(s string) colorful.Color {
	c, err := colorful.Hex(s)
	if err != nil {
		panic(err)
	}
	return c
}

// printBanner writes the app's name and version to w, followed by a blank
// line, so there's something to look at while the library is scanned. It
// writes nothing unless w is a terminal. width is the terminal's width in
// columns, or 0 if it isn't known. r decides which colours, if any, are used.
func printBanner(w io.Writer, isTerminal bool, width int, version string, r *lipgloss.Renderer) {
	if !isTerminal {
		return
	}
	fmt.Fprintln(w, renderBanner(width, version, r))
	fmt.Fprintln(w)
}

func renderBanner(width int, version string, r *lipgloss.Renderer) string {
	var b strings.Builder
	if width > 0 && width < bannerWidth {
		b.WriteString(r.NewStyle().Bold(true).Render("flac-mirror"))
	} else {
		for i, line := range bannerArt {
			if i > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(gradientLine(line, r))
		}
	}
	b.WriteByte('\n')
	b.WriteString(r.NewStyle().Foreground(lipgloss.Color("240")).Render(bannerVersion(version)))
	return b.String()
}

// gradientLine colours line from gradientFrom at its left edge to
// gradientTo at the art's right edge.
func gradientLine(line string, r *lipgloss.Renderer) string {
	var b strings.Builder
	for col, ch := range []rune(line) {
		if ch == ' ' {
			b.WriteRune(ch)
			continue
		}
		t := float64(col) / float64(bannerWidth-1)
		c := gradientFrom.BlendRgb(gradientTo, t).Clamped()
		b.WriteString(r.NewStyle().Foreground(lipgloss.Color(c.Hex())).Render(string(ch)))
	}
	return b.String()
}

// bannerVersion formats version with a leading "v", which release builds
// leave off and Go's build info includes, so both read the same. Builds
// without a version show "dev".
func bannerVersion(version string) string {
	if version == "" || version == "dev" {
		return "dev"
	}
	return "v" + strings.TrimPrefix(version, "v")
}
