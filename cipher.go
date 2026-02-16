package main

import "encoding/binary"

// Cipher implements the GodsWar Origin dual-table XOR stream cipher.
// Each instance holds two 256-byte key tables and rolling indices.
// State carries across calls (stream cipher, never reset between packets).
type Cipher struct {
	table1 [256]byte
	table2 [256]byte
	index1 int
	index2 int
}

// generateTable fills a 256-byte key table using the quadratic recurrence:
//
//	table[0] = seed
//	table[i+1] = ((table[i] * a + b) * table[i] + c) & 0xFF
func generateTable(seed, a, b, c byte) [256]byte {
	var t [256]byte
	t[0] = seed
	for i := 0; i < 255; i++ {
		prev := uint32(t[i])
		t[i+1] = byte(((prev*uint32(a) + uint32(b)) * prev + uint32(c)) & 0xFF)
	}
	return t
}

// NewClientCipher creates a cipher with client key tables.
// Template: TEncryptClient<32, 253, 7, 31, 122, 207, 229, 63>
// Both directions (C→S and S→C) use TEncryptClient. XOR is symmetric,
// so DecryptClient serves as both encrypt and decrypt.
func NewClientCipher() *Cipher {
	return &Cipher{
		table1: generateTable(31, 32, 253, 7),
		table2: generateTable(63, 122, 207, 229),
	}
}

// DecryptClient processes data using the client cipher variant.
// Both indices advance per byte. XOR is symmetric: encrypt = decrypt.
func (c *Cipher) DecryptClient(data []byte) {
	for i := range data {
		data[i] ^= c.table1[c.index1]
		data[i] ^= c.table2[c.index2]
		c.index1 = (c.index1 + 1) & 0xFF
		c.index2 = (c.index2 + 1) & 0xFF
	}
}

// ChangeCode rekeys both tables by XORing with code and code^2.
// Tables are treated as 64 little-endian uint32 values each.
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
