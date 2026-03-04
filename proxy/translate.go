package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// ─── Message type and chat channels ─────────────────────────────────────────

const MsgTalk uint16 = 0x2743

// Chat channel constants (TQ Digital convention — needs validation from live captures).
const (
	ChanNormal  uint16 = 2000
	ChanWhisper uint16 = 2001
	ChanAction  uint16 = 2002
	ChanTeam    uint16 = 2003
	ChanGuild   uint16 = 2004
	ChanSystem  uint16 = 2005
	ChanWorld   uint16 = 2006
)

// ─── MsgTalkData — parsed chat message ──────────────────────────────────────
//
// FORMAT (best-guess, derived from TQ Digital conventions + decompiled hints):
//
//   [4  bytes] color        (ARGB text color)
//   [2  bytes] channel      (chat channel / talk type)
//   [2  bytes] style        (text style flags)
//   [4  bytes] senderUID    (entity ID of sender)
//   [4  bytes] receiverUID  (entity ID of target, 0 = broadcast)
//   [1  byte ] stringCount  (number of packed strings, typically 4)
//   For each string:
//     [1 byte] length
//     [N bytes] UTF-8 text
//   Strings order: senderName, targetName, suffix, message
//
// ⚠  This layout is NOT confirmed from live captures yet.
//    Enable sniff mode (-translate-sniff) to log raw 0x2743 payloads and
//    determine the real offsets from actual chat traffic.

type MsgTalkData struct {
	Color       uint32
	Channel     uint16
	Style       uint16
	SenderUID   uint32
	ReceiverUID uint32
	SenderName  string
	TargetName  string
	Suffix      string
	Message     string
}

// ParseMsgTalk attempts to extract chat fields from a 0x2743 payload.
// Returns nil if the payload doesn't look like a chat message.
func ParseMsgTalk(payload []byte) *MsgTalkData {
	if len(payload) < 17 {
		return nil
	}

	t := &MsgTalkData{
		Color:       binary.LittleEndian.Uint32(payload[0:4]),
		Channel:     binary.LittleEndian.Uint16(payload[4:6]),
		Style:       binary.LittleEndian.Uint16(payload[6:8]),
		SenderUID:   binary.LittleEndian.Uint32(payload[8:12]),
		ReceiverUID: binary.LittleEndian.Uint32(payload[12:16]),
	}

	off := 16
	count := int(payload[off])
	off++

	if count < 1 || count > 8 {
		return nil // doesn't look like packed-string chat
	}

	strs := make([]string, 0, count)
	for i := 0; i < count && off < len(payload); i++ {
		sLen := int(payload[off])
		off++
		if off+sLen > len(payload) {
			return nil
		}
		strs = append(strs, string(payload[off:off+sLen]))
		off += sLen
	}

	if len(strs) >= 1 {
		t.SenderName = strs[0]
	}
	if len(strs) >= 2 {
		t.TargetName = strs[1]
	}
	if len(strs) >= 3 {
		t.Suffix = strs[2]
	}
	if len(strs) >= 4 {
		t.Message = strs[3]
	}

	// Sanity: reject if message is empty or not printable
	if t.Message == "" || !isPrintable(t.Message) {
		return nil
	}
	return t
}

// Serialize rebuilds the wire payload for a MsgTalkData.
func (t *MsgTalkData) Serialize() []byte {
	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, t.Color)
	binary.Write(&buf, binary.LittleEndian, t.Channel)
	binary.Write(&buf, binary.LittleEndian, t.Style)
	binary.Write(&buf, binary.LittleEndian, t.SenderUID)
	binary.Write(&buf, binary.LittleEndian, t.ReceiverUID)

	strs := []string{t.SenderName, t.TargetName, t.Suffix, t.Message}
	buf.WriteByte(byte(len(strs)))
	for _, s := range strs {
		if len(s) > 255 {
			s = s[:255]
		}
		buf.WriteByte(byte(len(s)))
		buf.WriteString(s)
	}
	return buf.Bytes()
}

// ─── ChatTranslator ─────────────────────────────────────────────────────────

