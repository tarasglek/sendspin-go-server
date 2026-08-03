package pipewiresink

import (
	"testing"
	"time"
)

func TestIdleSinkProducesSilence(t *testing.T) {
	sink, err := Open("sendspin-idle-silence-test", 0)
	if err != nil {
		t.Skipf("PipeWire unavailable: %v", err)
	}

	type result struct {
		data []byte
		err  error
	}
	resultChan := make(chan result, 1)
	go func() {
		buffer := make([]byte, 3840)
		n, readErr := sink.Read(buffer)
		resultChan <- result{data: buffer[:n], err: readErr}
	}()

	select {
	case got := <-resultChan:
		sink.Close()
		if got.err != nil {
			t.Fatalf("idle read failed: %v", got.err)
		}
		if len(got.data) == 0 {
			t.Fatal("idle read returned no audio")
		}
		for i, sample := range got.data {
			if sample != 0 {
				t.Fatalf("idle audio byte %d = %d, want silence", i, sample)
			}
		}
	case <-time.After(500 * time.Millisecond):
		sink.Close()
		t.Fatal("idle sink did not produce a block within 500ms")
	}
}

func TestOpenRejectsInvalidConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name    string
		latency time.Duration
	}{
		{"", 750 * time.Millisecond},
		{"native-test", -time.Millisecond},
	} {
		if sink, err := Open(tc.name, tc.latency); err == nil {
			sink.Close()
			t.Fatalf("Open(%q, %v) succeeded, want error", tc.name, tc.latency)
		}
	}
}
