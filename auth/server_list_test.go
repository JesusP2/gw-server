package main

import "testing"

func TestParseServerListDefaults(t *testing.T) {
	list, err := parseServerList("", "")
	if err != nil {
		t.Fatalf("parse default list: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("list len: got %d want 2", len(list))
	}
	if list[0].Name != "Origin" || list[0].ID != 1 {
		t.Fatalf("default first server = %#v", list[0])
	}
	if list[1].Name != "Olympus" || list[1].ID != 2 {
		t.Fatalf("default second server = %#v", list[1])
	}
}

func TestParseServerListDefaultPrimaryName(t *testing.T) {
	list, err := parseServerList("", "Tartarus")
	if err != nil {
		t.Fatalf("parse default list with primary name: %v", err)
	}
	if got := list[0].Name; got != "Tartarus" {
		t.Fatalf("primary server name: got %q want %q", got, "Tartarus")
	}
}

func TestParseServerListExplicit(t *testing.T) {
	list, err := parseServerList("1:Origin, 2:Olympus,3:Tartarus", "ignored")
	if err != nil {
		t.Fatalf("parse explicit list: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("list len: got %d want 3", len(list))
	}
	if list[2].ID != 3 || list[2].Name != "Tartarus" {
		t.Fatalf("third server = %#v", list[2])
	}
}

func TestParseServerListErrors(t *testing.T) {
	tests := []string{
		"bad-format",
		"1:",
		"1:A,1:B",
		"x:Name",
		",,",
	}

	for _, spec := range tests {
		t.Run(spec, func(t *testing.T) {
			if _, err := parseServerList(spec, "Origin"); err == nil {
				t.Fatalf("expected parse error for %q", spec)
			}
		})
	}
}

func TestFormatServerList(t *testing.T) {
	if got := formatServerList(nil); got != "(none)" {
		t.Fatalf("empty format: got %q want %q", got, "(none)")
	}

	in := []ServerEntry{
		{Name: "Origin", ID: 1},
		{Name: "Olympus", ID: 2},
	}
	if got := formatServerList(in); got != "1:Origin, 2:Olympus" {
		t.Fatalf("format: got %q want %q", got, "1:Origin, 2:Olympus")
	}
}
