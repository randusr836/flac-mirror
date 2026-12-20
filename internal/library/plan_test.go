package library

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/randusr836/flac-mirror/internal/outputformat"
)

func TestBuild(t *testing.T) {
	src := t.TempDir()
	dest := t.TempDir()

	// A track that needs transcoding (no destination yet).
	mustWriteFile(t, filepath.Join(src, "Artist", "Album", "01 New.flac"), "flac")

	// A track that's already up to date: write the destination mp3 first,
	// then the source with an older mtime.
	upToDateSrc := filepath.Join(src, "Artist", "Album", "02 Current.flac")
	upToDateDest := filepath.Join(dest, "Artist", "Album", "02 Current.mp3")
	mustWriteFile(t, upToDateDest, "mp3")
	mustWriteFile(t, upToDateSrc, "flac")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(upToDateSrc, old, old); err != nil {
		t.Fatal(err)
	}

	// A cover art file with no destination yet, so it needs copying.
	mustWriteFile(t, filepath.Join(src, "Artist", "Album", "cover.jpg"), "jpg")

	// An orphan on the destination with no corresponding source file.
	orphan := filepath.Join(dest, "Artist", "Album", "old track.mp3")
	mustWriteFile(t, orphan, "stale")

	plan, err := Build(src, dest, outputformat.MP3, false, nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	if len(plan.ToTranscode) != 1 || plan.ToTranscode[0].RelPath != filepath.Join("Artist", "Album", "01 New.mp3") {
		t.Errorf("ToTranscode = %+v, want just 01 New.mp3", plan.ToTranscode)
	}
	if len(plan.UpToDate) != 1 || plan.UpToDate[0].RelPath != filepath.Join("Artist", "Album", "02 Current.mp3") {
		t.Errorf("UpToDate = %+v, want just 02 Current.mp3", plan.UpToDate)
	}
	if len(plan.ToCopy) != 1 || plan.ToCopy[0].RelPath != filepath.Join("Artist", "Album", "cover.jpg") {
		t.Errorf("ToCopy = %+v, want just cover.jpg", plan.ToCopy)
	}
	if len(plan.ToDelete) != 1 || plan.ToDelete[0] != orphan {
		t.Errorf("ToDelete = %+v, want just %q", plan.ToDelete, orphan)
	}
}

func TestBuildDestNotYetCreated(t *testing.T) {
	src := t.TempDir()
	dest := filepath.Join(t.TempDir(), "does-not-exist-yet")
	mustWriteFile(t, filepath.Join(src, "Artist", "Album", "01 Track.flac"), "flac")

	plan, err := Build(src, dest, outputformat.MP3, false, nil)
	if err != nil {
		t.Fatalf("Build with missing dest root: %v", err)
	}
	if len(plan.ToTranscode) != 1 {
		t.Errorf("ToTranscode = %+v, want 1 item", plan.ToTranscode)
	}
	if len(plan.ToDelete) != 0 {
		t.Errorf("ToDelete = %+v, want none", plan.ToDelete)
	}
}

func TestFindOrphansSkipsReservedDirs(t *testing.T) {
	dest := t.TempDir()
	mustWriteFile(t, filepath.Join(dest, ".Spotlight-V100", "store.db"), "index")
	mustWriteFile(t, filepath.Join(dest, "Artist", "Album", "track.mp3"), "mp3")

	orphans, _, err := findOrphans(dest, map[string]bool{
		filepath.Join(dest, "Artist", "Album", "track.mp3"): true,
	})
	if err != nil {
		t.Fatalf("findOrphans: %v", err)
	}
	if len(orphans) != 0 {
		t.Errorf("findOrphans returned %v, want none (Spotlight dir should be skipped, track.mp3 is expected)", orphans)
	}
}

func TestPruneEmptyDirs(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "KeepMe", "track.mp3"), "mp3")
	if err := os.MkdirAll(filepath.Join(root, "EmptyArtist", "EmptyAlbum"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := PruneEmptyDirs(root); err != nil {
		t.Fatalf("PruneEmptyDirs: %v", err)
	}

	if _, err := os.Stat(filepath.Join(root, "EmptyArtist")); !os.IsNotExist(err) {
		t.Errorf("expected EmptyArtist to be pruned, stat err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "KeepMe", "track.mp3")); err != nil {
		t.Errorf("expected KeepMe/track.mp3 to survive, stat err = %v", err)
	}
}

func TestBuildRewritesStalePlaylists(t *testing.T) {
	src := t.TempDir()
	dest := t.TempDir()

	// The source playlist predates its destination copy, so an mtime check
	// alone would call it up to date, but the copy still points at the old,
	// uncleaned filename.
	srcPlaylist := filepath.Join(src, "Mix.m3u")
	mustWriteFile(t, filepath.Join(dest, "Mix.m3u"), "Don't Cry.mp3\n")
	mustWriteFile(t, srcPlaylist, "Don't Cry.flac\n")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(srcPlaylist, old, old); err != nil {
		t.Fatal(err)
	}

	plan, err := Build(src, dest, outputformat.MP3, true, nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(plan.ToCopy) != 1 {
		t.Fatalf("ToCopy = %+v, want the stale playlist", plan.ToCopy)
	}

	// Once the destination matches, it's up to date again.
	mustWriteFile(t, filepath.Join(dest, "Mix.m3u"), "Dont Cry.mp3\n")
	plan, err = Build(src, dest, outputformat.MP3, true, nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(plan.ToCopy) != 0 || len(plan.UpToDate) != 1 {
		t.Errorf("ToCopy = %+v, UpToDate = %+v; want playlist up to date", plan.ToCopy, plan.UpToDate)
	}
}

// A source with no Tracks is far more likely to be the wrong folder, or a
// drive that isn't mounted, than a request to wipe the Destination.
func TestBuildRefusesToWipeDestinationForEmptySource(t *testing.T) {
	src, dest := t.TempDir(), t.TempDir()

	if _, err := Build(src, dest, outputformat.MP3, false, nil); err != nil {
		t.Errorf("Build with nothing to delete: %v", err)
	}

	mustWriteFile(t, filepath.Join(src, "cover.jpg"), "jpg")
	mustWriteFile(t, filepath.Join(dest, "1.mp3"), "mp3")
	if plan, err := Build(src, dest, outputformat.MP3, false, nil); err == nil {
		t.Errorf("Build succeeded, planning to delete %v", plan.ToDelete)
	}

	mustWriteFile(t, filepath.Join(src, "2.flac"), "track")
	if plan, err := Build(src, dest, outputformat.MP3, false, nil); err != nil || len(plan.ToDelete) != 1 {
		t.Errorf("with a Track: ToDelete = %v, err = %v; want one deletion", plan.ToDelete, err)
	}
}
