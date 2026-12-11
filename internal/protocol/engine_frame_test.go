package protocol

import (
	"bytes"
	"compress/zlib"
	"errors"
	"io"
	"math"
	"runtime"
	"testing"
	"testing/iotest"
)

// maxFrameLen is the longest frame the 2 byte size field can describe.
const maxFrameLen = 2 + math.MaxUint16

// largestPlain is the longest payload a frame carries as it is.
const largestPlain = math.MaxUint16 - MinFrameSize

// chunkReader hands out its data in the given chunks, one per Read, the way
// a socket delivers a stream cut at arbitrary points.
type chunkReader struct{ chunks [][]byte }

func (r *chunkReader) Read(p []byte) (int, error) {
	for len(r.chunks) > 0 && len(r.chunks[0]) == 0 {
		r.chunks = r.chunks[1:]
	}
	if len(r.chunks) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.chunks[0])
	r.chunks[0] = r.chunks[0][n:]
	return n, nil
}

// pattern is a payload of n bytes that zlib compresses well.
func pattern(n int) []byte {
	payload := make([]byte, n)
	for i := range payload {
		payload[i] = byte(i % 7)
	}
	return payload
}

// checkFrame fails unless frame is the plain frame of id, index and payload.
func checkFrame(t *testing.T, frame []byte, id, index int, payload []byte) {
	t.Helper()
	if len(frame) != HeaderSize+len(payload) {
		t.Fatalf("frame of %d bytes, want %d", len(frame), HeaderSize+len(payload))
	}
	if size, err := FrameSize(frame); err != nil || size != len(frame) {
		t.Errorf("size field gives %d (%v), want %d", size, err, len(frame))
	}
	if frame[2] != 0x00 {
		t.Errorf("flag %#x, want 0 (not compressed)", frame[2])
	}
	if header := ParseHeader(frame); header.ID != id || header.Index != index {
		t.Errorf("header %+v, want id %d and index %d", header, id, index)
	}
	if !bytes.Equal(frame[HeaderSize:], payload) {
		t.Errorf("payload %x, want %x", frame[HeaderSize:], payload)
	}
}

// TestEngine_Frame_RoundTrip: a frame written by AppendFrame reads back
// whole with its id, index and payload, and nothing is left behind it.
func TestEngine_Frame_RoundTrip(t *testing.T) {
	cases := []struct {
		name      string
		id, index int
		payload   []byte
	}{
		{"empty payload", 10020, 0, nil},
		{"small payload", 10800, 1, []byte{0x08, 0x01, 0x12, 0x02, 'E', 'N'}},
		{"largest id and index", math.MaxUint16, math.MaxUint16, []byte{0x08, 0x2a}},
		{"largest plain payload", 12001, 7, pattern(largestPlain)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := bytes.NewReader(frameOf(t, nil, tc.id, tc.index, tc.payload))
			frame, err := ReadFrame(r)
			if err != nil {
				t.Fatal(err)
			}
			checkFrame(t, frame, tc.id, tc.index, tc.payload)
			if _, err := ReadFrame(r); err != io.EOF {
				t.Errorf("after the frame: %v, want io.EOF", err)
			}
		})
	}
}

// TestEngine_Frame_CompressedWhenTooLarge: a payload the size field can't
// describe goes zlib compressed and flagged, and inflates back to itself.
func TestEngine_Frame_CompressedWhenTooLarge(t *testing.T) {
	payload := pattern(largestPlain + 1)
	frame, err := ReadFrame(bytes.NewReader(frameOf(t, nil, 12001, 3, payload)))
	if err != nil {
		t.Fatal(err)
	}
	if frame[2] != 0x01 {
		t.Fatalf("flag %#x, want 1 (compressed)", frame[2])
	}
	if header := ParseHeader(frame); header.ID != 12001 || header.Index != 3 {
		t.Errorf("header %+v, want id 12001 and index 3", header)
	}
	inflater, err := zlib.NewReader(bytes.NewReader(frame[HeaderSize:]))
	if err != nil {
		t.Fatal(err)
	}
	inflated, err := io.ReadAll(inflater)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(inflated, payload) {
		t.Errorf("inflated %d bytes, not the %d sent", len(inflated), len(payload))
	}
}

// TestEngine_Frame_SeveralInOneBuffer: AppendFrame keeps what dst already
// has, and the frames of one buffer read back one by one.
func TestEngine_Frame_SeveralInOneBuffer(t *testing.T) {
	first, second := []byte{0x08, 0x01}, []byte{0x08, 0x02, 0x10, 0x03}
	buffer := frameOf(t, nil, 11000, 1, first)
	buffer = frameOf(t, buffer, 11001, 1, second)
	r := bytes.NewReader(buffer)
	frame, err := ReadFrame(r)
	if err != nil {
		t.Fatal(err)
	}
	checkFrame(t, frame, 11000, 1, first)
	if frame, err = ReadFrame(r); err != nil {
		t.Fatal(err)
	}
	checkFrame(t, frame, 11001, 1, second)
	if _, err := ReadFrame(r); err != io.EOF {
		t.Errorf("after the frames: %v, want io.EOF", err)
	}
}

