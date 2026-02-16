package gwproto

import "testing"

func TestMessageName(t *testing.T) {
	if got := MessageName(MsgAuthGameLogin); got != "AUTH_GAME_LOGIN" {
		t.Fatalf("known name: got %q", got)
	}
	if got := MessageName(0xFFFF); got != "UNKNOWN_FFFF" {
		t.Fatalf("unknown name: got %q", got)
	}
}

func TestLikelyHeuristics(t *testing.T) {
	if !IsLikelyMsgType(MsgAuthLoginReq) {
		t.Fatalf("expected auth msg type to be likely")
	}
	if !IsLikelyMsgType(0x280A) {
		t.Fatalf("expected game-range msg type to be likely")
	}
	if IsLikelyMsgType(0x0400) {
		t.Fatalf("unexpected likely verdict for 0x0400")
	}

	if !IsLikelyRouteID(0x0002) {
		t.Fatalf("expected route 0x0002 to be likely")
	}
	if IsLikelyRouteID(0x1234) {
		t.Fatalf("unexpected likely verdict for route 0x1234")
	}
}
