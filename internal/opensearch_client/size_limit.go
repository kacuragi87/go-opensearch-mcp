package opensearch_client

import (
	"errors"
	"fmt"
	"io"
	"net/http"
)

// ErrResponseTooLarge is the sentinel returned when a response body exceeds
// opensearch.max_response_size. It carries no HTTP status — the cap fires
// mid-stream, before a status is meaningful — mirroring Python's
// ResponseSizeExceededError. Classify maps it to ErrTooLarge.
var ErrResponseTooLarge = errors.New("response too large")

// sizeLimitedTransport wraps an http.RoundTripper and caps the response body
// at max bytes. Past the cap it stops reading and returns ErrResponseTooLarge,
// so an oversized dump is never fully buffered. max <= 0 means no cap.
type sizeLimitedTransport struct {
	base http.RoundTripper
	max  int64
}

func (t *sizeLimitedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	if err != nil || t.max <= 0 {
		return resp, err
	}
	resp.Body = &limitReader{rc: resp.Body, max: t.max}
	return resp, nil
}

// limitReader counts bytes read and fails past max.
type limitReader struct {
	rc    io.ReadCloser
	max   int64
	read  int64
	erred bool
	err   error
}

func (l *limitReader) Read(p []byte) (int, error) {
	if l.erred {
		return 0, l.err
	}
	n, err := l.rc.Read(p)
	l.read += int64(n)
	if l.read > l.max {
		l.erred = true
		l.err = fmt.Errorf("%w: response exceeded %d bytes", ErrResponseTooLarge, l.max)
		_ = l.rc.Close()
		return n, l.err
	}
	return n, err
}

func (l *limitReader) Close() error { return l.rc.Close() }