// TestEngine_Frame_Truncated: a stream that ends between frames is a clean
// end (io.EOF); one cut anywhere inside a frame, even right after its size
// field, is io.ErrUnexpectedEOF, so the two can be told apart.
func TestEngine_Frame_Truncated(t *testing.T) {
	frame := frameOf(t, nil, 10800, 1, []byte{0x08, 0x01, 0x12, 0x02, 'E', 'N'})
	for cut := 0; cut < len(frame); cut++ {
		want := io.ErrUnexpectedEOF
		if cut == 0 {
			want = io.EOF
		}
		got, err := ReadFrame(bytes.NewReader(frame[:cut]))
		if err != want || got != nil {
			t.Errorf("%d of %d bytes: %v, frame %x; want %v and no frame", cut, len(frame), err, got, want)
		}
	}
}

// TestEngine_Frame_SizeBelowHeader: a size field too small to hold the rest
// of the header is refused before anything else is read.
func TestEngine_Frame_SizeBelowHeader(t *testing.T) {
	for size := 0; size < MinFrameSize; size++ {
		stream := append([]byte{0x00, byte(size)}, make([]byte, 16)...)
		r := bytes.NewReader(stream)
		if frame, err := ReadFrame(r); err == nil || frame != nil {
			t.Errorf("size %d: frame %x, error %v; want an error", size, frame, err)
		}
		if read := len(stream) - r.Len(); read != 2 {
			t.Errorf("size %d: %d bytes read, want only the size field", size, read)
		}
	}
	frame, err := ReadFrame(bytes.NewReader([]byte{0x00, MinFrameSize, 0x00, 0x27, 0x10, 0x00, 0x00}))
	if err != nil {
		t.Fatalf("size %d (an empty payload): %v", MinFrameSize, err)
	}
	checkFrame(t, frame, 10000, 0, nil)
}

// TestEngine_Frame_LargestSize: the largest size field reads a frame of
// maxFrameLen bytes, and one that announces it and stops there takes no
// more memory than that one frame.
func TestEngine_Frame_LargestSize(t *testing.T) {
	stream := frameOf(t, nil, 12001, 1, pattern(largestPlain))
	if size, err := FrameSize(stream); err != nil || size != maxFrameLen {
		t.Fatalf("size field gives %d (%v), want %d", size, err, maxFrameLen)
	}
	frame, err := ReadFrame(bytes.NewReader(stream))
	if err != nil || len(frame) != maxFrameLen {
		t.Fatalf("frame of %d bytes (%v), want %d", len(frame), err, maxFrameLen)
	}

	announced := []byte{0xff, 0xff, 0x00}
	const runs = 64
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for range runs {
		if _, err := ReadFrame(bytes.NewReader(announced)); err != io.ErrUnexpectedEOF {
			t.Fatalf("announced and cut: %v, want io.ErrUnexpectedEOF", err)
		}
	}
	runtime.ReadMemStats(&after)
	if perRead := (after.TotalAlloc - before.TotalAlloc) / runs; perRead > 2*maxFrameLen {
		t.Errorf("%d bytes allocated per read, want at most %d", perRead, 2*maxFrameLen)
	}
}

// TestEngine_Frame_SplitAcrossReads: frames arrive whole whatever the reads
// that deliver them, cut at every point of the stream or a byte at a time.
func TestEngine_Frame_SplitAcrossReads(t *testing.T) {
	first, second := []byte{0x08, 0x01, 0x12, 0x02, 'E', 'N'}, []byte{0x08, 0x2a}
	stream := frameOf(t, frameOf(t, nil, 10800, 1, first), 10020, 2, second)
	readBoth := func(t *testing.T, r io.Reader) {
		t.Helper()
		frame, err := ReadFrame(r)
		if err != nil {
			t.Fatal(err)
		}
		checkFrame(t, frame, 10800, 1, first)
		if frame, err = ReadFrame(r); err != nil {
			t.Fatal(err)
		}
		checkFrame(t, frame, 10020, 2, second)
		if _, err := ReadFrame(r); err != io.EOF {
			t.Errorf("after the frames: %v, want io.EOF", err)
		}
	}
	for cut := 1; cut < len(stream); cut++ {
		readBoth(t, &chunkReader{chunks: [][]byte{bytes.Clone(stream[:cut]), bytes.Clone(stream[cut:])}})
	}
	readBoth(t, iotest.OneByteReader(bytes.NewReader(stream)))
	readBoth(t, iotest.HalfReader(bytes.NewReader(stream)))
	readBoth(t, iotest.DataErrReader(bytes.NewReader(stream)))
}

