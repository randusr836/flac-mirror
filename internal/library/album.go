package library

import (
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/randusr836/flac-mirror/internal/copyfile"
	"github.com/randusr836/flac-mirror/internal/profile"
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

// pathKey is the form Albums, Playlists and the Tracks Playlists list are
// compared in: slash-separated and cleaned of stray slashes, and
// Unicode-normalised, because macOS may give names decomposed (o and a
// combining diaeresis) where a hand-edited Profile has them composed.
// Backslashes are only separators on Windows: elsewhere they're ordinary
// characters in names.
func pathKey(p string) string {
	return norm.NFC.String(path.Clean(filepath.ToSlash(p)))
}

// entryKey is pathKey for a Playlist entry, which may use backslashes as
// separators whatever system it is read on, as Playlists written on
// Windows do.
func entryKey(entry string) string {
	return pathKey(strings.ReplaceAll(entry, "\\", "/"))
}

// keySet is a set of pathKeys that can also be looked up ignoring case.
type keySet struct {
	exact   map[string]bool
	byLower map[string][]string
}

func newKeySet() keySet { return keySet{map[string]bool{}, map[string][]string{}} }

func (s keySet) add(key string) {
	if !s.exact[key] {
		s.exact[key] = true
		s.byLower[strings.ToLower(key)] = append(s.byLower[strings.ToLower(key)], key)
	}
}

// find returns the key in s that p means. Source filesystems are often
// case-insensitive, so a hand-edited path in the wrong case still finds
// its file or folder, unless several differ from it only by case.
func (s keySet) find(p string) (string, bool) {
	key := pathKey(p)
	if s.exact[key] {
		return key, true
	}
	if matches := s.byLower[strings.ToLower(key)]; len(matches) == 1 {
		return matches[0], true
	}
	return "", false
}

// selectItems returns the items that sel puts on the Destination: the
// Tracks and cover art of its Albums, and its Playlists with the Tracks
// they list. It also returns the Albums and Playlists of sel that aren't in
// the Source library, as given in sel.
func selectItems(sourceRoot string, items []Item, sel *profile.Selection) (selected []Item, missingAlbums, missingPlaylists []string, err error) {
	rels := make([]string, len(items))   // each item's path, as a pathKey
	albums := make([]string, len(items)) // each item's Album, as a pathKey
	found := newKeySet()                 // Albums with Tracks
	tracks := newKeySet()
	playlists := newKeySet()
	byRel := make(map[string]int, len(items))
	for i, item := range items {
		rels[i] = pathKey(sourceRel(sourceRoot, item.SourcePath))
		albums[i] = pathKey(AlbumOf(rels[i]))
		byRel[rels[i]] = i
		switch {
		case isTrack(item):
			found.add(albums[i])
			tracks.add(rels[i])
		case item.Kind == KindPlaylist:
			playlists.add(rels[i])
		}
	}

	chosenAlbums := map[string]bool{}
	for _, album := range sel.Albums {
		if key, ok := found.find(album); ok {
			chosenAlbums[key] = true
		} else {
			missingAlbums = append(missingAlbums, album)
		}
	}

	keep := make([]bool, len(items))
	for i, item := range items {
		switch {
		case isTrack(item):
			keep[i] = chosenAlbums[albums[i]]
		case item.Kind == KindCoverArt:
			// Cover art may be in a folder of its own, such as "Album/Scans",
			// so it belongs to the nearest Album above it.
			album, ok := nearestAlbum(albums[i], found.exact)
			keep[i] = ok && chosenAlbums[album]
		}
	}

	for _, playlist := range sel.Playlists {
		key, ok := playlists.find(playlist)
		if !ok {
			missingPlaylists = append(missingPlaylists, playlist)
			continue
		}
		i := byRel[key]
		keep[i] = true
		entries, err := copyfile.PlaylistEntries(items[i].SourcePath)
		if err != nil {
			return nil, nil, nil, err
		}
		for _, entry := range entries {
			// Entries are relative to the Playlist's folder. Ones that aren't
			// Tracks in the Source library are left alone, as on any player.
			if track, ok := tracks.find(path.Join(path.Dir(key), entryKey(entry))); ok {
				keep[byRel[track]] = true
			}
		}
	}

	for i, item := range items {
		if keep[i] {
			selected = append(selected, item)
		}
	}
	slices.Sort(missingAlbums)
	slices.Sort(missingPlaylists)
	return selected, slices.Compact(missingAlbums), slices.Compact(missingPlaylists), nil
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
