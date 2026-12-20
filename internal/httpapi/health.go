package httpapi

import (
	"context"
	"net/http"
	"time"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.db.PingContext(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, dataEnvelope{Data: map[string]string{
			"status":   "unavailable",
			"database": "unreachable",
		}})
		return
	}
	writeData(w, http.StatusOK, map[string]string{"status": "ok", "database": "ok"})
}
