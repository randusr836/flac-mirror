package copyfile

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/randusr836/flac-mirror/internal/outputformat"
)

func TestPlain(t *testing.T) {
	src := filepath.Join(t.TempDir(), "cover.jpg")
	if err := os.WriteFile(src, []byte("fake jpg bytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(t.TempDir(), "nested", "deep", "cover.jpg")
	if err := Plain(context.Background(), src, dest); err != nil {
		t.Fatalf("Plain: %v", err)
	}

	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("reading copied file: %v", err)
	}
	if string(got) != "fake jpg bytes" {
		t.Errorf("copied content = %q, want %q", got, "fake jpg bytes")
	}
}

func TestPlainMissingSource(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "cover.jpg")
	if err := Plain(context.Background(), filepath.Join(t.TempDir(), "does-not-exist.jpg"), dest); err == nil {
		t.Fatal("expected error for missing source, got nil")
	}
}

func TestPlaylist(t *testing.T) {
	src := filepath.Join(t.TempDir(), "Album.m3u")
	content := "#EXTM3U\n" +
		"#EXTINF:123,Artist - Track One\n" +
		"01 Track One.flac\n" +
		"\n" +
		"02 Track Two.FLAC\n" + // uppercase extension should still be rewritten
		"not-a-flac.txt\n"
	if err := os.WriteFile(src, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(t.TempDir(), "Album.m3u")
	if err := Playlist(src, dest, outputformat.MP3, false); err != nil {
		t.Fatalf("Playlist: %v", err)
	}

	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}

	want := "#EXTM3U\n" +
		"#EXTINF:123,Artist - Track One\n" +
		"01 Track One.mp3\n" +
		"\n" +
		"02 Track Two.mp3\n" +
		"not-a-flac.txt\n"
	if string(got) != want {
		t.Errorf("rewritten playlist = %q, want %q", got, want)
	}
}

func TestPlaylistMissingSource(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "Album.m3u")
	if err := Playlist(filepath.Join(t.TempDir(), "does-not-exist.m3u"), dest, outputformat.MP3, false); err == nil {
		t.Fatal("expected error for missing source, got nil")
	}
}

func TestPlaylistSafeNames(t *testing.T) {
	src := filepath.Join(t.TempDir(), "Mix.m3u")
	content := "#EXTINF:123,Guns N' Roses - Don't Cry\n" +
		"Guns N' Roses/Use Your Illusion/04 Don't Cry.flac\n" +
		"../Beyoncé/Lemonade/01 Pray.flac\n" +
		"http://example.com/stream's.mp3\n"
	if err := os.WriteFile(src, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(t.TempDir(), "Mix.m3u")
	if err := Playlist(src, dest, outputformat.MP3, true); err != nil {
		t.Fatalf("Playlist: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}

	want := "#EXTINF:123,Guns N' Roses - Don't Cry\n" + // comments untouched
		"Guns N Roses/Use Your Illusion/04 Dont Cry.mp3\n" +
		"../Beyonce/Lemonade/01 Pray.mp3\n" +
		"http://example.com/stream's.mp3\n" // URLs untouched
	if string(got) != want {
		t.Errorf("rewritten playlist = %q, want %q", got, want)
	}
}

// An interrupted copy must never leave a truncated file under the real
// name, where its fresh mtime would make it look up to date. A source that
// opens but can't be read (a directory) stands in for the interruption.
func TestPlainFailureKeepsExistingDest(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "track.flac")
	if err := os.WriteFile(dest, []byte("previous copy"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := Plain(context.Background(), t.TempDir(), dest); err == nil {
		t.Fatal("expected error for unreadable source, got nil")
	}

	if got, err := os.ReadFile(dest); err != nil || string(got) != "previous copy" {
		t.Errorf("dest = %q, err = %v; want the previous copy untouched", got, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("leftover files after a failed copy: %v", entries)
	}
}

func TestPlainCancelled(t *testing.T) {
	src := filepath.Join(t.TempDir(), "track.flac")
	if err := os.WriteFile(src, []byte("audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	dir := t.TempDir()
	if err := Plain(ctx, src, filepath.Join(dir, "track.flac")); !errors.Is(err, context.Canceled) {
		t.Errorf("Plain error = %v, want context.Canceled", err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("cancelled copy left %v (err %v)", entries, err)
	}
}

func TestPlainLongName(t *testing.T) {
	name := strings.Repeat("a", 250) + ".flac" // 255 bytes, the usual limit
	src := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(src, []byte("audio"), 0o644); err != nil {
		t.Skipf("filesystem doesn't allow long names: %v", err)
	}
	if err := Plain(context.Background(), src, filepath.Join(t.TempDir(), name)); err != nil {
		t.Errorf("Plain: %v", err)
	}
}

func TestPlaylistEntries(t *testing.T) {
	src := filepath.Join(t.TempDir(), "mix.m3u8")
	content := "\ufeffA/1.flac\n#EXTINF:1,Two\n  ..\\B\\2.flac  \n\nhttp://radio.example/stream\n/abs/3.flac\nC:\\Music\\4.flac\n"
	if err := os.WriteFile(src, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := PlaylistEntries(src)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"A/1.flac", `..\B\2.flac`}; !reflect.DeepEqual(got, want) {
		t.Errorf("PlaylistEntries = %q, want %q", got, want)
	}
}
