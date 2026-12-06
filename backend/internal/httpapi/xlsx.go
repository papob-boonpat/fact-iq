package httpapi

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"factiq/internal/domain"
)

const (
	xlsxContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	xmlHeader       = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	sheetName       = "Report"
)

// encodeReportXLSX writes the report as a single-sheet workbook using only the
// standard library. Text goes in as inline strings, which spreadsheet apps never
// evaluate as formulas, so no formula neutralising is needed. Numeric columns
// are written as numbers; an empty cell stays empty.
func encodeReportXLSX(report domain.R01ReportResponse) ([]byte, error) {
	var sheet strings.Builder
	sheet.WriteString(xmlHeader)
	sheet.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)

	writeRow := func(n int, cells []string, numeric func(i int) bool) {
		fmt.Fprintf(&sheet, `<row r="%d">`, n)
		for i, text := range cells {
			if text == "" {
				continue
			}
			ref := columnName(i) + strconv.Itoa(n)
			if numeric(i) {
				if _, err := strconv.ParseFloat(text, 64); err == nil {
					fmt.Fprintf(&sheet, `<c r="%s"><v>%s</v></c>`, ref, text)
					continue
				}
			}
			fmt.Fprintf(&sheet, `<c r="%s" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, ref, escapeXML(text))
		}
		sheet.WriteString(`</row>`)
	}

	header := make([]string, len(report.Columns))
	for i, c := range report.Columns {
		header[i] = c.Name
	}
	writeRow(1, header, func(int) bool { return false })
	for r, row := range report.Rows {
		writeRow(r+2, row, func(i int) bool { return i < len(report.Columns) && report.Columns[i].Numeric })
	}
	sheet.WriteString(`</sheetData></worksheet>`)

	files := []struct{ name, body string }{
		{"[Content_Types].xml", xmlHeader + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
			`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
			`</Types>`},
		{"_rels/.rels", xmlHeader + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
			`</Relationships>`},
		{"xl/workbook.xml", xmlHeader + `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" ` +
			`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
			`<sheets><sheet name="` + sheetName + `" sheetId="1" r:id="rId1"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", xmlHeader + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>` +
			`</Relationships>`},
		{"xl/worksheets/sheet1.xml", sheet.String()},
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		w, err := zw.Create(f.name)
		if err != nil {
			return nil, fmt.Errorf("encode report XLSX: %w", err)
		}
		if _, err := w.Write([]byte(f.body)); err != nil {
			return nil, fmt.Errorf("encode report XLSX: %w", err)
		}
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("encode report XLSX: %w", err)
	}
	return buf.Bytes(), nil
}

// columnName is the spreadsheet column letter of a zero-based index: A, B, ... Z, AA.
func columnName(i int) string {
	name := ""
	for i++; i > 0; i = (i - 1) / 26 {
		name = string(rune('A'+(i-1)%26)) + name
	}
	return name
}

// escapeXML escapes text and drops characters XML 1.0 cannot carry.
func escapeXML(text string) string {
	clean := strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' || (r >= 0x20 && r != 0xFFFE && r != 0xFFFF && (r < 0xD800 || r > 0xDFFF)) {
			return r
		}
		return -1
	}, text)
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(clean)) // strings.Builder never fails
	return b.String()
}
