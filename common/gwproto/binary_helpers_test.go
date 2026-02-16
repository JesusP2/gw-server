package gwproto

import "testing"

func TestFixedCStringHelpers(t *testing.T) {
	buf := make([]byte, 8)
	WriteFixedCString(buf, "hero")
	if got := ReadFixedCString(buf); got != "hero" {
		t.Fatalf("ReadFixedCString: got %q want %q", got, "hero")
	}

	WriteFixedCString(buf, "verylongname")
	if got := ReadFixedCString(buf); got != "verylong" {
		t.Fatalf("truncated fixed string: got %q want %q", got, "verylong")
	}
}

func TestUTF16Helpers(t *testing.T) {
	raw := EncodeUTF16LEZ("Athens")
	if got := DecodeUTF16LEZ(raw); got != "Athens" {
		t.Fatalf("DecodeUTF16LEZ: got %q want %q", got, "Athens")
	}

	if got := DecodeUTF16LEZ(nil); got != "" {
		t.Fatalf("nil decode: got %q want empty", got)
	}
}

func TestApplyPatches(t *testing.T) {
	buf := make([]byte, 10)
	err := ApplyPatches(buf,
		Patch{Offset: 0, Data: []byte{1, 2}},
		Patch{Offset: 5, Data: []byte{9, 8, 7}},
	)
	if err != nil {
		t.Fatalf("ApplyPatches: %v", err)
	}
	if buf[0] != 1 || buf[1] != 2 || buf[5] != 9 || buf[7] != 7 {
		t.Fatalf("patch data mismatch: %v", buf)
	}

	if err := ApplyPatches(buf, Patch{Offset: -1, Data: []byte{1}}); err == nil {
		t.Fatalf("expected negative offset error")
	}
	if err := ApplyPatches(buf, Patch{Offset: 9, Data: []byte{1, 2}}); err == nil {
		t.Fatalf("expected overflow patch error")
	}
}
