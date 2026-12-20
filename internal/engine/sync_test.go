package engine

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/randusr836/flac-mirror/internal/library"
	"github.com/randusr836/flac-mirror/internal/outputformat"
	"github.com/randusr836/flac-mirror/internal/profile"
)

// These tests build a plan from a real Source library, run it, and check
// what ends up on the Destination.

// runSync plans and runs one sync, failing the test on any job error.
func runSync(t *testing.T, src, dest string, format outputformat.Format, safeNames bool) library.Plan {
	t.Helper()
	plan, err := library.Build(src, dest, format, safeNames, nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	events := make(chan Event)
	go Run(ctx, plan, Options{Workers: 2, Bitrate: "320k", DestRoot: dest, OutputFormat: format, SafeNames: safeNames}, events)
	for _, ev := range collect(events) {
		if ev.Err != nil {
			t.Errorf("job failed for %s: %v", ev.Item.RelPath, ev.Err)
		}
	}
	return plan
}

// tree returns the contents of every file under root by slash-separated
// relative path. Directories left empty are included with a trailing slash.
func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	got := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || path == root {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			entries, err := os.ReadDir(path)
			if err == nil && len(entries) == 0 {
				got[rel+"/"] = ""
			}
			return err
		}
		b, err := os.ReadFile(path)
		got[rel] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func assertTree(t *testing.T, root string, want map[string]string) {
	t.Helper()
	if got := tree(t, root); !reflect.DeepEqual(got, want) {
		t.Errorf("destination = %q\nwant %q", got, want)
	}
}

func assertNothingToDo(t *testing.T, plan library.Plan) {
	t.Helper()
	if n := len(plan.ToTranscode) + len(plan.ToCopy) + len(plan.ToDelete); n != 0 {
		t.Errorf("expected nothing to do, got plan %+v", plan)
	}
}

func setModTime(t *testing.T, path string, when time.Time) {
	t.Helper()
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatal(err)
	}
}

func TestSyncFLACCopiesTracksUnchanged(t *testing.T) {
	src, dest := t.TempDir(), filepath.Join(t.TempDir(), "new")
	files := map[string]string{
		"Artist/Album/01 Don't.flac": "track one \x00\xff",
		"Artist/Album/02 Loud.FLAC":  "track two",
		"Artist/Album/Album.m3u":     "#EXTM3U\n01 Don't.flac\n02 Loud.FLAC\n",
		"Artist/Album/cover.jpg":     "jpg",
	}
	for rel, content := range files {
		mustWriteFile(t, filepath.Join(src, rel), content)
	}

	plan := runSync(t, src, dest, outputformat.FLAC, false)
	if len(plan.ToTranscode) != 0 || len(plan.ToCopy) != 4 {
		t.Errorf("planned %d to transcode, %d to copy; want 0 and 4", len(plan.ToTranscode), len(plan.ToCopy))
	}
	assertTree(t, dest, files)
}

func TestSyncFLACSafeNames(t *testing.T) {
	src, dest := t.TempDir(), t.TempDir()
	mustWriteFile(t, filepath.Join(src, "Beyoncé", "01 Don't.flac"), "track")
	mustWriteFile(t, filepath.Join(src, "Mix.m3u"), "Beyoncé/01 Don't.flac\n")

	runSync(t, src, dest, outputformat.FLAC, true)
	assertTree(t, dest, map[string]string{
		"Beyonce/01 Dont.flac": "track",
		"Mix.m3u":              "Beyonce/01 Dont.flac\n",
	})
}

func TestSyncFLACIncremental(t *testing.T) {
	src, dest := t.TempDir(), t.TempDir()
	one, two := filepath.Join(src, "A", "1.flac"), filepath.Join(src, "B", "2.flac")
	mustWriteFile(t, one, "one")
	mustWriteFile(t, two, "two")
	mustWriteFile(t, filepath.Join(src, "Mix.m3u"), "A/1.flac\nB/2.flac\n")

	runSync(t, src, dest, outputformat.FLAC, false)
	assertNothingToDo(t, runSync(t, src, dest, outputformat.FLAC, false))

	// Only the changed Track is copied again.
	mustWriteFile(t, one, "one, remastered")
	setModTime(t, one, time.Now().Add(time.Hour))
	plan := runSync(t, src, dest, outputformat.FLAC, false)
	if len(plan.ToCopy) != 1 || plan.ToCopy[0].SourcePath != one {
		t.Errorf("ToCopy = %+v, want just the changed Track", plan.ToCopy)
	}

	// A Track removed from the Source library goes, along with its folder.
	if err := os.RemoveAll(filepath.Dir(two)); err != nil {
		t.Fatal(err)
	}
	runSync(t, src, dest, outputformat.FLAC, false)
	assertTree(t, dest, map[string]string{
		"A/1.flac": "one, remastered",
		"Mix.m3u":  "A/1.flac\nB/2.flac\n",
	})
}

