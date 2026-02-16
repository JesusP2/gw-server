package main

import "testing"

func TestClientCipherRoundTrip(t *testing.T) {
	plain := []byte("auth cipher test payload")
	data := append([]byte(nil), plain...)

	enc := NewClientCipher()
	enc.DecryptClient(data)

	dec := NewClientCipher()
	dec.DecryptClient(data)

	if string(data) != string(plain) {
		t.Fatalf("roundtrip mismatch: got %q want %q", string(data), string(plain))
	}
}

func TestChangeCodeDeterministic(t *testing.T) {
	c1 := NewClientCipher()
	c2 := NewClientCipher()
	c1.ChangeCode(0x12345678)
	c2.ChangeCode(0x12345678)

	if c1.table1 != c2.table1 || c1.table2 != c2.table2 {
		t.Fatalf("ChangeCode should be deterministic")
	}
}