// ChatTranslator detects chat packets, translates them, and caches results.
// It operates in two modes:
//
//   Sidecar (default): log translated text to the console. No packet modification.
//   Inject:            rewrite the packet payload with translated text (requires MITM relay).
type ChatTranslator struct {
	cache      sync.Map // original text → translated text
	enabled    bool
	sniffMode  bool   // log raw payloads for format analysis
	injectMode bool   // rewrite packets (vs sidecar console-only)
	apiURL     string // e.g. "http://localhost:5000" for LibreTranslate
	srcLang    string
	dstLang    string

	mu    sync.Mutex
	stats struct {
		Hits       uint64
		Misses     uint64
		Errors     uint64
		Sniffed    uint64
		Translated uint64
	}

	cachePath string
	httpC     *http.Client
}

func NewChatTranslator(apiURL, srcLang, dstLang, cachePath string, sniffMode, injectMode bool) *ChatTranslator {
	ct := &ChatTranslator{
		enabled:    true,
		sniffMode:  sniffMode,
		injectMode: injectMode,
		apiURL:     strings.TrimRight(apiURL, "/"),
		srcLang:    srcLang,
		dstLang:    dstLang,
		cachePath:  cachePath,
		httpC: &http.Client{
			Timeout: 5 * time.Second,
		},
	}
	if cachePath != "" {
		ct.loadCache()
	}
	return ct
}

// ProcessS2CPacket is called for every decrypted server→client packet.
// Returns (newPayload, true) if the packet was rewritten, (nil, false) otherwise.
func (ct *ChatTranslator) ProcessS2CPacket(pkt *Packet) ([]byte, bool) {
	if pkt.MsgType != MsgTalk {
		return nil, false
	}

	// ── Sniff mode: log every 0x2743 for format analysis ──
	if ct.sniffMode {
		ct.sniff(pkt)
	}

	if !ct.enabled {
		return nil, false
	}

	// ── Try to parse as chat ──
	talk := ParseMsgTalk(pkt.Payload)
	if talk == nil {
		// Couldn't parse as chat — might be a non-chat 0x2743 sub-type
		return nil, false
	}

	// ── Translate ──
	translated := ct.translate(talk.Message)
	if translated == talk.Message {
		return nil, false
	}

	// ── Sidecar mode: just log ──
	if !ct.injectMode {
		chanName := channelName(talk.Channel)
		log.Printf("[CHAT %s] <%s> %s", chanName, talk.SenderName, talk.Message)
		log.Printf("[  EN %s] <%s> %s", chanName, talk.SenderName, translated)
		return nil, false
	}

	// ── Inject mode: rewrite payload ──
	talk.Message = translated
	return talk.Serialize(), true
}

// translate returns the translated text, checking cache first.
func (ct *ChatTranslator) translate(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return text
	}

	// Cache hit
	if v, ok := ct.cache.Load(text); ok {
		ct.mu.Lock()
		ct.stats.Hits++
		ct.mu.Unlock()
		return v.(string)
	}

	// Cache miss — call API
	ct.mu.Lock()
	ct.stats.Misses++
	ct.mu.Unlock()

	result, err := ct.callTranslateAPI(text)
	if err != nil {
		log.Printf("[TRANSLATE] API error: %v (text: %q)", err, truncate(text, 60))
		ct.mu.Lock()
		ct.stats.Errors++
		ct.mu.Unlock()
		return text
	}

	ct.cache.Store(text, result)
	ct.mu.Lock()
	ct.stats.Translated++
	ct.mu.Unlock()

	// Persist periodically (every 10 new translations)
	if ct.cachePath != "" && ct.stats.Translated%10 == 0 {
		go ct.saveCache()
	}

	return result
}

