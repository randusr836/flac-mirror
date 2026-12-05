// Package safename rewrites file and directory names into a conservative
// ASCII-only form that basic car stereos and other embedded players can
// cope with.
//
// Many units only handle a narrow
// character set in FAT long filenames: a track whose name contains an
// apostrophe, accented letter or other punctuation shows up greyed out and
// is skipped. Tags inside the MP3 are untouched, so the title the player
// displays keeps its original spelling; only the name on disk changes.
package safename

import (
	"fmt"
	"hash/fnv"
	"path/filepath"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// replacements maps characters that don't decompose into a base letter plus
// accents to a readable ASCII equivalent.
var replacements = map[rune]string{
	'ß': "ss", 'Æ': "AE", 'æ': "ae", 'Œ': "OE", 'œ': "oe",
	'Ø': "O", 'ø': "o", 'Đ': "D", 'đ': "d", 'Ð': "D", 'ð': "d",
	'Þ': "Th", 'þ': "th", 'Ł': "L", 'ł': "l", 'ı': "i",
	'–': "-", '—': "-", '‐': "-", '‑': "-", '‒': "-", '−': "-",
	'/': "-", '\\': "-", ':': "-", '|': "-",
	'\t': " ", ' ': " ",
}

// allowedPunct is the ASCII punctuation kept as-is. Everything else
// (apostrophes, quotes, ?, *, <, >, !, #, ...) is dropped.
const allowedPunct = " -_.,()&+"

// Name returns a safe version of a single path component (no separators),
// e.g. "Don't Stop Me Now" -> "Dont Stop Me Now", "Beyoncé" -> "Beyonce".
// If nothing usable is left (e.g. a name written entirely in a non-Latin
// script), a short hash of the original is used so distinct names stay
// distinct.
func Name(name string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(name) {
		switch {
		case unicode.Is(unicode.Mn, r):
			// Combining accent left over from decomposition: drop it so
			// "é" becomes "e".
		case r < 0x80 && (unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(allowedPunct, r)):
			b.WriteRune(r)
		default:
			if rep, ok := replacements[r]; ok {
				b.WriteString(rep)
			}
		}
	}

	out := strings.Join(strings.Fields(b.String()), " ")
	// FAT strips trailing dots/spaces, and a leading dot hides the file.
	out = strings.Trim(out, " .")
	if out == "" || strings.Trim(out, "-_.,()&+ ") == "" {
		h := fnv.New32a()
		h.Write([]byte(name))
		return fmt.Sprintf("_%08x", h.Sum32())
	}
	return out
}

// File is like Name but keeps ext (e.g. ".mp3") intact and sanitises only
// the part before it.
func File(name string) string {
	ext := filepath.Ext(name)
	if ext == "" {
		return Name(name)
	}
	return Name(strings.TrimSuffix(name, ext)) + "." + Name(ext[1:])
}

// Path sanitises every component of a slash- or backslash-separated
// relative path, leaving "." and ".." components alone and preserving the
// separators used. The final component is treated as a file name.
func Path(p string) string {
	var b strings.Builder
	start := 0
	for i := 0; i <= len(p); i++ {
		if i < len(p) && p[i] != '/' && p[i] != '\\' {
			continue
		}
		comp := p[start:i]
		switch {
		case comp == "" || comp == "." || comp == "..":
			b.WriteString(comp)
		case i == len(p):
			b.WriteString(File(comp))
		default:
			b.WriteString(Name(comp))
		}
		if i < len(p) {
			b.WriteByte(p[i])
		}
		start = i + 1
	}
	return b.String()
}
