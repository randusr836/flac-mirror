package library

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/randusr836/flac-mirror/internal/copyfile"
	"github.com/randusr836/flac-mirror/internal/outputformat"
	"github.com/randusr836/flac-mirror/internal/profile"
)

// Plan is the full set of work needed to bring destRoot in line with
// sourceRoot: which items need (re)generating, which are already current,
// and which files on the destination are orphaned and should be deleted.
type Plan struct {
	ToTranscode []Item
	ToCopy      []Item // playlists + cover art, and tracks if the output format copies them
	UpToDate    []Item
	ToDelete    []string // absolute paths under destRoot with no matching source item

	// MissingAlbums are the Albums of the Selection that have no Tracks in
	// the Source library, because they were renamed or deleted.
	MissingAlbums []string

	// MissingPlaylists are the Playlists of the Selection that aren't in
	// the Source library.
	MissingPlaylists []string

	// Leftovers are temporary files left on the destination by copies that
	// were interrupted. They're this tool's own, so unlike ToDelete they
	// are removed without being reported or needing confirmation.
	Leftovers []string
}

// Build scans sourceRoot, compares it against the current state of
// destRoot, and returns the resulting Plan. format and safeNames are passed
// through to Scan. If sel is not nil, destRoot mirrors only the Albums and
// Playlists it chooses, rather than the whole of sourceRoot. It is an error for sourceRoot to be destRoot or inside
// it, since the source files would be deleted, or for a source without any
// tracks to result in deletions.
func Build(sourceRoot, destRoot string, format outputformat.Format, safeNames bool, sel *profile.Selection) (Plan, error) {
	if err := checkOverlap(sourceRoot, destRoot); err != nil {
		return Plan{}, err
	}

	items, err := Scan(sourceRoot, destRoot, format, safeNames)
	if err != nil {
		return Plan{}, err
	}

	// Whether the Source library has Tracks, whatever is selected.
	hasTracks := slices.ContainsFunc(items, isTrack)

	var plan Plan
	// Selected after the scan, so that names on the Destination, which can
	// depend on other files' (see uniquePath), don't change with the
	// Selection.
	if sel != nil {
		items, plan.MissingAlbums, plan.MissingPlaylists, err = selectItems(sourceRoot, items, sel)
		if err != nil {
			return Plan{}, err
		}
	}

	expected := make(map[string]bool, len(items)+1)
	// The Destination's own settings are never an orphan.
	expected[profile.Path(destRoot)] = true

	for _, item := range items {
		expected[item.DestPath] = true

		var stale bool
		if item.Kind == KindPlaylist {
			// Playlists are cheap to regenerate, and their content depends
			// on how the tracks they list are named on the destination,
			// which can change without the playlist itself changing (e.g.
			// when the output format changes or filename cleanup is turned on). So compare what would be
			// written against what's there rather than trusting mtimes.
			stale, err = playlistNeedsWork(item, format, safeNames)
		} else {
			stale, err = NeedsWork(item)
		}
		if err != nil {
			return Plan{}, err
		}
		if !stale {
			plan.UpToDate = append(plan.UpToDate, item)
			continue
		}
		if item.Kind == KindTranscode {
			plan.ToTranscode = append(plan.ToTranscode, item)
		} else {
			plan.ToCopy = append(plan.ToCopy, item)
		}
	}

	toDelete, leftovers, err := findOrphans(destRoot, expected)
	if err != nil {
		return Plan{}, err
	}
	plan.ToDelete = toDelete
	plan.Leftovers = leftovers

	// Far more likely to be the wrong folder, or a drive that isn't
	// mounted, than a request to empty the destination.
	if !hasTracks && len(plan.ToDelete) > 0 {
		return Plan{}, fmt.Errorf("no FLAC tracks found in source %q, so every track on destination %q would be deleted: check that the source is the right folder and is mounted", sourceRoot, destRoot)
	}

	// Likewise when no Track chosen is there: most likely the source isn't
	// the library it was chosen from. Choosing nothing at all is a
	// deliberate request to empty the Destination.
	if sel != nil && len(sel.Albums)+len(sel.Playlists) > 0 && !slices.ContainsFunc(items, isTrack) && len(plan.ToDelete) > 0 {
		return Plan{}, fmt.Errorf("nothing chosen was found in source %q, so every track on destination %q would be deleted: check that the source is the right folder, or update the selection", sourceRoot, destRoot)
	}

	return plan, nil
}

// playlistNeedsWork reports whether item's destination playlist is missing
// or differs from what copyfile.RenderPlaylist would produce now.
func playlistNeedsWork(item Item, format outputformat.Format, safeNames bool) (bool, error) {
	want, err := copyfile.RenderPlaylist(item.SourcePath, format, safeNames)
	if err != nil {
		return false, err
	}
	have, err := os.ReadFile(item.DestPath)
	if err != nil {
		if os.IsNotExist(err) {
			return true, nil
		}
		return false, fmt.Errorf("reading %s: %w", item.DestPath, err)
	}
	return !bytes.Equal(want, have), nil
}

// findOrphans walks destRoot and returns every file not present in
// expected. destRoot may not exist yet, which is not an error. Temporary
// files left by interrupted copies are returned separately.
func findOrphans(destRoot string, expected map[string]bool) (orphans, leftovers []string, err error) {

	// On case-insensitive filesystems (FAT/exFAT cards), a file whose name
	// differs from an expected one only by case is that expected file.
	byLower := make(map[string]string, len(expected))
	for path := range expected {
		byLower[strings.ToLower(path)] = path
	}

	err = walkSkippingReserved(destRoot, func(path string, d fs.DirEntry, err error) error {
		if d.IsDir() {
			return nil
		}
		if expected[path] {
			return nil
		}
		if copyfile.IsPartial(d.Name()) {
			leftovers = append(leftovers, path)
			return nil
		}
		if want, ok := byLower[strings.ToLower(path)]; ok && sameFile(path, want) {
			return nil
		}
		orphans = append(orphans, path)
		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("scanning %s for orphaned files: %w", destRoot, err)
	}

	return orphans, leftovers, nil
}

func sameFile(a, b string) bool {
	aInfo, err := os.Stat(a)
	if err != nil {
		return false
	}
	bInfo, err := os.Stat(b)
	return err == nil && os.SameFile(aInfo, bInfo)
}

// PruneEmptyDirs removes any directory under root that is empty (or only
// contains other empty directories), deepest first. Call it after deleting
// orphaned files so album/artist folders left with nothing in them don't
// linger.
func PruneEmptyDirs(root string) error {
	var dirs []string
	err := walkSkippingReserved(root, func(path string, d fs.DirEntry, err error) error {
		if d.IsDir() && path != root {
			dirs = append(dirs, path)
		}
		return nil
	})
	if err != nil {
		return err
	}

	// Deepest paths first, so parents become empty only after their
	// children have already been removed.
	for i := len(dirs) - 1; i >= 0; i-- {
		entries, err := os.ReadDir(dirs[i])
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return err
		}
		if len(entries) == 0 {
			if err := os.Remove(dirs[i]); err != nil {
				return err
			}
		}
	}
	return nil
}
