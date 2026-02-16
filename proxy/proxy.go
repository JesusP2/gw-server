package main

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	packetCount      atomic.Uint64
	bytesTotal       atomic.Uint64
	bytesC2S         atomic.Uint64
	bytesS2C         atomic.Uint64
	unknownMsgCount  atomic.Uint64
	resyncDropTotal  atomic.Uint64
)

var debugRekeyLogging bool

// connState holds the shared cipher state for a single proxied connection.
// Both directions use TEncryptClient (same tables, both indices advance per byte).
// Each direction has its own independent cipher instance (indices advance separately).
type connState struct {
	mu        sync.Mutex
	c2sCipher *Cipher // decrypts client→server traffic
	s2cCipher *Cipher // decrypts server→client traffic
}

func (cs *connState) decrypt(data []byte, isC2S bool) {
	cs.mu.Lock()
	if isC2S {
		cs.c2sCipher.DecryptClient(data)
	} else {
		cs.s2cCipher.DecryptClient(data)
	}
	cs.mu.Unlock()
}

func (cs *connState) rekey(code uint32) {
	cs.mu.Lock()
	cs.c2sCipher.ChangeCode(code)
	cs.s2cCipher.ChangeCode(code)
	cs.mu.Unlock()
}

// handleConnection manages a single proxied connection.
func handleConnection(clientConn net.Conn, remoteAddr string, connType string) {
	defer clientConn.Close()

	clientAddr := clientConn.RemoteAddr().String()
	log.Printf("[%s] New connection from %s -> %s", connType, clientAddr, remoteAddr)

	remoteConn, err := net.DialTimeout("tcp", remoteAddr, 10*time.Second)
	if err != nil {
		log.Printf("[%s] Failed to connect to %s: %v", connType, remoteAddr, err)
		return
	}
	defer remoteConn.Close()

	// Match original proxy: set TCP_NODELAY and tune buffers
	if tc, ok := remoteConn.(*net.TCPConn); ok {
		tc.SetNoDelay(true)
		tc.SetReadBuffer(256 * 1024)
		tc.SetWriteBuffer(256 * 1024)
	}
	if tc, ok := clientConn.(*net.TCPConn); ok {
		tc.SetNoDelay(true)
		tc.SetReadBuffer(256 * 1024)
		tc.SetWriteBuffer(256 * 1024)
	}

	log.Printf("[%s] Connected to remote %s", connType, remoteAddr)

	// Both directions use TEncryptClient — confirmed by decompiled
	// CClientSocket init creating two TEncryptClient instances.
	state := &connState{
		c2sCipher: NewClientCipher(),
		s2cCipher: NewClientCipher(),
	}

	var wg sync.WaitGroup
	wg.Add(2)

	// Client → Server
	go func() {
		defer wg.Done()
		relay(clientConn, remoteConn, state, true, connType)
		if tc, ok := remoteConn.(*net.TCPConn); ok {
			tc.CloseWrite()
		}
	}()

	// Server → Client
	go func() {
		defer wg.Done()
		relay(remoteConn, clientConn, state, false, connType)
		if tc, ok := clientConn.(*net.TCPConn); ok {
			tc.CloseWrite()
		}
	}()

	wg.Wait()
	log.Printf("[%s] Connection closed: %s <-> %s", connType, clientAddr, remoteAddr)
}

