// Package imaging identifies image containers and reads their header metadata.
package imaging

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
)

// checkedReader observes cancellation between reads, including short reads.
type checkedReader struct {
	ctx context.Context
	r   io.Reader
}

// Match the consecutive empty-read limit used by bufio.
const maxConsecutiveEmptyReads = 100

func (r checkedReader) Read(b []byte) (int, error) {
	for i := 0; i < maxConsecutiveEmptyReads; i++ {
		if err := r.ctx.Err(); err != nil {
			return 0, err
		}
		n, err := r.r.Read(b)
		if cancel := r.ctx.Err(); cancel != nil {
			return n, cancel
		}
		if n != 0 || err != nil || len(b) == 0 {
			return n, err
		}
	}
	return 0, io.ErrNoProgress
}

// readFull retains an error returned alongside the last requested byte.
func (r checkedReader) readFull(b []byte) (int, error) {
	n := 0
	for n < len(b) {
		k, err := r.Read(b[n:])
		n += k
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

func readPrefix(ctx context.Context, r io.Reader) ([]byte, error) {
	b := make([]byte, prefixSize)
	n, err := (checkedReader{ctx, r}).readFull(b)
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		err = io.EOF
	}
	return b[:n], err
}

func seekable(r io.Reader) (io.ReadSeeker, error) {
	if f, ok := r.(*os.File); ok {
		stat, err := f.Stat()
		if err != nil {
			return nil, err
		}
		if !stat.Mode().IsRegular() {
			return nil, nil
		}
	}
	s, _ := r.(io.ReadSeeker)
	return s, nil
}

// DetectFormatReader reads the signature from the start of a seekable input or
// the current position of a forward-only stream. It leaves the reader open.
func DetectFormatReader(ctx context.Context, r io.Reader) (Format, error) {
	if err := ctx.Err(); err != nil {
		return Unknown, err
	}
	s, err := seekable(r)
	if err != nil {
		return Unknown, err
	}
	if s != nil {
		if _, err = s.Seek(0, io.SeekStart); err != nil {
			return Unknown, err
		}
	}
	b, err := readPrefix(ctx, r)
	if err != nil && err != io.EOF {
		return Unknown, err
	}
	return DetectFormat(b), nil
}

// ProbeBytes reads metadata directly from data.
func ProbeBytes(ctx context.Context, data []byte) (ImageInfo, error) {
	return probeAt(ctx, bytes.NewReader(data), int64(len(data)))
}

// ProbeFile opens the path for the duration of the probe.
func ProbeFile(ctx context.Context, path string) (ImageInfo, error) {
	if err := ctx.Err(); err != nil {
		return ImageInfo{}, err
	}
	f, err := os.Open(path)
	if err != nil {
		return ImageInfo{}, err
	}
	defer f.Close()
	return Probe(ctx, f)
}

type seekingReaderAt struct {
	ctx context.Context
	r   io.ReadSeeker
}

func (s seekingReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if _, err := s.r.Seek(off, io.SeekStart); err != nil {
		return 0, err
	}
	return (checkedReader{s.ctx, s.r}).readFull(p)
}

// Probe reads a seekable input from its beginning. Forward-only input starts
// at its current position. Ownership of the reader stays with the caller.
func Probe(ctx context.Context, r io.Reader) (ImageInfo, error) {
	if err := ctx.Err(); err != nil {
		return ImageInfo{}, err
	}
	s, err := seekable(r)
	if err != nil {
		return ImageInfo{}, err
	}
	if s != nil {
		end, err := s.Seek(0, io.SeekEnd)
		if err != nil {
			return ImageInfo{}, err
		}
		at, ok := r.(io.ReaderAt)
		if !ok {
			at = seekingReaderAt{ctx, s}
		}
		return probeAt(ctx, at, end)
	}
	header, err := readPrefix(ctx, r)
	if err == io.EOF {
		return ProbeBytes(ctx, header)
	}
	if err != nil {
		return ImageInfo{}, err
	}
	format := DetectFormat(header)
	if info, done := fixedInfo(format, header); done {
		if err := ctx.Err(); err != nil {
			return ImageInfo{}, err
		}
		return info, nil
	}
	// Use disk to bound memory on forward-only inputs, including multi-page files.
	f, err := os.CreateTemp("", "aspose-imaging-*")
	if err != nil {
		return ImageInfo{}, err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, err = f.Write(header); err != nil {
		return ImageInfo{}, err
	}
	n, err := io.Copy(f, checkedReader{ctx, r})
	if err != nil {
		return ImageInfo{}, err
	}
	return probeAt(ctx, f, int64(len(header))+n)
}

type source struct {
	ctx    context.Context
	r      io.ReaderAt
	size   int64
	header []byte
	err    error
}

// read returns the available prefix at off. Physical I/O errors and cancellation
// are retained for the public API. Each parser bounds its own requested size.
func (s *source) read(off int64, n int) []byte {
	if s.err != nil {
		return nil
	}
	if s.err = s.ctx.Err(); s.err != nil {
		return nil
	}
	if off < 0 || off >= s.size || n <= 0 {
		return nil
	}
	n = int(min(int64(n), s.size-off))
	if off <= int64(len(s.header))-int64(n) {
		return s.header[int(off) : int(off)+n]
	}
	b := make([]byte, n)
	k, err := s.r.ReadAt(b, off)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		s.err = err
		return nil
	}
	if k < n && err == nil {
		s.err = io.ErrNoProgress
		return nil
	}
	return b[:k]
}

func probeAt(ctx context.Context, r io.ReaderAt, size int64) (ImageInfo, error) {
	s := source{ctx: ctx, r: r, size: size}
	s.header = s.read(0, prefixSize)
	format := DetectFormat(s.header)
	info, done := fixedInfo(format, s.header)
	if !done {
		switch format {
		case TIFF:
			s.tiff(&info)
		case DICOM:
			s.dicom(&info)
		case PNG:
			s.png(&info)
		case JPEG:
			s.jpeg(&info)
		case GIF:
			s.gif(&info)
		case WebP:
			s.webp(&info)
		case DjVu:
			s.djvu(&info)
		case AVIF, HEIC:
			s.heif(&info)
		}
	}
	if s.err != nil {
		return ImageInfo{}, s.err
	}
	if err := ctx.Err(); err != nil {
		return ImageInfo{}, err
	}
	return info, nil
}

// Result is the single value delivered by an asynchronous probe.
type Result struct {
	Info ImageInfo
	Err  error
}

func async(run func() (ImageInfo, error)) <-chan Result {
	result := make(chan Result, 1)
	go func() {
		defer close(result)
		info, err := run()
		result <- Result{info, err}
	}()
	return result
}

// ProbeAsync runs Probe in a goroutine. Wait for the result before reusing r.
func ProbeAsync(ctx context.Context, r io.Reader) <-chan Result {
	return async(func() (ImageInfo, error) { return Probe(ctx, r) })
}

// ProbeFileAsync runs ProbeFile in a goroutine and closes the file before delivery.
func ProbeFileAsync(ctx context.Context, path string) <-chan Result {
	return async(func() (ImageInfo, error) { return ProbeFile(ctx, path) })
}
