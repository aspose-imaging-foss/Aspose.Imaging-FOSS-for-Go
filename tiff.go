package imaging

import "encoding/binary"

func (s *source) tiff(info *ImageInfo) {
	var header [8]byte
	copy(header[:], s.header)
	var order binary.ByteOrder = le
	if header[0] == 'M' {
		order = be
	}
	offset := order.Uint32(header[4:])
	seen := make(map[uint32]bool)
	for offset != 0 && !seen[offset] && len(seen) < 65536 {
		count := s.read(int64(offset), 2)
		if len(count) < 2 {
			break
		}
		seen[offset] = true
		entries := int(order.Uint16(count))
		start := int64(offset) + 2
		if len(seen) == 1 {
			for i := 0; i < entries; i++ {
				e := s.read(start+int64(i)*12, 12)
				if len(e) < 12 {
					break
				}
				switch order.Uint16(e) {
				case 256:
					info.Width = s.tiffValue(e, order)
				case 257:
					info.Height = s.tiffValue(e, order)
				case 258:
					info.BitDepth = s.tiffValue(e, order)
				}
			}
		}
		next := s.read(start+int64(entries)*12, 4)
		if len(next) < 4 {
			break
		}
		offset = order.Uint32(next)
	}
	info.FrameCount = positive(int64(len(seen)))
}

func (s *source) tiffValue(entry []byte, order binary.ByteOrder) *int {
	var size int
	switch order.Uint16(entry[2:]) {
	case 3:
		size = 2
	case 4:
		size = 4
	default:
		return nil
	}
	count := order.Uint32(entry[4:])
	if count == 0 {
		return nil
	}
	value := entry[8:]
	if int64(count)*int64(size) > 4 {
		value = s.read(int64(order.Uint32(value)), size)
		if len(value) < size {
			return nil
		}
	}
	if size == 2 {
		return positive(int64(order.Uint16(value)))
	}
	return positive(int64(order.Uint32(value)))
}
