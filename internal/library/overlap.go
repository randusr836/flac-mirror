package library

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// checkOverlap returns an error if sourceRoot is destRoot or is anywhere
// inside it. Everything in destRoot that isn't part of the mirror gets
// deleted, which would then include the source library itself.
//
// Folders are compared by identity rather than by path, so that symlinks,
// relative paths and differences in case can't hide an overlap. destRoot
// inside sourceRoot is fine: Scan skips it.
func checkOverlap(sourceRoot, destRoot string) error {
	destInfo, err := os.Stat(destRoot)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // nothing can be inside it yet
	}
	if err != nil {
		return fmt.Errorf("checking destination %q: %w", destRoot, err)
	}

	source, err := filepath.Abs(sourceRoot)
	if err == nil {
		source, err = filepath.EvalSymlinks(source)
	}
	if err != nil {
		return fmt.Errorf("checking source %q: %w", sourceRoot, err)
	}

	for dir := source; ; dir = filepath.Dir(dir) {
		info, err := os.Stat(dir)
		if err != nil {
			return fmt.Errorf("checking source %q: %w", sourceRoot, err)
		}
		if os.SameFile(info, destInfo) {
			if dir == source {
				return fmt.Errorf("source and destination are the same folder (%q): syncing could delete your source files, so choose a different destination", sourceRoot)
			}
			return fmt.Errorf("source %q is inside destination %q: syncing would delete your source files, so choose a different destination", sourceRoot, destRoot)
		}
		if filepath.Dir(dir) == dir {
			return nil
		}
	}
}