func TestSyncSwitchFromMP3ToFLAC(t *testing.T) {
	src, dest := t.TempDir(), t.TempDir()
	mustWriteFile(t, filepath.Join(src, "Artist", "1.flac"), "flac")
	mustWriteFile(t, filepath.Join(src, "Mix.m3u"), "Artist/1.flac\n")

	// What an earlier mp3 sync left behind, newer than the Source library.
	mustWriteFile(t, filepath.Join(dest, "Artist", "1.mp3"), "mp3")
	mustWriteFile(t, filepath.Join(dest, "Removed", "2.mp3"), "mp3")
	mustWriteFile(t, filepath.Join(dest, "Mix.m3u"), "Artist/1.mp3\n")

	runSync(t, src, dest, outputformat.FLAC, false)
	assertTree(t, dest, map[string]string{
		"Artist/1.flac": "flac",
		"Mix.m3u":       "Artist/1.flac\n",
	})
	assertNothingToDo(t, runSync(t, src, dest, outputformat.FLAC, false))
}

func TestSyncMP3(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not on PATH, skipping integration test")
	}

	src, dest := t.TempDir(), t.TempDir()
	track := filepath.Join(src, "Artist", "01 Don't.flac")
	mustWriteFile(t, filepath.Join(src, "Artist", "cover.jpg"), "jpg")
	mustWriteFile(t, filepath.Join(src, "Mix.m3u"), "Artist/01 Don't.flac\n")
	gen := exec.Command("ffmpeg", "-y", "-loglevel", "error",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=1", track)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Fatalf("generating test flac: %v\n%s", err, out)
	}

	// assertMP3 checks for the one Track as a real MP3, and nothing extra.
	assertMP3 := func(trackName, entry string) {
		t.Helper()
		got := tree(t, dest)
		mp3 := got[trackName]
		if !strings.HasPrefix(mp3, "ID3") {
			t.Errorf("%s is missing or not an MP3", trackName)
		}
		assertTree(t, dest, map[string]string{
			trackName:          mp3,
			"Artist/cover.jpg": "jpg",
			"Mix.m3u":          entry + "\n",
		})
	}

	// Start from a flac Destination, so this also covers switching back.
	runSync(t, src, dest, outputformat.FLAC, false)

	plan := runSync(t, src, dest, outputformat.MP3, false)
	if len(plan.ToTranscode) != 1 {
		t.Errorf("ToTranscode = %+v, want the one Track", plan.ToTranscode)
	}
	assertMP3("Artist/01 Don't.mp3", "Artist/01 Don't.mp3")
	assertNothingToDo(t, runSync(t, src, dest, outputformat.MP3, false))

	setModTime(t, track, time.Now().Add(time.Hour))
	if plan := runSync(t, src, dest, outputformat.MP3, false); len(plan.ToTranscode) != 1 || len(plan.ToCopy) != 0 {
		t.Errorf("plan = %+v, want just the changed Track", plan)
	}
	setModTime(t, track, time.Now().Add(-time.Hour))

	runSync(t, src, dest, outputformat.MP3, true)
	assertMP3("Artist/01 Dont.mp3", "Artist/01 Dont.mp3")
}

func TestSyncFLACDestInsideSource(t *testing.T) {
	src := t.TempDir()
	dest := filepath.Join(src, "card")
	mustWriteFile(t, filepath.Join(src, "Artist", "1.flac"), "track")

	runSync(t, src, dest, outputformat.FLAC, false)
	assertNothingToDo(t, runSync(t, src, dest, outputformat.FLAC, false))
	assertTree(t, dest, map[string]string{"Artist/1.flac": "track"})
}

