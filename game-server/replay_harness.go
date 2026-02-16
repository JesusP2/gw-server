package main

import (
	"fmt"
	"net"
	"time"
)

type ReplayPacket struct {
	MsgType uint16
	Payload []byte
}

type ReplayScript struct {
	Name             string
	ClientPackets    []ReplayPacket
	StrictExpected   []uint16
	TolerantExpected []uint16
	StepDelay        time.Duration
}

type ReplayResult struct {
	ObservedTypes []uint16
}

// ExtractGameClientPacketsFromCapture builds a replayable C->S packet list from
// a proxy .gwpk capture.
func ExtractGameClientPacketsFromCapture(path string, startAtLogin bool) ([]ReplayPacket, error) {
	recs, err := readCapture(path)
	if err != nil {
		return nil, err
	}

	started := !startAtLogin
	out := make([]ReplayPacket, 0, len(recs))
	for _, rec := range recs {
		if rec.ConnType != connGame || rec.Direction != dirC2S {
			continue
		}
		if !started {
			if rec.MsgType != MsgAuthGameLogin {
				continue
			}
			started = true
		}
		out = append(out, ReplayPacket{
			MsgType: rec.MsgType,
			Payload: append([]byte(nil), rec.Payload...),
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no game C->S packets extracted from %s", path)
	}
	return out, nil
}

// RunReplayScript feeds a deterministic client packet script into a handler
// and checks strict/tolerant response requirements.
func RunReplayScript(
	handlerFactory func(serverConn net.Conn) *GameHandler,
	script ReplayScript,
	timeout time.Duration,
) (*ReplayResult, error) {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	h := handlerFactory(serverConn)
	done := make(chan error, 1)
	go func() {
		defer serverConn.Close()
		done <- h.Handle()
	}()

	client := &replayClient{
		conn:       clientConn,
		sendCipher: NewClientCipher(),
		recvCipher: NewClientCipher(),
		reader:     &PacketReader{},
	}
	observedCh := make(chan uint16, 8192)
	stopReader := make(chan struct{})
	stepDelay := script.StepDelay
	if stepDelay <= 0 {
		stepDelay = 5 * time.Millisecond
	}

	go func() {
		for {
			select {
			case <-stopReader:
				close(observedCh)
				return
			default:
			}
			func() {
				defer func() {
					_ = recover()
				}()
				pkt := client.recvPacketNoFail(50 * time.Millisecond)
				if pkt != nil {
					observedCh <- pkt.MsgType
				}
			}()
		}
	}()

	for _, step := range script.ClientPackets {
		client.sendPacketNoFail(step.MsgType, step.Payload)
		time.Sleep(stepDelay)
	}

	// Allow in-flight world updates to flush before closing C->S.
	time.Sleep(200 * time.Millisecond)
	clientConn.Close()
	select {
	case <-done:
	case <-time.After(timeout):
		close(stopReader)
		return nil, fmt.Errorf("replay %q timed out", script.Name)
	}

	// Drain final S->C packets emitted just before handler exit.
	time.Sleep(100 * time.Millisecond)
	close(stopReader)
	observed := make([]uint16, 0, len(observedCh))
	for msg := range observedCh {
		observed = append(observed, msg)
	}

	if !isSubsequence(observed, script.StrictExpected) {
		return nil, fmt.Errorf("replay %q strict expectation failed: expected subsequence %v in observed %v",
			script.Name, script.StrictExpected, observed)
	}
	for _, msg := range script.TolerantExpected {
		if !containsMsg(observed, msg) {
			return nil, fmt.Errorf("replay %q missing tolerant expected msg 0x%04X (observed %v)",
				script.Name, msg, observed)
		}
	}

	return &ReplayResult{ObservedTypes: observed}, nil
}

func isSubsequence(observed []uint16, expected []uint16) bool {
	if len(expected) == 0 {
		return true
	}
	j := 0
	for _, msg := range observed {
		if msg == expected[j] {
			j++
			if j == len(expected) {
				return true
			}
		}
	}
	return false
}

func containsMsg(observed []uint16, msgType uint16) bool {
	for _, got := range observed {
		if got == msgType {
			return true
		}
	}
	return false
}

type replayClient struct {
	conn       net.Conn
	sendCipher *Cipher
	recvCipher *Cipher
	reader     *PacketReader
}

func (c *replayClient) sendPacketNoFail(msgType uint16, payload []byte) {
	raw := BuildPacket(msgType, payload)
	c.sendCipher.DecryptClient(raw)
	_ = c.conn.SetWriteDeadline(time.Now().Add(500 * time.Millisecond))
	_, _ = c.conn.Write(raw)
}

func (c *replayClient) recvPacketNoFail(timeout time.Duration) *Packet {
	buf := make([]byte, 4096)
	for {
		if pkt, ok := c.reader.Next(); ok {
			return pkt
		}
		_ = c.conn.SetReadDeadline(time.Now().Add(timeout))
		n, err := c.conn.Read(buf)
		if err != nil {
			return nil
		}
		chunk := append([]byte(nil), buf[:n]...)
		c.recvCipher.DecryptClient(chunk)
		c.reader.Write(chunk)
	}
}
