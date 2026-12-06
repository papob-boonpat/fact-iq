package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"factiq/internal/domain"
)

type errorBody struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		slog.Warn("write JSON response", "error", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorBody{Error: message})
}

// serverError logs the cause and returns a generic message to the client.
func serverError(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "request failed",
		"request_id", requestID(r), "path", r.URL.Path, "error", err)
	writeError(w, http.StatusInternalServerError, "internal server error")
}

// fail reports a use-case error: a *domain.InputError is the caller's to fix,
// anything else is a server error.
func fail(w http.ResponseWriter, r *http.Request, err error) {
	var input *domain.InputError
	if errors.As(err, &input) {
		writeError(w, http.StatusBadRequest, input.Message)
		return
	}
	serverError(w, r, err)
}

// respond writes the result of a use case.
func respond[T any](w http.ResponseWriter, r *http.Request, payload T, err error) {
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, payload)
}
