package main

import (
	"errors"
	"flag"
	"io"
	"strings"
	"testing"

	"github.com/randusr836/flac-mirror/internal/outputformat"
)

func TestParseOptions(t *testing.T) {
	cases := []struct {
		name        string
		flags       []string
		wantFormat  outputformat.Format
		wantBitrate string
		wantFFmpeg  bool
	}{
		{"defaults", nil, outputformat.MP3, "320k", true},
		{"explicit mp3", []string{"-output-format", "mp3"}, outputformat.MP3, "320k", true},
		{"mp3 with bitrate", []string{"-output-format", "mp3", "-bitrate", "192k"}, outputformat.MP3, "192k", true},
		{"bitrate alone", []string{"-bitrate", "192k"}, outputformat.MP3, "192k", true},
		{"flac with default bitrate", []string{"-output-format", "flac"}, outputformat.FLAC, "320k", false},
		{"upper case", []string{"-output-format", "FLAC"}, outputformat.FLAC, "320k", false},
		{"mixed case", []string{"-output-format=Flac"}, outputformat.FLAC, "320k", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts, err := parseOptions(append(tc.flags, "src", "dst"), io.Discard)
			if err != nil {
				t.Fatalf("parseOptions: %v", err)
			}
			if opts.outputFormat != tc.wantFormat || opts.bitrate != tc.wantBitrate {
				t.Errorf("got format %v bitrate %q, want %v %q", opts.outputFormat, opts.bitrate, tc.wantFormat, tc.wantBitrate)
			}
			if got := opts.needsFFmpeg(); got != tc.wantFFmpeg {
				t.Errorf("needsFFmpeg() = %v, want %v", got, tc.wantFFmpeg)
			}
			if opts.source != "src" || opts.dest != "dst" {
				t.Errorf("got source %q dest %q", opts.source, opts.dest)
			}
		})
	}
}

func TestParseOptionsErrors(t *testing.T) {
	cases := []struct {
		name  string
		flags []string
		want  string
	}{
		{"unknown format", []string{"-output-format", "Ogg"}, `unknown output format "Ogg" (valid: mp3, flac)`},
		{"empty format", []string{"-output-format", ""}, `unknown output format "" (valid: mp3, flac)`},
		{"bitrate with flac", []string{"-output-format", "flac", "-bitrate", "192k"}, "-bitrate only applies when transcoding"},
		{"default bitrate passed explicitly with flac", []string{"-bitrate", "320k", "-output-format", "flac"}, "-bitrate only applies when transcoding"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseOptions(append(tc.flags, "src", "dst"), io.Discard)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestParseOptionsUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"src"}, {"src", "dst", "extra"}, {"-no-such-flag", "src", "dst"}} {
		var out strings.Builder
		if _, err := parseOptions(args, &out); !errors.Is(err, errUsage) {
			t.Errorf("parseOptions(%q) error = %v, want errUsage", args, err)
		}
		if !strings.Contains(out.String(), "Usage:") {
			t.Errorf("parseOptions(%q) didn't print usage", args)
		}
	}

	var out strings.Builder
	if _, err := parseOptions([]string{"-help"}, &out); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("-help error = %v, want flag.ErrHelp", err)
	}
	if !strings.Contains(out.String(), "-output-format") {
		t.Error("-help doesn't describe -output-format")
	}

	// -version needs no directories.
	if opts, err := parseOptions([]string{"-version"}, io.Discard); err != nil || !opts.showVersion {
		t.Errorf("-version: opts = %+v, err = %v", opts, err)
	}
}
