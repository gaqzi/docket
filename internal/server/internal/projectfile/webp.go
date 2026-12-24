package projectfile

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// webpSize reads the width and height from the header of a WebP file: the
// RIFF header, then the first chunk, which is a VP8 (lossy), VP8L (lossless)
// or VP8X (extended) chunk. It fails for a layout it does not know and for a
// header that is cut short or has a bad signature.
func webpSize(data []byte) (int, int, error) {
	const payload = 20 // RIFF, size and WEBP are 12 bytes, the chunk header 8
	if len(data) < payload || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return 0, 0, fmt.Errorf("not a RIFF WebP header")
	}
	body := data[payload:]
	switch fourcc := string(data[12:16]); fourcc {
	case "VP8 ":
		if len(body) < 10 || !bytes.Equal(body[3:6], []byte{0x9d, 0x01, 0x2a}) {
			return 0, 0, fmt.Errorf("VP8 chunk is cut short or lacks its start code")
		}
		w := binary.LittleEndian.Uint16(body[6:8]) & 0x3fff
		h := binary.LittleEndian.Uint16(body[8:10]) & 0x3fff
		return int(w), int(h), nil
	case "VP8L":
		if len(body) < 5 || body[0] != 0x2f {
			return 0, 0, fmt.Errorf("VP8L chunk is cut short or lacks its signature")
		}
		bits := binary.LittleEndian.Uint32(body[1:5])
		return int(bits&0x3fff) + 1, int(bits>>14&0x3fff) + 1, nil
	case "VP8X":
		if len(body) < 10 {
			return 0, 0, fmt.Errorf("VP8X chunk is cut short")
		}
		w := int(body[4]) | int(body[5])<<8 | int(body[6])<<16
		h := int(body[7]) | int(body[8])<<8 | int(body[9])<<16
		return w + 1, h + 1, nil
	default:
		return 0, 0, fmt.Errorf("unknown WebP chunk %q", fourcc)
	}
}
