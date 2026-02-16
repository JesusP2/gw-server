package main

import (
	"encoding/hex"
	"fmt"
	"testing"
)

// First 8 bytes verified by hand-tracing the decompiled formula:
//   FUN_10006460: cVar1 = (cVar1 * 0x20 + (-3)) * cVar1 + 7
var clientTable1First8 = []byte{0x1F, 0xCA, 0x29, 0xAC, 0x03, 0x1E, 0x2D, 0xA0}
var clientTable2First8 = []byte{0x3F, 0x50, 0x95, 0x8A, 0x23, 0xFC, 0x49, 0x86}

func TestClientKeyTable1Seeds(t *testing.T) {
	c := NewClientCipher()
	for i, want := range clientTable1First8 {
		if c.table1[i] != want {
			t.Fatalf("table1[%d]: got 0x%02X, want 0x%02X", i, c.table1[i], want)
		}
	}
	t.Logf("client table1 first 32 bytes: %s", hex.EncodeToString(c.table1[:32]))
}

func TestClientKeyTable2Seeds(t *testing.T) {
	c := NewClientCipher()
	for i, want := range clientTable2First8 {
		if c.table2[i] != want {
			t.Fatalf("table2[%d]: got 0x%02X, want 0x%02X", i, c.table2[i], want)
		}
	}
	t.Logf("client table2 first 32 bytes: %s", hex.EncodeToString(c.table2[:32]))
}

func TestServerKeySeeds(t *testing.T) {
	c := NewServerCipher()
	// Server table 1 seed = 157 (0x9D), from decompiled: cVar1 = -99
	if c.table1[0] != 0x9D {
		t.Fatalf("server table1[0]: got 0x%02X, want 0x9D", c.table1[0])
	}
	// Server table 2 seed = 98 (0x62), from decompiled: cVar1 = 'b'
	if c.table2[0] != 0x62 {
		t.Fatalf("server table2[0]: got 0x%02X, want 0x62", c.table2[0])
	}
	t.Logf("server table1 first 32 bytes: %s", hex.EncodeToString(c.table1[:32]))
	t.Logf("server table2 first 32 bytes: %s", hex.EncodeToString(c.table2[:32]))
}

func TestDumpAllTables(t *testing.T) {
	// Dump full tables for manual inspection and future validation
	cc := NewClientCipher()
	sc := NewServerCipher()
	t.Logf("=== Client Table 1 ===")
	for i := 0; i < 256; i += 16 {
		t.Logf("  %03d: %s", i, hex.EncodeToString(cc.table1[i:i+16]))
	}
	t.Logf("=== Client Table 2 ===")
	for i := 0; i < 256; i += 16 {
		t.Logf("  %03d: %s", i, hex.EncodeToString(cc.table2[i:i+16]))
	}
	t.Logf("=== Server Table 1 ===")
	for i := 0; i < 256; i += 16 {
		t.Logf("  %03d: %s", i, hex.EncodeToString(sc.table1[i:i+16]))
	}
	t.Logf("=== Server Table 2 ===")
	for i := 0; i < 256; i += 16 {
		t.Logf("  %03d: %s", i, hex.EncodeToString(sc.table2[i:i+16]))
	}
}

func TestClientEncryptDecryptRoundtrip(t *testing.T) {
	plaintext := []byte("Hello GodsWar Origin! This is a test message for the cipher.")
	original := make([]byte, len(plaintext))
	copy(original, plaintext)

	enc := NewClientCipher()
	enc.DecryptClient(plaintext)

	// Verify it actually changed
	same := true
	for i := range plaintext {
		if plaintext[i] != original[i] {
			same = false
			break
		}
	}
	if same {
		t.Fatal("encryption produced identical output")
	}

	// Decrypt with fresh cipher (same initial state)
	dec := NewClientCipher()
	dec.DecryptClient(plaintext)

	for i := range plaintext {
		if plaintext[i] != original[i] {
			t.Fatalf("byte %d: got 0x%02X, want 0x%02X", i, plaintext[i], original[i])
		}
	}
}

