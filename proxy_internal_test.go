package main

import "testing"

func TestConnStateDecryptDirection(t *testing.T) {
	orig := []byte("0123456789abcdef")
	c2sData := append([]byte(nil), orig...)
	s2cData := append([]byte(nil), orig...)

	state := &connState{
		c2sCipher: NewClientCipher(),
		s2cCipher: NewClientCipher(),
	}

	state.decrypt(c2sData, true)
	state.decrypt(s2cData, false)

	// Since both ciphers start from same state and process same bytes once,
	// outputs should match here.
	if string(c2sData) != string(s2cData) {
		t.Fatalf("direction decrypt mismatch for identical initial state")
	}

	// Decrypting again with fresh ciphers should recover original bytes.
	dec1 := NewClientCipher()
	dec1.DecryptClient(c2sData)
	if string(c2sData) != string(orig) {
		t.Fatalf("c2s roundtrip failed")
	}

	dec2 := NewClientCipher()
	dec2.DecryptClient(s2cData)
	if string(s2cData) != string(orig) {
		t.Fatalf("s2c roundtrip failed")
	}
}

func TestConnStateRekeyAppliesToBothDirections(t *testing.T) {
	state := &connState{
		c2sCipher: NewClientCipher(),
		s2cCipher: NewClientCipher(),
	}

	origC2S1 := state.c2sCipher.table1
	origS2C1 := state.s2cCipher.table1
	origC2S2 := state.c2sCipher.table2
	origS2C2 := state.s2cCipher.table2

	state.rekey(0x12345678)

	if state.c2sCipher.table1 == origC2S1 || state.c2sCipher.table2 == origC2S2 {
		t.Fatalf("c2s cipher tables were not rekeyed")
	}
	if state.s2cCipher.table1 == origS2C1 || state.s2cCipher.table2 == origS2C2 {
		t.Fatalf("s2c cipher tables were not rekeyed")
	}

	if state.c2sCipher.table1 != state.s2cCipher.table1 || state.c2sCipher.table2 != state.s2cCipher.table2 {
		t.Fatalf("both directions should apply identical rekey state")
	}
}

func TestHandleRekeyDoesNotPanicOnShortPayloads(t *testing.T) {
	state := &connState{
		c2sCipher: NewClientCipher(),
		s2cCipher: NewClientCipher(),
	}

	short := &Packet{MsgType: 0x272b, Payload: []byte{0x01, 0x02}}
	handleRekey(short, state)

	longer := &Packet{MsgType: 0x2730, Payload: make([]byte, 24)}
	handleRekey(longer, state)
}
