// Package copyfile handles the non-transcoding destination writes: plain
// file copies (cover art) and playlist rewriting (.m3u/.m3u8).
package copyfile

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/randusr836/flac-mirror/internal/safename"
)

// Plain copies src to dest byte-for-byte, creating dest's parent directory
// if needed.
func Plain(src, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("creating destination directory: %w", err)
	}

	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("opening %s: %w", src, err)
	}
	defer in.Close()

	out, err := os.Create(dest)
	if err != nil {
		return fmt.Errorf("creating %s: %w", dest, err)
	}
	defer out.Close()

	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(dest)
		return fmt.Errorf("copying %s to %s: %w", src, dest, err)
	}
	return out.Close()
}

// Playlist copies src (a .m3u/.m3u8 file) to dest, with its entries
// rewritten by RenderPlaylist.
func Playlist(src, dest string, safeNames bool) error {
	data, err := RenderPlaylist(src, safeNames)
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
// they should appear on the destination: .flac references on non-comment
// lines become .mp3 so the playlist plays the transcoded files, and if
// safeNames is set, relative entries are also passed through safename.Path
// so they match the renamed files (absolute paths and URLs are left
// alone).
func RenderPlaylist(src string, safeNames bool) ([]byte, error) {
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

		if ext := filepath.Ext(line); strings.EqualFold(ext, ".flac") {
			line = line[:len(line)-len(ext)] + ".mp3"
		}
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
