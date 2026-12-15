package diskspace

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestFree(t *testing.T) {
	free, err := Free(t.TempDir())
	if errors.Is(err, errors.ErrUnsupported) {
		t.Skip("not supported on this platform")
	}
	if err != nil || free <= 0 {
		t.Errorf("Free = %d, %v; want some free space", free, err)
	}

	if _, err := Free(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("expected an error for a missing folder")
	}
}
