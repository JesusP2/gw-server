package main

import (
	"fmt"
	"strconv"
	"strings"
)

func parseServerList(spec string, primaryName string) ([]ServerEntry, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		name := strings.TrimSpace(primaryName)
		if name == "" {
			name = "Origin"
		}
		return []ServerEntry{
			{Name: name, ID: 1},
			{Name: "Olympus", ID: 2},
		}, nil
	}

	parts := strings.Split(spec, ",")
	out := make([]ServerEntry, 0, len(parts))
	seenIDs := make(map[byte]struct{}, len(parts))

	for _, raw := range parts {
		item := strings.TrimSpace(raw)
		if item == "" {
			continue
		}

		pair := strings.SplitN(item, ":", 2)
		if len(pair) != 2 {
			return nil, fmt.Errorf("bad entry %q: expected id:name", item)
		}

		idNum, err := strconv.ParseUint(strings.TrimSpace(pair[0]), 10, 8)
		if err != nil {
			return nil, fmt.Errorf("bad id in %q: %w", item, err)
		}
		id := byte(idNum)
		if _, exists := seenIDs[id]; exists {
			return nil, fmt.Errorf("duplicate server id %d", id)
		}

		name := strings.TrimSpace(pair[1])
		if name == "" {
			return nil, fmt.Errorf("empty server name in %q", item)
		}

		seenIDs[id] = struct{}{}
		out = append(out, ServerEntry{Name: name, ID: id})
	}

	if len(out) == 0 {
		return nil, fmt.Errorf("no valid servers parsed")
	}

	return out, nil
}

func formatServerList(list []ServerEntry) string {
	if len(list) == 0 {
		return "(none)"
	}

	parts := make([]string, 0, len(list))
	for _, s := range list {
		parts = append(parts, fmt.Sprintf("%d:%s", s.ID, s.Name))
	}
	return strings.Join(parts, ", ")
}
