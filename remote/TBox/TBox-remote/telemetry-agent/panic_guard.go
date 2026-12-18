package main

import (
	"log"
	"net/http"
	"os"
	"runtime/debug"
)

// net/http recovers handler panics by default and continues serving. That is
// unsafe here because a handler may have partially updated durable state.
// Record the stack in agent.log, then let systemd restart the whole process.
func restartOnHandlerPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if value := recover(); value != nil {
				log.Printf("FATAL handler panic path=%s method=%s value=%v\n%s", r.URL.Path, r.Method, value, debug.Stack())
				os.Exit(70)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
