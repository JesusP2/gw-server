package main

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"log"
	"math"
	"net"

	"godswar-common/gwproto"
)

func isTimeoutError(err error) bool {
	ne, ok := err.(net.Error)
	return ok && ne.Timeout()
}

func (h *GameHandler) logClientPacket(phase string, pkt *Packet) {
	log.Printf("[GAME] C→S %s 0x%04X %s (%d bytes)", phase, pkt.MsgType, pkt.Name(), len(pkt.Payload))
	if !h.shouldDumpPayload(pkt) {
		return
	}

	dumpLen := len(pkt.Payload)
	if h.opts.DumpPayloadBytes > 0 && dumpLen > h.opts.DumpPayloadBytes {
		dumpLen = h.opts.DumpPayloadBytes
	}
	log.Printf("[GAME] C→S %s 0x%04X payload first %d bytes:\n%s",
		phase, pkt.MsgType, dumpLen, hex.Dump(pkt.Payload[:dumpLen]))
}

func (h *GameHandler) shouldDumpPayload(pkt *Packet) bool {
	if len(pkt.Payload) == 0 || h.opts.DumpPayloadBytes <= 0 {
		return false
	}
	switch pkt.MsgType {
	case MsgHeartbeatTick, 0x27d2:
		return false
	default:
		return true
	}
}

func minInt(a int, b int) int {
	if a < b {
		return a
	}
	return b
}

func mathFloat32Bits(v float32) uint32 {
	return math.Float32bits(v)
}

func mathFloat32FromBits(v uint32) float32 {
	return math.Float32frombits(v)
}

func (h *GameHandler) recvPacket() (*Packet, error) {
	buf := make([]byte, 4096)
	for {
		if pkt, ok := h.reader.Next(); ok {
			return pkt, nil
		}

		n, err := h.conn.Read(buf)
		if n > 0 {
			decrypted := make([]byte, n)
			copy(decrypted, buf[:n])
			h.recvCipher.DecryptClient(decrypted)
			h.reader.Write(decrypted)
		}
		if err != nil {
			if buffered := h.reader.Buffered(); buffered > 0 {
				dumpLen := buffered
				if dumpLen > 64 {
					dumpLen = 64
				}
				head := h.reader.Peek(dumpLen)
				log.Printf("[GAME] recv error with %d buffered decrypted bytes (first %d):\n%s",
					buffered, dumpLen, hex.Dump(head))
			}
			return nil, err
		}
	}
}

func (h *GameHandler) sendRaw(plaintext []byte) error {
	encrypted := make([]byte, len(plaintext))
	copy(encrypted, plaintext)
	h.sendCipher.DecryptClient(encrypted)

	written := 0
	for written < len(encrypted) {
		n, err := h.conn.Write(encrypted[written:])
		if err != nil {
			return err
		}
		written += n
	}
	return nil
}

func parseGameAuthPayload(payload []byte) (username string, token string, tail byte, err error) {
	if len(payload) < 58 {
		return "", "", 0, fmt.Errorf("payload too short: %d", len(payload))
	}

	username = gwproto.ReadFixedCString(payload[0:32])
	token = gwproto.ReadFixedCString(payload[32:57])
	tail = payload[57]
	if username == "" {
		return "", "", 0, fmt.Errorf("empty username")
	}
	if token == "" {
		return "", "", 0, fmt.Errorf("empty token")
	}
	return username, token, tail, nil
}

func trimNullString(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

func packetName(msgType uint16) string {
	return gwproto.MessageName(msgType)
}
