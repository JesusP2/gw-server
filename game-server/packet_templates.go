package main

import "encoding/binary"

func buildUint32Payload(values ...uint32) []byte {
	out := make([]byte, 4*len(values))
	for i, v := range values {
		binary.LittleEndian.PutUint32(out[i*4:(i+1)*4], v)
	}
	return out
}

func sendUint32Packet(h *GameHandler, msgType uint16, values ...uint32) error {
	return h.sendRaw(BuildPacket(msgType, buildUint32Payload(values...)))
}
