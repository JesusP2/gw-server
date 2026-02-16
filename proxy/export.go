package main

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type packetJSONRecord struct {
	Timestamp string `json:"timestamp"`
	ConnType  string `json:"conn_type"`
	Direction string `json:"direction"`
	MsgType   uint16 `json:"msg_type"`
	MsgTypeHex string `json:"msg_type_hex"`
	MsgName   string `json:"msg_name"`
	RouteID   uint16 `json:"route_id,omitempty"`
	HasRoute  bool   `json:"has_route"`
	Size      int    `json:"size"`
}

type rawJSONRecord struct {
	Timestamp string `json:"timestamp"`
	ConnType  string `json:"conn_type"`
	Direction string `json:"direction"`
	MsgType   uint16 `json:"msg_type"`
	RouteID   uint16 `json:"route_id"`
	Size      int    `json:"size"`
}

type timelineEvent struct {
	Event         string   `json:"event"`
	StartTime     string   `json:"start_time"`
	EndTime       string   `json:"end_time"`
	PacketCount   int      `json:"packet_count"`
	ConnTypes     []string `json:"conn_types"`
	Directions    []string `json:"directions"`
	MessageTypes  []string `json:"message_types"`
}

type protocolCatalog struct {
	GeneratedAt string                 `json:"generated_at"`
	Source      string                 `json:"source"`
	Entries     []protocolCatalogEntry `json:"entries"`
}

type protocolCatalogEntry struct {
	MsgType    uint16   `json:"msg_type"`
	MsgTypeHex string   `json:"msg_type_hex"`
	Name       string   `json:"name"`
	Count      int      `json:"count"`
	C2SCount   int      `json:"c2s_count"`
	S2CCount   int      `json:"s2c_count"`
	Bytes      int      `json:"bytes"`
	ConnTypes  []string `json:"conn_types"`
	HasRoute   bool     `json:"has_route"`
	Confidence string   `json:"confidence"`
}

type analysisReport struct {
	Source              string  `json:"source"`
	Packets             int     `json:"packets"`
	DurationMS          int64   `json:"duration_ms"`
	UnknownCount        int     `json:"unknown_count"`
	UnknownRatePercent  float64 `json:"unknown_rate_percent"`
	BytesC2S            int     `json:"bytes_c2s"`
	BytesS2C            int     `json:"bytes_s2c"`
	ThroughputC2SBps    float64 `json:"throughput_c2s_bps"`
	ThroughputS2CBps    float64 `json:"throughput_s2c_bps"`
	ResyncDropsFromLogs uint64  `json:"resync_drops_from_logs"`
}

func exportCaptureJSON(path string) ([]byte, error) {
	records, err := readCapture(path)
	if err != nil {
		return nil, err
	}
	out := make([]packetJSONRecord, 0, len(records))
	for _, rec := range records {
		out = append(out, packetJSONRecord{
			Timestamp: rec.Timestamp.Format(time.RFC3339Nano),
			ConnType:  connTypeName(rec.ConnType),
			Direction: directionName(rec.Direction),
			MsgType:   rec.MsgType,
			MsgTypeHex: fmt.Sprintf("0x%04X", rec.MsgType),
			MsgName:   MessageName(rec.MsgType),
			RouteID:   rec.RouteID,
			HasRoute:  rec.HasRoute,
			Size:      HeaderSize + len(rec.Payload),
		})
	}
	return json.MarshalIndent(out, "", "  ")
}

func exportRawCaptureJSON(path string) ([]byte, error) {
	records, err := readRawCapture(path)
	if err != nil {
		return nil, err
	}
	out := make([]rawJSONRecord, 0, len(records))
	for _, rec := range records {
		out = append(out, rawJSONRecord{
			Timestamp: rec.Timestamp.Format(time.RFC3339Nano),
			ConnType:  connTypeName(rec.ConnType),
			Direction: directionName(rec.Direction),
			MsgType:   0,
			RouteID:   0,
			Size:      len(rec.Chunk),
		})
	}
	return json.MarshalIndent(out, "", "  ")
}

