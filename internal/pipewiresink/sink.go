//go:build linux && cgo

package pipewiresink

/*
#cgo pkg-config: libpipewire-0.3
#include <stdlib.h>
#include "pipewire_sink.h"
*/
import "C"

import (
	"fmt"
	"io"
	"runtime"
	"sync/atomic"
	"time"
	"unsafe"
)

type Sink struct {
	handle *C.ss_pw_sink
	closed atomic.Bool
}

func Open(name string, latency time.Duration) (*Sink, error) {
	if name == "" {
		return nil, fmt.Errorf("PipeWire sink name must not be empty")
	}
	if latency < 0 {
		return nil, fmt.Errorf("presentation latency must not be negative")
	}
	cname := C.CString(name)
	defer C.free(unsafe.Pointer(cname))
	errorBuffer := make([]byte, 256)
	handle := C.ss_pw_sink_open(cname, C.int64_t(latency.Nanoseconds()),
		(*C.char)(unsafe.Pointer(&errorBuffer[0])), C.size_t(len(errorBuffer)))
	if handle == nil {
		return nil, fmt.Errorf("open PipeWire sink: %s", C.GoString((*C.char)(unsafe.Pointer(&errorBuffer[0]))))
	}
	return &Sink{handle: handle}, nil
}

func (s *Sink) Read(buffer []byte) (int, error) {
	if len(buffer) == 0 {
		return 0, nil
	}
	for {
		if s.closed.Load() {
			return 0, io.EOF
		}
		n := int(C.ss_pw_sink_read(s.handle, (*C.uint8_t)(unsafe.Pointer(&buffer[0])), C.uint32_t(len(buffer))))
		runtime.KeepAlive(s)
		if n < 0 {
			return 0, fmt.Errorf("read PipeWire sink: errno %d", -n)
		}
		if n > 0 {
			return n, nil
		}
		time.Sleep(time.Millisecond)
	}
}

func (s *Sink) Overruns() uint64 {
	if s == nil || s.handle == nil {
		return 0
	}
	return uint64(C.ss_pw_sink_overruns(s.handle))
}

func (s *Sink) Close() error {
	if s == nil || !s.closed.CompareAndSwap(false, true) {
		return nil
	}
	C.ss_pw_sink_close(s.handle)
	s.handle = nil
	return nil
}
