// Package client talks to the TodayERP REST API.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"factiq/internal/erp"
)

const (
	PageLimit   = 500
	maxPages    = 1000     // guards against a total_pages that never converges
	maxBodySize = 32 << 20 // bytes per page

	pathWorkSessions = "/api/v1/work-sessions.php"
	pathDailyPlans   = "/api/v1/daily-plans.php"
	pathQuality      = "/api/v1/quality-results.php"
)

// ErrIncomplete means the rows do not provably cover the whole query. Callers
// may upsert what they have but must not soft-delete.
var ErrIncomplete = errors.New("erp: incomplete result set")

// API is what the sync pipeline needs from TodayERP. A nil error means every
// page was read.
type API interface {
	WorkSessions(ctx context.Context, machineCode string, r erp.DateRange) ([]erp.WorkSession, error)
	// DailyPlans and QualityResults never filter by date.
	DailyPlans(ctx context.Context, jobNo string) ([]erp.DailyPlan, error)
	QualityResults(ctx context.Context, lotNo string) ([]erp.QualityResult, error)
}

// Doer is satisfied by *http.Client. Retry, rate limiting and circuit breaking
// are decorators around it.
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// Auth header schemes. TodaySoft issues one of the two; see ERP spec 4.1.
const (
	AuthBearer = "bearer" // Authorization: Bearer <token>
	AuthAPIKey = "apikey" // X-API-Key: <token>
)

// ErrNoToken is returned before any request when the token is missing or still
// the placeholder from .env.example.
var ErrNoToken = errors.New("erp: TODAYERP_API_TOKEN is not set to a real token")

type HTTP struct {
	BaseURL    string
	Token      string
	AuthScheme string // AuthBearer (default) or AuthAPIKey
	PageLimit  int    // rows per page; 0 means PageLimit
	Client     Doer   // nil: a client with a 30s timeout
}

var _ API = (*HTTP)(nil)

// page is the assumed response envelope. A bare JSON array is also accepted and
// counts as a single, complete page (see decodePage).
type page struct {
	Data       []json.RawMessage `json:"data"`
	Pagination *struct {
		Page       int  `json:"page"`
		TotalPages int  `json:"total_pages"`
		Total      *int `json:"total"`
	} `json:"pagination"`
}

func (c *HTTP) WorkSessions(ctx context.Context, machineCode string, r erp.DateRange) ([]erp.WorkSession, error) {
	q := url.Values{
		"machine_code": {machineCode},
		"from_date":    {r.From.In(erp.Bangkok).Format(time.DateOnly)},
		"to_date":      {r.To.In(erp.Bangkok).Format(time.DateOnly)},
		"sort":         {"started_at"},
	}
	return fetchAll(ctx, c, pathWorkSessions, q, func(w *erp.WorkSession, raw json.RawMessage) { w.Payload = raw })
}

func (c *HTTP) DailyPlans(ctx context.Context, jobNo string) ([]erp.DailyPlan, error) {
	return fetchAll(ctx, c, pathDailyPlans, url.Values{"job_no": {jobNo}},
		func(p *erp.DailyPlan, raw json.RawMessage) { p.Payload = raw })
}

func (c *HTTP) QualityResults(ctx context.Context, lotNo string) ([]erp.QualityResult, error) {
	return fetchAll(ctx, c, pathQuality, url.Values{"lot_no": {lotNo}},
		func(r *erp.QualityResult, raw json.RawMessage) { r.Payload = raw })
}

// fetchAll reads pages until page >= total_pages.
func fetchAll[T any](ctx context.Context, c *HTTP, path string, q url.Values, keep func(*T, json.RawMessage)) ([]T, error) {
	var rows []T
	var firstTotal *int
	for n := 1; n <= maxPages; n++ {
		q.Set("limit", strconv.Itoa(c.pageLimit()))
		q.Set("page", strconv.Itoa(n))
		p, err := c.get(ctx, path, q)
		if err != nil {
			return rows, fmt.Errorf("%s page %d: %w", path, n, errors.Join(ErrIncomplete, err))
		}
		// Without the envelope an error body would look like "no rows".
		if p.Data == nil || p.Pagination == nil {
			return rows, fmt.Errorf("%s page %d: unexpected response shape: %w", path, n, ErrIncomplete)
		}
		// An ERP that ignored the page parameter would repeat page 1.
		if got := p.Pagination.Page; got != 0 && got != n {
			return rows, fmt.Errorf("%s: asked for page %d, got %d: %w", path, n, got, ErrIncomplete)
		}
		for _, raw := range p.Data {
			var row T
			if err := json.Unmarshal(raw, &row); err != nil {
				return rows, fmt.Errorf("%s page %d: decode row: %w", path, n, errors.Join(ErrIncomplete, err))
			}
			keep(&row, raw)
			rows = append(rows, row)
		}
		total := p.Pagination.Total
		if n == 1 {
			firstTotal = total
		} else if total != nil && firstTotal != nil && *total != *firstTotal {
			// Rows moved between pages while we read them.
			return rows, fmt.Errorf("%s: total changed during pagination: %w", path, ErrIncomplete)
		}
		if n >= p.Pagination.TotalPages { // also ends when total_pages is 0
			if total != nil && len(rows) < *total {
				return rows, fmt.Errorf("%s: got %d of %d rows: %w", path, len(rows), *total, ErrIncomplete)
			}
			return rows, nil
		}
	}
	return rows, fmt.Errorf("%s: more than %d pages: %w", path, maxPages, ErrIncomplete)
}

func (c *HTTP) get(ctx context.Context, path string, q url.Values) (page, error) {
	var p page
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseOf(c.BaseURL)+path+"?"+q.Encode(), nil)
	if err != nil {
		return p, err
	}
	req.Header.Set("Accept", "application/json")
	if c.Token == "" || strings.HasPrefix(c.Token, "your_") {
		return p, ErrNoToken
	}
	if c.AuthScheme == AuthAPIKey {
		req.Header.Set("X-API-Key", c.Token)
	} else {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	doer := c.Client
	if doer == nil {
		doer = &http.Client{Timeout: 30 * time.Second}
	}
	res, err := doer.Do(req)
	if err != nil {
		return p, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return p, fmt.Errorf("status %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBodySize))
	if err != nil {
		return p, fmt.Errorf("read body: %w", err)
	}
	return decodePage(body)
}

func (c *HTTP) pageLimit() int {
	if c.PageLimit > 0 {
		return c.PageLimit
	}
	return PageLimit
}

// decodePage accepts {"data":[...],"pagination":{...}} or a bare array. A bare
// array is only trusted as complete while it is shorter than a full page, which
// fetchAll cannot see, so it is reported with total_pages 1 and the caller's
// row count check is the only guard: confirm the real shape with TodaySoft.
func decodePage(body []byte) (page, error) {
	var p page
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &p.Data); err != nil {
			return p, fmt.Errorf("decode: %w", err)
		}
		p.Pagination = &struct {
			Page       int  `json:"page"`
			TotalPages int  `json:"total_pages"`
			Total      *int `json:"total"`
		}{Page: 1, TotalPages: 1}
		return p, nil
	}
	if err := json.Unmarshal(trimmed, &p); err != nil {
		return p, fmt.Errorf("decode: %w", err)
	}
	return p, nil
}

// baseOf accepts the base with or without the /api/v1 prefix, which the request
// paths already carry (.env.example shows it with the prefix).
func baseOf(u string) string {
	return strings.TrimSuffix(strings.TrimRight(u, "/"), "/api/v1")
}
