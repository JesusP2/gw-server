package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

const (
	captureVersion = 1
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
				break
			}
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
	if version != captureVersion {
		return nil, fmt.Errorf("unsupported capture version %d", version)
	}

	records := make([]captureRecord, 0, 512)
	var hdr [16]byte
	for {
		if _, err := io.ReadFull(f, hdr[:]); err != nil {
			if err == io.EOF || err == io.ErrUnexpectedEOF {
				break
			}
			return nil, fmt.Errorf("read record header: %w", err)
		}

		payloadLen := binary.LittleEndian.Uint32(hdr[12:16])
		payload := make([]byte, payloadLen)
		if payloadLen > 0 {
			if _, err := io.ReadFull(f, payload); err != nil {
				return nil, fmt.Errorf("read record payload: %w", err)
			}
		}

		records = append(records, captureRecord{
			Direction: hdr[8],
			ConnType:  hdr[9],
			MsgType:   binary.LittleEndian.Uint16(hdr[10:12]),
			Payload:   payload,
		})
	}

	return records, nil
}
