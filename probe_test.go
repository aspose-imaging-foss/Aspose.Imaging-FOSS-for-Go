package imaging_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/csv"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"

	imaging "github.com/aspose-imaging-foss/Aspose.Imaging-FOSS-for-Go"
)

type shortStream struct{ r *bytes.Reader }

func (s shortStream) Read(b []byte) (int, error) { return s.r.Read(b[:min(3, len(b))]) }

func number(t *testing.T, text string) *int {
	t.Helper()
	if text == "" {
		return nil
	}
	n, err := strconv.Atoi(text)
	if err != nil {
		t.Fatal(err)
	}
	return &n
}

func TestReferenceSamples(t *testing.T) {
	f, err := os.Open("testdata/reference-samples.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, row := range rows[1:] {
		t.Run(row[0], func(t *testing.T) {
			data, err := base64.StdEncoding.DecodeString(row[1])
			if err != nil {
				t.Fatal(err)
			}
			want := imaging.ImageInfo{Format: imaging.Format(row[2]), Width: number(t, row[3]), Height: number(t, row[4]), BitDepth: number(t, row[5]), FrameCount: number(t, row[6])}
			check := func(got imaging.ImageInfo, err error) {
				t.Helper()
				if err != nil || !reflect.DeepEqual(want, got) {
					t.Fatalf("expected %v, got %v (error %v)", row[2:], got, err)
				}
			}
			if format := imaging.DetectFormat(data); format != want.Format {
				t.Fatal(format)
			}
			r := bytes.NewReader(data)
			r.Seek(0, io.SeekEnd)
			if format, err := imaging.DetectFormatReader(ctx, r); err != nil || format != want.Format {
				t.Fatal(format, err)
			}
			check(imaging.ProbeBytes(ctx, data))
			check(imaging.Probe(ctx, r))
			check(imaging.Probe(ctx, shortStream{bytes.NewReader(data)}))
			path := filepath.Join(t.TempDir(), "image")
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			check(imaging.ProbeFile(ctx, path))
			result := <-imaging.ProbeFileAsync(ctx, path)
			check(result.Info, result.Err)
			cancelled, stop := context.WithCancel(ctx)
			stop()
			result = <-imaging.ProbeAsync(cancelled, r)
			if !errors.Is(result.Err, context.Canceled) {
				t.Fatal(result.Err)
			}
		})
	}
}

func TestEncodedFiles(t *testing.T) {
	for _, sample := range []struct {
		path         string
		format       imaging.Format
		w, h, frames int
	}{
		{"animation.png", imaging.PNG, 12, 7, 2}, {"animation.webp", imaging.WebP, 12, 7, 3},
		{"primary.avif", imaging.AVIF, 73, 41, 0}, {"cropped.heic", imaging.HEIC, 74, 64, 0},
	} {
		t.Run(sample.path, func(t *testing.T) {
			info, err := imaging.ProbeFile(context.Background(), filepath.Join("testdata", sample.path))
			if err != nil || info.Format != sample.format || info.Width == nil || *info.Width != sample.w || info.Height == nil || *info.Height != sample.h {
				t.Fatal(info, err)
			}
			if sample.frames == 0 && info.FrameCount != nil || sample.frames != 0 && (info.FrameCount == nil || *info.FrameCount != sample.frames) {
				t.Fatal(info.FrameCount)
			}
		})
	}
}

func TestCancellationBeforeFileOpen(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	path := filepath.Join(t.TempDir(), "missing")
	result := <-imaging.ProbeFileAsync(ctx, path)
	if !errors.Is(result.Err, context.Canceled) {
		t.Fatal(result.Err)
	}
	if _, err := imaging.ProbeFile(context.Background(), path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

type readFunc func([]byte) (int, error)

func (f readFunc) Read(p []byte) (int, error) { return f(p) }

func TestCancellationDuringStreamCopy(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	t.Setenv("TMP", dir)
	t.Setenv("TEMP", dir)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	prefix := make([]byte, 132)
	copy(prefix, "II*\x00")
	tail := readFunc(func(p []byte) (int, error) { cancel(); return 1, nil })
	results := imaging.ProbeAsync(ctx, io.MultiReader(bytes.NewReader(prefix), tail))
	if got := <-results; !errors.Is(got.Err, context.Canceled) {
		t.Fatal(got)
	}
	if _, open := <-results; open {
		t.Fatal("unexpected second result")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}

func TestReadErrors(t *testing.T) {
	fail := errors.New("read failed")
	_, err := imaging.Probe(context.Background(), readFunc(func([]byte) (int, error) { return 0, fail }))
	if !errors.Is(err, fail) {
		t.Fatal(err)
	}
	_, err = imaging.Probe(context.Background(), readFunc(func([]byte) (int, error) { return 0, nil }))
	if !errors.Is(err, io.ErrNoProgress) {
		t.Fatal(err)
	}
}

func FuzzProbe(f *testing.F) {
	file, err := os.Open("testdata/reference-samples.csv")
	if err != nil {
		f.Fatal(err)
	}
	rows, err := csv.NewReader(file).ReadAll()
	file.Close()
	if err != nil {
		f.Fatal(err)
	}
	for _, row := range rows[1:] {
		sample, err := base64.StdEncoding.DecodeString(row[1])
		if err != nil {
			f.Fatal(err)
		}
		f.Add(sample)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		got, err := imaging.ProbeBytes(context.Background(), b)
		if err != nil || got.Format != imaging.DetectFormat(b) {
			t.Fatal(got, err)
		}
		for _, v := range []*int{got.Width, got.Height, got.BitDepth, got.FrameCount} {
			if v != nil && *v <= 0 {
				t.Fatal(*v)
			}
		}
	})
}

// This stream exposes the interval during which the caller still owns a
// blocked read. The async result must arrive after that read returns.
func TestAsyncWaitsForActiveRead(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{})
	release := make(chan struct{})
	results := imaging.ProbeAsync(ctx, readFunc(func(p []byte) (int, error) {
		close(started)
		<-release
		return 0, io.EOF
	}))
	<-started
	cancel()
	select {
	case <-results:
		close(release)
		t.Fatal("completed while the read was blocked")
	default:
	}
	close(release)
	if result := <-results; !errors.Is(result.Err, context.Canceled) {
		t.Fatal(result.Err)
	}
}

type seekOnly struct{ io.ReadSeeker }

func TestSeekOnlyAndPipeInputs(t *testing.T) {
	b, err := os.ReadFile("testdata/cropped.heic")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	expected, err := imaging.ProbeBytes(ctx, b)
	if err != nil {
		t.Fatal(err)
	}
	s := bytes.NewReader(b)
	s.Seek(30, io.SeekStart)
	got, err := imaging.Probe(ctx, seekOnly{s})
	if err != nil || !reflect.DeepEqual(expected, got) {
		t.Fatal(got, err)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	result := imaging.ProbeAsync(ctx, r)
	_, writeErr := w.Write(b)
	closeErr := w.Close()
	if writeErr != nil || closeErr != nil {
		t.Fatal(writeErr, closeErr)
	}
	if value := <-result; value.Err != nil || !reflect.DeepEqual(value.Info, expected) {
		t.Fatal(value)
	}
}
