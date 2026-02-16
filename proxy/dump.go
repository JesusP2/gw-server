package main

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"sort"
	"time"
)

type captureRecord struct {
	Timestamp time.Time
	Direction byte
	ConnType  byte
	MsgType   uint16
	RouteID   uint16
	HasRoute  bool
	Payload   []byte
}

type rawCaptureRecord struct {
	Timestamp time.Time
	Direction byte
	ConnType  byte
	Chunk     []byte
}

func readCapture(path string) ([]captureRecord, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var magic [4]byte
	var version uint16
	if err := binary.Read(f, binary.LittleEndian, &magic); err != nil {
		return nil, fmt.Errorf("reading magic: %w", err)
	}
	if magic != captureMagic {
		return nil, fmt.Errorf("bad magic: %v (expected GWPK)", magic)
	}
	if err := binary.Read(f, binary.LittleEndian, &version); err != nil {
		return nil, fmt.Errorf("reading version: %w", err)
	}
	if version != 1 && version != captureVersion {
		return nil, fmt.Errorf("unsupported version: %d", version)
	}

	var records []captureRecord
	for {
		var (
			tsNano     int64
			direction  byte
			connType   byte
			msgType    uint16
			routeID    uint16
			hasRoute   bool
			payloadLen uint32
		)

		if version == 1 {
			var hdr [16]byte
			if _, err := io.ReadFull(f, hdr[:]); err != nil {
				if err == io.EOF || err == io.ErrUnexpectedEOF {
					break
				}
				return nil, fmt.Errorf("reading v1 record: %w", err)
			}
			tsNano = int64(binary.LittleEndian.Uint64(hdr[0:8]))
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
				return nil, fmt.Errorf("reading v2 record: %w", err)
			}
			tsNano = int64(binary.LittleEndian.Uint64(hdr[0:8]))
			direction = hdr[8]
			connType = hdr[9]
			flags := hdr[10]
			msgType = binary.LittleEndian.Uint16(hdr[12:14])
			routeID = binary.LittleEndian.Uint16(hdr[14:16])
			hasRoute = flags&captureFlagHasRoute != 0
			payloadLen = binary.LittleEndian.Uint32(hdr[16:20])
		}

		var payload []byte
		if payloadLen > 0 {
			payload = make([]byte, payloadLen)
			if _, err := io.ReadFull(f, payload); err != nil {
				return nil, fmt.Errorf("reading payload: %w", err)
			}
		}

		records = append(records, captureRecord{
			Timestamp: time.Unix(0, tsNano),
			Direction: direction,
			ConnType:  connType,
			MsgType:   msgType,
			RouteID:   routeID,
			HasRoute:  hasRoute,
			Payload:   payload,
		})
	}

	return records, nil
}

func dumpCapture(path string, full bool) {
	records, err := readCapture(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if len(records) == 0 {
		fmt.Println("No packets in capture file.")
		return
	}

	for i, rec := range records {
		dir := "C→S"
		if rec.Direction == DirS2C {
			dir = "S→C"
		}
		conn := connTypeName(rec.ConnType)
		name := MessageName(rec.MsgType)
		totalLen := uint16(len(rec.Payload)) + HeaderSize

		if rec.HasRoute {
			fmt.Printf("[%s] %s %-5s #%-5d len=%-4d route=0x%04X 0x%04X %s\n",
				rec.Timestamp.Format("15:04:05.000000"),
				dir, conn, i+1, totalLen, rec.RouteID, rec.MsgType, name)
		} else {
			fmt.Printf("[%s] %s %-5s #%-5d len=%-4d 0x%04X %s\n",
				rec.Timestamp.Format("15:04:05.000000"),
				dir, conn, i+1, totalLen, rec.MsgType, name)
		}

		if full && len(rec.Payload) > 0 {
			fmt.Print(hex.Dump(rec.Payload))
		}
	}

	// Summary
	fmt.Printf("\n========== Summary ==========\n")
	fmt.Printf("Packets: %d\n", len(records))
	if len(records) > 1 {
		duration := records[len(records)-1].Timestamp.Sub(records[0].Timestamp)
		fmt.Printf("Duration: %s\n", duration.Round(time.Millisecond))
	}

	type msgCount struct {
		msgType uint16
		count   int
		c2s     int
		s2c     int
		bytes   int
	}
	counts := make(map[uint16]*msgCount)
	var totalBytes int
	for _, rec := range records {
		mc, ok := counts[rec.MsgType]
		if !ok {
			mc = &msgCount{msgType: rec.MsgType}
			counts[rec.MsgType] = mc
		}
		mc.count++
		mc.bytes += len(rec.Payload) + HeaderSize
		totalBytes += len(rec.Payload) + HeaderSize
		if rec.Direction == DirC2S {
			mc.c2s++
		} else {
			mc.s2c++
		}
	}

	var sorted []*msgCount
	for _, mc := range counts {
		sorted = append(sorted, mc)
	}
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].count > sorted[j].count
	})

	fmt.Printf("Total bytes: %d (%.1f KB)\n\n", totalBytes, float64(totalBytes)/1024)
	fmt.Printf("%-8s %-30s %6s %6s %6s %8s\n", "MsgType", "Name", "Total", "C→S", "S→C", "Bytes")
	fmt.Println("-------- ------------------------------ ------ ------ ------ --------")
	for _, mc := range sorted {
		fmt.Printf("0x%04X   %-30s %6d %6d %6d %8d\n",
			mc.msgType, MessageName(mc.msgType), mc.count, mc.c2s, mc.s2c, mc.bytes)
	}
}

