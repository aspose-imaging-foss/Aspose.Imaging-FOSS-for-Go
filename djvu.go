package imaging

// IFF chunk sizes exclude the pad byte after an odd-length payload.
func (s *source) djvuChunks(pos, end int64, visit func(string, int64, int64) bool) {
	for end-pos >= 8 {
		h := s.read(pos, 8)
		if len(h) < 8 {
			return
		}
		size := int64(be.Uint32(h[4:]))
		start := pos + 8
		if visit(string(h[:4]), start, start+size) || size == 0 {
			return
		}
		pos = start + size + size%2
	}
}

func (s *source) djvuPage(info *ImageInfo, pos, end int64) {
	info.Width, info.Height = nil, nil
	s.djvuChunks(pos, end, func(kind string, start, stop int64) bool {
		if kind != "INFO" || stop-start < 4 {
			return false
		}
		data := s.read(start, 4)
		if len(data) == 4 {
			info.Width = positive(int64(be.Uint16(data)))
			info.Height = positive(int64(be.Uint16(data[2:])))
		}
		return true
	})
}

func (s *source) djvu(info *ImageInfo) {
	h := s.header
	if len(h) < 16 {
		return
	}
	end := 12 + int64(be.Uint32(h[8:]))
	switch string(h[12:16]) {
	case "DJVU":
		s.djvuPage(info, 16, end)
		info.FrameCount = positive(1)
	case "DJVM":
		var pages int64
		bundled := false
		s.djvuChunks(16, end, func(kind string, start, stop int64) bool {
			switch kind {
			case "DIRM":
				bundled = false
				if stop > start {
					b := s.read(start, 1)
					bundled = len(b) == 1 && b[0]&0x80 != 0
				}
			case "FORM":
				if string(s.read(start, 4)) == "DJVU" {
					pages++
					if info.Width == nil {
						s.djvuPage(info, start+4, stop)
					}
				}
			}
			return false
		})
		if bundled && end <= s.size {
			info.FrameCount = positive(pages)
		}
	}
}
