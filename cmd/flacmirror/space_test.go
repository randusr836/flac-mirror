package main

import "testing"

func TestFormatBytes(t *testing.T) {
	for n, want := range map[int64]string{
		0:               "0 bytes",
		999:             "999 bytes",
		1_500:           "1.5 KB",
		24_340_000:      "24.3 MB",
		210_400_000_000: "210.4 GB",
		3_600e9:         "3.6 TB",
	} {
		if got := formatBytes(n); got != want {
			t.Errorf("formatBytes(%d) = %q, want %q", n, got, want)
		}
	}
}