// On a case-insensitive Destination the old and new names are the same
// file, which must not be deleted as an orphan of itself.
func TestSyncFLACCaseOnlyRename(t *testing.T) {
	src, dest := t.TempDir(), t.TempDir()
	mustWriteFile(t, filepath.Join(src, "1.flac"), "track")
	runSync(t, src, dest, outputformat.FLAC, false)

	if err := os.Rename(filepath.Join(src, "1.flac"), filepath.Join(src, "1.FLAC")); err != nil {
		t.Fatal(err)
	}
	runSync(t, src, dest, outputformat.FLAC, false)

	got := tree(t, dest)
	if len(got) != 1 {
		t.Fatalf("destination = %q, want just the one Track", got)
	}
	for name, content := range got {
		if !strings.EqualFold(name, "1.flac") || content != "track" {
			t.Errorf("destination = %q, want the Track", got)
		}
	}
}

// A temporary file left by a run that was killed mid-copy is cleaned up
// without counting as a deletion, which would need the user's confirmation.
func TestSyncCleansUpInterruptedCopy(t *testing.T) {
	src, dest := t.TempDir(), t.TempDir()
	mustWriteFile(t, filepath.Join(src, "1.flac"), "track")
	mustWriteFile(t, filepath.Join(dest, ".flacmirror-123.partial"), "tra")

	plan := runSync(t, src, dest, outputformat.FLAC, false)
	if len(plan.ToDelete) != 0 {
		t.Errorf("ToDelete = %v, want none", plan.ToDelete)
	}
	assertTree(t, dest, map[string]string{"1.flac": "track"})
}

func TestRunCancelledIsNotAllDone(t *testing.T) {
	src, dest := t.TempDir(), t.TempDir()
	mustWriteFile(t, filepath.Join(src, "1.flac"), "track")
	plan, err := library.Build(src, dest, outputformat.FLAC, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	events := make(chan Event)
	go Run(ctx, plan, Options{Workers: 1, DestRoot: dest, OutputFormat: outputformat.FLAC}, events)
	for _, ev := range collect(events) {
		if ev.Type == EventAllDone {
			t.Error("cancelled run reported EventAllDone")
		}
	}
}

// Either folder may be given as a symlink, and is then treated just like
// the folder it points to.
func TestSyncThroughSymlinks(t *testing.T) {
	for _, tc := range []struct {
		name              string
		linkSrc, linkDest bool
	}{
		{"source", true, false},
		{"destination", false, true},
		{"both", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src, dest := t.TempDir(), t.TempDir()
			mustWriteFile(t, filepath.Join(src, "Artist", "1.flac"), "track")
			mustWriteFile(t, filepath.Join(src, "Mix.m3u"), "Artist/1.flac\n")
			mustWriteFile(t, filepath.Join(dest, "Removed", "old.flac"), "old")
			mustWriteFile(t, filepath.Join(dest, ".flacmirror-123.partial"), "tra")

			srcArg, destArg := src, dest
			if tc.linkSrc {
				srcArg = symlinkTo(t, src)
			}
			if tc.linkDest {
				destArg = symlinkTo(t, dest)
			}

			plan := runSync(t, srcArg, destArg, outputformat.FLAC, false)
			if want := filepath.Join(destArg, "Removed", "old.flac"); len(plan.ToDelete) != 1 || plan.ToDelete[0] != want {
				t.Errorf("ToDelete = %v, want just %s", plan.ToDelete, want)
			}
			assertTree(t, dest, map[string]string{
				"Artist/1.flac": "track",
				"Mix.m3u":       "Artist/1.flac\n",
			})
			assertNothingToDo(t, runSync(t, srcArg, destArg, outputformat.FLAC, false))
		})
	}
}

func symlinkTo(t *testing.T, target string) string {
	t.Helper()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("can't create symlinks: %v", err)
	}
	return link
}

