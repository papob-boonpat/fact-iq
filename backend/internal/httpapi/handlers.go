package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"factiq/internal/domain"
	"factiq/internal/ratelimit"
	"factiq/internal/service"
)

// maxLoginBodyBytes bounds the only request body the API accepts.
const maxLoginBodyBytes = 64 << 10

type handlers struct {
	svc     Services
	session SessionCookie
	logins  *loginGuard
	// syncLimit caps on-demand sync requests per user.
	syncLimit *ratelimit.Limiter
}

func (h *handlers) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *handlers) login(w http.ResponseWriter, r *http.Request) {
	// Both limits are checked before any password hashing happens.
	if ok, wait := h.logins.byClient.Take(clientKey(clientFrom(r.Context()))); !ok {
		tooManyAttempts(w, wait)
		return
	}
	req, err := decodeLogin(http.MaxBytesReader(w, r.Body, maxLoginBodyBytes))
	if err != nil {
		fail(w, r, err)
		return
	}
	account := accountKey(req.Username)
	if ok, wait := h.logins.byAccount.Take(account); !ok {
		tooManyAttempts(w, wait)
		return
	}

	resp, err := h.svc.Auth.Login(r.Context(), req)
	switch {
	case err == nil:
		h.logins.byAccount.Reset(account)
		h.session.set(w, resp.Token)
	case errors.Is(err, service.ErrInvalidCredentials):
		// The attempt stays counted against the account.
		writeError(w, http.StatusUnauthorized, "ชื่อผู้ใช้หรือรหัสผ่านไม่ถูกต้อง")
		return
	default:
		// Not the caller's fault, so it does not count against the account.
		h.logins.byAccount.Refund(account)
		if errors.Is(err, service.ErrBusy) {
			setRetryAfter(w, time.Second)
			writeError(w, http.StatusServiceUnavailable, "ระบบกำลังทำงานหนัก กรุณาลองใหม่")
			return
		}
	}
	respond(w, r, resp, err)
}

// logout drops the session cookie. It needs no valid token, so that an expired
// session can be cleared too. Tokens are stateless: a copy of one stays valid
// until it expires.
func (h *handlers) logout(w http.ResponseWriter, _ *http.Request) {
	h.session.clear(w)
	w.WriteHeader(http.StatusNoContent)
}

// decodeLogin reads exactly one JSON object holding usable credentials.
func decodeLogin(body io.Reader) (domain.LoginRequest, error) {
	var req domain.LoginRequest
	decoder := json.NewDecoder(body)
	err := decoder.Decode(&req)
	if err == nil {
		// Anything after the object makes the body invalid.
		if _, next := decoder.Token(); next != io.EOF {
			err = errors.New("unexpected data after JSON body")
		}
	}
	if err != nil {
		return req, &domain.InputError{Field: "body", Message: "รูปแบบคำขอไม่ถูกต้อง"}
	}
	return req, req.Validate()
}

func (h *handlers) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, domain.NewProfile(userFrom(r.Context())))
}

// machine resolves the optional "machine" query parameter; without it the
// default machine is used.
func (h *handlers) machine(r *http.Request) (string, error) {
	return h.svc.Machines.Resolve(r.Context(), r.URL.Query().Get("machine"))
}

func (h *handlers) overview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	machine, err := h.machine(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	resp, err := h.svc.Overview.Get(ctx, machine, r.URL.Query().Get("month"), userFrom(ctx))
	respond(w, r, resp, err)
}

func (h *handlers) machineDetail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	machine, err := h.machine(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	resp, err := h.svc.Machines.Detail(ctx, machine, r.URL.Query().Get("date"), userFrom(ctx))
	respond(w, r, resp, err)
}

func (h *handlers) comparison(w http.ResponseWriter, r *http.Request) {
	machine, err := h.machine(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	resp, err := h.svc.Machines.Comparison(r.Context(), machine)
	respond(w, r, resp, err)
}

func (h *handlers) operators(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	query := r.URL.Query()
	filter := domain.OperatorFilter{SKU: query.Get("sku"), Machine: query.Get("mc")}
	resp, err := h.svc.Operators.List(ctx, filter, userFrom(ctx))
	respond(w, r, resp, err)
}

func (h *handlers) dataIssues(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	machine, err := h.machine(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	resp, err := h.svc.Quality.Issues(ctx, machine, r.URL.Query().Get("issue_type"), userFrom(ctx))
	respond(w, r, resp, err)
}

func (h *handlers) qcStatus(w http.ResponseWriter, r *http.Request) {
	machine, err := h.machine(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	resp, err := h.svc.Quality.QCStatus(r.Context(), machine)
	respond(w, r, resp, err)
}

func (h *handlers) report(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	machine, err := h.machine(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	resp, err := h.svc.Reports.Build(r.Context(), machine, query.Get("dataset"), query.Get("month"), userFrom(r.Context()))
	respond(w, r, resp, err)
}
