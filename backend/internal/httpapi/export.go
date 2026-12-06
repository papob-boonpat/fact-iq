package httpapi

import (
	"bytes"
	"cmp"
	"encoding/csv"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"factiq/internal/domain"
)

// utf8BOM makes Excel read Thai text correctly.
var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

func (h *handlers) exportReport(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	format := cmp.Or(query.Get("format"), "csv")
	if format != "csv" && format != "xlsx" {
		writeError(w, http.StatusBadRequest, "รูปแบบไฟล์ต้องเป็น csv หรือ xlsx")
		return
	}
	machine, err := h.machine(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	report, err := h.svc.Reports.Build(r.Context(), machine, query.Get("dataset"), query.Get("month"), userFrom(r.Context()))
	if err != nil {
		fail(w, r, err)
		return
	}
	if len(report.Rows) == 0 {
		writeError(w, http.StatusBadRequest, "ไม่มีข้อมูลในเดือนที่เลือก")
		return
	}

	var body []byte
	contentType, filename := "text/csv; charset=utf-8", report.Filename
	if format == "xlsx" {
		contentType, filename = xlsxContentType, strings.TrimSuffix(report.Filename, ".csv")+".xlsx"
		body, err = encodeReportXLSX(report)
	} else {
		body, err = encodeReportCSV(report)
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body) // the client has gone away if this fails
}

func encodeReportCSV(report domain.R01ReportResponse) ([]byte, error) {
	var buf bytes.Buffer
	buf.Write(utf8BOM)
	cw := csv.NewWriter(&buf)

	header := make([]string, len(report.Columns))
	for i, column := range report.Columns {
		header[i] = column.Name
	}
	// csv.Writer errors are sticky and checked once after Flush.
	_ = cw.Write(header)
	for _, row := range report.Rows {
		record := slices.Clone(row)
		for i := range record {
			if !report.Columns[i].Numeric {
				record[i] = neutralizeFormula(record[i])
			}
		}
		_ = cw.Write(record)
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return nil, fmt.Errorf("encode report CSV: %w", err)
	}
	return buf.Bytes(), nil
}

// neutralizeFormula stops spreadsheet apps from evaluating text as a formula. A
// lone "-" is a normal "no value" marker and is left as is. The browser-built
// CSV (frontend/src/shared/lib/csv.ts) follows the same rule.
func neutralizeFormula(text string) string {
	if text == "" || text == "-" || !strings.ContainsRune("=+-@\t\r", rune(text[0])) {
		return text
	}
	return "'" + text
}