func TestSyncKeepsProfile(t *testing.T) {
	src, dest := t.TempDir(), t.TempDir()
	mustWriteFile(t, filepath.Join(src, "A", "1.flac"), "one")
	if _, err := profile.Save(dest, profile.Profile{Source: src, OutputFormat: "flac"}); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(profile.Path(dest))
	if err != nil {
		t.Fatal(err)
	}

	plan := runSync(t, src, dest, outputformat.FLAC, false)
	if len(plan.ToDelete) != 0 {
		t.Errorf("planned to delete %q, want nothing deleted", plan.ToDelete)
	}
	assertTree(t, dest, map[string]string{
		"A/1.flac":       "one",
		profile.FileName: string(saved),
	})
	assertNothingToDo(t, runSync(t, src, dest, outputformat.FLAC, false))
}

func TestEmptySourceWithOnlyProfileIsNotAnError(t *testing.T) {
	// The Profile alone isn't a mirror the empty-source guard should protect.
	src, dest := t.TempDir(), t.TempDir()
	if _, err := profile.Save(dest, profile.Profile{Source: src}); err != nil {
		t.Fatal(err)
	}
	if _, err := library.Build(src, dest, outputformat.FLAC, false, nil); err != nil {
		t.Errorf("Build: %v", err)
	}
}

// runSyncSelected is runSync with a Selection of Albums.
func runSyncSelected(t *testing.T, src, dest string, albums ...string) library.Plan {
	t.Helper()
	return runSyncSelection(t, src, dest, &profile.Selection{Albums: albums})
}

// runSyncSelection is runSync with a Selection.
func runSyncSelection(t *testing.T, src, dest string, sel *profile.Selection) library.Plan {
	t.Helper()
	plan, err := library.Build(src, dest, outputformat.FLAC, false, sel)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	events := make(chan Event)
	go Run(ctx, plan, Options{Workers: 2, DestRoot: dest, OutputFormat: outputformat.FLAC}, events)
	for _, ev := range collect(events) {
		if ev.Err != nil {
			t.Errorf("job failed for %s: %v", ev.Item.RelPath, ev.Err)
		}
	}
	return plan
}

// selectionLibrary writes a Source library with several layouts.
func selectionLibrary(t *testing.T) string {
	t.Helper()
	src := t.TempDir()
	for rel, content := range map[string]string{
		"A/One/1.flac":        "a1",
		"A/One/cover.jpg":     "a1 art",
		"A/Two/2.flac":        "a2",
		"B/Box/CD1/1.flac":    "box1",
		"B/Box/CD2/2.flac":    "box2",
		"B/Box/cover.jpg":     "box art",
		"B/Box/CD2/front.png": "box2 art",
		"Mix.m3u":             "A/One/1.flac\n",
		"root.flac":           "root",
	} {
		mustWriteFile(t, filepath.Join(src, rel), content)
	}
	return src
}

func TestSyncSelectedAlbums(t *testing.T) {
	src, dest := selectionLibrary(t), t.TempDir()
	plan := runSyncSelected(t, src, dest, "A/One", "B/Box")
	if len(plan.MissingAlbums) != 0 {
		t.Errorf("MissingAlbums = %q, want none", plan.MissingAlbums)
	}
	// Only the chosen Albums' Tracks and cover art; no Playlists or other Albums.
	assertTree(t, dest, map[string]string{
		"A/One/1.flac":        "a1",
		"A/One/cover.jpg":     "a1 art",
		"B/Box/CD1/1.flac":    "box1",
		"B/Box/CD2/2.flac":    "box2",
		"B/Box/cover.jpg":     "box art",
		"B/Box/CD2/front.png": "box2 art",
	})
	assertNothingToDo(t, runSyncSelected(t, src, dest, "A/One", "B/Box"))
}

func TestSyncRootAlbum(t *testing.T) {
	src, dest := selectionLibrary(t), t.TempDir()
	runSyncSelected(t, src, dest, library.RootAlbum)
	assertTree(t, dest, map[string]string{"root.flac": "root"})
}

func TestSyncUntickedAlbumIsDeleted(t *testing.T) {
	src, dest := selectionLibrary(t), t.TempDir()
	runSyncSelected(t, src, dest, "A/One", "A/Two")
	plan := runSyncSelected(t, src, dest, "A/One")
	if len(plan.ToDelete) != 1 {
		t.Errorf("ToDelete = %q, want just A/Two's Track", plan.ToDelete)
	}
	assertTree(t, dest, map[string]string{
		"A/One/1.flac":    "a1",
		"A/One/cover.jpg": "a1 art",
	})
}