func TestServerEncryptDecryptRoundtrip(t *testing.T) {
	// Use 300+ bytes to test index1 wrap behavior
	plaintext := make([]byte, 300)
	for i := range plaintext {
		plaintext[i] = byte(i * 7)
	}
	original := make([]byte, len(plaintext))
	copy(original, plaintext)

	enc := NewServerCipher()
	enc.DecryptServer(plaintext)

	dec := NewServerCipher()
	dec.DecryptServer(plaintext)

	for i := range plaintext {
		if plaintext[i] != original[i] {
			t.Fatalf("byte %d: got 0x%02X, want 0x%02X", i, plaintext[i], original[i])
		}
	}
}

func TestChangeCode(t *testing.T) {
	c1 := NewClientCipher()
	c2 := NewClientCipher()

	c1.ChangeCode(12345)
	c2.ChangeCode(12345)

	if c1.table1 != c2.table1 || c1.table2 != c2.table2 {
		t.Fatal("ChangeCode produced different results for same input")
	}

	orig := NewClientCipher()
	if c1.table1 == orig.table1 {
		t.Fatal("ChangeCode did not modify table1")
	}
	if c1.table2 == orig.table2 {
		t.Fatal("ChangeCode did not modify table2")
	}

	// Encrypt with rekeyed cipher should still roundtrip
	data := []byte("test after rekey with some extra bytes to be sure")
	original := make([]byte, len(data))
	copy(original, data)

	c1.DecryptClient(data)
	c2.DecryptClient(data)

	for i := range data {
		if data[i] != original[i] {
			t.Fatalf("post-rekey roundtrip failed at byte %d", i)
		}
	}
}

func TestStreamStateCarries(t *testing.T) {
	// Processing in chunks must give same result as all at once
	allAtOnce := make([]byte, 512)
	for i := range allAtOnce {
		allAtOnce[i] = byte(i)
	}
	chunked := make([]byte, 512)
	copy(chunked, allAtOnce)

	c1 := NewClientCipher()
	c1.DecryptClient(allAtOnce)

	c2 := NewClientCipher()
	c2.DecryptClient(chunked[:100])
	c2.DecryptClient(chunked[100:300])
	c2.DecryptClient(chunked[300:])

	for i := range allAtOnce {
		if allAtOnce[i] != chunked[i] {
			t.Fatalf("stream state mismatch at byte %d", i)
		}
	}
}

func TestServerStreamStateCarries(t *testing.T) {
	allAtOnce := make([]byte, 512)
	for i := range allAtOnce {
		allAtOnce[i] = byte(i)
	}
	chunked := make([]byte, 512)
	copy(chunked, allAtOnce)

	c1 := NewServerCipher()
	c1.DecryptServer(allAtOnce)

	c2 := NewServerCipher()
	c2.DecryptServer(chunked[:100])
	c2.DecryptServer(chunked[100:300])
	c2.DecryptServer(chunked[300:])

	for i := range allAtOnce {
		if allAtOnce[i] != chunked[i] {
			t.Fatalf("stream state mismatch at byte %d", i)
		}
	}
}

func TestClientServerDifferent(t *testing.T) {
	data1 := []byte("test data for comparison")
	data2 := make([]byte, len(data1))
	copy(data2, data1)

	cc := NewClientCipher()
	cc.DecryptClient(data1)

	sc := NewServerCipher()
	sc.DecryptServer(data2)

	same := true
	for i := range data1 {
		if data1[i] != data2[i] {
			same = false
			break
		}
	}
	if same {
		t.Fatal("client and server ciphers produced identical output")
	}
}

func ExampleNewClientCipher() {
	c := NewClientCipher()
	fmt.Printf("table1[0:8] = %s\n", hex.EncodeToString(c.table1[:8]))
	fmt.Printf("table2[0:8] = %s\n", hex.EncodeToString(c.table2[:8]))
	// Output:
	// table1[0:8] = 1fca29ac031e2da0
	// table2[0:8] = 3f50958a23fc4986
}
