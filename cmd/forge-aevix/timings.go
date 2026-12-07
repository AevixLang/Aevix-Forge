package main

import (
	"encoding/json"
	"fmt"
	"io"
	"time"
)

// compileTimings records elapsed milliseconds only when explicitly enabled.
type compileTimings map[string]float64

func (t compileTimings) track(phase string) func() {
	if t == nil {
		return func() {}
	}
	start := time.Now()
	return func() { t[phase] += float64(time.Since(start)) / float64(time.Millisecond) }
}

func (t compileTimings) write(out io.Writer) {
	raw, err := json.Marshal(t)
	if err == nil {
		_, _ = fmt.Fprintf(out, "forge-timings: %s\n", raw)
	}
}
