package gwproto

import (
	"encoding/binary"
	"fmt"
	"unicode/utf16"
)

// ReadFixedCString reads a null-terminated C string from a fixed-width field.
func ReadFixedCString(raw []byte) string {
	for i, b := range raw {
		if b == 0 {
			return string(raw[:i])
		}
	}
	return string(raw)
}

// WriteFixedCString writes a null-padded C string into a fixed-width field.
func WriteFixedCString(dst []byte, value string) {
	for i := range dst {
		dst[i] = 0
	}
	copy(dst, value)
}

// EncodeUTF16LEZ encodes UTF-8 text as UTF-16LE with trailing 0x0000.
func EncodeUTF16LEZ(value string) []byte {
	if value == "" {
		return []byte{0, 0}
	}
	u := utf16.Encode([]rune(value))
	out := make([]byte, 0, len(u)*2+2)
	for _, r := range u {
		var b [2]byte
		binary.LittleEndian.PutUint16(b[:], r)
		out = append(out, b[:]...)
	}
	out = append(out, 0, 0)
	return out
}

// DecodeUTF16LEZ decodes UTF-16LE data until the first 0x0000 terminator.
func DecodeUTF16LEZ(raw []byte) string {
	n := len(raw)
	if n < 2 {
		return ""
	}
	if n%2 != 0 {
		n--
	}

	u16 := make([]uint16, 0, n/2)
	for i := 0; i+1 < n; i += 2 {
		v := binary.LittleEndian.Uint16(raw[i : i+2])
		if v == 0 {
			break
		}
		u16 = append(u16, v)
	}
	if len(u16) == 0 {
		return ""
	}
	return string(utf16.Decode(u16))
}

type Patch struct {
	Offset int
	Data   []byte
}

// ApplyPatches applies one or more fixed-offset patch fragments.
func ApplyPatches(dst []byte, patches ...Patch) error {
	for _, p := range patches {
		if p.Offset < 0 {
			return fmt.Errorf("negative patch offset %d", p.Offset)
		}
		end := p.Offset + len(p.Data)
		if end > len(dst) {
			return fmt.Errorf("patch offset=%d len=%d exceeds dst len=%d", p.Offset, len(p.Data), len(dst))
		}
		copy(dst[p.Offset:end], p.Data)
	}
	return nil
}
