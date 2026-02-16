package main

import "testing"

func TestClientCipherRoundTrip(t *testing.T) {
	plain := []byte("hello godswar")
	data := append([]byte(nil), plain...)

	enc := NewClientCipher()
	enc.DecryptClient(data)

	dec := NewClientCipher()
	dec.DecryptClient(data)

	if string(data) != string(plain) {
		t.Fatalf("client cipher roundtrip failed: got %q want %q", string(data), string(plain))
	}
}

func TestServerCipherRoundTrip(t *testing.T) {
	plain := make([]byte, 512)
	for i := range plain {
		plain[i] = byte(i)
	}
	data := append([]byte(nil), plain...)

	enc := NewServerCipher()
	enc.DecryptServer(data)

	dec := NewServerCipher()
	dec.DecryptServer(data)

	for i := range data {
		if data[i] != plain[i] {
			t.Fatalf("server cipher roundtrip failed at %d", i)
		}
	}
}

func TestChangeCodeDeterministic(t *testing.T) {
	c1 := NewClientCipher()
	c2 := NewClientCipher()
	c1.ChangeCode(12345)
	c2.ChangeCode(12345)

	if c1.table1 != c2.table1 || c1.table2 != c2.table2 {
		t.Fatalf("ChangeCode must be deterministic")
	}
}
