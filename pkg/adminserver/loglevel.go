// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package adminserver

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/log"
)

// logLevelResult is the response body of the /loglevel methods.
type logLevelResult struct {
	Level string `json:"level"`
}

// handleLogLevel handles dynamic log level adjustment (a second entry point alongside file watching):
//   - GET            /loglevel          query the current level;
//   - PUT/POST       /loglevel?level=N  set the level (N is a non-negative integer);
//   - DELETE         /loglevel          restore the startup default level.
func (s *Server) handleLogLevel(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeLogLevel(w)
	case http.MethodPut, http.MethodPost:
		level := r.URL.Query().Get("level")
		if level == "" {
			http.Error(w, "missing required query parameter: level", http.StatusBadRequest)
			return
		}
		if n, err := strconv.Atoi(level); err != nil || n < 0 {
			http.Error(w, fmt.Sprintf("invalid level %q: must be a non-negative integer", level), http.StatusBadRequest)
			return
		}
		old := log.GetLogLevel()
		log.SetLogLevel(level)
		s.getLogger().Info("log level updated via admin server", "old", old, "new", log.GetLogLevel())
		writeLogLevel(w)
	case http.MethodDelete:
		log.ResetLogLevel()
		s.getLogger().Info("log level reset to default via admin server", "level", log.GetLogLevel())
		writeLogLevel(w)
	default:
		http.Error(w, "method not allowed, use GET/PUT/POST/DELETE", http.StatusMethodNotAllowed)
	}
}

func writeLogLevel(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(logLevelResult{Level: log.GetLogLevel()})
}
