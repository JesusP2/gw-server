package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

const (
	captureVersion = 2
	dirC2S         = 0
	dirS2C         = 1
	connGame       = 2
)

var captureMagic = [4]byte{'G', 'W', 'P', 'K'}

type scriptedPacket struct {
	MsgType uint16
	Payload []byte
}

// StartupScript is split around the second client auth message (0x2716).
// PreToken packets are sent after 0x2710, PostToken packets after 0x2716.
// PostToken extraction keeps startup S->C packets through LOGIN_COMPLETE and
// one final S->C burst, then stops at the first subsequent C->S packet.
type StartupScript struct {
	PreToken  []scriptedPacket
	PostToken []scriptedPacket
}

type captureRecord struct {
	Direction byte
	ConnType  byte
	MsgType   uint16
	Payload   []byte
}

func LoadStartupScript(path string) (*StartupScript, error) {
	recs, err := readCapture(path)
	if err != nil {
		return nil, err
	}

	script := &StartupScript{}
	started := false
	sawGameToken := false
	sawLoginComplete := false

	for _, rec := range recs {
		if rec.ConnType != connGame {
			continue
		}

		if !started {
			if rec.Direction == dirC2S && rec.MsgType == MsgAuthGameLogin {
				started = true
			}
			continue
		}

		if !sawGameToken {
			if rec.Direction == dirC2S && rec.MsgType == MsgAuthGameToken {
				sawGameToken = true
				continue
			}
			if rec.Direction == dirS2C {
				script.PreToken = append(script.PreToken, scriptedPacket{
					MsgType: rec.MsgType,
					Payload: append([]byte(nil), rec.Payload...),
				})
			}
			continue
		}

		if rec.Direction == dirS2C {
			script.PostToken = append(script.PostToken, scriptedPacket{
				MsgType: rec.MsgType,
				Payload: append([]byte(nil), rec.Payload...),
			})
			if rec.MsgType == MsgLoginComplete {
				sawLoginComplete = true
			}
			continue
		}

		// Reached the first client world packet after login complete.
		// Treat that as the end of startup replay extraction.
		if sawLoginComplete {
			break
		}

		// If a new 0x2710 appears before we observe login-complete, current
		// session is incomplete; stop so the caller can fail clearly.
		if rec.MsgType == MsgAuthGameLogin {
			break
		}
	}

	if !started {
		return nil, fmt.Errorf("no GAME 0x2710 found in capture")
	}
	if len(script.PreToken) == 0 && len(script.PostToken) == 0 {
		return nil, fmt.Errorf("no startup S→C packets extracted from capture")
	}
	if !sawGameToken {
		return nil, fmt.Errorf("capture missing GAME 0x2716 boundary")
	}
	if !sawLoginComplete {
		return nil, fmt.Errorf("capture missing GAME 0x2715 after 0x2716")
	}

	return script, nil
}

func readCapture(path string) ([]captureRecord, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open capture %s: %w", path, err)
	}
	defer f.Close()

	var magic [4]byte
	if err := binary.Read(f, binary.LittleEndian, &magic); err != nil {
		return nil, fmt.Errorf("read magic: %w", err)
	}
	if magic != captureMagic {
		return nil, fmt.Errorf("invalid capture magic")
	}

	var version uint16
	if err := binary.Read(f, binary.LittleEndian, &version); err != nil {
		return nil, fmt.Errorf("read version: %w", err)
	}
	if version != 1 && version != captureVersion {
		return nil, fmt.Errorf("unsupported capture version %d", version)
	}

	records := make([]captureRecord, 0, 512)
	for {
		var (
			direction  byte
			connType   byte
			msgType    uint16
			payloadLen uint32
		)

		if version == 1 {
			var hdr [16]byte
			if _, err := io.ReadFull(f, hdr[:]); err != nil {
				if err == io.EOF || err == io.ErrUnexpectedEOF {
					break
				}
				return nil, fmt.Errorf("read v1 record header: %w", err)
			}
			direction = hdr[8]
			connType = hdr[9]
			msgType = binary.LittleEndian.Uint16(hdr[10:12])
			payloadLen = binary.LittleEndian.Uint32(hdr[12:16])
		} else {
			var hdr [20]byte
			if _, err := io.ReadFull(f, hdr[:]); err != nil {
				if err == io.EOF || err == io.ErrUnexpectedEOF {
					break
				}
				return nil, fmt.Errorf("read v2 record header: %w", err)
			}
			direction = hdr[8]
			connType = hdr[9]
			msgType = binary.LittleEndian.Uint16(hdr[12:14])
			payloadLen = binary.LittleEndian.Uint32(hdr[16:20])
		}

		payload := make([]byte, payloadLen)
		if payloadLen > 0 {
			if _, err := io.ReadFull(f, payload); err != nil {
				return nil, fmt.Errorf("read record payload: %w", err)
			}
		}

		records = append(records, captureRecord{
			Direction: direction,
			ConnType:  connType,
			MsgType:   msgType,
			Payload:   payload,
		})
	}

	return records, nil
}