func exportTimelineJSON(path string) ([]byte, error) {
	records, err := readCapture(path)
	if err != nil {
		return nil, err
	}
	events := buildTimeline(records)
	return json.MarshalIndent(events, "", "  ")
}

func exportProtocolCatalogJSON(path string) ([]byte, error) {
	records, err := readCapture(path)
	if err != nil {
		return nil, err
	}
	cat := buildProtocolCatalog(path, records)
	return json.MarshalIndent(cat, "", "  ")
}

func buildProtocolCatalog(source string, records []captureRecord) protocolCatalog {
	type aggregate struct {
		entry     protocolCatalogEntry
		connTypes map[string]struct{}
	}

	agg := map[uint16]*aggregate{}
	for _, rec := range records {
		a, ok := agg[rec.MsgType]
		if !ok {
			a = &aggregate{
				entry: protocolCatalogEntry{
					MsgType:    rec.MsgType,
					MsgTypeHex: fmt.Sprintf("0x%04X", rec.MsgType),
					Name:       MessageName(rec.MsgType),
				},
				connTypes: map[string]struct{}{},
			}
			agg[rec.MsgType] = a
		}

		a.entry.Count++
		a.entry.Bytes += HeaderSize + len(rec.Payload)
		a.entry.HasRoute = a.entry.HasRoute || rec.HasRoute
		if rec.Direction == DirC2S {
			a.entry.C2SCount++
		} else {
			a.entry.S2CCount++
		}
		a.connTypes[connTypeName(rec.ConnType)] = struct{}{}
	}

	entries := make([]protocolCatalogEntry, 0, len(agg))
	for _, a := range agg {
		for conn := range a.connTypes {
			a.entry.ConnTypes = append(a.entry.ConnTypes, conn)
		}
		sort.Strings(a.entry.ConnTypes)
		a.entry.Confidence = catalogConfidence(a.entry)
		entries = append(entries, a.entry)
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].MsgType < entries[j].MsgType
	})

	return protocolCatalog{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Source:      source,
		Entries:     entries,
	}
}

func catalogConfidence(entry protocolCatalogEntry) string {
	if strings.HasPrefix(entry.Name, "UNKNOWN_") {
		return "low"
	}
	if entry.C2SCount > 0 && entry.S2CCount > 0 && entry.Count >= 10 {
		return "high"
	}
	if entry.Count >= 3 {
		return "medium"
	}
	return "low"
}

func buildTimeline(records []captureRecord) []timelineEvent {
	type builder struct {
		event        string
		start        time.Time
		end          time.Time
		packetCount  int
		connTypes    map[string]struct{}
		directions   map[string]struct{}
		messageTypes map[string]struct{}
	}

	builders := make([]*builder, 0, 32)
	const mergeWindow = 2 * time.Second

	for _, rec := range records {
		event := classifyEvent(rec.MsgType)
		if event == "" {
			continue
		}

		msgHex := fmt.Sprintf("0x%04X", rec.MsgType)
		conn := connTypeName(rec.ConnType)
		dir := directionName(rec.Direction)

		n := len(builders)
		if n > 0 && builders[n-1].event == event && rec.Timestamp.Sub(builders[n-1].end) <= mergeWindow {
			b := builders[n-1]
			b.end = rec.Timestamp
			b.packetCount++
			b.connTypes[conn] = struct{}{}
			b.directions[dir] = struct{}{}
			b.messageTypes[msgHex] = struct{}{}
			continue
		}

		builders = append(builders, &builder{
			event:       event,
			start:       rec.Timestamp,
			end:         rec.Timestamp,
			packetCount: 1,
			connTypes: map[string]struct{}{
				conn: {},
			},
			directions: map[string]struct{}{
				dir: {},
			},
			messageTypes: map[string]struct{}{
				msgHex: {},
			},
		})
	}

	out := make([]timelineEvent, 0, len(builders))
	for _, b := range builders {
		event := timelineEvent{
			Event:       b.event,
			StartTime:   b.start.Format(time.RFC3339Nano),
			EndTime:     b.end.Format(time.RFC3339Nano),
			PacketCount: b.packetCount,
		}
		for conn := range b.connTypes {
			event.ConnTypes = append(event.ConnTypes, conn)
		}
		for dir := range b.directions {
			event.Directions = append(event.Directions, dir)
		}
		for msg := range b.messageTypes {
			event.MessageTypes = append(event.MessageTypes, msg)
		}
		sort.Strings(event.ConnTypes)
		sort.Strings(event.Directions)
		sort.Strings(event.MessageTypes)
		out = append(out, event)
	}
	return out
}

