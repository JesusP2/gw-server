package schema

import (
	"encoding/binary"
	"fmt"
)

type Cursor struct {
	buf []byte
}

func NewCursor(buf []byte) Cursor {
	return Cursor{buf: buf}
}

func (c Cursor) Len() int {
	return len(c.buf)
}

func (c Cursor) Slice(offset int, size int) ([]byte, error) {
	if offset < 0 || size < 0 {
		return nil, fmt.Errorf("invalid slice range offset=%d size=%d", offset, size)
	}
	end := offset + size
	if end > len(c.buf) {
		return nil, fmt.Errorf("slice range offset=%d size=%d exceeds len=%d", offset, size, len(c.buf))
	}
	return c.buf[offset:end], nil
}

func (c Cursor) U8(offset int) (byte, error) {
	frag, err := c.Slice(offset, 1)
	if err != nil {
		return 0, err
	}
	return frag[0], nil
}

func (c Cursor) U16(offset int) (uint16, error) {
	frag, err := c.Slice(offset, 2)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint16(frag), nil
}

func (c Cursor) I16(offset int) (int16, error) {
	v, err := c.U16(offset)
	if err != nil {
		return 0, err
	}
	return int16(v), nil
}

func (c Cursor) U32(offset int) (uint32, error) {
	frag, err := c.Slice(offset, 4)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(frag), nil
}

func (c Cursor) U64(offset int) (uint64, error) {
	frag, err := c.Slice(offset, 8)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint64(frag), nil
}

func (c Cursor) PutU8(offset int, v byte) error {
	frag, err := c.Slice(offset, 1)
	if err != nil {
		return err
	}
	frag[0] = v
	return nil
}

func (c Cursor) PutU16(offset int, v uint16) error {
	frag, err := c.Slice(offset, 2)
	if err != nil {
		return err
	}
	binary.LittleEndian.PutUint16(frag, v)
	return nil
}

func (c Cursor) PutU32(offset int, v uint32) error {
	frag, err := c.Slice(offset, 4)
	if err != nil {
		return err
	}
	binary.LittleEndian.PutUint32(frag, v)
	return nil
}

func (c Cursor) PutU64(offset int, v uint64) error {
	frag, err := c.Slice(offset, 8)
	if err != nil {
		return err
	}
	binary.LittleEndian.PutUint64(frag, v)
	return nil
}
