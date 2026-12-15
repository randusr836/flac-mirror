//go:build !darwin && !linux && !windows

package diskspace

import "errors"

func usage(string) (free, total uint64, err error) {
	return 0, 0, errors.ErrUnsupported
}