func readRawCapture(path string) ([]rawCaptureRecord, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var magic [4]byte
	var version uint16
	if err := binary.Read(f, binary.LittleEndian, &magic); err != nil {
		return nil, fmt.Errorf("reading raw magic: %w", err)
	}
	if magic != rawCaptureMagic {
		return nil, fmt.Errorf("bad raw magic: %v (expected GWRW)", magic)
	}
	if err := binary.Read(f, binary.LittleEndian, &version); err != nil {
		return nil, fmt.Errorf("reading raw version: %w", err)
	}
	if version != rawCaptureVersion {
		return nil, fmt.Errorf("unsupported raw version: %d", version)
	}

	var records []rawCaptureRecord
	var hdr [16]byte

	for {
		if _, err := io.ReadFull(f, hdr[:]); err != nil {
			if err == io.EOF || err == io.ErrUnexpectedEOF {
				break
			}
			return nil, fmt.Errorf("reading raw record: %w", err)
		}

		tsNano := int64(binary.LittleEndian.Uint64(hdr[0:8]))
		chunkLen := binary.LittleEndian.Uint32(hdr[12:16])

		var chunk []byte
		if chunkLen > 0 {
			chunk = make([]byte, chunkLen)
			if _, err := io.ReadFull(f, chunk); err != nil {
				return nil, fmt.Errorf("reading raw chunk: %w", err)
			}
		}

		records = append(records, rawCaptureRecord{
			Timestamp: time.Unix(0, tsNano),
			Direction: hdr[8],
			ConnType:  hdr[9],
			Chunk:     chunk,
		})
	}

	return records, nil
}

func dumpRawCapture(path string, full bool) {
	records, err := readRawCapture(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if len(records) == 0 {
		fmt.Println("No raw chunks in capture file.")
		return
	}

	var totalBytes int
	s2cChunks := 0
	c2sChunks := 0

	for i, rec := range records {
		dir := "C→S"
		if rec.Direction == DirS2C {
			dir = "S→C"
			s2cChunks++
		} else {
			c2sChunks++
		}
		totalBytes += len(rec.Chunk)

		fmt.Printf("[%s] %s %-5s #%-5d chunk=%d bytes\n",
			rec.Timestamp.Format("15:04:05.000000"),
			dir, connTypeName(rec.ConnType), i+1, len(rec.Chunk))

		if full && len(rec.Chunk) > 0 {
			fmt.Print(hex.Dump(rec.Chunk))
		}
	}

	fmt.Printf("\n========== Raw Summary ==========\n")
	fmt.Printf("Chunks: %d\n", len(records))
	if len(records) > 1 {
		duration := records[len(records)-1].Timestamp.Sub(records[0].Timestamp)
		fmt.Printf("Duration: %s\n", duration.Round(time.Millisecond))
	}
	fmt.Printf("C→S chunks: %d\n", c2sChunks)
	fmt.Printf("S→C chunks: %d\n", s2cChunks)
	fmt.Printf("Total raw bytes: %d (%.1f KB)\n", totalBytes, float64(totalBytes)/1024)
}
