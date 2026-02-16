package main

import "encoding/binary"

// Cipher implements the GodsWar Origin dual-table XOR stream cipher.
type Cipher struct {
	table1 [256]byte
	table2 [256]byte
	index1 int
	index2 int
}

func generateTable(seed, a, b, c byte) [256]byte {
	var t [256]byte
	t[0] = seed
	for i := 0; i < 255; i++ {
		prev := uint32(t[i])
		t[i+1] = byte(((prev*uint32(a)+uint32(b))*prev + uint32(c)) & 0xFF)
	}
	return t
}

func NewClientCipher() *Cipher {
	return &Cipher{
		table1: generateTable(31, 32, 253, 7),
		table2: generateTable(63, 122, 207, 229),
	}
}

func NewServerCipher() *Cipher {
	return &Cipher{
		table1: generateTable(157, 250, 15, 19),
		table2: generateTable(98, 164, 121, 109),
	}
}

func (c *Cipher) DecryptClient(data []byte) {
	for i := range data {
		data[i] ^= c.table1[c.index1]
		data[i] ^= c.table2[c.index2]
		c.index1 = (c.index1 + 1) & 0xFF
		c.index2 = (c.index2 + 1) & 0xFF
	}
}

func (c *Cipher) DecryptServer(data []byte) {
	for i := range data {
		data[i] ^= c.table1[c.index1]
		data[i] ^= c.table2[c.index2]
		c.index1++
		if c.index1 > 255 {
			c.index1 = 0
			c.index2++
			if c.index2 > 255 {
				c.index2 = 0
			}
		}
	}
}

func (c *Cipher) ChangeCode(code uint32) {
	codeSq := code * code
	for i := 0; i < 64; i++ {
		off := i * 4
		v1 := binary.LittleEndian.Uint32(c.table1[off : off+4])
		v1 ^= code
		binary.LittleEndian.PutUint32(c.table1[off:off+4], v1)

		v2 := binary.LittleEndian.Uint32(c.table2[off : off+4])
		v2 ^= codeSq
		binary.LittleEndian.PutUint32(c.table2[off:off+4], v2)
	}
}
