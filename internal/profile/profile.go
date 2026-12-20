// Package profile loads and saves a Destination's Profile: the settings it
// is synced with, kept in a file at the root of the Destination itself so
// that they follow it to any computer and mount point (see ADR 0002).
package profile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/randusr836/flac-mirror/internal/copyfile"
)

// FileName is the name of the Profile file at the root of a Destination.
const FileName = ".flac-mirror.json"

// CurrentVersion is the version of the Profile format this build writes.
// A Profile with a higher version was written by a newer build and is
// refused rather than misread.
const CurrentVersion = 1

// Profile is the saved settings of one Destination. Empty strings mean the
// setting was never saved, so the default applies.
type Profile struct {
	Version      int    `json:"version"`
	Source       string `json:"source,omitempty"` // absolute path of the Source library
	OutputFormat string `json:"outputFormat,omitempty"`
	Bitrate      string `json:"bitrate,omitempty"`
	SafeNames    bool   `json:"safeNames"`

	// Selection is nil when there is none, in which case the whole Source
	// library is synced.
	Selection *Selection `json:"selection"`
}

// Selection is the Albums and Playlists chosen to go on the Destination,
// as slash-separated paths relative to the Source library's root.
type Selection struct {
	Albums    []string `json:"albums"`
	Playlists []string `json:"playlists"`
}

// Path returns the path of the Profile file for the Destination dest.
func Path(dest string) string { return filepath.Join(dest, FileName) }

// Load reads dest's Profile. found is false, with no error, if dest has no
// Profile or doesn't exist yet. A Profile that can't be read, or that was
// written by a newer version, is an error.
func Load(dest string) (p Profile, found bool, err error) {
	path := Path(dest)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Profile{}, false, nil
	}
	if err != nil {
		return Profile{}, false, fmt.Errorf("reading settings file %s: %w", path, err)
	}

	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields() // so a misspelt setting isn't silently ignored
	if err := dec.Decode(&p); err != nil {
		return Profile{}, false, fmt.Errorf("can't read settings file %s: %w (fix or delete it; it hasn't been changed)", path, err)
	}
	if p.Version > CurrentVersion {
		return Profile{}, false, fmt.Errorf("settings file %s was written by a newer version of flacmirror: please upgrade", path)
	}
	if p.Source != "" && !filepath.IsAbs(p.Source) {
		// It would depend on the folder flacmirror is run from.
		return Profile{}, false, fmt.Errorf("settings file %s has source %q, which must be an absolute path", path, p.Source)
	}
	if p.Version == 0 { // left out of a hand-written Profile
		p.Version = CurrentVersion
	}
	return p, true, nil
}

// Save writes p as dest's Profile, creating dest if needed, and reports
// whether the file was newly created. The file is only rewritten if its
// content changes. The Selection's paths are saved sorted, one per line, so
// that the file is easy to edit by hand and diffs cleanly.
func Save(dest string, p Profile) (created bool, err error) {
	p.Version = CurrentVersion
	if p.Selection != nil {
		sel := Selection{
			Albums:    sortedCopy(p.Selection.Albums),
			Playlists: sortedCopy(p.Selection.Playlists),
		}
		p.Selection = &sel
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return false, err
	}
	data = append(data, '\n')

	path := Path(dest)
	old, err := os.ReadFile(path)
	switch {
	case err == nil && bytes.Equal(old, data):
		return false, nil
	case err == nil:
	case errors.Is(err, fs.ErrNotExist):
		created = true
	default:
		return false, fmt.Errorf("reading settings file %s: %w", path, err)
	}
	if err := copyfile.WriteFile(path, data); err != nil {
		return false, fmt.Errorf("saving settings: %w", err)
	}
	return created, nil
}

// sortedCopy returns s sorted, never nil, so that it is saved as [] rather
// than null.
func sortedCopy(s []string) []string {
	out := append([]string{}, s...)
	slices.Sort(out)
	return out
}
