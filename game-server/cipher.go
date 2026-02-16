package main

import "godswar-common/gwcipher"

// Cipher implements the GodsWar Origin dual-table XOR stream cipher.
type Cipher struct {
	table1 [256]byte
	table2 [256]byte
	index1 int
	index2 int
}

func NewClientCipher() *Cipher {
	return &Cipher{
		table1: gwcipher.GenerateTable(31, 32, 253, 7),
		table2: gwcipher.GenerateTable(63, 122, 207, 229),
	}
}

func NewServerCipher() *Cipher {
	return &Cipher{
		table1: gwcipher.GenerateTable(157, 250, 15, 19),
		table2: gwcipher.GenerateTable(98, 164, 121, 109),
	}
}

func (c *Cipher) DecryptClient(data []byte) {
	gwcipher.ApplyClient(&c.table1, &c.table2, &c.index1, &c.index2, data)
}

func (c *Cipher) DecryptServer(data []byte) {
	gwcipher.ApplyServer(&c.table1, &c.table2, &c.index1, &c.index2, data)
}

func (c *Cipher) ChangeCode(code uint32) {
	gwcipher.ChangeCode(&c.table1, &c.table2, code)
}
