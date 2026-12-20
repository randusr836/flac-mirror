package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/randusr836/flac-mirror/internal/outputformat"
	"github.com/randusr836/flac-mirror/internal/profile"
)

// withProfile returns a new Destination folder holding p as its Profile.
func withProfile(t *testing.T, p profile.Profile) string {
	t.Helper()
	dest := t.TempDir()
	if _, err := profile.Save(dest, p); err != nil {
		t.Fatal(err)
	}
	return dest
}

func TestOptionsFromProfile(t *testing.T) {
	src := t.TempDir()
	saved := profile.Profile{Source: src, OutputFormat: "flac", SafeNames: true, Bitrate: "192k"}

	cases := []struct {
		name        string
		args        func(dest string) []string
		wantSource  string
		wantFormat  outputformat.Format
		wantBitrate string
		wantSafe    bool
	}{
		{"destination only", func(d string) []string { return []string{d} },
			src, outputformat.FLAC, "192k", true},
		{"format flag overrides", func(d string) []string { return []string{"-output-format", "mp3", d} },
			src, outputformat.MP3, "192k", true},
		{"bitrate flag overrides", func(d string) []string { return []string{"-output-format", "mp3", "-bitrate", "256k", d} },
			src, outputformat.MP3, "256k", true},
		{"safe-names can be turned off", func(d string) []string { return []string{"-safe-names=false", d} },
			src, outputformat.FLAC, "192k", false},
		{"source on the command line overrides", func(d string) []string { return []string{"other-src", d} },
			"other-src", outputformat.FLAC, "192k", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dest := withProfile(t, saved)
			opts, err := parseOptions(tc.args(dest), io.Discard)
			if err != nil {
				t.Fatalf("parseOptions: %v", err)
			}
			if opts.source != tc.wantSource || opts.dest != dest {
				t.Errorf("source %q dest %q, want %q %q", opts.source, opts.dest, tc.wantSource, dest)
			}
			if opts.outputFormat != tc.wantFormat || opts.bitrate != tc.wantBitrate || opts.safeNames != tc.wantSafe {
				t.Errorf("format %v bitrate %q safe-names %v, want %v %q %v",
					opts.outputFormat, opts.bitrate, opts.safeNames, tc.wantFormat, tc.wantBitrate, tc.wantSafe)
			}
		})
	}
}

