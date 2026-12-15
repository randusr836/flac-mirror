// Package outputformat defines the Output formats a Track can become on the
// Destination. It is the one place that knows what each format's files are
// called and whether producing them means Transcoding.
package outputformat

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Format is an Output format. The zero value is MP3, the default.
type Format int

const (
	MP3 Format = iota
	FLAC
)

type spec struct {
	name string // as given to -output-format
	ext  string // file extension of Tracks on the Destination

	// ffmpegArgs returns the ffmpeg output options that Transcode a Track
	// to this format. It is nil if Tracks are copied unchanged instead.
	ffmpegArgs func(bitrate string) []string

	// maxBitrate is the highest bitrate, in bits per second, that the
	// encoder uses whatever it's asked for. Only for Transcoded formats.
	maxBitrate float64
}

// specs holds every supported format, indexed by Format. Adding a format
// means adding a constant above and its entry here.
var specs = [...]spec{
	MP3: {
		name: "mp3",
		ext:  ".mp3",
		ffmpegArgs: func(bitrate string) []string {
			return []string{
				"-codec:a", "libmp3lame",
				"-b:a", bitrate,
				"-id3v2_version", "3",
			}
		},
		maxBitrate: 320_000,
	},
	FLAC: {name: "flac", ext: sourceExt},
}

// sourceExt is the extension of Tracks in the Source library.
const sourceExt = ".flac"

// Parse returns the Output format called name, in any case.
func Parse(name string) (Format, error) {
	for f, s := range specs {
		if strings.EqualFold(name, s.name) {
			return Format(f), nil
		}
	}
	return 0, fmt.Errorf("unknown output format %q (valid: %s)", name, strings.Join(Names(), ", "))
}

// Names returns the names of every supported Output format, default first.
func Names() []string {
	names := make([]string, len(specs))
	for i, s := range specs {
		names[i] = s.name
	}
	return names
}

func (f Format) String() string { return specs[f].name }

// Transcodes reports whether Tracks are Transcoded to this format, as
// opposed to copied unchanged.
func (f Format) Transcodes() bool { return specs[f].ffmpegArgs != nil }

// FFmpegArgs returns the ffmpeg output options that Transcode a Track to
// this format at bitrate, or nil if the format doesn't Transcode.
func (f Format) FFmpegArgs(bitrate string) []string {
	if !f.Transcodes() {
		return nil
	}
	return specs[f].ffmpegArgs(bitrate)
}

// EstimateSize returns roughly how many bytes a Track of the given duration
// takes when Transcoded to this format at bitrate (as given to ffmpeg, e.g.
// "320k"). It reports false if there's no telling.
func (f Format) EstimateSize(duration time.Duration, bitrate string) (int64, bool) {
	bits, ok := parseBitrate(bitrate)
	if !ok || !f.Transcodes() || duration <= 0 {
		return 0, false
	}
	return int64(min(bits, specs[f].maxBitrate) / 8 * duration.Seconds()), true
}

// parseBitrate returns the bits per second meant by the common ways of
// writing a bitrate for ffmpeg: "320k", "320000" or "0.32M".
func parseBitrate(s string) (float64, bool) {
	unit := 1.0
	switch {
	case strings.HasSuffix(s, "k"), strings.HasSuffix(s, "K"):
		unit = 1e3
	case strings.HasSuffix(s, "M"):
		unit = 1e6
	}
	if unit > 1 {
		s = s[:len(s)-1]
	}
	n, err := strconv.ParseFloat(s, 64)
	return n * unit, err == nil && n > 0
}

// IsTrack reports whether name is that of a Track in the Source library.
func IsTrack(name string) bool {
	return strings.EqualFold(filepath.Ext(name), sourceExt)
}

// TrackName returns the Destination name of the Track called name in the
// Source library (a file name or any path to it). Names that aren't a
// Track's are returned as they are, as are all names if Tracks are copied
// unchanged, so "01.FLAC" keeps its capitals.
func (f Format) TrackName(name string) string {
	ext := filepath.Ext(name)
	if !IsTrack(name) || strings.EqualFold(ext, specs[f].ext) {
		return name
	}
	return strings.TrimSuffix(name, ext) + specs[f].ext
}
