package outputformat

import "testing"

func TestIsTrack(t *testing.T) {
	cases := map[string]bool{
		"Track.flac":   true,
		"Track.FLAC":   true,
		"Track.mp3":    false,
		"Track":        false,
		"._Track.flac": true, // extension check alone; AppleDouble filtering happens separately
	}
	for name, want := range cases {
		if got := IsTrack(name); got != want {
			t.Errorf("IsTrack(%q) = %v, want %v", name, got, want)
		}
	}
}
