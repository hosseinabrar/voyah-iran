package main

import (
	"io"
	"regexp"
	"strings"
	"sync"
)

// Keep only a bounded tail while streaming diagnostics to the existing log.
// Preserve a specific installer error instead of hiding it behind I190.
type installOutput struct {
	destination io.Writer
	mu          sync.Mutex
	tail        []byte
}

var installErrorCode = regexp.MustCompile(`(?m)^ERROR: (I[0-9]{3})\r?$`)

var installStepError = regexp.MustCompile(`(?m)^VI_STEP_ERROR (I11[4-9])\r?$`)

func (w *installOutput) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.tail = append(w.tail, p...)
	if len(w.tail) > 8192 {
		w.tail = append([]byte(nil), w.tail[len(w.tail)-8192:]...)
	}
	return w.destination.Write(p)
}
func (w *installOutput) failureCode() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	matches := installErrorCode.FindAllSubmatch(w.tail, -1)
	if len(matches) > 0 {
		return string(matches[len(matches)-1][1])
	}
	// Emit a safe code, never copy device paths or shell output into the UI.
	text := strings.ToLower(string(w.tail))
	switch {
	case strings.Contains(text, "no space left on device"):
		return "I112"
	case strings.Contains(text, "read-only file system"):
		return "I141"
	case strings.Contains(text, "permission denied"):
		return "I142"
	case strings.Contains(text, "input/output error"):
		return "I143"
	}
	if match := installStepError.FindSubmatch(w.tail); match != nil {
		return string(match[1])
	}
	return "I190"
}
