// Package copyfile handles the non-transcoding destination writes: plain
// file copies (cover art, and tracks that are kept as FLAC) and playlist rewriting (.m3u/.m3u8).
package copyfile

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	"github.com/randusr836/flac-mirror/internal/outputformat"
	"github.com/randusr836/flac-mirror/internal/safename"
)

// Plain copies src to dest byte-for-byte, creating dest's parent directory
// if needed. The copy is written under a temporary name and only renamed to
// dest once complete: a truncated file left at dest by an interrupted run
// would be newer than src, so would pass for up to date forever. If ctx is
// cancelled the copy is abandoned.
func Plain(ctx context.Context, src, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("creating destination directory: %w", err)
	}

	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("opening %s: %w", src, err)
	}
	defer in.Close()

	// Not derived from dest's name, which may already be as long as the
	// filesystem allows.
	out, err := os.CreateTemp(filepath.Dir(dest), partialPrefix+"*"+partialSuffix)
	if err != nil {
		return fmt.Errorf("creating temporary file for %s: %w", dest, err)
	}
	partial := out.Name()
	_ = out.Chmod(0o644) // CreateTemp makes it private; FAT may not support this

	_, err = io.Copy(out, ctxReader{ctx, in})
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

// WriteFile writes data to dest, creating its directory if needed. Like
// Plain, it writes under a temporary name and renames that to dest only
// once complete, so dest is never left half written.
func WriteFile(dest string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("creating directory for %s: %w", dest, err)
	}
	out, err := os.CreateTemp(filepath.Dir(dest), partialPrefix+"*"+partialSuffix)
	if err != nil {
		return fmt.Errorf("creating temporary file for %s: %w", dest, err)
	}
	partial := out.Name()
	_ = out.Chmod(0o644) // CreateTemp makes it private; FAT may not support this

	_, err = out.Write(data)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(partial, dest)
	}
	if err != nil {
		os.Remove(partial)
		return fmt.Errorf("writing %s: %w", dest, err)
	}
	return nil
}

// Temporary files written by Plain and WriteFile are named partialPrefix +
// random digits + partialSuffix.
const (
	partialPrefix = ".flacmirror-"
	partialSuffix = ".partial"
)

// IsPartial reports whether name is that of a temporary file written by
// Plain. One that's still there on a later run was left by an interrupted
// copy.
func IsPartial(name string) bool {
	return strings.HasPrefix(name, partialPrefix) && strings.HasSuffix(name, partialSuffix)
}

// ctxReader is a reader that fails once ctx is cancelled.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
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

// PlaylistEntries returns the relative file paths src (a .m3u/.m3u8 file)
// lists, as written: relative to src's folder, with either kind of slash.
// Comments, URLs and absolute paths are left out. Entries are returned as
// UTF-8: those that aren't already are taken to be Windows-1252, as plain
// .m3u files written on Windows often are.
func PlaylistEntries(src string) ([]string, error) {
	in, err := os.Open(src)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", src, err)
	}
	defer in.Close()

	var entries []string
	scanner := bufio.NewScanner(in)
	for first := true; scanner.Scan(); first = false {
		entry := strings.TrimSpace(scanner.Text())
		if first {
			entry = strings.TrimPrefix(entry, "\ufeff") // byte order mark
		}
		if entry == "" || strings.HasPrefix(entry, "#") || !isRelativeEntry(entry) {
			continue
		}
		if !utf8.ValidString(entry) {
			if decoded, err := charmap.Windows1252.NewDecoder().String(entry); err == nil {
				entry = decoded
			}
		}
		entries = append(entries, entry)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading %s: %w", src, err)
	}
	return entries, nil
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
