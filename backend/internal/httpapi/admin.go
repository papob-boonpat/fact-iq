package httpapi

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"factiq/internal/domain"
	"factiq/internal/service"
)

const (
	maxJSONBody   = 1 << 20 // 1 MiB
	maxImportBody = 4 << 20 // 4 MiB
)

// decodeJSON reads exactly one JSON object into v.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return &domain.InputError{Field: "body", Message: "รูปแบบคำขอไม่ถูกต้อง"}
	}
	if _, next := dec.Token(); next != io.EOF {
		return &domain.InputError{Field: "body", Message: "รูปแบบคำขอไม่ถูกต้อง"}
	}
	return nil
}

// failAdmin adds the admin-only statuses to fail.
func failAdmin(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, domain.ErrUnavailable):
		writeError(w, http.StatusNotImplemented, "ฟีเจอร์นี้ใช้ได้เมื่อ DATA_STORE=postgres")
	case errors.Is(err, domain.ErrNotFound):
		writeError(w, http.StatusNotFound, "ไม่พบรายการ")
	default:
		fail(w, r, err)
	}
}

// requestSync serves both queues: on-demand (any signed-in user, short range,
// per-user rate limit) and manual (admin, long range).
func (h *handlers) requestSync(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := userFrom(r.Context())
		if kind == "ON_DEMAND" {
			if ok, wait := h.syncLimit.Take(user.Username); !ok {
				tooManyAttempts(w, wait)
				return
			}
		}
		var in domain.SyncRequestInput
		if err := decodeJSON(w, r, &in); err != nil {
			failAdmin(w, r, err)
			return
		}
		resp, err := h.svc.Admin.RequestSync(r.Context(), kind, user, in)
		if err != nil {
			failAdmin(w, r, err)
			return
		}
		writeJSON(w, http.StatusAccepted, resp)
	}
}

