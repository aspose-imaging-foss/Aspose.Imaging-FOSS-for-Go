package imaging_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"reflect"
	"testing"

	imaging "github.com/aspose-imaging-foss/Aspose.Imaging-FOSS-for-Go"
)

func TestProbeRetriesIntermittentEmptyReads(t *testing.T) {
	data, err := os.ReadFile("testdata/animation.png")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	want, err := imaging.ProbeBytes(ctx, data)
	if err != nil {
		t.Fatal(err)
	}
	// Alternate an empty read with one byte, across both signature and stream copy.
	input := bytes.NewReader(data)
	empty := false
	stream := readFunc(func(p []byte) (int, error) {
		empty = !empty
		if empty {
			return 0, nil
		}
		return input.Read(p[:1])
	})
	got, err := imaging.Probe(ctx, stream)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
}

func TestCancelBetweenEmptyReads(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reads := 0
	stream := readFunc(func([]byte) (int, error) {
		reads++
		switch reads {
		case 2:
			cancel()
		case 3:
			t.Fatal("read again after cancellation")
		}
		return 0, nil
	})
	_, err := imaging.DetectFormatReader(ctx, stream)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

// Return the final bytes and their error together. Embedding ReadSeeker also
// lets the same input exercise the adapter for seekers without ReadAt.
type terminalReader struct {
	io.ReadSeeker
	err error
}

func (r terminalReader) Read(p []byte) (int, error) {
	n, err := r.ReadSeeker.Read(p)
	if n > 0 {
		return n, r.err
	}
	return n, err
}

func TestErrorWithLastSignatureByte(t *testing.T) {
	data := make([]byte, 132)
	copy(data, "BM")
	data[14] = 40
	ctx := context.Background()
	fault := errors.New("storage error")
	reader := func() terminalReader {
		return terminalReader{bytes.NewReader(data), fault}
	}
	t.Run("Probe", func(t *testing.T) {
		_, err := imaging.Probe(ctx, readFunc(reader().Read))
		if !errors.Is(err, fault) {
			t.Fatal("lost read error:", err)
		}
	})
	t.Run("DetectFormatReader", func(t *testing.T) {
		_, err := imaging.DetectFormatReader(ctx, readFunc(reader().Read))
		if !errors.Is(err, fault) {
			t.Fatal("lost read error:", err)
		}
	})
	t.Run("ReadSeeker", func(t *testing.T) {
		_, err := imaging.Probe(ctx, reader())
		if !errors.Is(err, fault) {
			t.Fatal("lost read error:", err)
		}
	})
}

func TestProbeAcceptsEOFWithFullSignatureBuffer(t *testing.T) {
	data, err := os.ReadFile("testdata/animation.png")
	if err != nil {
		t.Fatal(err)
	}
	data = data[:132]
	ctx := context.Background()
	want, err := imaging.ProbeBytes(ctx, data)
	if err != nil {
		t.Fatal(err)
	}
	done := false
	r := readFunc(func(p []byte) (int, error) {
		if done {
			t.Fatal("read again after EOF")
		}
		done = true
		return copy(p, data), io.EOF
	})
	got, err := imaging.Probe(ctx, r)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
}
