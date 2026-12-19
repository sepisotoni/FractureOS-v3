package main

import (
	"strings"
	"sync"
)

// deviceProgress captures a bounded diagnostic tail while forwarding complete
// progress lines from the device deployer to the dashboard.
type deviceProgress struct {
	mu       sync.Mutex
	pending  string
	tail     string
	progress func(string)
}

func (p *deviceProgress) Write(data []byte) (int, error) {
	p.mu.Lock()
	p.tail += string(data)
	if len(p.tail) > 8192 {
		p.tail = p.tail[len(p.tail)-8192:]
	}
	p.pending += string(data)
	if len(p.pending) > 16384 {
		p.pending = p.pending[len(p.pending)-16384:]
	}
	var updates []string
	for {
		line, rest, ok := strings.Cut(p.pending, "\n")
		if !ok {
			break
		}
		p.pending = rest
		if text, ok := strings.CutPrefix(strings.TrimSpace(line), "FRACTURE_PROGRESS "); ok {
			text = strings.TrimSpace(text)
			if len(text) > 120 {
				text = text[:120]
			}
			if text != "" {
				updates = append(updates, text)
			}
		}
	}
	p.mu.Unlock()
	if p.progress != nil {
		for _, text := range updates {
			p.progress(text)
		}
	}
	return len(data), nil
}

func (p *deviceProgress) diagnostics() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return strings.TrimSpace(p.tail)
}
