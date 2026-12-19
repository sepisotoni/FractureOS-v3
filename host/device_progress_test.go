package main

import (
	"strings"
	"testing"
)

func TestDeviceProgressHandlesSplitLinesAndBoundsDiagnostics(t *testing.T) {
	var updates []string
	p := &deviceProgress{progress: func(s string) { updates = append(updates, s) }}
	_, _ = p.Write([]byte("FRACTURE_PROGRESS Sending "))
	_, _ = p.Write([]byte("files 1/2\nordinary output\nFRACTURE_PROGRESS Verifying files 2/2\n"))
	if len(updates) != 2 || updates[0] != "Sending files 1/2" || updates[1] != "Verifying files 2/2" {
		t.Fatalf("unexpected progress: %v", updates)
	}
	_, _ = p.Write([]byte(strings.Repeat("x", 20000)))
	if len(p.diagnostics()) != 8192 {
		t.Fatalf("diagnostics are not bounded: %d", len(p.diagnostics()))
	}
}