func TestSyncSelectionReplacesWholeMirror(t *testing.T) {
	// A Destination first mirrored without a Selection keeps only the
	// chosen Album once it has one.
	src, dest := selectionLibrary(t), t.TempDir()
	runSync(t, src, dest, outputformat.FLAC, false)
	runSyncSelected(t, src, dest, "A/Two")
	assertTree(t, dest, map[string]string{"A/Two/2.flac": "a2"})
}

func TestSyncMissingAlbum(t *testing.T) {
	src, dest := selectionLibrary(t), t.TempDir()
	runSyncSelected(t, src, dest, "A/One", "A/Two")

	// Renamed in the Source library: the old name is missing and its copy goes.
	if err := os.Rename(filepath.Join(src, "A", "Two"), filepath.Join(src, "A", "Too")); err != nil {
		t.Fatal(err)
	}
	plan := runSyncSelected(t, src, dest, "A/One", "A/Two", "Never/There")
	if want := []string{"A/Two", "Never/There"}; !reflect.DeepEqual(plan.MissingAlbums, want) {
		t.Errorf("MissingAlbums = %q, want %q", plan.MissingAlbums, want)
	}
	assertTree(t, dest, map[string]string{"A/One/1.flac": "a1", "A/One/cover.jpg": "a1 art"})
}

func TestSyncEmptySelection(t *testing.T) {
	// Choosing nothing empties the Destination: not the empty-source guard's
	// business, as the source has Tracks. The caller asks for confirmation.
	src, dest := selectionLibrary(t), t.TempDir()
	runSyncSelected(t, src, dest, "A/One")
	plan := runSyncSelected(t, src, dest)
	if len(plan.ToDelete) != 2 {
		t.Errorf("ToDelete = %q, want both of A/One's files", plan.ToDelete)
	}
	assertTree(t, dest, map[string]string{})
}

func TestSyncSelectionMatchesUnicodeForms(t *testing.T) {
	// macOS may hand back names decomposed (o + combining diaeresis) while a
	// hand-edited Profile has them composed, or the other way round.
	src, dest := t.TempDir(), t.TempDir()
	decomposed := "Bjo\u0308rk"
	mustWriteFile(t, filepath.Join(src, decomposed, "Post", "1.flac"), "post")
	plan := runSyncSelected(t, src, dest, "Bj\u00f6rk/Post")
	if len(plan.MissingAlbums) != 0 || len(plan.ToCopy) != 1 {
		t.Errorf("MissingAlbums %q, ToCopy %d; want the Album found and copied", plan.MissingAlbums, len(plan.ToCopy))
	}
}

func TestSyncSelectionToleratesSlashes(t *testing.T) {
	// A hand-edited Profile may have a trailing slash.
	src, dest := selectionLibrary(t), t.TempDir()
	plan := runSyncSelected(t, src, dest, "A/Two/")
	if len(plan.MissingAlbums) != 0 || len(plan.ToCopy) != 1 {
		t.Errorf("MissingAlbums %q, ToCopy %d", plan.MissingAlbums, len(plan.ToCopy))
	}
}

func TestSyncAllChosenAlbumsMissingIsRefused(t *testing.T) {
	// Far more likely to be the wrong source than a wish to empty the card.
	src, dest := selectionLibrary(t), t.TempDir()
	runSyncSelected(t, src, dest, "A/One")
	_, err := library.Build(src, dest, outputformat.FLAC, false, &profile.Selection{Albums: []string{"Elsewhere/One", "Elsewhere/Two"}})
	if err == nil || !strings.Contains(err.Error(), "nothing chosen") {
		t.Errorf("Build error = %v, want a refusal", err)
	}
}

func TestSyncSelectionCaseFallback(t *testing.T) {
	// A hand-edited Album in the wrong case still finds its folder...
	src, dest := selectionLibrary(t), t.TempDir()
	plan := runSyncSelected(t, src, dest, "a/one")
	if len(plan.MissingAlbums) != 0 {
		t.Errorf("MissingAlbums = %q, want none", plan.MissingAlbums)
	}
	assertTree(t, dest, map[string]string{"A/One/1.flac": "a1", "A/One/cover.jpg": "a1 art"})
}

