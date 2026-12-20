package library

import (
	"path/filepath"
	"testing"
)

func TestAlbumOf(t *testing.T) {
	cases := map[string]string{
		"Radiohead/OK Computer/01 Airbag.flac": "Radiohead/OK Computer",
		"Radiohead/OK Computer/cover.jpg":      "Radiohead/OK Computer",
		"Pink Floyd/The Wall/CD1/01.flac":      "Pink Floyd/The Wall",
		"Pink Floyd/The Wall/cd 2/01.flac":     "Pink Floyd/The Wall",
		"Pink Floyd/The Wall/Disc2/01.flac":    "Pink Floyd/The Wall",
		"Pink Floyd/The Wall/DISC 3/cover.jpg": "Pink Floyd/The Wall",
		"Box/Disk 1/01.flac":                   "Box",
		"Compilations/Now 48/01.flac":          "Compilations/Now 48",
		"Soundtracks/Film/Score/01.flac":       "Soundtracks/Film/Score",
		"Misc/single.flac":                     "Misc",
		"root.flac":                            RootAlbum,
		"CD1/01.flac":                          RootAlbum, // a disc folder at the root is part of the root Album
		"Artist/CD Collection/01.flac":         "Artist/CD Collection",
		"Artist/Discovery/01.flac":             "Artist/Discovery",
	}
	for rel, want := range cases {
		if got := AlbumOf(rel); got != want {
			t.Errorf("AlbumOf(%q) = %q, want %q", rel, got, want)
		}
	}
}

func TestAlbumOfAcceptsOSSeparators(t *testing.T) {
	// Scan works with OS paths; on Windows those use backslashes.
	if got := AlbumOf(filepath.Join("A", "B", "1.flac")); got != "A/B" {
		t.Errorf("AlbumOf = %q, want %q", got, "A/B")
	}
}
