package storage

import (
	"errors"
	"io"
)

var ErrQuotaExceeded = errors.New("upload exceeds the server's quota")

// QuotaReader counts bytes and fails as soon as more than Remaining have been read,
// so an upload is stopped while streaming instead of after it is fully written.
type QuotaReader struct {
	R         io.Reader
	Remaining int64
	N         int64
}

func (q *QuotaReader) Read(p []byte) (int, error) {
	n, err := q.R.Read(p)
	q.N += int64(n)
	if q.N > q.Remaining {
		return n, ErrQuotaExceeded
	}
	return n, err
}
