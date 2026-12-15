package main

import (
	"fmt"

	"github.com/randusr836/flac-mirror/internal/library"
)

// checkSpace prints how much space plan needs and how much there is. It
// returns an error if it clearly won't fit, and prints a warning if it might
// not, or if there's no telling.
func checkSpace(plan library.Plan, opts options) error {
	free, err := library.FreeSpace(opts.dest)
	if err != nil {
		fmt.Printf("Warning: can't check that there's enough space: %v\n", err)
		return nil
	}

	fmt.Println("Checking free space...")
	est := library.EstimateSpace(plan, opts.outputFormat, opts.bitrate, free)

	about := "About"
	if est.AtMost {
		about = "At most"
	}
	fmt.Printf("%s %s to write, %s available", about, formatBytes(est.Needed), formatBytes(free+est.Freed))
	if est.Freed > 0 {
		fmt.Printf(" (%s free now + %s from files deleted or replaced)", formatBytes(free), formatBytes(est.Freed))
	}
	fmt.Println()

	switch est.Fit(free) {
	case library.WontFit:
		return fmt.Errorf("not enough space on destination %q: about %s more is needed", opts.dest, formatBytes(est.Needed-est.Freed-free))
	case library.MightNotFit:
		fmt.Println("Warning: this is close to filling the destination, and might not fit.")
	}
	return nil
}

// formatBytes formats n in decimal units, as used on storage packaging.
func formatBytes(n int64) string {
	if n < 1000 {
		return fmt.Sprintf("%d bytes", n)
	}
	value, unit := float64(n)/1000, 0
	units := []string{"KB", "MB", "GB", "TB"}
	for value >= 1000 && unit < len(units)-1 {
		value /= 1000
		unit++
	}
	return fmt.Sprintf("%.1f %s", value, units[unit])
}
