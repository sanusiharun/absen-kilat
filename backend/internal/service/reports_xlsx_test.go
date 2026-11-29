package service

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"path"
	"reflect"
	"strings"
	"testing"
)

func TestWriteAttendanceXLSX(t *testing.T) {
	name := " =1+1 & <é>\n_x0041_ _x00aF_ _x000G_"
	device := "=1+1\r\n_x000D_\r"
	for _, rows := range [][]ExportRow{nil, {{Name: name, NIP: "0012", Device: device}}} {
		var buf bytes.Buffer
		if err := WriteAttendanceXLSX(&buf, rows); err != nil {
			t.Fatal(err)
		}
		workbook, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		if err != nil {
			t.Fatal(err)
		}
		var data struct {
			XMLName xml.Name `xml:"http://schemas.openxmlformats.org/spreadsheetml/2006/main worksheet"`
			Rows    []struct {
				Cells []struct {
					Type    string  `xml:"t,attr"`
					Text    string  `xml:"is>t"`
					Formula *string `xml:"f"`
				} `xml:"c"`
			} `xml:"sheetData>row"`
		}
		readXLSXPart(t, workbook, attendanceWorksheetPart(t, workbook), &data)
		var got [][]string
		for _, row := range data.Rows {
			var values []string
			for _, cell := range row.Cells {
				if cell.Type != "inlineStr" || cell.Formula != nil {
					t.Fatalf("expected literal text cell, got %+v", cell)
				}
				values = append(values, cell.Text)
			}
			got = append(got, values)
		}
		want := [][]string{AttendanceCSVHeader}
		if len(rows) > 0 {
			want = append(want, []string{"", "0012", " =1+1 & <é>\n_x005F_x0041_ _x005F_x00aF_ _x000G_", "", "", "", "", "", "=1+1_x000D_\n_x005F_x000D__x000D_", "", ""})
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("worksheet rows = %#v, want %#v", got, want)
		}
	}
}

func attendanceWorksheetPart(t *testing.T, book *zip.Reader) string {
	t.Helper()
	var types struct {
		XMLName  xml.Name `xml:"http://schemas.openxmlformats.org/package/2006/content-types Types"`
		Defaults []struct {
			Extension   string `xml:"Extension,attr"`
			ContentType string `xml:"ContentType,attr"`
		} `xml:"Default"`
		Overrides []struct {
			Name        string `xml:"PartName,attr"`
			ContentType string `xml:"ContentType,attr"`
		} `xml:"Override"`
	}
	readXLSXPart(t, book, "[Content_Types].xml", &types)
	contentTypes := make(map[string]string)
	for _, override := range types.Overrides {
		contentTypes[override.Name] = override.ContentType
	}
	extensions := make(map[string]string)
	for _, entry := range types.Defaults {
		extensions[entry.Extension] = entry.ContentType
	}
	requireType := func(part, want string) {
		t.Helper()
		got, ok := contentTypes["/"+part]
		if !ok {
			got = extensions[strings.TrimPrefix(path.Ext(part), ".")]
		}
		if got != want {
			t.Fatalf("content type for %q = %q, want %q", part, got, want)
		}
	}

	const relsType = "application/vnd.openxmlformats-package.relationships+xml"
	requireType("_rels/.rels", relsType)
	workbook := xlsxRelationshipTarget(t, book, "_rels/.rels", "", "", "officeDocument")
	requireType(workbook, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml")
	var sheets struct {
		XMLName xml.Name `xml:"http://schemas.openxmlformats.org/spreadsheetml/2006/main workbook"`
		Sheets  []struct {
			RelationshipID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	readXLSXPart(t, book, workbook, &sheets)
	if len(sheets.Sheets) != 1 || sheets.Sheets[0].RelationshipID == "" {
		t.Fatalf("expected one sheet with a relationship ID, got %+v", sheets.Sheets)
	}
	workbookRels := path.Join(path.Dir(workbook), "_rels", path.Base(workbook)+".rels")
	requireType(workbookRels, relsType)
	sheet := xlsxRelationshipTarget(t, book, workbookRels, workbook, sheets.Sheets[0].RelationshipID, "worksheet")
	requireType(sheet, "application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml")
	return sheet
}

func xlsxRelationshipTarget(t *testing.T, book *zip.Reader, relsPart, source, id, kind string) string {
	t.Helper()
	var relationships struct {
		XMLName xml.Name `xml:"http://schemas.openxmlformats.org/package/2006/relationships Relationships"`
		Entries []struct {
			ID     string `xml:"Id,attr"`
			Type   string `xml:"Type,attr"`
			Target string `xml:"Target,attr"`
			Mode   string `xml:"TargetMode,attr"`
		} `xml:"Relationship"`
	}
	readXLSXPart(t, book, relsPart, &relationships)
	for _, entry := range relationships.Entries {
		if entry.Type != relationshipNS+"/"+kind || (id != "" && entry.ID != id) {
			continue
		}
		if entry.ID == "" || entry.Target == "" || (entry.Mode != "" && entry.Mode != "Internal") {
			t.Fatalf("invalid internal relationship in %q: %+v", relsPart, entry)
		}
		if strings.HasPrefix(entry.Target, "/") {
			return strings.TrimPrefix(path.Clean(entry.Target), "/")
		}
		return path.Join(path.Dir(source), entry.Target)
	}
	t.Fatalf("missing %s relationship with ID %q in %q", kind, id, relsPart)
	return ""
}

func readXLSXPart(t *testing.T, book *zip.Reader, part string, dst any) {
	t.Helper()
	file, err := book.Open(part)
	if err != nil {
		t.Fatalf("open %q: %v", part, err)
	}
	defer file.Close()
	if err := xml.NewDecoder(file).Decode(dst); err != nil {
		t.Fatalf("decode %q: %v", part, err)
	}
}
