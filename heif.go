package imaging

type box struct {
	kind       string
	start, end int64
}
type dimensions struct{ width, height uint32 }

func (d dimensions) area() uint64 { return uint64(d.width) * uint64(d.height) }

func (s *source) boxAt(pos, end int64) (box, bool) {
	available := end - pos
	if available < 8 {
		return box{}, false
	}
	h := s.read(pos, 8)
	if len(h) < 8 {
		return box{}, false
	}
	size := uint64(be.Uint32(h))
	header := int64(8)
	switch size {
	case 1:
		if available < 16 {
			return box{}, false
		}
		ext := s.read(pos+8, 8)
		if len(ext) < 8 {
			return box{}, false
		}
		size = be.Uint64(ext)
		header = 16
	case 0:
		size = uint64(available)
	}
	if size < uint64(header) {
		return box{}, false
	}
	return box{string(h[4:]), pos + header, pos + int64(min(size, uint64(available)))}, true
}

func (s *source) findBox(start, end int64, kind string) (box, bool) {
	for pos := start; pos < end; {
		b, ok := s.boxAt(pos, end)
		if !ok {
			break
		}
		if b.kind == kind {
			return b, true
		}
		pos = b.end
	}
	return box{}, false
}

func (s *source) payload(b box, limit int64) []byte {
	n := b.end - b.start
	if n > limit {
		return nil
	}
	return s.read(b.start, int(n))
}

func (s *source) heif(info *ImageInfo) {
	meta, ok := s.findBox(0, s.size, "meta")
	if !ok || meta.end-meta.start < 4 {
		return
	}
	children := meta.start + 4
	iprp, ok := s.findBox(children, meta.end, "iprp")
	if !ok {
		return
	}
	ipco, ok := s.findBox(iprp.start, iprp.end, "ipco")
	if !ok {
		return
	}
	sizes := make(map[int]dimensions)
	var largest dimensions
	pos := ipco.start
	for index := 1; index <= 0x7fff; index++ {
		prop, ok := s.boxAt(pos, ipco.end)
		if !ok {
			break
		}
		pos = prop.end
		if prop.kind != "ispe" {
			continue
		}
		b := s.payload(prop, 64)
		if len(b) < 12 {
			continue
		}
		d := dimensions{be.Uint32(b[4:]), be.Uint32(b[8:])}
		sizes[index] = d
		if d.area() >= largest.area() {
			largest = d
		}
	}
	if len(sizes) == 0 {
		return
	}
	chosen := largest
	if pitm, ok := s.findBox(children, meta.end, "pitm"); ok {
		data := s.payload(pitm, 64)
		if len(data) >= 6 && (data[0] == 0 || len(data) >= 8) {
			id := uint32(be.Uint16(data[4:]))
			if data[0] != 0 {
				id = be.Uint32(data[4:])
			}
			for pos := iprp.start; pos < iprp.end; {
				b, ok := s.boxAt(pos, iprp.end)
				if !ok {
					break
				}
				pos = b.end
				if b.kind == "ipma" {
					if d, ok := associatedSize(s.payload(b, 1024*1024), id, sizes); ok {
						chosen = d
						break
					}
				}
			}
		}
	}
	info.Width = positive(int64(chosen.width))
	info.Height = positive(int64(chosen.height))
}

func associatedSize(b []byte, primary uint32, sizes map[int]dimensions) (dimensions, bool) {
	if len(b) < 8 {
		return dimensions{}, false
	}
	idBytes, indexBytes := 2, 1
	if b[0] != 0 {
		idBytes = 4
	}
	if b[3]&1 != 0 {
		indexBytes = 2
	}
	pos := 8
	for remaining := be.Uint32(b[4:]); remaining > 0; remaining-- {
		if len(b)-pos < idBytes+1 {
			break
		}
		id := uint32(be.Uint16(b[pos:]))
		if idBytes == 4 {
			id = be.Uint32(b[pos:])
		}
		pos += idBytes
		count := int(b[pos])
		pos++
		end := pos + count*indexBytes
		if end > len(b) {
			break
		}
		if id == primary {
			for ; pos < end; pos += indexBytes {
				index := int(b[pos] & 0x7f)
				if indexBytes == 2 {
					index = int(be.Uint16(b[pos:]) & 0x7fff)
				}
				if d, ok := sizes[index]; ok {
					return d, true
				}
			}
			break
		}
		pos = end
	}
	return dimensions{}, false
}
