// Package copyfile handles the non-transcoding destination writes: plain
// file copies (cover art, and tracks that are kept as FLAC) and playlist rewriting (.m3u/.m3u8).
package copyfile

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/randusr836/flac-mirror/internal/outputformat"
	"github.com/randusr836/flac-mirror/internal/safename"
)

// Plain copies src to dest byte-for-byte, creating dest's parent directory
// if needed. The copy is written under a temporary name and only renamed to
// dest once complete: a truncated file left at dest by an interrupted run
// would be newer than src, so would pass for up to date forever. A leftover
// temporary file is just an orphan, deleted by the next run.
func Plain(src, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("creating destination directory: %w", err)
	}

	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("opening %s: %w", src, err)
	}
	defer in.Close()

	partial := dest + ".partial"
	out, err := os.Create(partial)
	if err != nil {
		return fmt.Errorf("creating %s: %w", partial, err)
	}

	_, err = io.Copy(out, in)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(partial, dest)
	}
	if err != nil {
		os.Remove(partial)
		return fmt.Errorf("copying %s to %s: %w", src, dest, err)
	}
	return nil
}

// Playlist copies src (a .m3u/.m3u8 file) to dest, with its entries
// rewritten by RenderPlaylist.
func Playlist(src, dest string, format outputformat.Format, safeNames bool) error {
	data, err := RenderPlaylist(src, format, safeNames)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("creating destination directory: %w", err)
	}
	if err := os.WriteFile(dest, data, 0o644); err != nil {
		os.Remove(dest)
		return fmt.Errorf("writing %s: %w", dest, err)
	}
	return nil
}

// RenderPlaylist reads src (a .m3u/.m3u8 file) and returns its contents as
// they should appear on the destination: tracks listed on non-comment lines
// get the name they have there in the given output format, and if
// safeNames is set, relative entries are also passed through safename.Path
// so they match the renamed files (absolute paths and URLs are left
// alone).
func RenderPlaylist(src string, format outputformat.Format, safeNames bool) ([]byte, error) {
	in, err := os.Open(src)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", src, err)
	}
	defer in.Close()

	var buf bytes.Buffer
	scanner := bufio.NewScanner(in)
	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			fmt.Fprintln(&buf, line)
			continue
		}

		line = format.TrackName(line)
		if safeNames && isRelativeEntry(trimmed) {
			line = safename.Path(strings.TrimSpace(line))
		}
		fmt.Fprintln(&buf, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading %s: %w", src, err)
	}
	return buf.Bytes(), nil
}

// isRelativeEntry reports whether a playlist entry is a relative file path
// (as opposed to a URL or an absolute Unix/Windows path).
func isRelativeEntry(entry string) bool {
	if strings.Contains(entry, "://") || strings.HasPrefix(entry, "/") || strings.HasPrefix(entry, "\\") {
		return false
	}
	if len(entry) >= 2 && entry[1] == ':' {
		return false // Windows drive letter, e.g. C:\Music
	}
	return true
}