func (h *handlers) syncStatus(w http.ResponseWriter, r *http.Request) {
	machine, err := h.machine(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	resp, err := h.svc.Admin.SyncStatus(r.Context(), userFrom(r.Context()), machine, r.URL.Query().Get("month"))
	if err != nil {
		failAdmin(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *handlers) listMachines(w http.ResponseWriter, r *http.Request) {
	rows, err := h.svc.Admin.Machines(r.Context())
	if err != nil {
		failAdmin(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"machines": rows})
}

func (h *handlers) saveMachine(w http.ResponseWriter, r *http.Request) {
	var m domain.MachineConfig
	if err := decodeJSON(w, r, &m); err != nil {
		failAdmin(w, r, err)
		return
	}
	if code := chi.URLParam(r, "code"); m.Code == "" {
		m.Code = code
	} else if m.Code != code {
		failAdmin(w, r, &domain.InputError{Field: "machine_code", Message: "รหัสเครื่องใน URL และ body ไม่ตรงกัน"})
		return
	}
	if err := h.svc.Admin.SaveMachine(r.Context(), m); err != nil {
		failAdmin(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (h *handlers) listCalendar(w http.ResponseWriter, r *http.Request) {
	rows, err := h.svc.Admin.Calendar(r.Context(), r.URL.Query().Get("machine"), r.URL.Query().Get("month"))
	if err != nil {
		failAdmin(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": rows})
}

func (h *handlers) saveCalendar(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Rows []domain.CalendarDay `json:"rows"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		failAdmin(w, r, err)
		return
	}
	h.respondSaved(w, r)(h.svc.Admin.SaveCalendar(r.Context(), in.Rows))
}

func (h *handlers) importCalendar(w http.ResponseWriter, r *http.Request) {
	rows, err := parseCSV(w, r, []string{"machine_code", "work_date", "planned_min", "ot_min", "break_min"}, 3,
		func(c map[string]string, line int) (domain.CalendarDay, error) {
			var d domain.CalendarDay
			var err error
			d.Machine, d.Date = c["machine_code"], c["work_date"]
			if d.PlannedMin, err = number(c["planned_min"], line, "planned_min"); err != nil {
				return d, err
			}
			if c["ot_min"] != "" {
				ot, err := number(c["ot_min"], line, "ot_min")
				if err != nil {
					return d, err
				}
				d.OTMin = &ot
			}
			if c["break_min"] != "" {
				if d.BreakMin, err = number(c["break_min"], line, "break_min"); err != nil {
					return d, err
				}
			}
			return d, nil
		})
	if err != nil {
		failAdmin(w, r, err)
		return
	}
	h.respondSaved(w, r)(h.svc.Admin.SaveCalendar(r.Context(), rows))
}

func (h *handlers) listStandards(w http.ResponseWriter, r *http.Request) {
	rows, err := h.svc.Admin.PartStandards(r.Context())
	if err != nil {
		failAdmin(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": rows})
}

func (h *handlers) saveStandards(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Rows []domain.PartStandard `json:"rows"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		failAdmin(w, r, err)
		return
	}
	h.respondSaved(w, r)(h.svc.Admin.SavePartStandards(r.Context(), in.Rows))
}

func (h *handlers) importStandards(w http.ResponseWriter, r *http.Request) {
	rows, err := parseCSV(w, r, []string{"part_no", "process_name", "machine_code", "valid_from", "std_ct_min"}, 4,
		func(c map[string]string, line int) (domain.PartStandard, error) {
			p := domain.PartStandard{PartNo: c["part_no"], Process: c["process_name"], Machine: c["machine_code"], ValidFrom: c["valid_from"]}
			var err error
			p.StdCTMin, err = number(c["std_ct_min"], line, "std_ct_min")
			return p, err
		})
	if err != nil {
		failAdmin(w, r, err)
		return
	}
	h.respondSaved(w, r)(h.svc.Admin.SavePartStandards(r.Context(), rows))
}

func (h *handlers) listDevices(w http.ResponseWriter, r *http.Request) {
	rows, err := h.svc.Admin.Devices(r.Context())
	if err != nil {
		failAdmin(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": rows})
}

func (h *handlers) saveDevice(w http.ResponseWriter, r *http.Request) {
	var d domain.Device
	if err := decodeJSON(w, r, &d); err != nil {
		failAdmin(w, r, err)
		return
	}
	if err := h.svc.Admin.SaveDevice(r.Context(), d); err != nil {
		failAdmin(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (h *handlers) deleteDevice(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Admin.DeleteDevice(r.Context(), chi.URLParam(r, "key")); err != nil {
		failAdmin(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// respondSaved answers a save with the number of rows written.
func (h *handlers) respondSaved(w http.ResponseWriter, r *http.Request) func(int, error) {
	return func(n int, err error) {
		if err != nil {
			failAdmin(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]int{"saved": n})
	}
}

func number(v string, line int, field string) (float64, error) {
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil {
		return 0, &domain.InputError{Field: field, Message: fmt.Sprintf("แถว %d: %s ต้องเป็นตัวเลข", line, field)}
	}
	return f, nil
}

// parseCSV reads a CSV body whose header row names the columns (any order, extra
// columns ignored). The first `required` entries of want must be present; the
// rest are optional.
func parseCSV[T any](w http.ResponseWriter, r *http.Request, want []string, required int, row func(map[string]string, int) (T, error)) ([]T, error) {
	cr := csv.NewReader(http.MaxBytesReader(w, r.Body, maxImportBody))
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	head, err := cr.Read()
	if err != nil {
		return nil, &domain.InputError{Field: "csv", Message: "ไม่พบแถวหัวตาราง CSV"}
	}
	index := map[string]int{}
	for i, name := range head {
		index[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(name, "\ufeff")))] = i
	}
	for _, name := range want[:required] {
		if _, ok := index[name]; !ok {
			return nil, &domain.InputError{Field: "csv", Message: "CSV ต้องมีคอลัมน์ " + strings.Join(want[:required], ", ")}
		}
	}
	var out []T
	for line := 2; ; line++ {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, &domain.InputError{Field: "csv", Message: fmt.Sprintf("แถว %d: รูปแบบ CSV ไม่ถูกต้อง", line)}
		}
		cells := map[string]string{}
		for _, name := range want {
			if i, ok := index[name]; ok && i < len(rec) {
				cells[name] = strings.TrimSpace(rec[i])
			}
		}
		parsed, err := row(cells, line)
		if err != nil {
			return nil, err
		}
		out = append(out, parsed)
		if len(out) > service.MaxImportRows {
			return nil, &domain.InputError{Field: "csv", Message: fmt.Sprintf("นำเข้าได้ไม่เกิน %d แถว", service.MaxImportRows)}
		}
	}
	return out, nil
}
