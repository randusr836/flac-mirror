package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/randusr836/flac-mirror/internal/outputformat"
)

// Syncing onto a Destination that contains the Source library would delete
// the user's originals as orphans, so no plan may be built for one.
func TestBuildRefusesSourceInDestination(t *testing.T) {
	root := t.TempDir()
	music := filepath.Join(root, "Music")
	flac := filepath.Join(music, "Lossless", "FLAC")
	mustWriteFile(t, filepath.Join(flac, "1.flac"), "track")

	cases := []struct{ name, source, dest string }{
		{"same folder", flac, flac},
		{"same folder spelled differently", flac, flac + "/../FLAC/"},
		{"directly inside", flac, filepath.Dir(flac)},
		{"deeper inside", flac, music},
	}

	link := filepath.Join(root, "link")
	if err := os.Symlink(music, link); err == nil {
		cases = append(cases,
			struct{ name, source, dest string }{"destination is a symlink", flac, link},
			struct{ name, source, dest string }{"source is through a symlink", filepath.Join(link, "Lossless", "FLAC"), music},
		)
	}
	if upper := filepath.Join(root, "MUSIC"); dirExists(upper) { // case-insensitive filesystem
		cases = append(cases, struct{ name, source, dest string }{"different case", flac, upper})
	}

	for _, tc := range cases {
		for _, format := range []outputformat.Format{outputformat.MP3, outputformat.FLAC} {
			t.Run(tc.name+"/"+format.String(), func(t *testing.T) {
				plan, err := Build(tc.source, tc.dest, format, false, nil)
				if err == nil {
					t.Fatalf("Build succeeded, planning to delete %v", plan.ToDelete)
				}
				if !strings.Contains(err.Error(), "destination") {
					t.Errorf("error = %v, want it to explain the overlap", err)
				}
			})
		}
	}

	t.Run("relative paths", func(t *testing.T) {
		t.Chdir(flac)
		if _, err := Build(".", filepath.Join("..", ".."), outputformat.MP3, false, nil); err == nil {
			t.Error("Build succeeded, want an error")
		}
	})
}

func TestBuildAllowsOtherLayouts(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "Music")
	mustWriteFile(t, filepath.Join(src, "1.flac"), "track")
	for _, dir := range []string{"Music 2", filepath.Join("Music", "card")} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	for name, dest := range map[string]string{
		"sibling with the same prefix": filepath.Join(root, "Music 2"),
		"destination inside source":    filepath.Join(src, "card"),
		"destination not created yet":  filepath.Join(root, "new"),
	} {
		t.Run(name, func(t *testing.T) {
			plan, err := Build(src, dest, outputformat.MP3, false, nil)
			if err != nil {
				t.Fatalf("Build: %v", err)
			}
			if len(plan.ToTranscode) != 1 || len(plan.ToDelete) != 0 {
				t.Errorf("plan = %+v, want just the one Track to transcode", plan)
			}
		})
	}
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
