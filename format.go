package imaging

import (
	"encoding/binary"
	"math"
)

// Format identifies the image container, independently of its file extension.
type Format string

const (
	Unknown Format = "UNKNOWN"
	PNG     Format = "PNG"
	JPEG    Format = "JPEG"
	GIF     Format = "GIF"
	BMP     Format = "BMP"
	WebP    Format = "WEBP"
	ICO     Format = "ICO"
	TIFF    Format = "TIFF"
	PSD     Format = "PSD"
	EMF     Format = "EMF"
	WMF     Format = "WMF"
	DICOM   Format = "DICOM"
	DjVu    Format = "DJVU"
	AVIF    Format = "AVIF"
	HEIC    Format = "HEIC"
)

// ImageInfo contains the supported metadata. An unavailable numeric field is nil.
type ImageInfo struct {
	Format     Format
	Width      *int
	Height     *int
	BitDepth   *int
	FrameCount *int
}

var le = binary.LittleEndian
var be = binary.BigEndian

const prefixSize = 132

func positive(v int64) *int {
	if v <= 0 || v > math.MaxInt32 {
		return nil
	}
	n := int(v)
	return &n
}

func match(b []byte, off int, s string) bool {
	return off+len(s) <= len(b) && string(b[off:off+len(s)]) == s
}

// DetectFormat inspects at most the first 132 bytes.
func DetectFormat(b []byte) Format {
	b = b[:min(len(b), prefixSize)]
	switch {
	case match(b, 0, "\x89PNG\r\n\x1a\n"):
		return PNG
	case match(b, 0, "\xff\xd8\xff"):
		return JPEG
	case match(b, 0, "GIF87a") || match(b, 0, "GIF89a"):
		return GIF
	case len(b) >= 18 && match(b, 0, "BM"):
		n := le.Uint32(b[14:])
		if n == 12 || (n >= 16 && n <= 64) || n == 108 || n == 124 {
			return BMP
		}
	}
	switch {
	case match(b, 0, "RIFF") && match(b, 8, "WEBP"):
		return WebP
	case match(b, 0, "\x00\x00\x01\x00"):
		return ICO
	case match(b, 0, "II*\x00") || match(b, 0, "MM\x00*"):
		return TIFF
	case match(b, 0, "8BPS"):
		return PSD
	case match(b, 0, "\x01\x00\x00\x00") && match(b, 40, " EMF"):
		return EMF
	case isWMF(b):
		return WMF
	case match(b, 128, "DICM"):
		return DICOM
	case match(b, 0, "AT&TFORM"):
		return DjVu
	case len(b) >= 12 && match(b, 4, "ftyp"):
		major := string(b[8:12])
		switch major {
		case "heic", "heix", "hevc", "hevx", "heim", "heis", "hevm", "hevs":
			return HEIC
		case "avif", "avis":
			return AVIF
		}
		end := int64(len(b))
		if n := le.Uint32(b); n != 0 {
			end = min(end, int64(n))
		}
		for i := 16; int64(i+4) <= end; i += 4 {
			if match(b, i, "avif") || match(b, i, "avis") {
				return AVIF
			}
		}
		if major == "mif1" || major == "mif2" {
			return HEIC
		}
	}
	return Unknown
}

func isWMF(b []byte) bool {
	if len(b) < 6 {
		return false
	}
	if match(b, 0, "\x9a\xc6\xcd\xd7") {
		return true
	}
	kind, headerWords, version := le.Uint16(b), le.Uint16(b[2:]), le.Uint16(b[4:])
	return (kind == 1 || kind == 2) && headerWords == 9 && (version == 0x100 || version == 0x300)
}
