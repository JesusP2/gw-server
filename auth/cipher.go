package main

import "godswar-common/gwcipher"

// Cipher implements the GodsWar Origin dual-table XOR stream cipher.
// Each instance holds two 256-byte key tables and rolling indices.
// State carries across calls (stream cipher, never reset between packets).
type Cipher struct {
	table1 [256]byte
	table2 [256]byte
	index1 int
	index2 int
}

// NewClientCipher creates a cipher with client key tables.
// Template: TEncryptClient<32, 253, 7, 31, 122, 207, 229, 63>
// Both directions (C→S and S→C) use TEncryptClient. XOR is symmetric,
// so DecryptClient serves as both encrypt and decrypt.
func NewClientCipher() *Cipher {
	return &Cipher{
		table1: gwcipher.GenerateTable(31, 32, 253, 7),
		table2: gwcipher.GenerateTable(63, 122, 207, 229),
	}
}

// DecryptClient processes data using the client cipher variant.
// Both indices advance per byte. XOR is symmetric: encrypt = decrypt.
func (c *Cipher) DecryptClient(data []byte) {
	gwcipher.ApplyClient(&c.table1, &c.table2, &c.index1, &c.index2, data)
}

// ChangeCode rekeys both tables by XORing with code and code^2.
// Tables are treated as 64 little-endian uint32 values each.
func (c *Cipher) ChangeCode(code uint32) {
	gwcipher.ChangeCode(&c.table1, &c.table2, code)
}