func TestSyncSelectionExactCaseWins(t *testing.T) {
	// ...but where folders differ only by case (as Linux allows), the exact
	// one is meant.
	src, dest := t.TempDir(), t.TempDir()
	mustWriteFile(t, filepath.Join(src, "X", "Album", "1.flac"), "upper")
	if err := os.MkdirAll(filepath.Join(src, "X", "album"), 0o755); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(filepath.Join(src, "X")); len(entries) != 2 {
		t.Skip("case-insensitive filesystem")
	}
	mustWriteFile(t, filepath.Join(src, "X", "album", "1.flac"), "lower")
	runSyncSelected(t, src, dest, "X/album")
	// Only the exact Album's Track. It's named "1 (2)" because the two
	// Tracks' paths differ only by case, which would collide on a
	// case-insensitive card, and names don't depend on the Selection.
	assertTree(t, dest, map[string]string{"X/album/1 (2).flac": "lower"})
}

func TestSyncCoverArtInSubfolder(t *testing.T) {
	src, dest := t.TempDir(), t.TempDir()
	mustWriteFile(t, filepath.Join(src, "PF", "The Wall", "CD1", "1.flac"), "t1")
	mustWriteFile(t, filepath.Join(src, "PF", "The Wall", "Scans", "cover.jpg"), "scan")
	mustWriteFile(t, filepath.Join(src, "PF", "Other", "1.flac"), "o1")
	mustWriteFile(t, filepath.Join(src, "Art", "cover.jpg"), "belongs to no Album")
	runSyncSelected(t, src, dest, "PF/The Wall")
	assertTree(t, dest, map[string]string{
		"PF/The Wall/CD1/1.flac":      "t1",
		"PF/The Wall/Scans/cover.jpg": "scan",
	})
}

// playlistLibrary is selectionLibrary plus a Playlist in a folder of its
// own, listing Tracks relative to it.
func playlistLibrary(t *testing.T) string {
	t.Helper()
	src := selectionLibrary(t)
	mustWriteFile(t, filepath.Join(src, "Mixes", "Road.m3u"),
		"#EXTM3U\n#EXTINF:1,Two\n../A/Two/2.flac\n..\\B\\Box\\CD1\\1.flac\n../Gone/3.flac\nhttp://radio.example/stream\n")
	return src
}

func TestSyncChosenPlaylistBringsItsTracks(t *testing.T) {
	src, dest := playlistLibrary(t), t.TempDir()
	road, err := os.ReadFile(filepath.Join(src, "Mixes", "Road.m3u"))
	if err != nil {
		t.Fatal(err)
	}
	plan := runSyncSelection(t, src, dest, &profile.Selection{Playlists: []string{"Mixes/Road.m3u"}})
	if len(plan.MissingPlaylists) != 0 {
		t.Errorf("MissingPlaylists = %q, want none", plan.MissingPlaylists)
	}
	// Just the listed Tracks, not their Albums' other Tracks or cover art.
	// A listed Track that isn't in the library, and the URL, are left alone.
	assertTree(t, dest, map[string]string{
		"Mixes/Road.m3u":   string(road),
		"A/Two/2.flac":     "a2",
		"B/Box/CD1/1.flac": "box1",
	})
}

func TestSyncPlaylistTrackAlsoInChosenAlbum(t *testing.T) {
	src, dest := playlistLibrary(t), t.TempDir()
	plan := runSyncSelection(t, src, dest, &profile.Selection{
		Albums:    []string{"A/Two"},
		Playlists: []string{"Mixes/Road.m3u"},
	})
	if len(plan.ToCopy) != 3 { // the Playlist, A/Two/2.flac once, and the Box Track
		t.Errorf("ToCopy has %d items, want 3: %+v", len(plan.ToCopy), plan.ToCopy)
	}
}

func TestSyncUnchosenPlaylistsAreLeftOff(t *testing.T) {
	src, dest := playlistLibrary(t), t.TempDir()
	runSync(t, src, dest, outputformat.FLAC, false) // every Playlist, as there's no Selection
	if _, err := os.Stat(filepath.Join(dest, "Mix.m3u")); err != nil {
		t.Fatalf("without a Selection, Playlists should be copied: %v", err)
	}
	runSyncSelection(t, src, dest, &profile.Selection{Albums: []string{"A/One"}})
	assertTree(t, dest, map[string]string{"A/One/1.flac": "a1", "A/One/cover.jpg": "a1 art"})
}