// callTranslateAPI calls a LibreTranslate-compatible endpoint.
// LibreTranslate: POST /translate  { q, source, target, format }
// Google-compatible alternative: set apiURL to Google's endpoint and adjust.
func (ct *ChatTranslator) callTranslateAPI(text string) (string, error) {
	body := fmt.Sprintf(`{"q":%q,"source":%q,"target":%q,"format":"text"}`,
		text, ct.srcLang, ct.dstLang)

	resp, err := ct.httpC.Post(ct.apiURL+"/translate", "application/json", strings.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("POST %s/translate: %w", ct.apiURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d from translation API", resp.StatusCode)
	}

	var result struct {
		TranslatedText string `json:"translatedText"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}
	if result.TranslatedText == "" {
		return text, nil
	}
	return result.TranslatedText, nil
}

// ─── Sniff mode ─────────────────────────────────────────────────────────────

func (ct *ChatTranslator) sniff(pkt *Packet) {
	ct.mu.Lock()
	ct.stats.Sniffed++
	ct.mu.Unlock()

	readable, total := 0, len(pkt.Payload)
	for _, b := range pkt.Payload {
		if b >= 0x20 && b < 0x7F {
			readable++
		}
	}
	ratio := 0.0
	if total > 0 {
		ratio = float64(readable) / float64(total)
	}

	// Only log packets with significant readable content (likely chat)
	if ratio > 0.3 && total > 20 {
		log.Printf("[SNIFF] 0x%04X len=%d readable=%d/%d (%.0f%%)",
			pkt.MsgType, total, readable, total, ratio*100)
		dumpLen := total
		if dumpLen > 256 {
			dumpLen = 256
		}
		log.Printf("[SNIFF] Payload:\n%s", hex.Dump(pkt.Payload[:dumpLen]))

		// Try to extract visible strings
		extractStrings(pkt.Payload)
	}
}

// extractStrings finds and logs runs of printable bytes in a payload.
func extractStrings(data []byte) {
	var current []byte
	startOff := 0
	for i, b := range data {
		if b >= 0x20 && b < 0x7F {
			if len(current) == 0 {
				startOff = i
			}
			current = append(current, b)
		} else {
			if len(current) >= 4 {
				log.Printf("[SNIFF]   @0x%02X: %q", startOff, string(current))
			}
			current = current[:0]
		}
	}
	if len(current) >= 4 {
		log.Printf("[SNIFF]   @0x%02X: %q", startOff, string(current))
	}
}

// ─── Cache persistence ──────────────────────────────────────────────────────

func (ct *ChatTranslator) loadCache() {
	data, err := os.ReadFile(ct.cachePath)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("[TRANSLATE] Failed to load cache %s: %v", ct.cachePath, err)
		}
		return
	}
	m := make(map[string]string)
	if err := json.Unmarshal(data, &m); err != nil {
		log.Printf("[TRANSLATE] Failed to parse cache %s: %v", ct.cachePath, err)
		return
	}
	for k, v := range m {
		ct.cache.Store(k, v)
	}
	log.Printf("[TRANSLATE] Loaded %d cached translations from %s", len(m), ct.cachePath)
}

func (ct *ChatTranslator) saveCache() {
	m := make(map[string]string)
	ct.cache.Range(func(k, v any) bool {
		m[k.(string)] = v.(string)
		return true
	})
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		log.Printf("[TRANSLATE] Failed to marshal cache: %v", err)
		return
	}
	if err := os.WriteFile(ct.cachePath, data, 0644); err != nil {
		log.Printf("[TRANSLATE] Failed to write cache %s: %v", ct.cachePath, err)
	}
}

// SaveCache persists the cache to disk. Call on shutdown.
func (ct *ChatTranslator) SaveCache() {
	if ct.cachePath != "" {
		ct.saveCache()
	}
}

// Stats returns a printable summary.
func (ct *ChatTranslator) Stats() string {
	ct.mu.Lock()
	defer ct.mu.Unlock()
	return fmt.Sprintf("translated=%d cached=%d errors=%d sniffed=%d",
		ct.stats.Translated, ct.stats.Hits, ct.stats.Errors, ct.stats.Sniffed)
}

// ─── MITM relay (for inject mode) ───────────────────────────────────────────
//
// mitmRelayS2C replaces the normal relay() for the server→client direction.
// It decrypts, parses, optionally translates chat, rebuilds, re-encrypts, and
// forwards to the client.
//
// The key insight: the XOR cipher is symmetric. We maintain two cipher instances
// (decryptCipher and encryptCipher), both initialized identically. decryptCipher
// advances with every byte received from the server; encryptCipher advances with
// every byte sent to the client. If no packets are modified, they process
// identical bytes and stay in perfect sync. If a packet is modified (different
// length), they diverge — but that's correct, because the client's own decrypt
// cipher matches our encryptCipher.
//
// Rekeying: when a rekey message is detected, ChangeCode must be applied to BOTH
// cipher instances.

func mitmRelayS2C(src, dst interface{ Read([]byte) (int, error) },
	writer interface{ Write([]byte) (int, error) },
	decryptCipher, encryptCipher *Cipher,
	ct *ChatTranslator,
	connType string,
	state *connState,
) {
	reader := &PacketReader{}
	buf := make([]byte, 65536)

	for {
		n, err := src.Read(buf)
		if n > 0 {
			bytesTotal.Add(uint64(n))
			bytesS2C.Add(uint64(n))

			if globalRawRecorder != nil {
				globalRawRecorder.RecordChunk(buf[:n], false, connType)
			}

			// Decrypt in place
			decrypted := make([]byte, n)
			copy(decrypted, buf[:n])
			decryptCipher.DecryptClient(decrypted)

			// Feed to packet reader
			reader.Write(decrypted)

			// Extract and process complete packets
			var outBuf bytes.Buffer
			for {
				pkt, ok := reader.Next()
				if !ok {
					break
				}
				logPacket(pkt, "S→C", connType)
				if globalRecorder != nil {
					globalRecorder.Record(pkt, false, connType)
				}

				// Check for rekeying
				if RekeyMsgTypes[pkt.MsgType] {
					handleRekey(pkt, state)
					// TODO: when rekeying is implemented, also call
					// encryptCipher.ChangeCode(code)
				}

				// Translate chat
				newPayload, modified := ct.ProcessS2CPacket(pkt)

				// Rebuild wire bytes
				if modified {
					if pkt.HasRoute {
						outBuf.Write(BuildRoutePacket(pkt.RouteID, pkt.MsgType, newPayload))
					} else {
						outBuf.Write(BuildPacket(pkt.MsgType, newPayload))
					}
				} else {
					// Rebuild original wire bytes (no change)
					if pkt.HasRoute {
						outBuf.Write(BuildRoutePacket(pkt.RouteID, pkt.MsgType, pkt.Payload))
					} else {
						outBuf.Write(BuildPacket(pkt.MsgType, pkt.Payload))
					}
				}
			}

			// Re-encrypt and forward
			outBytes := outBuf.Bytes()
			if len(outBytes) > 0 {
				encryptCipher.DecryptClient(outBytes) // XOR is symmetric: encrypt == decrypt
				if _, wErr := writer.Write(outBytes); wErr != nil {
					log.Printf("[%s] S→C MITM write error: %v", connType, wErr)
					return
				}
			}
		}

		if err != nil {
			if err.Error() == "EOF" {
				log.Printf("[%s] S→C MITM reached EOF", connType)
			} else {
				log.Printf("[%s] S→C MITM read error: %v", connType, err)
			}
			return
		}
	}
}

// ─── Helpers ────────────────────────────────────────────────────────────────

func isPrintable(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7F {
			return false
		}
	}
	return len(s) > 0
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

func channelName(ch uint16) string {
	switch ch {
	case ChanNormal:
		return "LOCAL"
	case ChanWhisper:
		return "WHISPER"
	case ChanAction:
		return "ACTION"
	case ChanTeam:
		return "TEAM"
	case ChanGuild:
		return "GUILD"
	case ChanSystem:
		return "SYSTEM"
	case ChanWorld:
		return "WORLD"
	default:
		return fmt.Sprintf("CH_%d", ch)
	}
}

// ─── CLI integration helpers ────────────────────────────────────────────────

// TranslateFlags holds the CLI flags for the translation system.
type TranslateFlags struct {
	Enable    bool
	Sniff     bool
	Inject    bool
	APIUrl    string
	SrcLang   string
	DstLang   string
	CachePath string
}

// RegisterTranslateFlags adds -translate-* flags. Call from main() before flag.Parse().
func RegisterTranslateFlags(f *TranslateFlags) {
	// Import flag package in main.go and call these:
	// flag.BoolVar(&translateFlags.Enable, "translate", false, "Enable chat translation")
	// flag.BoolVar(&translateFlags.Sniff, "translate-sniff", false, "Log raw 0x2743 payloads for format analysis")
	// flag.BoolVar(&translateFlags.Inject, "translate-inject", false, "Rewrite packets with translated text (MITM mode)")
	// flag.StringVar(&translateFlags.APIUrl, "translate-api", "http://localhost:5000", "LibreTranslate API URL")
	// flag.StringVar(&translateFlags.SrcLang, "translate-src", "tl", "Source language code (tl=Tagalog)")
	// flag.StringVar(&translateFlags.DstLang, "translate-dst", "en", "Target language code")
	// flag.StringVar(&translateFlags.CachePath, "translate-cache", "translations.json", "Translation cache file path")
	_ = f // flags are registered directly in main.go
}

// URLForDisplay returns a masked API URL suitable for logging.
func (f *TranslateFlags) URLForDisplay() string {
	u, err := url.Parse(f.APIUrl)
	if err != nil {
		return f.APIUrl
	}
	return u.Host
}
