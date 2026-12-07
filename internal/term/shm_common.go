package term

import (
	"fmt"
	"io"
	"os"
)

// readShmFile reads a bounded slice of a shared-memory object. size 0 means
// "until EOF", capped by maxImageBytes; offset is the byte offset requested by
// kitty's O key.
func readShmFile(f *os.File, size, offset int) ([]byte, error) {
	if offset < 0 || size < 0 {
		return nil, fmt.Errorf("invalid shared memory range")
	}
	limit := size
	if limit == 0 {
		limit = maxImageBytes
	}
	if limit > maxImageBytes {
		return nil, fmt.Errorf("shared memory object is too large")
	}
	if _, err := f.Seek(int64(offset), io.SeekStart); err != nil {
		return nil, fmt.Errorf("cannot seek shared memory")
	}
	raw, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return nil, fmt.Errorf("cannot read shared memory")
	}
	if len(raw) > limit {
		return nil, fmt.Errorf("shared memory object is too large")
	}
	return raw, nil
}
