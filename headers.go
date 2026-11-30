package imaging

import "bytes"

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func fixedInfo(format Format, b []byte) (ImageInfo, bool) {
	info := ImageInfo{Format: format}
	var w, h, d, frames int64
	switch format {
	case Unknown:
		return info, true
	case BMP:
		if le.Uint32(b[14:]) == 12 {
			if len(b) < 26 {
				return info, true
			}
			w = int64(le.Uint16(b[18:]))
			h = int64(le.Uint16(b[20:]))
			d = int64(le.Uint16(b[24:]))
		} else {
			if len(b) < 30 {
				return info, true
			}
			w = int64(int32(le.Uint32(b[18:])))
			h = abs(int64(int32(le.Uint32(b[22:]))))
			d = int64(le.Uint16(b[28:]))
		}
		frames = 1
	case ICO:
		if len(b) < 14 || le.Uint16(b[4:]) == 0 {
			return info, true
		}
		w, h = int64(b[6]), int64(b[7])
		if w == 0 {
			w = 256
		}
		if h == 0 {
			h = 256
		}
		d = int64(le.Uint16(b[12:]))
		frames = int64(le.Uint16(b[4:]))
	case PSD:
		if len(b) < 24 {
			return info, true
		}
		w = int64(be.Uint32(b[18:]))
		h = int64(be.Uint32(b[14:]))
		d = int64(be.Uint16(b[22:]))
		frames = 1
	case EMF:
		x := func(at int) int64 { return int64(int32(le.Uint32(b[at:]))) }
		w = x(16) - x(8) + 1
		h = x(20) - x(12) + 1
		frames = 1
	case WMF:
		if len(b) < 16 || !match(b, 0, "\x9a\xc6\xcd\xd7") || le.Uint16(b[14:]) == 0 {
			return info, true
		}
		x := func(at int) int64 { return int64(int16(le.Uint16(b[at:]))) }
		units := int64(le.Uint16(b[14:]))
		w = abs(x(10)-x(6)) * 96 / units
		h = abs(x(12)-x(8)) * 96 / units
		frames = 1
	default:
		return info, false
	}
	info.Width, info.Height = positive(w), positive(h)
	info.BitDepth, info.FrameCount = positive(d), positive(frames)
	return info, true
}

func (s *source) png(info *ImageInfo) {
	h := s.header
	if len(h) < 25 || !match(h, 8, "\x00\x00\x00\rIHDR") {
		return
	}
	info.Width = positive(int64(be.Uint32(h[16:])))
	info.Height = positive(int64(be.Uint32(h[20:])))
	info.BitDepth = positive(int64(h[24]))
	for pos := int64(33); pos <= s.size-8; {
		chunk := s.read(pos, 8)
		if len(chunk) < 8 {
			return
		}
		n := int64(be.Uint32(chunk))
		if match(chunk, 4, "IDAT") {
			info.FrameCount = positive(1)
			return
		}
		pos += 8
		if n+4 > s.size-pos || match(chunk, 4, "IEND") {
			return
		}
		if match(chunk, 4, "acTL") {
			if n == 8 {
				if data := s.read(pos, 8); len(data) == 8 {
					info.FrameCount = positive(int64(be.Uint32(data)))
				}
			}
			return
		}
		pos += n + 4
	}
}

// nextMarker skips non-marker bytes and repeated 0xff fill bytes, including
// runs that span two reads. It returns the byte after the marker code as next.
func (s *source) nextMarker(pos int64) (code byte, next int64, ok bool) {
	found := false
	for pos < s.size {
		n := int(min(int64(4096), s.size-pos))
		if pos < int64(len(s.header)) {
			n = min(n, len(s.header)-int(pos))
		}
		data := s.read(pos, n)
		if len(data) == 0 {
			break
		}
		i := 0
		if !found {
			i = bytes.IndexByte(data, 0xff)
			if i < 0 {
				pos += int64(len(data))
				continue
			}
			found = true
		}
		for ; i < len(data); i++ {
			if data[i] != 0xff {
				return data[i], pos + int64(i) + 1, true
			}
		}
		pos += int64(len(data))
	}
	return 0, pos, false
}

func (s *source) jpeg(info *ImageInfo) {
	pos := int64(2)
	for pos < s.size {
		marker, next, ok := s.nextMarker(pos)
		if !ok {
			return
		}
		pos = next
		if marker == 1 || (marker >= 0xd0 && marker <= 0xd9) {
			continue
		}
		length := s.read(pos, 2)
		if len(length) < 2 {
			return
		}
		n := int64(be.Uint16(length))
		if n < 2 || marker == 0xda {
			return
		}
		if marker >= 0xc0 && marker <= 0xcf && marker != 0xc4 && marker != 0xc8 && marker != 0xcc {
			sof := s.read(pos+2, 5)
			if len(sof) < 5 {
				return
			}
			info.Width = positive(int64(be.Uint16(sof[3:])))
			info.Height = positive(int64(be.Uint16(sof[1:])))
			info.BitDepth = positive(int64(sof[0]))
			info.FrameCount = positive(1)
			return
		}
		pos += n
	}
}
