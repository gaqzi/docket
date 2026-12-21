package server_test

import (
	"encoding/binary"
	"hash/crc32"
)

// The images below are headers only: each holds just what its format's
// header says about the size, so a test can declare a huge picture in a few
// bytes. Each starts as http.DetectContentType expects its type to start.

func pngSized(w, h uint32) string {
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	ihdr[8] = 8 // bit depth
	ihdr[9] = 6 // RGBA
	chunk := append([]byte("IHDR"), ihdr...)
	out := []byte("\x89PNG\r\n\x1a\n")
	out = binary.BigEndian.AppendUint32(out, 13)
	out = append(out, chunk...)
	out = binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(chunk))
	return string(out)
}

func jpegSized(w, h uint16) string {
	// image.DecodeConfig stops at the size only in a JFIF file, so an APP0 comes first.
	out := []byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00")
	out = append(out, "\xff\xc0\x00\x0b\x08"...)
	out = binary.BigEndian.AppendUint16(out, h)
	out = binary.BigEndian.AppendUint16(out, w)
	out = append(out, 0x01, 0x01, 0x11, 0x00)
	return string(out)
}

func gifSized(w, h uint16) string {
	out := []byte("GIF89a")
	out = binary.LittleEndian.AppendUint16(out, w)
	out = binary.LittleEndian.AppendUint16(out, h)
	out = append(out, 0x00, 0x00, 0x00)
	return string(out)
}

// riff wraps one chunk of a WebP: the fourcc, its size and its payload.
func riff(fourcc string, payload []byte) string {
	out := []byte("RIFF")
	out = binary.LittleEndian.AppendUint32(out, uint32(4+8+len(payload)))
	out = append(out, "WEBP"...)
	out = append(out, fourcc...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(payload)))
	out = append(out, payload...)
	return string(out)
}

// webpLossy is the "VP8 " layout: a frame tag, the start code 9d 01 2a, then
// 14-bit width and height, little endian.
func webpLossy(w, h uint16) string {
	p := []byte("\x30\x01\x00\x9d\x01\x2a")
	p = binary.LittleEndian.AppendUint16(p, w)
	p = binary.LittleEndian.AppendUint16(p, h)
	return riff("VP8 ", p)
}

// webpLossless is the "VP8L" layout: the signature 0x2f, then width-1 and
// height-1 in 14 bits each.
func webpLossless(w, h uint32) string {
	p := []byte{0x2f}
	p = binary.LittleEndian.AppendUint32(p, (w-1)|(h-1)<<14)
	return riff("VP8L", p)
}

// webpExtended is the "VP8X" layout: flags, then width-1 and height-1 in 24
// bits each.
func webpExtended(w, h uint32) string {
	p := []byte{0, 0, 0, 0}
	p = append(p, byte(w-1), byte((w-1)>>8), byte((w-1)>>16))
	p = append(p, byte(h-1), byte((h-1)>>8), byte((h-1)>>16))
	return riff("VP8X", p)
}
