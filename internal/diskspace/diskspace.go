// Package diskspace reports how much free space a filesystem has.
package diskspace

import (
	"errors"
	"fmt"
	"math"
)

// Free returns the number of bytes the current user can still write to the
// filesystem holding the existing folder dir. The error is
// errors.ErrUnsupported if that can't be found out.
func Free(dir string) (int64, error) {
	free, total, err := usage(dir)
	if err != nil {
		return 0, fmt.Errorf("getting free space of %s: %w", dir, err)
	}
	// Some network and virtual filesystems don't report their size.
	if total == 0 {
		return 0, fmt.Errorf("getting free space of %s: %w", dir, errors.ErrUnsupported)
	}
	return int64(min(free, math.MaxInt64)), nil
}
