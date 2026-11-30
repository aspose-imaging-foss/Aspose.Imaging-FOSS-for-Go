package imaging

import (
	"encoding/binary"
	"strings"
)

func (s *source) dicomLength(pos int64, order binary.ByteOrder, implicit bool) (size, next int64, ok bool) {
	b := s.read(pos, 4)
	if len(b) < 4 {
		return
	}
	if implicit {
		return int64(order.Uint32(b)), pos + 4, true
	}
	switch string(b[:2]) {
	case "OB", "OW", "OF", "OD", "OL", "SQ", "UC", "UR", "UT", "UN":
		length := s.read(pos+4, 4)
		if len(length) < 4 {
			return
		}
		return int64(order.Uint32(length)), pos + 8, true
	}
	return int64(order.Uint16(b[2:])), pos + 4, true
}

func (s *source) dicom(info *ImageInfo) {
	pos := int64(132)
	var syntax string
	for {
		tag := s.read(pos, 4)
		if len(tag) < 4 {
			return
		}
		if le.Uint16(tag) != 2 {
			break
		}
		size, data, ok := s.dicomLength(pos+4, le, false)
		if !ok || size == 0xffffffff {
			return
		}
		if le.Uint16(tag[2:]) == 16 {
			if size > 64 {
				return
			}
			uid := s.read(data, int(size))
			if int64(len(uid)) != size {
				return
			}
			syntax = strings.TrimRight(string(uid), "\x00 ")
		}
		pos = data + size
	}
	var order binary.ByteOrder = le
	if syntax == "1.2.840.10008.1.2.2" {
		order = be
	}
	implicit := syntax == "1.2.840.10008.1.2"
	var foundRows, foundCols, foundDepth bool
	for i := 0; i < 100000 && !(foundRows && foundCols && foundDepth); i++ {
		tag := s.read(pos, 4)
		if len(tag) < 4 {
			return
		}
		group, element := order.Uint16(tag), order.Uint16(tag[2:])
		if group == 0x7fe0 && element == 0x10 {
			return
		}
		size, data, ok := s.dicomLength(pos+4, order, implicit)
		if !ok || size == 0xffffffff {
			return
		}
		pos = data + size
		if group != 0x28 || size != 2 || (element != 0x10 && element != 0x11 && element != 0x100) {
			continue
		}
		b := s.read(data, 2)
		if len(b) < 2 {
			return
		}
		value := positive(int64(order.Uint16(b)))
		switch element {
		case 0x10:
			info.Height = value
			foundRows = true
		case 0x11:
			info.Width = value
			foundCols = true
		case 0x100:
			info.BitDepth = value
			foundDepth = true
		}
	}
}
