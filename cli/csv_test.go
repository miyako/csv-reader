package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func rows(t *testing.T, r *result) string {
	t.Helper()
	b, _ := json.Marshal(r.Rows)
	return string(b)
}

func TestRecords(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"delimiter in quotes", "a,b\n\"1,2\",3\n", `[["1,2","3"]]`},
		{"doubled quote", "a,b\n\"say \"\"hi\"\"\",x\n", `[["say \"hi\"","x"]]`},
		{"CRLF kept in cell", "a,b\r\n\"l1\r\nl2\",x\r\n", `[["l1\r\nl2","x"]]`},
		{"no final newline", "a,b\n1,2", `[["1","2"]]`},
		{"trailing empty field", "a,b\n1,", `[["1",""]]`},
		{"quoted empty", "a,b\n\"\",\"\"\n", `[["",""]]`},
		{"spaces are data", "a,b\n 1 , 2 \n", `[[" 1 "," 2 "]]`},
		{"blank lines skipped", "a,b\n\n1,2\n\n", `[["1","2"]]`},
		{"blank value, one column", "a\n1\n\n2\n", `[["1"],[""],["2"]]`},
		{"old Mac endings", "a,b\r1,2\r", `[["1","2"]]`},
		{"header only", "a,b\n", `[]`},
		{"empty input", "", `[]`},
	}
	for _, c := range cases {
		r, err := parse([]byte(c.in), options{delimiter: ','})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := rows(t, r); got != c.want {
			t.Errorf("%s: got %s want %s", c.name, got, c.want)
		}
	}
}

func TestErrors(t *testing.T) {
	cases := []struct {
		in, code string
		line     int
	}{
		{"a,b\n\"x,1\n", "unterminated_quote", 2},
		{"a,b\n5\" nail,1\n", "bare_quote", 2},
		{"a,b\n\"x\"y,1\n", "text_after_quote", 2},
		{"a,b\n\"m\nn\",1\n1\n", "field_count", 4},
		{"a\"b,c\n", "bare_quote", 1},
		{"a\xff\n", "invalid_encoding", 0},
	}
	for _, c := range cases {
		_, err := parse([]byte(c.in), options{delimiter: ','})
		if err == nil || err.Code != c.code || err.Line != c.line {
			t.Errorf("%q: got %+v want %s at %d", c.in, err, c.code, c.line)
		}
	}
}

func TestLenientAndRagged(t *testing.T) {
	r, err := parse([]byte("a,b\n5\" nail,\"x\"y\"\n1\n1,2,3\n"), options{delimiter: ',', lenient: true, keepRagged: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := rows(t, r); got != `[["5\" nail","x\"y"],["1",""],["1","2","3"]]` || len(r.Ragged) != 2 {
		t.Error(got, r.Ragged)
	}
}

func TestPreambleDetectionAndNull(t *testing.T) {
	dash := "--"
	for _, delim := range []string{",", ";", "\t"} {
		in := "\uFEFF--" + delim + "--\nNotes, with 5\" stray; quotes\n\"never closed\n\n" +
			strings.Join([]string{"Type", "Title", "Fee"}, delim) + "\n" +
			strings.Join([]string{"Order", "\"a,b;c\td\"", "--"}, delim) + "\n"
		r, err := parse([]byte(in), options{require: []string{"Type", "Fee"}, null: &dash})
		if err != nil {
			t.Fatalf("%q: %v", delim, err)
		}
		if r.Delimiter != delim || r.Header != 5 || r.Rows[0][2] != nil || *r.Rows[0][1] != "a,b;c\td" {
			t.Errorf("%q: %+v", delim, r)
		}
	}
	if _, err := parse([]byte("a,b\n"), options{require: []string{"Type"}}); err == nil || err.Code != "header_not_found" {
		t.Error(err)
	}
}

func TestKeysAndEncodings(t *testing.T) {
	r, _ := parse([]byte("a,a,,a_2\n"), options{})
	if got := strings.Join(r.Keys, "|"); got != "a|a_2|column_3|a_2_2" {
		t.Error(got)
	}
	r, _ = parse([]byte{0xFF, 0xFE, 'a', 0, '\n', 0, 0xE9, 0, '\n', 0}, options{})
	if r == nil || *r.Rows[0][0] != "é" {
		t.Error("utf-16")
	}
	r, _ = parse([]byte("a\n\x80 \x93x\x94\n"), options{encoding: "windows-1252"})
	if r == nil || *r.Rows[0][0] != "€ “x”" {
		t.Error("windows-1252")
	}
}

func TestNoHeaderKeys(t *testing.T) {
	for in, want := range map[string]string{"1,2\n3,4\n": "column_1|column_2", "": ""} {
		r, err := parse([]byte(in), options{delimiter: ',', noHeader: true})
		if err != nil || strings.Join(r.Keys, "|") != want || len(r.Headers) != 0 {
			t.Errorf("%q: %+v %v", in, r, err)
		}
	}
}

// Whatever a strict RFC 4180 writer produces must read back byte for byte.
func FuzzRoundTrip(f *testing.F) {
	f.Add("a", "b,c", "d\"e", "f\r\ng")
	f.Fuzz(func(t *testing.T, a, b, c, d string) {
		quote := func(v string) string { return `"` + strings.ReplaceAll(v, `"`, `""`) + `"` }
		in := "w,x\r\n" + quote(a) + "," + quote(b) + "\r\n" + quote(c) + "," + quote(d) + "\r\n"
		s := start(in, ',', 1)
		for _, want := range [][]string{{a, b}, {c, d}} {
			got, _, err := s.record(false)
			if err != nil || len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
				t.Fatalf("%q: %q %v", in, got, err)
			}
		}
		if !s.done() {
			t.Fatal("trailing input")
		}
	})
}
