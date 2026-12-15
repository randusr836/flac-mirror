package library

import (
	"encoding/binary"
	"io"
	"os"
	"time"

	"github.com/randusr836/flac-mirror/internal/diskspace"
	"github.com/randusr836/flac-mirror/internal/outputformat"
)

// SpaceEstimate is how running a Plan affects the destination's free space,
// in bytes.
type SpaceEstimate struct {
	Needed int64 // size of the files that will be written
	Freed  int64 // size of the files that will be deleted or replaced
	Margin int64 // how much more than Needed it might take

	// AtMost is set if Needed is a generous upper limit, because there was
	// so much free space that a closer estimate wasn't worth making.
	AtMost bool
}

// Fit is whether a plan fits in the space available.
type Fit int

const (
	Fits Fit = iota
	MightNotFit
	WontFit
)

// Fit compares the estimate with the destination's current free space.
// Deletions happen before anything is written, so what they free counts.
func (e SpaceEstimate) Fit(free int64) Fit {
	spare := free + e.Freed - e.Needed
	switch {
	case spare < 0:
		return WontFit
	case spare < e.Margin:
		return MightNotFit
	default:
		return Fits
	}
}

// EstimateSpace works out the space that running plan takes. The sizes of
// copied files are known. Those of transcoded tracks are estimated from
// their duration and bitrate; where that isn't possible they only add to
// the margin, so that a guess never rules out a sync.
//
// Finding the durations means opening every track, which takes around 10ms
// each on some external drives. So if free, the destination's current free
// space, is plenty whatever they are, it doesn't look.
func EstimateSpace(plan Plan, format outputformat.Format, bitrate string, free int64) SpaceEstimate {
	var est SpaceEstimate

	for _, item := range plan.ToCopy {
		est.Needed += item.SourceSize
		est.Freed += fileSize(item.DestPath)
	}
	for _, path := range plan.ToDelete {
		est.Freed += fileSize(path)
	}
	for _, path := range plan.Leftovers {
		est.Freed += fileSize(path)
	}

	var flacSize int64
	for _, item := range plan.ToTranscode {
		est.Freed += fileSize(item.DestPath)
		flacSize += item.SourceSize
	}
	// Transcoded tracks are normally well under half the size of the FLACs.
	// Allow for double, as quiet or mono FLACs can be smaller than an MP3.
	if flacSize > 0 && est.Needed+2*flacSize <= free+est.Freed {
		est.Needed += flacSize
		est.AtMost = true
		return est
	}

	for _, item := range plan.ToTranscode {
		size, ok := format.EstimateSize(flacDuration(item.SourcePath), bitrate)
		if ok {
			est.Needed += size
		} else {
			est.Margin += item.SourceSize
		}
	}
	// Tags, folders, and the part of each file's last block that goes
	// unused, which adds up with the large blocks of exFAT cards.
	est.Margin += est.Needed / 50
	return est
}

// FreeSpace returns the free space for writing to dest, which doesn't have
// to exist yet.
func FreeSpace(dest string) (int64, error) {
	dir, err := nearestExistingDir(dest)
	if err != nil {
		return 0, err
	}
	return diskspace.Free(dir)
}

// fileSize returns the size of the file at path, or 0 if there isn't one.
func fileSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

// flacDuration returns how long the FLAC file at path plays for according to
// its header, or 0 if that can't be told.
func flacDuration(path string) time.Duration {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()

	// "fLaC", a 4-byte block header, then the STREAMINFO block, which is
	// always first. 10 bytes into that are the sample rate (20 bits),
	// channels (3), bits per sample (5) and number of samples (36).
	var header [26]byte
	if _, err := io.ReadFull(f, header[:]); err != nil || string(header[:4]) != "fLaC" {
		return 0
	}
	info := binary.BigEndian.Uint64(header[18:])
	rate, samples := info>>44, info&(1<<36-1)
	if rate == 0 {
		return 0
	}
	return time.Duration(float64(samples) / float64(rate) * float64(time.Second))
}
