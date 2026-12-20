package library

import (
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// RootAlbum is the Album of Tracks directly at the Source library's root.
const RootAlbum = "."

// discFolder matches the names of folders holding one disc of a multi-disc
// Album ("CD1", "cd 2", "Disc2", "Disk 3"), which are part of the Album
// above them rather than Albums of their own.
var discFolder = regexp.MustCompile(`(?i)^(cd|disc|disk) ?\d+$`)

// AlbumOf returns the Album that the file at rel, a path relative to the
// Source library's root, belongs to: the folder it is in, or that folder's
// parent if it is a disc folder. Albums are slash-separated paths relative
// to the root, with RootAlbum for the root itself.
func AlbumOf(rel string) string {
	dir := path.Dir(filepath.ToSlash(rel))
	if discFolder.MatchString(path.Base(dir)) {
		dir = path.Dir(dir)
	}
	return dir // path.Dir gives "." for the root
}

// albumKey is the form Albums are compared in: cleaned of stray slashes,
// and Unicode-normalised, because macOS may give names decomposed (o and a
// combining diaeresis) where a hand-edited Profile has them composed.
func albumKey(album string) string {
	return norm.NFC.String(path.Clean(filepath.ToSlash(album)))
}

// selectItems returns the items that a Selection of Albums puts on the
// Destination: the Tracks and cover art of the chosen Albums. It also
// returns the chosen Albums that have no Tracks in the Source library, as
// given in the Selection. Playlists aren't chosen here, so none are kept.
func selectItems(sourceRoot string, items []Item, albums []string) (selected []Item, missing []string) {
	keys := make([]string, len(items)) // each item's Album, as an albumKey
	found := map[string]bool{}         // Albums with Tracks
	byLower := map[string][]string{}   // found Albums by lower-cased key
	for i, item := range items {
		keys[i] = albumKey(AlbumOf(sourceRel(sourceRoot, item.SourcePath)))
		if isTrack(item) && !found[keys[i]] {
			found[keys[i]] = true
			byLower[strings.ToLower(keys[i])] = append(byLower[strings.ToLower(keys[i])], keys[i])
		}
	}

	chosen := make(map[string]bool, len(albums))
	for _, album := range albums {
		key := albumKey(album)
		if !found[key] {
			// Source filesystems are often case-insensitive, so a hand-edited
			// Album in the wrong case still means that folder, unless several
			// differ only by case.
			if matches := byLower[strings.ToLower(key)]; len(matches) == 1 {
				key = matches[0]
			}
		}
		if found[key] {
			chosen[key] = true
		} else {
			missing = append(missing, album)
		}
	}

	for i, item := range items {
		switch {
		case isTrack(item):
			if chosen[keys[i]] {
				selected = append(selected, item)
			}
		case item.Kind == KindCoverArt:
			// Cover art may be in a folder of its own, such as "Album/Scans",
			// so it belongs to the nearest Album above it.
			if album, ok := nearestAlbum(keys[i], found); ok && chosen[album] {
				selected = append(selected, item)
			}
		}
	}

	slices.Sort(missing)
	return selected, slices.Compact(missing)
}

// nearestAlbum returns key, or the closest folder above it, that is one of
// albums.
func nearestAlbum(key string, albums map[string]bool) (string, bool) {
	for {
		if albums[key] {
			return key, true
		}
		if key == RootAlbum {
			return "", false
		}
		key = path.Dir(key)
	}
}

func isTrack(item Item) bool { return item.Kind == KindTranscode || item.Kind == KindTrackCopy }

// sourceRel returns path relative to sourceRoot. Scan only gives paths
// under sourceRoot, so it can't fail.
func sourceRel(sourceRoot, p string) string {
	rel, err := filepath.Rel(sourceRoot, p)
	if err != nil {
		return p
	}
	return rel
}
