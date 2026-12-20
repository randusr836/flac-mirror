package profile

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestLoadMissing(t *testing.T) {
	for name, dest := range map[string]string{
		"no profile":         t.TempDir(),
		"no destination yet": filepath.Join(t.TempDir(), "not-mounted"),
	} {
		t.Run(name, func(t *testing.T) {
			p, found, err := Load(dest)
			if err != nil || found {
				t.Fatalf("Load = %+v, %v, %v; want not found and no error", p, found, err)
			}
		})
	}
}

func TestSaveThenLoad(t *testing.T) {
	dest := t.TempDir()
	want := Profile{
		Source:       "/music",
		OutputFormat: "flac",
		Bitrate:      "192k",
		SafeNames:    true,
		Selection: &Selection{
			Albums:    []string{"Radiohead/OK Computer", "Björk/Post"},
			Playlists: []string{"mix.m3u"},
		},
	}
	created, err := Save(dest, want)
	if err != nil || !created {
		t.Fatalf("Save = %v, %v; want created", created, err)
	}

	got, found, err := Load(dest)
	if err != nil || !found {
		t.Fatalf("Load: found %v, err %v", found, err)
	}
	want.Version = CurrentVersion
	want.Selection.Albums = []string{"Björk/Post", "Radiohead/OK Computer"} // sorted
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Load = %+v, want %+v", got, want)
	}
}

func TestSavedFileIsReadable(t *testing.T) {
	dest := t.TempDir()
	if _, err := Save(dest, Profile{Source: "/music", OutputFormat: "mp3", Bitrate: "320k",
		Selection: &Selection{Albums: []string{"B/Two", "A/One"}}}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dest, FileName))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	// One Album per line, sorted, so hand edits and diffs stay clean.
	if !strings.Contains(text, "\n      \"A/One\",\n      \"B/Two\"\n") {
		t.Errorf("albums not one per line and sorted:\n%s", text)
	}
	if !strings.HasSuffix(text, "}\n") {
		t.Errorf("file doesn't end with a newline:\n%s", text)
	}
}

func TestNoSelectionIsNull(t *testing.T) {
	dest := t.TempDir()
	if _, err := Save(dest, Profile{Source: "/music"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dest, FileName))
	if !strings.Contains(string(data), `"selection": null`) {
		t.Errorf("no Selection should be saved as null:\n%s", data)
	}
	p, _, err := Load(dest)
	if err != nil || p.Selection != nil {
		t.Errorf("Load: Selection = %+v, err %v; want nil", p.Selection, err)
	}
}

func TestSaveUnchangedDoesNotWrite(t *testing.T) {
	dest := t.TempDir()
	p := Profile{Source: "/music", OutputFormat: "mp3", Bitrate: "320k"}
	if _, err := Save(dest, p); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dest, FileName)
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}

	created, err := Save(dest, p)
	if err != nil || created {
		t.Fatalf("Save again = %v, %v; want not created", created, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(old) {
		t.Error("an unchanged Profile was rewritten")
	}

	p.Bitrate = "192k"
	if _, err := Save(dest, p); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := Load(dest); got.Bitrate != "192k" {
		t.Errorf("changed Profile not saved: bitrate %q", got.Bitrate)
	}
}

func TestSaveCreatesDestination(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "new", "card")
	if _, err := Save(dest, Profile{Source: "/music"}); err != nil {
		t.Fatal(err)
	}
	if _, found, err := Load(dest); err != nil || !found {
		t.Errorf("Load after Save into a new folder: found %v, err %v", found, err)
	}
	entries, _ := os.ReadDir(dest)
	if len(entries) != 1 {
		t.Errorf("Save left extra files behind: %v", entries)
	}
}

func TestLoadRejects(t *testing.T) {
	cases := map[string]struct{ content, want string }{
		"broken JSON":   {`{"version": 1, "source": "/music",}`, "can't read"},
		"newer version": {`{"version": 99, "source": "/music"}`, "newer version"},
		"unknown field": {`{"version": 1, "sauce": "/music"}`, "can't read"},
		"wrong type":    {`{"version": 1, "safeNames": "yes"}`, "can't read"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			dest := t.TempDir()
			path := filepath.Join(dest, FileName)
			if err := os.WriteFile(path, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
			_, _, err := Load(dest)
			if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), path) {
				t.Errorf("Load error = %v, want it to mention %q and the file's path", err, tc.want)
			}
		})
	}
}

func TestLoadAcceptsMissingVersion(t *testing.T) {
	// A Profile written by hand may leave the version out.
	dest := t.TempDir()
	if err := os.WriteFile(filepath.Join(dest, FileName), []byte(`{"source": "/music"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	p, found, err := Load(dest)
	if err != nil || !found || p.Source != "/music" {
		t.Errorf("Load = %+v, %v, %v", p, found, err)
	}
}

func TestLoadRejectsRelativeSource(t *testing.T) {
	// It would depend on the folder flacmirror is run from.
	dest := t.TempDir()
	if err := os.WriteFile(Path(dest), []byte(`{"source": "Music"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(dest); err == nil || !strings.Contains(err.Error(), "absolute") {
		t.Errorf("Load error = %v, want one saying the source must be absolute", err)
	}
}