func TestOptionsKeepSelection(t *testing.T) {
	sel := &profile.Selection{Albums: []string{"A/One"}, Playlists: []string{}}
	dest := withProfile(t, profile.Profile{Source: t.TempDir(), Selection: sel})
	opts, err := parseOptions([]string{"-output-format", "flac", dest}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveProfile(opts, io.Discard); err != nil {
		t.Fatal(err)
	}
	p, _, _ := profile.Load(dest)
	if p.Selection == nil || len(p.Selection.Albums) != 1 || p.OutputFormat != "flac" {
		t.Errorf("saved %+v, want the Selection kept and the new Output format", p)
	}
}

func TestOptionsProfileErrors(t *testing.T) {
	cases := []struct {
		name string
		dest func(t *testing.T) string
		args []string // before the destination
		want string
	}{
		{"saved source missing",
			func(t *testing.T) string {
				return withProfile(t, profile.Profile{Source: filepath.Join(t.TempDir(), "gone")})
			}, nil, "give the source on the command line"},
		{"broken profile",
			func(t *testing.T) string {
				dest := t.TempDir()
				os.WriteFile(profile.Path(dest), []byte("{"), 0o644)
				return dest
			}, []string{"src"}, "can't read settings file"},
		{"bitrate with saved flac",
			func(t *testing.T) string {
				return withProfile(t, profile.Profile{Source: t.TempDir(), OutputFormat: "flac"})
			}, []string{"-bitrate", "192k"}, "-bitrate only applies when transcoding"},
		{"unknown saved format",
			func(t *testing.T) string {
				return withProfile(t, profile.Profile{Source: t.TempDir(), OutputFormat: "ogg"})
			}, nil, "unknown output format"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dest := tc.dest(t)
			_, err := parseOptions(append(tc.args, dest), io.Discard)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestOptionsSavedBitrateWithFlacFlag(t *testing.T) {
	// A saved bitrate isn't an explicit -bitrate, so switching to FLAC is fine.
	dest := withProfile(t, profile.Profile{Source: t.TempDir(), OutputFormat: "mp3", Bitrate: "192k"})
	if _, err := parseOptions([]string{"-output-format", "flac", dest}, io.Discard); err != nil {
		t.Errorf("parseOptions: %v", err)
	}
}

func TestOptionsDestinationOnlyNeedsSavedSource(t *testing.T) {
	for name, dest := range map[string]string{
		"no profile":      t.TempDir(),
		"no saved source": withProfile(t, profile.Profile{OutputFormat: "flac"}),
	} {
		t.Run(name, func(t *testing.T) {
			var out strings.Builder
			_, err := parseOptions([]string{dest}, &out)
			if !errors.Is(err, errUsage) {
				t.Errorf("error = %v, want errUsage", err)
			}
			if !strings.Contains(out.String(), "Usage:") || !strings.Contains(out.String(), "no saved source") {
				t.Errorf("output doesn't explain the problem:\n%s", out.String())
			}
		})
	}
}

func TestSaveProfile(t *testing.T) {
	src := t.TempDir()
	dest := t.TempDir()
	opts, err := parseOptions([]string{"-output-format", "flac", "-safe-names", src, dest}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	if err := saveProfile(opts, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Saved settings to "+profile.Path(dest)) {
		t.Errorf("first save printed %q, want a notice naming the file", out.String())
	}
	p, found, err := profile.Load(dest)
	if err != nil || !found {
		t.Fatalf("Load: found %v err %v", found, err)
	}
	if p.Source != src || p.OutputFormat != "flac" || !p.SafeNames || p.Bitrate != "320k" {
		t.Errorf("saved %+v", p)
	}

	out.Reset()
	if err := saveProfile(opts, &out); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Errorf("a later save printed %q, want nothing", out.String())
	}
}

func TestSaveProfileStoresAbsoluteSource(t *testing.T) {
	src := t.TempDir()
	t.Chdir(filepath.Dir(src))
	dest := t.TempDir()
	opts, err := parseOptions([]string{filepath.Base(src), dest}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveProfile(opts, io.Discard); err != nil {
		t.Fatal(err)
	}
	p, _, _ := profile.Load(dest)
	if !filepath.IsAbs(p.Source) || filepath.Base(p.Source) != filepath.Base(src) {
		t.Errorf("saved source %q, want the absolute path of %q", p.Source, src)
	}
}

func TestDryRunNeverSavesProfile(t *testing.T) {
	dest := t.TempDir()
	opts, err := parseOptions([]string{"-dry-run", t.TempDir(), dest}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveProfile(opts, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := profile.Load(dest); found {
		t.Error("-dry-run saved a Profile")
	}

	saved := profile.Profile{Source: t.TempDir(), OutputFormat: "mp3"}
	dest = withProfile(t, saved)
	opts, err = parseOptions([]string{"-dry-run", "-output-format", "flac", dest}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveProfile(opts, io.Discard); err != nil {
		t.Fatal(err)
	}
	if p, _, _ := profile.Load(dest); p.OutputFormat != "mp3" {
		t.Errorf("-dry-run changed the saved Output format to %q", p.OutputFormat)
	}
}

func TestFlagAfterDirectoriesIsUsageError(t *testing.T) {
	// The flag package stops at the first directory, so a flag after it
	// would otherwise be taken as the destination.
	for _, args := range [][]string{{"dest", "-dry-run"}, {"src", "dest", "-y"}, {"dest", "-"}} {
		var out strings.Builder
		if _, err := parseOptions(args, &out); !errors.Is(err, errUsage) {
			t.Errorf("parseOptions(%q) error = %v, want errUsage", args, err)
		}
		if !strings.Contains(out.String(), "flags go before") {
			t.Errorf("parseOptions(%q) didn't explain the problem:\n%s", args, out.String())
		}
	}
}
