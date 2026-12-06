package main

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"factiq/internal/config"
	"factiq/internal/domain"
)

// TestNewHandler_RejectsInvalidInput drives the real router, so it also covers
// the mapping from validation errors to status codes.
func TestNewHandler_RejectsInvalidInput(t *testing.T) {
	cfg := config.Config{
		JWTSecret:      strings.Repeat("s", 32),
		TokenTTL:       time.Hour,
		AllowedOrigins: []string{"http://localhost:5173"},
	}
	handler, err := newHandler(cfg, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, target, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		for _, cookie := range cookies {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	session := sessionCookie(t, do(http.MethodPost, "/api/v1/auth/login", `{"username":"admin","password":"password"}`))

	gets := map[string]int{
		"m01/overview":                  http.StatusOK,
		"m01/overview?month=2030-01":    http.StatusOK,
		"m01/overview?month=2026-13":    http.StatusBadRequest,
		"m02/detail":                    http.StatusOK,
		"m02/detail?date=2026-09-11":    http.StatusOK,
		"m02/detail?date=2026-08-03":    http.StatusBadRequest, // a record, but no timeline
		"m02/detail?date=2026-02-30":    http.StatusBadRequest,
		"a01/issues?issue_type=ALL":     http.StatusOK,
		"a01/issues?issue_type=DUP_JOB": http.StatusOK,
		"a01/issues?issue_type=nope":    http.StatusBadRequest,
		"r01/report?month=2026-11":      http.StatusOK,
		"r01/report?dataset=qc_lots":    http.StatusOK,
		"r01/report?dataset=nope":       http.StatusBadRequest,
		"r01/report?month=bad":          http.StatusBadRequest,
		"r01/export?month=bad":          http.StatusBadRequest,
		"r01/export?dataset=..%2Fx":     http.StatusBadRequest,
		"r01/export?month=2026-09":      http.StatusOK,
	}
	for path, want := range gets {
		if got := do(http.MethodGet, "/api/v1/"+path, "", session); got.Code != want {
			t.Errorf("GET %s: status %d, want %d (%s)", path, got.Code, want, got.Body)
		}
	}

	bodies := []string{
		"", "nope", "null", "{}", `[]`,
		`{"username":"","password":"x"}`,
		`{"username":"admin","password":""}`,
		`{"username":"admin","password":"password"} x`,
	}
	for _, body := range bodies {
		if got := do(http.MethodPost, "/api/v1/auth/login", body); got.Code != http.StatusBadRequest {
			t.Errorf("login body %q: status %d, want 400", body, got.Code)
		}
	}
}

// TestNewHandler_ReportDatasets checks that each R01 dataset has its own table,
// that the export matches the preview, and that viewers see masked names.
func TestNewHandler_ReportDatasets(t *testing.T) {
	cfg := config.Config{JWTSecret: strings.Repeat("s", 32), TokenTTL: time.Hour}
	handler, err := newHandler(cfg, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, target, token, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	token := func(username string) string {
		rec := do(http.MethodPost, "/api/v1/auth/login", "", `{"username":"`+username+`","password":"password"}`)
		return sessionCookie(t, rec).Value
	}
	admin, viewer := token("admin"), token("viewer")

	cases := []struct {
		query, firstColumn, name string // name is a full operator name in the rows
		rows                     int
	}{
		{"dataset=oee_daily&month=2026-09", "date", "", 7},
		{"dataset=erp_scans&month=2026-09", "date", "สมชาย ใจดี", 7},
		{"dataset=operators&month=2026-09", "operator_id", "สมชาย ใจดี", 6},
		{"dataset=data_issues&month=2026-10", "id", "สมชาย ใจดี", 7},
		{"dataset=qc_lots&month=2026-09", "lot", "", 4},
	}
	for _, tc := range cases {
		preview := do(http.MethodGet, "/api/v1/r01/report?"+tc.query, admin, "")
		var report domain.R01ReportResponse
		if err := json.Unmarshal(preview.Body.Bytes(), &report); err != nil {
			t.Fatalf("%s: %d %s", tc.query, preview.Code, preview.Body)
		}
		if len(report.Rows) != tc.rows || report.Columns[0].Name != tc.firstColumn {
			t.Errorf("%s: %d rows starting %q, want %d starting %q",
				tc.query, len(report.Rows), report.Columns[0].Name, tc.rows, tc.firstColumn)
		}

		file := do(http.MethodGet, "/api/v1/r01/export?"+tc.query, admin, "")
		records, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(file.Body.String(), "\ufeff"))).ReadAll()
		if err != nil {
			t.Fatalf("%s: export %d: %v", tc.query, file.Code, err)
		}
		header := make([]string, len(report.Columns))
		for i, column := range report.Columns {
			header[i] = column.Name
		}
		want := append([][]string{header}, report.Rows...)
		if !slices.EqualFunc(records, want, slices.Equal) {
			t.Errorf("%s: export differs from preview:\n%v\n%v", tc.query, records, want)
		}

		if tc.name == "" {
			continue
		}
		if !strings.Contains(preview.Body.String(), tc.name) {
			t.Errorf("%s: admin preview should show %q", tc.query, tc.name)
		}
		masked := do(http.MethodGet, "/api/v1/r01/report?"+tc.query, viewer, "")
		if masked.Code != http.StatusOK || strings.Contains(masked.Body.String(), tc.name) {
			t.Errorf("%s: viewer preview %d must mask %q", tc.query, masked.Code, tc.name)
		}
	}
}

func TestNewHandler_ProductionNeedsOptInForDemoData(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	_, err := newHandler(config.Config{Env: "production"}, logger)
	if !errors.Is(err, errDemoDataInProduction) {
		t.Fatalf("expected demo data to be refused, got %v", err)
	}
	if _, err := newHandler(config.Config{Env: "production", AllowDemoData: true}, logger); err != nil {
		t.Fatalf("expected opt-in to start, got %v", err)
	}
	if _, err := newHandler(config.Config{Env: "development"}, logger); err != nil {
		t.Fatalf("expected development to start, got %v", err)
	}
}

// TestNewHandler_AdminRoutes checks the role gate and the memory store's 501.
func TestNewHandler_AdminRoutes(t *testing.T) {
	cfg := config.Config{JWTSecret: strings.Repeat("s", 32), TokenTTL: time.Hour, AllowedOrigins: []string{"http://localhost:5173"}}
	handler, err := newHandler(cfg, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, target, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	admin := sessionCookie(t, do(http.MethodPost, "/api/v1/auth/login", `{"username":"admin","password":"password"}`))
	viewer := sessionCookie(t, do(http.MethodPost, "/api/v1/auth/login", `{"username":"viewer","password":"password"}`))

	if got := do(http.MethodGet, "/api/v1/admin/machines", "").Code; got != http.StatusUnauthorized {
		t.Errorf("anonymous: got %d", got)
	}
	if got := do(http.MethodGet, "/api/v1/admin/machines", "", viewer).Code; got != http.StatusForbidden {
		t.Errorf("viewer: got %d", got)
	}
	if got := do(http.MethodPost, "/api/v1/admin/sync", `{}`, viewer).Code; got != http.StatusForbidden {
		t.Errorf("viewer sync: got %d", got)
	}
	if got := do(http.MethodGet, "/api/v1/admin/machines", "", admin).Code; got != http.StatusNotImplemented {
		t.Errorf("admin on memory store: got %d", got)
	}
}
