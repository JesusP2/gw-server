package gwcipher

import "encoding/binary"

func GenerateTable(seed, a, b, c byte) [256]byte {
	var t [256]byte
	t[0] = seed
	for i := 0; i < 255; i++ {
		prev := uint32(t[i])
		t[i+1] = byte(((prev*uint32(a)+uint32(b))*prev + uint32(c)) & 0xFF)
	}
	return t
}

func ApplyClient(table1, table2 *[256]byte, index1, index2 *int, data []byte) {
	for i := range data {
		data[i] ^= table1[*index1]
		data[i] ^= table2[*index2]
		*index1 = (*index1 + 1) & 0xFF
		*index2 = (*index2 + 1) & 0xFF
	}
}

func ApplyServer(table1, table2 *[256]byte, index1, index2 *int, data []byte) {
	for i := range data {
		data[i] ^= table1[*index1]
		data[i] ^= table2[*index2]
		*index1 = *index1 + 1
		if *index1 > 255 {
			*index1 = 0
			*index2 = *index2 + 1
			if *index2 > 255 {
				*index2 = 0
			}
		}
	}
}

func ChangeCode(table1, table2 *[256]byte, code uint32) {
	codeSq := code * code
	for i := 0; i < 64; i++ {
		off := i * 4
		v1 := binary.LittleEndian.Uint32(table1[off : off+4])
		v1 ^= code
		binary.LittleEndian.PutUint32(table1[off:off+4], v1)

		v2 := binary.LittleEndian.Uint32(table2[off : off+4])
		v2 ^= codeSq
		binary.LittleEndian.PutUint32(table2[off:off+4], v2)
	}
}
