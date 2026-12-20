package library

import (
	"path"
	"path/filepath"
	"regexp"
	"slices"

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
	chosen := make(map[string]bool, len(albums))
	for _, album := range albums {
		chosen[albumKey(album)] = true
	}

	found := map[string]bool{}
	for _, item := range items {
		if item.Kind == KindPlaylist {
			continue
		}
		key := albumKey(AlbumOf(sourceRel(sourceRoot, item.SourcePath)))
		if item.Kind == KindTranscode || item.Kind == KindTrackCopy {
			found[key] = true
		}
		if chosen[key] {
			selected = append(selected, item)
		}
	}

	for _, album := range albums {
		if !found[albumKey(album)] {
			missing = append(missing, album)
		}
	}
	slices.Sort(missing)
	return selected, slices.Compact(missing)
}

// sourceRel returns path relative to sourceRoot. Scan only gives paths
// under sourceRoot, so it can't fail.
func sourceRel(sourceRoot, p string) string {
	rel, err := filepath.Rel(sourceRoot, p)
	if err != nil {
		return p
	}
	return rel
}
