package gwcipher

import "testing"

func TestGenerateTableSeed(t *testing.T) {
	tbl := GenerateTable(31, 32, 253, 7)
	if tbl[0] != 31 {
		t.Fatalf("seed mismatch: got %d want 31", tbl[0])
	}
}

func TestApplyClientRoundTrip(t *testing.T) {
	t1 := GenerateTable(31, 32, 253, 7)
	t2 := GenerateTable(63, 122, 207, 229)
	orig := []byte("common cipher test")
	data := append([]byte(nil), orig...)

	i1, i2 := 0, 0
	ApplyClient(&t1, &t2, &i1, &i2, data)

	t1d := GenerateTable(31, 32, 253, 7)
	t2d := GenerateTable(63, 122, 207, 229)
	d1, d2 := 0, 0
	ApplyClient(&t1d, &t2d, &d1, &d2, data)

	if string(data) != string(orig) {
		t.Fatalf("roundtrip mismatch")
	}
}

func TestApplyServerRoundTrip(t *testing.T) {
	t1 := GenerateTable(157, 250, 15, 19)
	t2 := GenerateTable(98, 164, 121, 109)
	orig := make([]byte, 600)
	for i := range orig {
		orig[i] = byte(i)
	}
	data := append([]byte(nil), orig...)

	i1, i2 := 0, 0
	ApplyServer(&t1, &t2, &i1, &i2, data)

	t1d := GenerateTable(157, 250, 15, 19)
	t2d := GenerateTable(98, 164, 121, 109)
	d1, d2 := 0, 0
	ApplyServer(&t1d, &t2d, &d1, &d2, data)

	for i := range data {
		if data[i] != orig[i] {
			t.Fatalf("server roundtrip mismatch at %d", i)
		}
	}
}

func TestChangeCodeDeterministic(t *testing.T) {
	a1 := GenerateTable(31, 32, 253, 7)
	a2 := GenerateTable(63, 122, 207, 229)
	b1 := a1
	b2 := a2

	ChangeCode(&a1, &a2, 12345)
	ChangeCode(&b1, &b2, 12345)

	if a1 != b1 || a2 != b2 {
		t.Fatalf("ChangeCode should be deterministic")
	}
}
