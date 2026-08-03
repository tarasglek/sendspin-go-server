// ABOUTME: Raw fixed-format PCM source for low-latency pipe and stdin bridges
// ABOUTME: Reads exact 48 kHz stereo S16LE blocks into Sendspin's aligned sample format
package server

import (
	"encoding/binary"
	"io"
)

// RawPCMSource reads fixed 48 kHz stereo S16LE PCM from a stream.
type RawPCMSource struct {
	reader io.Reader
}

func NewRawPCMSource(reader io.Reader) *RawPCMSource {
	return &RawPCMSource{reader: reader}
}

func (s *RawPCMSource) Read(samples []int32) (int, error) {
	buf := make([]byte, len(samples)*2)
	n, err := readFull(s.reader, buf)
	count := n / 2
	for i := 0; i < count; i++ {
		sample := int16(binary.LittleEndian.Uint16(buf[i*2:]))
		samples[i] = int32(sample)
	}
	return count, err
}

func (s *RawPCMSource) SampleRate() int { return 48000 }
func (s *RawPCMSource) Channels() int   { return 2 }
func (s *RawPCMSource) BitDepth() int   { return 16 }
func (s *RawPCMSource) Metadata() (string, string, string) {
	return "PipeWire", "Sendspin Speakers", "Live PCM"
}
func (s *RawPCMSource) Close() error { return nil }
