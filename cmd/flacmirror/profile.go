package main

import (
	"fmt"
	"io"
	"path/filepath"

	"github.com/randusr836/flac-mirror/internal/profile"
)

// saveProfile saves the settings in opts as the destination's Profile,
// keeping anything else it holds, such as its Selection. The first time a
// destination gets a Profile, a line saying so is written to w, so the new
// file isn't a surprise. With -dry-run nothing is saved.
func saveProfile(opts options, w io.Writer) error {
	if opts.dryRun {
		return nil
	}
	source, err := filepath.Abs(opts.source)
	if err != nil {
		return fmt.Errorf("saving settings: %w", err)
	}

	p := opts.saved
	p.Source = source
	p.OutputFormat = opts.outputFormat.String()
	p.Bitrate = opts.bitrate
	p.SafeNames = opts.safeNames

	created, err := profile.Save(opts.dest, p)
	if err != nil {
		return err
	}
	if created {
		fmt.Fprintf(w, "Saved settings to %s\n", profile.Path(opts.dest))
	}
	return nil
}
