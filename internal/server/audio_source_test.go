package server

import (
	"bytes"
	"io"
	"net/http"
	"testing"
	"time"
)

type shortReader struct {
	reader *bytes.Reader
	limit  int
}

func (r *shortReader) Read(p []byte) (int, error) {
	if len(p) > r.limit {
		p = p[:r.limit]
	}
	return r.reader.Read(p)
}

func TestReadFullFillsAcrossShortReads(t *testing.T) {
	want := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	got := make([]byte, len(want))
	n, err := readFull(&shortReader{reader: bytes.NewReader(want), limit: 3}, got)
	if err != nil {
		t.Fatalf("readFull returned error: %v", err)
	}
	if n != len(want) {
		t.Fatalf("readFull read %d bytes, want %d", n, len(want))
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("readFull read %v, want %v", got, want)
	}
}

func TestReadFullReturnsPartialDataAtEOF(t *testing.T) {
	got := make([]byte, 8)
	n, err := readFull(bytes.NewReader([]byte{1, 2, 3}), got)
	if err != io.EOF {
		t.Fatalf("readFull error = %v, want EOF", err)
	}
	if n != 3 {
		t.Fatalf("readFull read %d bytes, want 3", n)
	}
}

func TestStreamingHTTPClientDoesNotExpireResponseBody(t *testing.T) {
	client := newStreamingHTTPClient()
	if client.Timeout != 0 {
		t.Fatalf("streaming client timeout = %v, want no whole-response timeout", client.Timeout)
	}
	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("streaming client transport = %T, want *http.Transport", client.Transport)
	}
	if transport.ResponseHeaderTimeout != 30*time.Second {
		t.Fatalf("response header timeout = %v, want 30s", transport.ResponseHeaderTimeout)
	}
}
