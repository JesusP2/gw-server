package schema

import "fmt"

const (
	NPCEntityDetailPayloadLen = 80

	npcEntityDetailEntityIDOffset = 0
	npcEntityDetailGroupOffset    = 4
	npcEntityDetailTemplateOffset = 8
	npcEntityDetailStyleOffset    = 32
	npcEntityDetailSigLoOffset    = 72
	npcEntityDetailSigHiOffset    = 76

	npcEntityDetailDefaultGroupCount = uint32(1)
	npcEntityDetailDefaultStyle      = uint32(0x01000101)
	npcEntityDetailDefaultSigLo      = uint32(0xC61508BF)
	npcEntityDetailDefaultSigHi      = uint32(0x00064AF4)
)

// NPCEntityDetail is a mutable typed view over 0x272D bytes.
type NPCEntityDetail struct {
	buf []byte
}

func WrapNPCEntityDetail(payload []byte) (NPCEntityDetail, error) {
	if len(payload) != NPCEntityDetailPayloadLen {
		return NPCEntityDetail{}, fmt.Errorf("0x272D payload len mismatch: got=%d want=%d", len(payload), NPCEntityDetailPayloadLen)
	}
	return NPCEntityDetail{buf: payload}, nil
}

func NewNPCEntityDetailPayload() NPCEntityDetail {
	msg := NPCEntityDetail{buf: make([]byte, NPCEntityDetailPayloadLen)}
	msg.SetGroupCount(npcEntityDetailDefaultGroupCount)
	msg.SetStyleMarker(npcEntityDetailDefaultStyle)
	msg.SetSignature(npcEntityDetailDefaultSigLo, npcEntityDetailDefaultSigHi)
	msg.FillMaskFF()
	return msg
}

func (m NPCEntityDetail) Bytes() []byte {
	return m.buf
}

func (m *NPCEntityDetail) FillMaskFF() {
	fillByte(m.buf, 12, 32, 0xFF)
}

func (m NPCEntityDetail) EntityID() uint32 {
	v, err := NewCursor(m.buf).U32(npcEntityDetailEntityIDOffset)
	if err != nil {
		return 0
	}
	return v
}

func (m *NPCEntityDetail) SetEntityID(v uint32) {
	_ = NewCursor(m.buf).PutU32(npcEntityDetailEntityIDOffset, v)
}

func (m NPCEntityDetail) GroupCount() uint32 {
	v, err := NewCursor(m.buf).U32(npcEntityDetailGroupOffset)
	if err != nil {
		return 0
	}
	return v
}

func (m *NPCEntityDetail) SetGroupCount(v uint32) {
	_ = NewCursor(m.buf).PutU32(npcEntityDetailGroupOffset, v)
}

func (m NPCEntityDetail) TemplateHint() uint32 {
	v, err := NewCursor(m.buf).U32(npcEntityDetailTemplateOffset)
	if err != nil {
		return 0
	}
	return v
}

func (m *NPCEntityDetail) SetTemplateHint(v uint32) {
	_ = NewCursor(m.buf).PutU32(npcEntityDetailTemplateOffset, v)
}

func (m NPCEntityDetail) StyleMarker() uint32 {
	v, err := NewCursor(m.buf).U32(npcEntityDetailStyleOffset)
	if err != nil {
		return 0
	}
	return v
}

func (m *NPCEntityDetail) SetStyleMarker(v uint32) {
	_ = NewCursor(m.buf).PutU32(npcEntityDetailStyleOffset, v)
}

func (m NPCEntityDetail) Signature() (uint32, uint32) {
	lo, err := NewCursor(m.buf).U32(npcEntityDetailSigLoOffset)
	if err != nil {
		return 0, 0
	}
	hi, err := NewCursor(m.buf).U32(npcEntityDetailSigHiOffset)
	if err != nil {
		return lo, 0
	}
	return lo, hi
}

func (m *NPCEntityDetail) SetSignature(lo uint32, hi uint32) {
	_ = NewCursor(m.buf).PutU32(npcEntityDetailSigLoOffset, lo)
	_ = NewCursor(m.buf).PutU32(npcEntityDetailSigHiOffset, hi)
}
