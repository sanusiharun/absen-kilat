package service

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"reflect"
	"testing"
)

func TestWriteAttendanceXLSX(t *testing.T) {
	name := " =1+1 & <é>\n"
	for _, rows := range [][]ExportRow{nil, {{Name: name, NIP: "0012", Device: "=1+1"}}} {
		var buf bytes.Buffer
		if err := WriteAttendanceXLSX(&buf, rows); err != nil {
			t.Fatal(err)
		}
		workbook, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		if err != nil {
			t.Fatal(err)
		}
		sheet, err := workbook.Open("xl/worksheets/sheet1.xml")
		if err != nil {
			t.Fatal(err)
		}
		var data struct {
			Rows []struct {
				Cells []struct {
					Type    string  `xml:"t,attr"`
					Text    string  `xml:"is>t"`
					Formula *string `xml:"f"`
				} `xml:"c"`
			} `xml:"sheetData>row"`
		}
		err = xml.NewDecoder(sheet).Decode(&data)
		sheet.Close()
		if err != nil {
			t.Fatal(err)
		}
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
			want = append(want, []string{"", "0012", name, "", "", "", "", "", "=1+1", "", ""})
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("worksheet rows = %#v, want %#v", got, want)
		}
	}
}
