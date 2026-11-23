package main

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
)

// Two bounded private files survive service restart and loss of the phone hotspot.
// Only operational metadata belongs here, never SMS bodies, keys or phone numbers.
type diagnosticLog struct {
	mu   sync.Mutex
	path string
}

func (w *diagnosticLog) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if st, err := os.Stat(w.path); err == nil && st.Size()+int64(len(p)) > 512*1024 {
		if err = os.Rename(w.path, w.path+".1"); err != nil {
			return 0, err
		}
	}
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return 0, err
	}
	n, err := f.Write(p)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	return n, err
}
func enableDiagnosticLog(statePath string) {
	log.SetOutput(io.MultiWriter(os.Stderr, &diagnosticLog{path: filepath.Join(filepath.Dir(statePath), "agent.log")}))
}