// TestEngine_Frame_ReadError: an error of the reader inside a frame is the
// one ReadFrame returns, with no frame.
func TestEngine_Frame_ReadError(t *testing.T) {
	failed := errors.New("connection reset")
	frame := frameOf(t, nil, 10800, 1, []byte{0x08, 0x01})
	for _, cut := range []int{0, 1, 2, HeaderSize} {
		r := io.MultiReader(bytes.NewReader(frame[:cut]), iotest.ErrReader(failed))
		if got, err := ReadFrame(r); err != failed || got != nil {
			t.Errorf("failing after %d bytes: %v, frame %x; want %v and no frame", cut, err, got, failed)
		}
	}
}

// FuzzEngine_Frame_Read reads any stream as frames, the way the server reads
// a connection: it never panics, never takes more than one frame's worth of
// memory for a frame, hands out exactly the bytes of the stream, and every
// frame it reads writes back to the same bytes.
func FuzzEngine_Frame_Read(f *testing.F) {
	f.Add(frameOf(f, nil, 10800, 1, []byte{0x08, 0x01, 0x12, 0x02, 'E', 'N'}))
	f.Add(frameOf(f, nil, 10020, 0, nil))
	f.Add(frameOf(f, frameOf(f, nil, 11000, 1, []byte{0x08, 0x01}), 11001, 2, []byte{0x08, 0x02}))
	f.Add(frameOf(f, nil, 12001, 3, pattern(largestPlain+1)))
	f.Add([]byte{})
	f.Add([]byte{0x00})
	f.Add([]byte{0x00, 0x04, 0x00, 0x2a, 0x30})
	f.Add([]byte{0x00, MinFrameSize})
	f.Add([]byte{0xff, 0xff, 0x00, 0x2a, 0x30, 0x00, 0x01})
	f.Add([]byte("GET / HTTP/1.1\r\n\r\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) >= 2 {
			if size, err := FrameSize(data); err == nil && (size < HeaderSize || size > maxFrameLen) {
				t.Fatalf("size field %x gives %d, want %d to %d", data[:2], size, HeaderSize, maxFrameLen)
			}
		}
		r := bytes.NewReader(data)
		read := 0
		for {
			frame, err := ReadFrame(r)
			if err != nil {
				if frame != nil {
					t.Errorf("a frame of %d bytes with the error %v", len(frame), err)
				}
				if left := len(data) - read; (left == 0) != (err == io.EOF) {
					t.Errorf("%d bytes left after the last frame, and the error is %v", left, err)
				}
				return
			}
			if len(frame) < HeaderSize || cap(frame) > maxFrameLen {
				t.Fatalf("frame of %d bytes in %d, want %d to %d", len(frame), cap(frame), HeaderSize, maxFrameLen)
			}
			if read+len(frame) > len(data) || !bytes.Equal(frame, data[read:read+len(frame)]) {
				t.Fatalf("frame %x is not the next %d bytes of the stream", frame, len(frame))
			}
			read += len(frame)
			if size, err := FrameSize(frame); err != nil || size != len(frame) {
				t.Fatalf("size field gives %d (%v) for a frame of %d bytes", size, err, len(frame))
			}
			header := ParseHeader(frame)
			again := frameOf(t, nil, header.ID, header.Index, frame[HeaderSize:])
			again[2] = frame[2] // the flag is the sender's
			if !bytes.Equal(again, frame) {
				t.Fatalf("frame %x writes back as %x", frame, again)
			}
		}
	})
}

// frameOf is AppendFrame for a payload that fits.
func frameOf(t testing.TB, dst []byte, id, index int, payload []byte) []byte {
	t.Helper()
	frame, err := AppendFrame(dst, id, index, payload)
	if err != nil {
		t.Fatal(err)
	}
	return frame
}

// TestEngine_Frame_TooLarge: a payload that doesn't fit even compressed is
// refused and dst left as it was, not framed with a wrong size.
func TestEngine_Frame_TooLarge(t *testing.T) {
	payload := make([]byte, 200000)
	state := uint32(1)
	for i := range payload {
		state = state*1664525 + 1013904223
		payload[i] = byte(state >> 24)
	}
	dst := []byte{1, 2, 3}
	got, err := AppendFrame(dst, 12001, 1, payload)
	if !errors.Is(err, ErrFrameTooLarge) {
		t.Fatalf("error %v, expected ErrFrameTooLarge", err)
	}
	if !bytes.Equal(got, dst) {
		t.Errorf("dst changed to %d bytes", len(got))
	}
}
