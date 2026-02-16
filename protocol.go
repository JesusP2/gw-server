package main

import "encoding/binary"

// Message type constants for the auth protocol.
const (
	MsgAuthLoginReq    = 0x0001
	MsgAuthAck         = 0x0003
	MsgAuthLoginData   = 0x0004
	MsgAuthSessionReq  = 0x0006
	MsgAuthServerInfo  = 0x0007
	MsgAuthServerName  = 0x2718
	MsgAuthGameRedirect = 0x2711
)

// BuildAuthAck constructs a 0x0003 AUTH_ACK packet.
// Payload: uint32 status (1 = success).
func BuildAuthAck(status uint32) []byte {
	payload := make([]byte, 4)
	binary.LittleEndian.PutUint32(payload[0:4], status)
	return BuildPacket(MsgAuthAck, payload)
}

// BuildServerName constructs a 0x2718 AUTH_SERVER_NAME packet.
// Payload: 44 bytes — char[32] name + 12 bytes flags.
//
// Layout:
//   +0x00  char[32]  server name
//   +0x20  uint32    server index (unique per entry — client dedup key)
//   +0x24  uint32    status flags (0x0101 = online)
//   +0x28  uint32    extra flags  (observed 0x00010000)
func BuildServerName(name string, index uint32) []byte {
	payload := make([]byte, 44)
	copy(payload[0:32], name)
	binary.LittleEndian.PutUint32(payload[32:36], index)
	payload[36] = 0x01
	payload[37] = 0x01
	payload[42] = 0x01
	return BuildPacket(MsgAuthServerName, payload)
}

// BuildServerInfo constructs a 0x0007 AUTH_SERVER_INFO packet.
// Payload: 80 bytes — 32 bytes padding + char[32] name + 16 bytes flags.
// Matches captured layout exactly.
func BuildServerInfo(name string) []byte {
	payload := make([]byte, 80)
	// +0x00: 32 bytes of zeros (padding / empty first field)
	// +0x20: server name (32 bytes, null-padded)
	copy(payload[32:64], name)
	// +0x40: 00 00 00 00
	// +0x44: 01 00 00 00 (status = online)
	payload[68] = 0x01
	// +0x48: 00 00 00 00
	// +0x4C: 01 00 01 01 (flags)
	payload[76] = 0x01
	payload[78] = 0x01
	payload[79] = 0x01
	return BuildPacket(MsgAuthServerInfo, payload)
}

// BuildGameRedirect constructs a 0x2711 AUTH_GAME_REDIRECT packet.
// Payload: 67 bytes — status + char[32] ip + padding + uint32 port + char[26] token.
// Matches captured layout exactly.
func BuildGameRedirect(ip string, port uint16, token string) []byte {
	payload := make([]byte, 67)
	// +0x00: status (1 = success)
	payload[0] = 0x01
	// +0x01: IP address (null-terminated, padded to 32 bytes)
	copy(payload[1:33], ip)
	// +0x21: 3 bytes padding (zeros)
	// +0x24: port as uint32 LE
	binary.LittleEndian.PutUint32(payload[0x24:0x28], uint32(port))
	// +0x28: null separator
	// +0x29: session token (up to 25 chars + null)
	copy(payload[0x29:], token)
	return BuildPacket(MsgAuthGameRedirect, payload)
}

// ExtractUsername reads a null-terminated string from the start of a payload.
// Used to extract username from AUTH_LOGIN_DATA and AUTH_SESSION_REQ.
func ExtractUsername(payload []byte) string {
	for i, b := range payload {
		if b == 0 {
			return string(payload[:i])
		}
	}
	if len(payload) > 32 {
		return string(payload[:32])
	}
	return string(payload)
}