func classifyEvent(msgType uint16) string {
	switch msgType {
	case 0x0001, 0x0003, 0x0004, 0x0006, 0x0007, 0x2711, 0x2718:
		return "auth_handshake"
	case 0x2710, 0x2716:
		return "game_login"
	case 0x2713, 0x27B4:
		return "character_create"
	case 0x2714:
		return "character_select"
	case 0x2876, 0x2712, 0x2723, 0x2731, 0x2715:
		return "world_bootstrap"
	case 0x271F, 0x2848:
		return "heartbeat"
	case 0x27D2:
		return "movement"
	case 0x272A, 0x273D, 0x273E, 0x273F:
		return "combat"
	case 0x2741:
		return "skill_upgrade"
	case 0x2742:
		return "quest_npc"
	case 0x2753, 0x2754, 0x277D, 0x277E, 0x2782, 0x2785:
		return "equipment_upgrade"
	case 0x2744:
		return "character_sync"
	default:
		return ""
	}
}

func analyzeCapture(path string, logPath string) (analysisReport, error) {
	records, err := readCapture(path)
	if err != nil {
		return analysisReport{}, err
	}
	if len(records) == 0 {
		return analysisReport{Source: path}, nil
	}

	first := records[0].Timestamp
	last := records[len(records)-1].Timestamp
	duration := last.Sub(first)
	if duration <= 0 {
		duration = time.Millisecond
	}
	seconds := duration.Seconds()

	var (
		unknownCount int
		bytesC2S     int
		bytesS2C     int
	)
	for _, rec := range records {
		if strings.HasPrefix(MessageName(rec.MsgType), "UNKNOWN_") {
			unknownCount++
		}
		size := HeaderSize + len(rec.Payload)
		if rec.Direction == DirC2S {
			bytesC2S += size
		} else {
			bytesS2C += size
		}
	}

	resyncDrops, err := parseResyncDropsFromLog(logPath)
	if err != nil {
		return analysisReport{}, err
	}

	return analysisReport{
		Source:              path,
		Packets:             len(records),
		DurationMS:          duration.Milliseconds(),
		UnknownCount:        unknownCount,
		UnknownRatePercent:  percent(unknownCount, len(records)),
		BytesC2S:            bytesC2S,
		BytesS2C:            bytesS2C,
		ThroughputC2SBps:    float64(bytesC2S) / seconds,
		ThroughputS2CBps:    float64(bytesS2C) / seconds,
		ResyncDropsFromLogs: resyncDrops,
	}, nil
}

func parseResyncDropsFromLog(path string) (uint64, error) {
	if strings.TrimSpace(path) == "" {
		return 0, nil
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, fmt.Errorf("read analyze log %q: %w", path, err)
	}

	re := regexp.MustCompile(`parser resync dropped ([0-9]+) bytes`)
	matches := re.FindAllStringSubmatch(string(raw), -1)
	var total uint64
	for _, m := range matches {
		v, err := strconv.ParseUint(m[1], 10, 64)
		if err != nil {
			continue
		}
		total += v
	}
	return total, nil
}

func percent(numerator int, denominator int) float64 {
	if denominator == 0 {
		return 0
	}
	return float64(numerator) * 100 / float64(denominator)
}

func directionName(direction byte) string {
	if direction == DirS2C {
		return "S2C"
	}
	return "C2S"
}

func writeJSONOutput(payload []byte, outPath string) error {
	if outPath == "" {
		_, err := os.Stdout.Write(payload)
		if err != nil {
			return err
		}
		_, err = os.Stdout.Write([]byte("\n"))
		return err
	}
	return os.WriteFile(outPath, append(payload, '\n'), 0o644)
}
