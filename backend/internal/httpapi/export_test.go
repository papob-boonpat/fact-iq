package httpapi

import (
	"strings"
	"testing"

	"factiq/internal/domain"
)

func TestEncodeReportCSV_NeutralizesFormulasInTextOnly(t *testing.T) {
	body, err := encodeReportCSV(domain.R01ReportResponse{
		Columns: []domain.ReportColumn{{Name: "note"}, {Name: "delta", Numeric: true}},
		Rows: [][]string{
			{"=1+1", "-5"},
			{"+x", ""},
			{"-x", "0"},
			{"@x", "0"},
			{"-", "0"},
			{"a=b", "0"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"note,delta", "'=1+1,-5", "'+x,", "'-x,0", "'@x,0", "-,0", "a=b,0", "",
	}, "\n")
	if got := strings.TrimPrefix(string(body), string(utf8BOM)); got != want {
		t.Errorf("CSV:\n%q\nwant:\n%q", got, want)
	}
}