// relay reads from src, writes to dst (unmodified encrypted bytes),
// and shadow-decrypts a copy for packet logging.
func relay(src, dst net.Conn, state *connState, isC2S bool, connType string) {
	direction := "S→C"
	if isC2S {
		direction = "C→S"
	}

	reader := &PacketReader{}
	buf := make([]byte, 65536)
	firstChunk := true

	for {
		n, err := src.Read(buf)
		if n > 0 {
			bytesTotal.Add(uint64(n))
			if isC2S {
				bytesC2S.Add(uint64(n))
			} else {
				bytesS2C.Add(uint64(n))
			}

			// Persist raw encrypted bytes. This guarantees we keep data even if
			// packet decode state drifts later in the stream.
			if globalRawRecorder != nil {
				globalRawRecorder.RecordChunk(buf[:n], isC2S, connType)
			}

			// Log raw (encrypted) first chunk for debugging cipher issues
			if firstChunk {
				firstChunk = false
				dumpLen := n
				if dumpLen > 64 {
					dumpLen = 64
				}
				log.Printf("[%s] %s RAW (encrypted) first %d bytes:\n%s",
					connType, direction, dumpLen, hex.Dump(buf[:dumpLen]))
			}

			// Forward raw encrypted bytes
			if _, wErr := dst.Write(buf[:n]); wErr != nil {
				log.Printf("[%s] %s write error: %v", connType, direction, wErr)
				return
			}

			// Shadow-decrypt a copy
			decrypted := make([]byte, n)
			copy(decrypted, buf[:n])
			state.decrypt(decrypted, isC2S)

			// Parse and log packets
			reader.Write(decrypted)
			for {
				pkt, ok := reader.Next()
				if !ok {
					break
				}
				logPacket(pkt, direction, connType)

				// Record full packet to capture file
				if globalRecorder != nil {
					globalRecorder.Record(pkt, isC2S, connType)
				}

				// Check for rekeying (server→client direction only)
				if !isC2S && RekeyMsgTypes[pkt.MsgType] {
					handleRekey(pkt, state)
				}
			}
		}

		if err != nil {
			if err == io.EOF {
				if reader.Buffered() > 0 {
					dumpLen := reader.Buffered()
					if dumpLen > 64 {
						dumpLen = 64
					}
					head := reader.Peek(dumpLen)
					log.Printf("[%s] %s EOF with %d undecoded decrypted bytes (first %d):\n%s",
						connType, direction, reader.Buffered(), dumpLen, hex.Dump(head))
				}
				if drops := reader.ResyncDrops(); drops > 0 {
					resyncDropTotal.Add(drops)
					log.Printf("[%s] %s parser resync dropped %d bytes", connType, direction, drops)
				}
				log.Printf("[%s] %s reached EOF", connType, direction)
			} else {
				log.Printf("[%s] %s read error: %v", connType, direction, err)
			}
			return
		}
	}
}

// handleRekey detects rekeying events and attempts to apply ChangeCode.
func handleRekey(pkt *Packet, state *connState) {
	if !debugRekeyLogging {
		log.Printf("[REKEY] 0x%04X %s payload=%d (use -debug-rekey for detailed payload dump)",
			pkt.MsgType, pkt.Name(), len(pkt.Payload))
		return
	}

	log.Printf("[REKEY] *** Rekey message 0x%04X (%s), payload %d bytes ***",
		pkt.MsgType, pkt.Name(), len(pkt.Payload))

	if len(pkt.Payload) > 0 {
		dumpLen := len(pkt.Payload)
		if dumpLen > 256 {
			dumpLen = 256
		}
		log.Printf("[REKEY] Payload:\n%s", hex.Dump(pkt.Payload[:dumpLen]))
	}

	// Log candidate DWORD values at common offsets for analysis.
	if len(pkt.Payload) >= 4 {
		for _, off := range []int{0, 4, 8, 12, 16} {
			if off+4 <= len(pkt.Payload) {
				code := binary.LittleEndian.Uint32(pkt.Payload[off : off+4])
				log.Printf("[REKEY]   candidate code at +%d: 0x%08X (%d)", off, code, code)
			}
		}
	}

	// TODO: Once we identify the correct offset, uncomment:
	// code := binary.LittleEndian.Uint32(pkt.Payload[OFFSET:OFFSET+4])
	// state.rekey(code)
	// log.Printf("[REKEY] Applied ChangeCode(0x%08X) to both ciphers", code)
}

// logPacket logs a decoded packet.
func logPacket(pkt *Packet, direction string, connType string) {
	num := packetCount.Add(1)
	ts := time.Now().Format("15:04:05.000")
	if strings.HasPrefix(MessageName(pkt.MsgType), "UNKNOWN_") {
		unknownMsgCount.Add(1)
	}

	name := MessageName(pkt.MsgType)
	if pkt.HasRoute {
		fmt.Printf("[%s] %s #%-5d len=%-4d route=0x%04X 0x%04X %s\n",
			ts, direction, num, pkt.Length, pkt.RouteID, pkt.MsgType, name)
	} else {
		fmt.Printf("[%s] %s #%-5d len=%-4d 0x%04X %s\n",
			ts, direction, num, pkt.Length, pkt.MsgType, name)
	}

	if len(pkt.Payload) > 0 {
		dumpLen := len(pkt.Payload)
		if dumpLen > 128 {
			dumpLen = 128
		}
		fmt.Print(hex.Dump(pkt.Payload[:dumpLen]))
		if len(pkt.Payload) > 128 {
			fmt.Printf("  ... (%d more bytes)\n", len(pkt.Payload)-128)
		}
	}
}
