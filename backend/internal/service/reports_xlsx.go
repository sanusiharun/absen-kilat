package service

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"regexp"
	"strings"
)

const spreadsheetNS = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
const relationshipNS = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
const packageRelationshipNS = "http://schemas.openxmlformats.org/package/2006/relationships"

// WriteAttendanceXLSX writes a single-sheet workbook with the CSV column layout.
func WriteAttendanceXLSX(w io.Writer, rows []ExportRow) error {
	records := [][]string{AttendanceCSVHeader}
	for _, r := range rows {
		records = append(records, r.values())
	}
	return writeXLSX(w, "Kehadiran", records)
}

// writeXLSX writes a single-sheet workbook of literal text cells. sheetName must
// be a constant that needs no XML escaping.
func writeXLSX(w io.Writer, sheetName string, records [][]string) error {
	book := zip.NewWriter(w)
	parts := []struct{ path, content string }{
		{"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
</Types>`},
		{"_rels/.rels", `<Relationships xmlns="` + packageRelationshipNS + `">
<Relationship Id="rId1" Type="` + relationshipNS + `/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`},
		{"xl/workbook.xml", `<workbook xmlns="` + spreadsheetNS + `" xmlns:r="` + relationshipNS + `">
<sheets><sheet name="` + sheetName + `" sheetId="1" r:id="rId1"/></sheets>
</workbook>`},
		{"xl/_rels/workbook.xml.rels", `<Relationships xmlns="` + packageRelationshipNS + `">
<Relationship Id="rId1" Type="` + relationshipNS + `/worksheet" Target="worksheets/sheet1.xml"/>
</Relationships>`},
	}
	for _, part := range parts {
		entry, err := book.Create(part.path)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(entry, part.content); err != nil {
			return err
		}
	}
	sheet, err := book.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		return err
	}
	if err := writeSheet(sheet, records); err != nil {
		return err
	}
	return book.Close()
}

type attendanceXLSXCell struct {
	Type string `xml:"t,attr"`
	Text struct {
		Space string `xml:"xml:space,attr"`
		Value string `xml:",chardata"`
	} `xml:"is>t"`
}

var xlsxEscapePrefix = regexp.MustCompile(`^_x[0-9a-fA-F]{4}_`)

// escapeXLSXText applies ST_Xstring escaping before XML encoding.
func escapeXLSXText(value string) string {
	var escaped strings.Builder
	start := 0
	for i := 0; i < len(value); i++ {
		var replacement string
		switch {
		case value[i] == '\r':
			replacement = "_x000D_"
		case value[i] == '_' && xlsxEscapePrefix.MatchString(value[i:]):
			replacement = "_x005F_"
		default:
			continue
		}
		escaped.WriteString(value[start:i])
		escaped.WriteString(replacement)
		start = i + 1
	}
	if start == 0 {
		return value
	}
	escaped.WriteString(value[start:])
	return escaped.String()
}

func writeSheet(w io.Writer, records [][]string) error {
	if _, err := io.WriteString(w, `<worksheet xmlns="`+spreadsheetNS+`"><sheetData>`); err != nil {
		return err
	}
	encoder := xml.NewEncoder(w)
	for _, values := range records {
		row := struct {
			XMLName xml.Name             `xml:"row"`
			Cells   []attendanceXLSXCell `xml:"c"`
		}{Cells: make([]attendanceXLSXCell, len(values))}
		for i, value := range values {
			// Inline strings keep identifiers and formula-looking input as literal text.
			row.Cells[i].Type = "inlineStr"
			row.Cells[i].Text.Space = "preserve"
			row.Cells[i].Text.Value = escapeXLSXText(value)
		}
		if err := encoder.Encode(row); err != nil {
			return err
		}
	}
	_, err := io.WriteString(w, "</sheetData></worksheet>")
	return err
}
