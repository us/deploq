package server

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/us/deploq/internal/config"
	"github.com/us/deploq/internal/provider"
)

// maxBodySize is the most that GitHub sends. A push of many files needs more than 1 MB.
const maxBodySize = 25 << 20

// bigBody is the size from which a request needs one of the few slots of
// Server.bigBodies. The body is read before the signature can be checked, so
// without the slots anybody could fill the memory of a small server.
const bigBody = 1 << 20

func (s *Server) handleWebhook(w http.ResponseWriter, r *http.Request) {
	projectName := r.PathValue("project")

	// Validate project name (prevent path traversal)
	if !config.ValidProjectName.MatchString(projectName) {
		slog.Warn("invalid project name", "project", projectName)
		http.Error(w, "invalid project name", http.StatusBadRequest)
		return
	}

	// Look up project config
	project, ok := s.cfg.Projects[projectName]
	if !ok {
		slog.Warn("unknown project", "project", projectName)
		http.Error(w, "project not found", http.StatusNotFound)
		return
	}

	// Read body with size limit. A length of -1 is unknown, so it may be big.
	if r.ContentLength > bigBody || r.ContentLength < 0 {
		select {
		case s.bigBodies <- struct{}{}:
			defer func() { <-s.bigBodies }()
		case <-time.After(5 * time.Second):
			slog.Warn("too many big requests at once", "project", projectName)
			http.Error(w, "too many big requests at once, send it again", http.StatusServiceUnavailable)
			return
		}
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodySize)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		slog.Warn("failed to read request body", "error", err)
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "failed to read request body", http.StatusBadRequest)
		}
		return
	}

	// Detect provider
	prov, eventType, err := provider.Detect(r)
	if err != nil {
		slog.Warn("unknown webhook provider", "error", err)
		http.Error(w, "unrecognized webhook source", http.StatusBadRequest)
		return
	}
	slog.Info("webhook received", "project", projectName, "provider", prov.Name(), "event_type", eventType)

	// Verify signature/token
	if err := prov.Verify(r, body, project.Secret); err != nil {
		slog.Warn("webhook verification failed",
			"project", projectName,
			"provider", prov.Name(),
			"error", err,
		)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	// GitHub sends forms unless the hook is set to JSON, and a form cannot be
	// parsed. Say so, also to the ping, which would otherwise look fine. JSON that
	// only carries the wrong header (curl -d) goes on.
	if prov.Name() == "github" && !json.Valid(body) &&
		strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
		slog.Warn("webhook sends a form, not JSON", "project", projectName)
		http.Error(w, "invalid payload: set the webhook's content type to application/json", http.StatusBadRequest)
		return
	}

	// Parse event
	event, err := prov.ParseEvent(body, eventType)
	if err != nil {
		slog.Warn("failed to parse webhook event",
			"project", projectName,
			"provider", prov.Name(),
			"error", err,
		)
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}

	// Ping event — early return
	if event.EventType == "ping" {
		respondJSON(w, http.StatusOK, map[string]string{
			"status": "pong",
		})
		return
	}

	// Event type filter
	if !slices.Contains(project.Trigger, event.EventType) {
		slog.Info("skipping unconfigured event type",
			"project", projectName,
			"event_type", event.EventType,
			"configured", project.Trigger,
		)
		respondJSON(w, http.StatusOK, map[string]string{
			"status": "skipped",
			"reason": "event type not configured",
		})
		return
	}

	// Branch filter (skip for release events — they are tag-based)
	if event.EventType != "release" && event.Branch != project.Branch {
		slog.Info("skipping non-matching branch",
			"project", projectName,
			"got", event.Branch,
			"want", project.Branch,
		)
		respondJSON(w, http.StatusOK, map[string]string{
			"status": "skipped",
			"reason": "branch mismatch",
		})
		return
	}

	// Start deploy (async)
	isDuplicate, isCoalesced, err := s.deployer.Deploy(projectName, project, event.SHA)
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}

	if isDuplicate {
		respondJSON(w, http.StatusOK, map[string]string{
			"status": "skipped",
			"reason": "duplicate sha",
		})
		return
	}

	if isCoalesced {
		// A deploy is already running; this request was coalesced onto it and
		// the in-flight deploy will rerun against the latest commit when it
		// finishes. Accepted (not rejected) — the newest commit still ships.
		respondJSON(w, http.StatusAccepted, map[string]string{
			"status": "coalesced",
			"reason": "deploy in progress; latest will be deployed",
		})
		return
	}

	respondJSON(w, http.StatusAccepted, map[string]string{
		"status": "accepted",
		"sha":    event.SHA,
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
	})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	projectName := r.PathValue("project")

	if !config.ValidProjectName.MatchString(projectName) {
		http.Error(w, "invalid project name", http.StatusBadRequest)
		return
	}

	if _, ok := s.cfg.Projects[projectName]; !ok {
		http.Error(w, "project not found", http.StatusNotFound)
		return
	}

	respondJSON(w, http.StatusOK, s.deployer.Report(projectName))
}

func respondJSON(w http.ResponseWriter, status int, data any) {
	buf, err := json.Marshal(data)
	if err != nil {
		slog.Error("failed to marshal json response", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err := w.Write(buf); err != nil {
		slog.Warn("failed to write response", "error", err)
	}
}