func TestSyncMissingPlaylist(t *testing.T) {
	src, dest := playlistLibrary(t), t.TempDir()
	plan := runSyncSelection(t, src, dest, &profile.Selection{
		Albums:    []string{"A/One"},
		Playlists: []string{"Mixes/Gone.m3u", "Mixes/Road.m3u"},
	})
	if want := []string{"Mixes/Gone.m3u"}; !reflect.DeepEqual(plan.MissingPlaylists, want) {
		t.Errorf("MissingPlaylists = %q, want %q", plan.MissingPlaylists, want)
	}
}

func TestSyncPlaylistMatchesCaseAndUnicode(t *testing.T) {
	src, dest := playlistLibrary(t), t.TempDir()
	plan := runSyncSelection(t, src, dest, &profile.Selection{Playlists: []string{"mixes/road.m3u"}})
	if len(plan.MissingPlaylists) != 0 {
		t.Errorf("MissingPlaylists = %q, want the Playlist found despite its case", plan.MissingPlaylists)
	}
}

func TestSyncAllChosenPlaylistsMissingIsRefused(t *testing.T) {
	src, dest := playlistLibrary(t), t.TempDir()
	runSyncSelected(t, src, dest, "A/One")
	_, err := library.Build(src, dest, outputformat.FLAC, false, &profile.Selection{Playlists: []string{"Nope.m3u"}})
	if err == nil || !strings.Contains(err.Error(), "nothing chosen") {
		t.Errorf("Build error = %v, want a refusal", err)
	}
}

func TestSyncChosenPlaylistWithoutTracksIsRefused(t *testing.T) {
	// A Playlist found without any of its Tracks is no sign the source is
	// right: the card would still lose every Track.
	src, dest := t.TempDir(), t.TempDir()
	mustWriteFile(t, filepath.Join(src, "A", "One", "1.flac"), "a1")
	runSyncSelected(t, src, dest, "A/One")
	mustWriteFile(t, filepath.Join(src, "Mixes", "Road.m3u"), "../Elsewhere/1.flac\n")
	_, err := library.Build(src, dest, outputformat.FLAC, false, &profile.Selection{
		Albums: []string{"Gone/Album"}, Playlists: []string{"Mixes/Road.m3u"},
	})
	if err == nil || !strings.Contains(err.Error(), "nothing chosen") {
		t.Errorf("Build error = %v, want a refusal", err)
	}
}

func TestSyncBackslashInFileName(t *testing.T) {
	// A backslash is an ordinary character in names on macOS and Linux.
	if filepath.Separator == '\\' {
		t.Skip("backslash is the separator on Windows")
	}
	src, dest := t.TempDir(), t.TempDir()
	mustWriteFile(t, filepath.Join(src, "Artist", `Live\Studio.flac`), "ls")
	plan := runSyncSelected(t, src, dest, "Artist")
	if len(plan.MissingAlbums) != 0 || len(plan.ToCopy) != 1 {
		t.Errorf("MissingAlbums %q, ToCopy %d; want the Track in Album \"Artist\"", plan.MissingAlbums, len(plan.ToCopy))
	}
}

func TestSyncWindows1252Playlist(t *testing.T) {
	// Plain .m3u files written on Windows are often not UTF-8.
	src, dest := t.TempDir(), t.TempDir()
	mustWriteFile(t, filepath.Join(src, "Bj\u00f6rk", "Post", "1.flac"), "post")
	mustWriteFile(t, filepath.Join(src, "Mix.m3u"), "Bj\xf6rk\\Post\\1.flac\n") // ö as one CP1252 byte
	runSyncSelection(t, src, dest, &profile.Selection{Playlists: []string{"Mix.m3u"}})
	if _, err := os.Stat(filepath.Join(dest, "Bj\u00f6rk", "Post", "1.flac")); err != nil {
		t.Errorf("the Track the Playlist lists wasn't copied: %v", err)
	}
}
