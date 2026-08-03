package server

import (
	"bytes"
	"io"
	"net/http"
	"slices"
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

func TestRawPCMSourceReadsS16StereoBlocks(t *testing.T) {
	pcm := []byte{0x00, 0x80, 0xff, 0x7f, 0x34, 0x12, 0xcc, 0xed}
	source := NewRawPCMSource(&shortReader{reader: bytes.NewReader(pcm), limit: 3})
	got := make([]int32, 4)

	n, err := source.Read(got)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if n != len(got) {
		t.Fatalf("Read returned %d samples, want %d", n, len(got))
	}
	want := []int32{-32768, 32767, 0x1234, -0x1234}
	if !slices.Equal(got, want) {
		t.Fatalf("samples = %v, want %v", got, want)
	}
	if source.SampleRate() != 48000 || source.Channels() != 2 || source.BitDepth() != 16 {
		t.Fatalf("format = %dHz/%dch/%dbit", source.SampleRate(), source.Channels(), source.BitDepth())
	}
}

type closeTrackingReader struct{ closed bool }

func (r *closeTrackingReader) Read([]byte) (int, error) { return 0, io.EOF }
func (r *closeTrackingReader) Close() error             { r.closed = true; return nil }

func TestRawPCMSourceClosesReader(t *testing.T) {
	reader := &closeTrackingReader{}
	source := NewRawPCMSource(reader)
	if err := source.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if !reader.closed {
		t.Fatal("reader was not closed")
	}
}
