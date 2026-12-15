// Package library scans a source music tree (artist/album/track layout)
// and figures out what needs to exist on the mirrored destination.
package library

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/randusr836/flac-mirror/internal/outputformat"
	"github.com/randusr836/flac-mirror/internal/safename"
)

// Kind identifies what kind of destination artifact a source file maps to.
type Kind int

const (
	// KindTranscode is a track that is transcoded to the output format.
	KindTranscode Kind = iota
	// KindTrackCopy is a track that is copied byte-for-byte, because the
	// output format is the one it already has.
	KindTrackCopy
	// KindPlaylist is a .m3u/.m3u8 playlist, copied with the tracks
	// listed in it rewritten to their names on the destination.
	KindPlaylist
	// KindCoverArt is a cover-image file, copied byte-for-byte.
	KindCoverArt
)

func (k Kind) String() string {
	switch k {
	case KindTranscode:
		return "transcode"
	case KindTrackCopy:
		return "track copy"
	case KindPlaylist:
		return "playlist"
	case KindCoverArt:
		return "cover art"
	default:
		return "unknown"
	}
}

// Item is one file discovered on the source side, along with where it
// should end up on the destination.
type Item struct {
	RelPath       string // destination-relative path, e.g. "Artist/Album/01 Track.mp3"
	SourcePath    string
	DestPath      string
	Kind          Kind
	SourceModTime time.Time
	SourceSize    int64
}

var coverArtBaseNames = map[string]bool{
	"cover":    true,
	"folder":   true,
	"front":    true,
	"albumart": true,
}

var coverArtExts = map[string]bool{
	".jpg":  true,
	".jpeg": true,
	".png":  true,
}

func isCoverArt(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	if !coverArtExts[ext] {
		return false
	}
	base := strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
	return coverArtBaseNames[base]
}

func isPlaylist(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".m3u" || ext == ".m3u8"
}

// isAppleDouble reports whether name is a macOS AppleDouble sidecar file
// (e.g. "._Track.flac") — metadata macOS writes alongside real files on
// non-native filesystems (exFAT/FAT32 SD cards, network shares). These
// share their real counterpart's extension but aren't valid audio/text,
// so they must never be scanned as if they were.
func isAppleDouble(name string) bool {
	return strings.HasPrefix(name, "._")
}

// Scan walks sourceRoot and returns every FLAC, playlist and cover-art file
// found, mapped to its destination-relative path and kind. Tracks are named
// and either transcoded or copied according to format. If safeNames is set, every destination path component is rewritten with safename so
// players with limited filename support (e.g. car stereos) can read it. If
// destRoot is inside sourceRoot it is skipped, so that the mirror isn't
// mirrored into itself.
func Scan(sourceRoot, destRoot string, format outputformat.Format, safeNames bool) ([]Item, error) {
	var items []Item
	// Destination paths claimed so far, lower-cased because FAT/exFAT
	// cards are case-insensitive. Used to keep two sources that clean up
	// to the same name (e.g. "Don't.flac" and "Dont.flac") from
	// overwriting each other.
	taken := map[string]bool{}

	destInfo, err := os.Stat(destRoot)
	if err != nil {
		destInfo = nil // not created yet, so there's nothing to skip
	}

	err = walkSkippingReserved(sourceRoot, func(path string, d fs.DirEntry, err error) error {
		if d.IsDir() {
			if destInfo != nil && path != sourceRoot {
				if info, err := d.Info(); err == nil && os.SameFile(info, destInfo) {
					return filepath.SkipDir
				}
			}
			return nil
		}

		name := d.Name()
		if isAppleDouble(name) {
			return nil
		}

		var kind Kind

		switch {
		case outputformat.IsTrack(name):
			kind = KindTrackCopy
			if format.Transcodes() {
				kind = KindTranscode
			}
		case isPlaylist(name):
			kind = KindPlaylist
		case isCoverArt(name):
			kind = KindCoverArt
		default:
			return nil
		}

		relPath, err := filepath.Rel(sourceRoot, path)
		if err != nil {
			return fmt.Errorf("computing relative path for %s: %w", path, err)
		}

		destRel := format.TrackName(relPath) // leaves non-tracks alone
		if safeNames {
			destRel = safename.Path(destRel)
		}
		destRel = uniquePath(destRel, taken)

		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("stat %s: %w", path, err)
		}

		items = append(items, Item{
			RelPath:       destRel,
			SourcePath:    path,
			DestPath:      filepath.Join(destRoot, destRel),
			Kind:          kind,
			SourceModTime: info.ModTime(),
			SourceSize:    info.Size(),
		})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scanning %s: %w", sourceRoot, err)
	}

	return items, nil
}

// uniquePath returns rel, or rel with " (2)", " (3)", ... inserted before
// its extension if a case-insensitively equal path is already in taken,
// and records the result in taken. Walk order is lexical, so the same
// source tree always gets the same numbering.
func uniquePath(rel string, taken map[string]bool) string {
	ext := filepath.Ext(rel)
	stem := strings.TrimSuffix(rel, ext)
	candidate := rel
	for n := 2; taken[strings.ToLower(candidate)]; n++ {
		candidate = fmt.Sprintf("%s (%d)%s", stem, n, ext)
	}
	taken[strings.ToLower(candidate)] = true
	return candidate
}

// NeedsWork reports whether an item's destination is missing or older than
// its source, i.e. whether it needs to be (re)generated.
func NeedsWork(item Item) (bool, error) {
	info, err := os.Stat(item.DestPath)
	if err != nil {
		if os.IsNotExist(err) {
			return true, nil
		}
		return false, fmt.Errorf("stat %s: %w", item.DestPath, err)
	}
	return item.SourceModTime.After(info.ModTime()), nil
}
