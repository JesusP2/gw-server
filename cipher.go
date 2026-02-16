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
// Mapping: <A1, B1, C1, SEED1, A2, B2, C2, SEED2>
func NewClientCipher() *Cipher {
	return &Cipher{
		table1: generateTable(31, 32, 253, 7),   // seed=31, a=32, b=253, c=7
		table2: generateTable(63, 122, 207, 229), // seed=63, a=122, b=207, c=229
	}
}

// NewServerCipher creates a cipher with server key tables.
// Template: TEncryptServer<2996649092, 3428993754>
// Derived constants from decompiled FUN_10006cf0.
func NewServerCipher() *Cipher {
	return &Cipher{
		table1: generateTable(157, 250, 15, 19),  // seed=0x9D, a=0xFA, b=0x0F, c=0x13
		table2: generateTable(98, 164, 121, 109),  // seed=0x62, a=0xA4, b=0x79, c=0x6D
	}
}

// DecryptClient decrypts data using the client variant.
// Both indices advance per byte. Effective period: 256 bytes.
// Used for: client→server traffic (client encrypts outgoing with this).
func (c *Cipher) DecryptClient(data []byte) {
	for i := range data {
		data[i] ^= c.table1[c.index1]
		data[i] ^= c.table2[c.index2]
		c.index1 = (c.index1 + 1) & 0xFF
		c.index2 = (c.index2 + 1) & 0xFF
	}
}

// DecryptServer decrypts data using the server variant.
// index2 only advances when index1 wraps. Effective period: 65,536 bytes.
// Used for: server→client traffic (server encrypts outgoing with this).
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

// ChangeCode rekeys both tables by XORing with code and code^2.
// Tables are treated as 64 little-endian uint32 values each.
// Triggered by messages 0x272b, 0x2730, and 0x2744.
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
