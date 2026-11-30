package imaging

func paletteSize(flags byte) int64 {
	if flags&0x80 == 0 {
		return 0
	}
	return 6 << (flags & 7)
}

func (s *source) gif(info *ImageInfo) {
	h := s.header
	if len(h) < 13 {
		return
	}
	info.Width = positive(int64(le.Uint16(h[6:])))
	info.Height = positive(int64(le.Uint16(h[8:])))
	var frames int64
	pos := 13 + paletteSize(h[10])
	for pos < s.size {
		tag := s.read(pos, 1)
		if len(tag) == 0 {
			return
		}
		pos++
		switch tag[0] {
		case 0x21:
			pos++ // Extension label.
		case 0x2c:
			descriptor := s.read(pos, 9)
			if len(descriptor) < 9 {
				return
			}
			frames++
			info.FrameCount = positive(frames)
			pos += 10 + paletteSize(descriptor[8]) // Descriptor, local palette and LZW code size.
		default:
			return
		}
		for {
			length := s.read(pos, 1)
			if len(length) == 0 {
				return
			}
			pos += 1 + int64(length[0])
			if length[0] == 0 {
				break
			}
		}
	}
}

func (s *source) webp(info *ImageInfo) {
	h := s.header
	var w, height int64
	frames := positive(1)
	switch {
	case len(h) >= 30 && match(h, 12, "VP8 ") && match(h, 23, "\x9d\x01\x2a"):
		w = int64(le.Uint16(h[26:]) & 0x3fff)
		height = int64(le.Uint16(h[28:]) & 0x3fff)
	case len(h) >= 25 && match(h, 12, "VP8L") && h[20] == 0x2f:
		bits := le.Uint32(h[21:])
		w = int64(bits&0x3fff) + 1
		height = int64((bits>>14)&0x3fff) + 1
	case len(h) >= 30 && match(h, 12, "VP8X"):
		uint24 := func(p []byte) int64 { return int64(le.Uint16(p)) | int64(p[2])<<16 }
		w = 1 + uint24(h[24:])
		height = 1 + uint24(h[27:])
		if h[20]&2 != 0 {
			frames = s.webpFrames(int64(le.Uint32(h[4:]))+8, int64(le.Uint32(h[16:])))
		}
	default:
		return
	}
	info.Width, info.Height, info.FrameCount = positive(w), positive(height), frames
}

func (s *source) webpFrames(end, headerSize int64) *int {
	pos := 20 + headerSize + headerSize%2
	if headerSize < 10 || pos > end || end > s.size {
		return nil
	}
	var frames int64
	anim := false
	for pos < end {
		if end-pos < 8 {
			return nil
		}
		h := s.read(pos, 8)
		if len(h) < 8 {
			return nil
		}
		n := int64(le.Uint32(h[4:]))
		pos += 8 + n + n%2
		if pos > end {
			return nil
		}
		switch string(h[:4]) {
		case "ANIM":
			if anim || n != 6 {
				return nil
			}
			anim = true
		case "ANMF":
			if !anim || n < 24 {
				return nil
			}
			frames++
		}
	}
	return positive(frames)
}
