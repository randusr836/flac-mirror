package library

import (
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/randusr836/flac-mirror/internal/outputformat"
	"github.com/randusr836/flac-mirror/internal/transcode"
)

// flacFile returns size bytes starting with the header of a 44.1kHz FLAC
// lasting the given number of seconds (0 meaning it isn't recorded).
func flacFile(seconds, size int) string {
	b := make([]byte, size)
	copy(b, "fLaC")
	b[7] = 34 // a STREAMINFO block of 34 bytes
	binary.BigEndian.PutUint64(b[18:], 44100<<44|uint64(seconds*44100))
	return string(b)
}

func estimate(t *testing.T, src, dest string, format outputformat.Format, bitrate string) SpaceEstimate {
	t.Helper()
	plan, err := Build(src, dest, format, false, nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return EstimateSpace(plan, format, bitrate, 0)
}

func TestEstimateSpaceFLAC(t *testing.T) {
	src, dest := t.TempDir(), t.TempDir()
	mustWriteFile(t, filepath.Join(src, "1.flac"), strings.Repeat("x", 10_000))
	mustWriteFile(t, filepath.Join(src, "cover.jpg"), strings.Repeat("x", 500))
	mustWriteFile(t, filepath.Join(dest, "1.mp3"), strings.Repeat("x", 3_000))
	mustWriteFile(t, filepath.Join(dest, ".flacmirror-1.partial"), strings.Repeat("x", 70))

	got := estimate(t, src, dest, outputformat.FLAC, "320k")
	if got.Needed != 10_500 || got.Freed != 3_070 {
		t.Errorf("estimate = %+v, want 10500 needed and 3070 freed", got)
	}
}

func TestEstimateSpaceCountsReplacedFilesAsFreed(t *testing.T) {
	src, dest := t.TempDir(), t.TempDir()
	mustWriteFile(t, filepath.Join(dest, "1.flac"), strings.Repeat("x", 4_000))
	old, err := os.Stat(filepath.Join(dest, "1.flac"))
	if err != nil {
		t.Fatal(err)
	}
	changed := filepath.Join(src, "1.flac")
	mustWriteFile(t, changed, strings.Repeat("x", 5_000))
	newer := old.ModTime().Add(3600e9)
	if err := os.Chtimes(changed, newer, newer); err != nil {
		t.Fatal(err)
	}

	got := estimate(t, src, dest, outputformat.FLAC, "320k")
	if got.Needed != 5_000 || got.Freed != 4_000 {
		t.Errorf("estimate = %+v, want 5000 needed and 4000 freed", got)
	}
}

func TestEstimateSpaceMP3(t *testing.T) {
	src := t.TempDir()
	mustWriteFile(t, filepath.Join(src, "1.flac"), flacFile(100, 9_000))

	for bitrate, want := range map[string]int64{
		"320k":   4_000_000,
		"192k":   2_400_000,
		"128000": 1_600_000,
		"900k":   4_000_000, // more than MP3 allows
	} {
		if got := estimate(t, src, t.TempDir(), outputformat.MP3, bitrate); got.Needed != want {
			t.Errorf("at %s: needed = %d, want %d", bitrate, got.Needed, want)
		}
	}

	// What can't be estimated must not make a sync look impossible, only
	// uncertain.
	if got := estimate(t, src, t.TempDir(), outputformat.MP3, "nonsense"); got.Needed != 0 || got.Margin < 9_000 {
		t.Errorf("unknown bitrate: %+v, want nothing needed and a margin", got)
	}
	mustWriteFile(t, filepath.Join(src, "1.flac"), flacFile(0, 9_000))
	if got := estimate(t, src, t.TempDir(), outputformat.MP3, "320k"); got.Needed != 0 || got.Margin < 9_000 {
		t.Errorf("unknown duration: %+v, want nothing needed and a margin", got)
	}
}

func TestEstimateSpaceWithPlentyFree(t *testing.T) {
	src := t.TempDir()
	mustWriteFile(t, filepath.Join(src, "1.flac"), flacFile(1, 90_000)) // a 40,000 byte MP3
	plan, err := Build(src, t.TempDir(), outputformat.MP3, false, nil)
	if err != nil {
		t.Fatal(err)
	}

	if got := EstimateSpace(plan, outputformat.MP3, "320k", 180_000); !got.AtMost || got.Needed != 90_000 || got.Fit(180_000) != Fits {
		t.Errorf("plenty free: estimate = %+v, want at most the FLAC's size", got)
	}
	if got := EstimateSpace(plan, outputformat.MP3, "320k", 179_999); got.AtMost || got.Needed != 40_000 {
		t.Errorf("less free: estimate = %+v, want the MP3's size", got)
	}
}

func TestEstimateSpaceMatchesRealMP3(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not on PATH, skipping integration test")
	}
	src, dest := t.TempDir(), t.TempDir()
	track := filepath.Join(src, "1.flac")
	gen := exec.Command("ffmpeg", "-y", "-loglevel", "error", "-f", "lavfi", "-i", "sine=duration=60", track)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Fatalf("generating test flac: %v\n%s", err, out)
	}

	est := estimate(t, src, dest, outputformat.MP3, "320k")
	out := filepath.Join(dest, "1.mp3")
	if err := transcode.Track(context.Background(), track, out, outputformat.MP3, "320k"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(out)
	if err != nil {
		t.Fatal(err)
	}
	if diff := info.Size() - est.Needed; diff < -est.Margin || diff > est.Margin {
		t.Errorf("MP3 is %d bytes, estimated %d ± %d", info.Size(), est.Needed, est.Margin)
	}
}

func TestSpaceEstimateFit(t *testing.T) {
	est := SpaceEstimate{Needed: 1000, Freed: 300, Margin: 20}
	for free, want := range map[int64]Fit{
		0:    WontFit,
		699:  WontFit,
		700:  MightNotFit,
		719:  MightNotFit,
		720:  Fits,
		5000: Fits,
	} {
		if got := est.Fit(free); got != want {
			t.Errorf("Fit(%d) = %v, want %v", free, got, want)
		}
	}

	// Never block a sync that doesn't need any more space than it frees.
	if got := (SpaceEstimate{Needed: 100, Freed: 100, Margin: 2}).Fit(0); got == WontFit {
		t.Error("a sync that frees as much as it needs was reported as not fitting")
	}
}
