// RFC 4180 reader. encoding/csv is not used: it rewrites CRLF inside quoted
// fields and silently drops blank lines.
package main

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// How far to look for the header row when --require is given.
const headerSearchLimit = 200

type failure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Line    int    `json:"line,omitempty"`
	exit    int
}

func (f *failure) Error() string { return f.Message }

type scanner struct {
	text  string
	pos   int
	line  int
	delim byte
}

func (s *scanner) done() bool { return s.pos >= len(s.text) }

// newline consumes CRLF, LF or a lone CR.
func (s *scanner) newline() bool {
	if s.done() || (s.text[s.pos] != '\r' && s.text[s.pos] != '\n') {
		return false
	}
	if strings.HasPrefix(s.text[s.pos:], "\r\n") {
		s.pos++
	}
	s.pos++
	s.line++
	return true
}

func (s *scanner) skipLine() string {
	start := s.pos
	for !s.done() && s.text[s.pos] != '\r' && s.text[s.pos] != '\n' {
		s.pos++
	}
	skipped := s.text[start:s.pos]
	s.newline()
	return skipped
}

func (s *scanner) atSeparator() bool {
	if s.done() {
		return true
	}
	c := s.text[s.pos]
	return c == s.delim || c == '\r' || c == '\n'
}

func (s *scanner) quoted(lenient bool) (string, *failure) {
	opened := s.line
	s.pos++ // opening quote
	var out strings.Builder
	for !s.done() {
		c := s.text[s.pos]
		switch {
		case c == '"':
			s.pos++
			if !s.done() && s.text[s.pos] == '"' {
				out.WriteByte('"') // "" is one literal quote
				s.pos++
				continue
			}
			if s.atSeparator() {
				return out.String(), nil
			}
			if !lenient {
				return "", &failure{Code: "text_after_quote", Message: "text follows a closing quote", Line: s.line, exit: 4}
			}
			out.WriteByte('"')
		case c == '\r' || c == '\n':
			start := s.pos
			s.newline()
			out.WriteString(s.text[start:s.pos]) // kept byte for byte
		default:
			out.WriteByte(c)
			s.pos++
		}
	}
	return "", &failure{Code: "unterminated_quote", Message: "quoted field is never closed", Line: opened, exit: 4}
}

func (s *scanner) bare(lenient bool) (string, *failure) {
	start := s.pos
	for !s.atSeparator() {
		if s.text[s.pos] == '"' && !lenient {
			return "", &failure{Code: "bare_quote", Message: "quote inside an unquoted field", Line: s.line, exit: 4}
		}
		s.pos++
	}
	return s.text[start:s.pos], nil
}

// record returns the next record; blank means a completely empty line.
func (s *scanner) record(lenient bool) (fields []string, blank bool, err *failure) {
	start := s.pos
	for {
		var value string
		if !s.done() && s.text[s.pos] == '"' {
			value, err = s.quoted(lenient)
		} else {
			value, err = s.bare(lenient)
		}
		if err != nil {
			return nil, false, err
		}
		fields = append(fields, value)
		if !s.done() && s.text[s.pos] == s.delim {
			s.pos++
			continue
		}
		blank = len(fields) == 1 && s.pos == start
		s.newline()
		return fields, blank, nil
	}
}

var cp1252 = [32]rune{
	0x20AC, 0x81, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x8D, 0x017D, 0x8F,
	0x90, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x9D, 0x017E, 0x0178,
}

// decode returns UTF-8 text. A byte order mark overrides the requested encoding.
func decode(data []byte, encoding string) (string, string, *failure) {
	bad := func(message string) (string, string, *failure) {
		return "", "", &failure{Code: "invalid_encoding", Message: message, exit: 4}
	}
	text := string(data)
	switch {
	case strings.HasPrefix(text, "\xEF\xBB\xBF"):
		text = text[3:]
		encoding = "utf-8"
	case strings.HasPrefix(text, "\xFF\xFE"), strings.HasPrefix(text, "\xFE\xFF"):
		if len(data)%2 != 0 {
			return bad("truncated UTF-16 input")
		}
		little := data[0] == 0xFF
		units := make([]uint16, 0, len(data)/2)
		for i := 2; i < len(data); i += 2 {
			high, low := data[i], data[i+1]
			if little {
				high, low = low, high
			}
			units = append(units, uint16(high)<<8|uint16(low))
		}
		return string(utf16.Decode(units)), "utf-16", nil
	case encoding == "windows-1252":
		var out strings.Builder
		for _, b := range data {
			r := rune(b)
			if b >= 0x80 && b <= 0x9F {
				r = cp1252[b-0x80]
			}
			out.WriteRune(r)
		}
		return out.String(), "windows-1252", nil
	}
	if !utf8.ValidString(text) {
		return bad("input is not UTF-8; try --encoding windows-1252")
	}
	return text, "utf-8", nil
}

type options struct {
	delimiter  byte // 0 means detect
	encoding   string
	noHeader   bool
	require    []string
	skipLines  int
	null       *string
	keepRagged bool
	lenient    bool
}

type result struct {
	Protocol  int         `json:"protocol"`
	Delimiter string      `json:"delimiter"`
	Encoding  string      `json:"encoding"`
	Header    int         `json:"headerLine"`
	Preamble  [][]string  `json:"preamble"`
	Headers   []string    `json:"headers"`
	Keys      []string    `json:"keys"`
	Rows      [][]*string `json:"rows"`
	Lines     []int       `json:"lines"`
	Ragged    []int       `json:"raggedLines"`
}

func hasAll(fields, required []string) bool {
	for _, name := range required {
		if !slices.ContainsFunc(fields, func(f string) bool { return strings.TrimSpace(f) == name }) {
			return false
		}
	}
	return true
}

// findHeader returns the first record holding every required name, or the
// first non-blank record. With --require, the lines above the table are free
// form: a malformed one is taken as a single line of text, so that a stray
// quote there cannot swallow the header.
func findHeader(s *scanner, o options) (preamble [][]string, header []string, line int, err *failure) {
	preamble = [][]string{}
	for count := 0; !s.done() && count < headerSearchLimit; count++ {
		pos, at := s.pos, s.line
		fields, blank, problem := s.record(o.lenient && len(o.require) == 0)
		if problem != nil {
			if len(o.require) == 0 {
				return nil, nil, 0, problem
			}
			s.pos, s.line = pos, at
			preamble = append(preamble, []string{s.skipLine()})
			continue
		}
		if blank {
			continue
		}
		if hasAll(fields, o.require) {
			return preamble, fields, at, nil
		}
		preamble = append(preamble, fields)
	}
	if len(o.require) == 0 {
		return preamble, []string{}, 0, nil // empty input
	}
	return nil, nil, 0, &failure{Code: "header_not_found", Message: "no record contains: " + strings.Join(o.require, ", "), exit: 5}
}

func start(text string, delim byte, skipLines int) *scanner {
	s := &scanner{text: text, line: 1, delim: delim}
	for i := 0; i < skipLines && !s.done(); i++ {
		s.skipLine()
	}
	return s
}

// detect picks the delimiter that finds the required header, or else the one
// giving the most records as wide as the first one. Ties go to the comma.
func detect(text string, o options) byte {
	best, bestScore := byte(','), 0
	for _, delim := range []byte{',', ';', '\t', '|'} {
		s := start(text, delim, o.skipLines)
		if len(o.require) > 0 {
			if _, _, _, err := findHeader(s, o); err == nil {
				return delim
			}
			continue
		}
		width, score := 0, 0
		for count := 0; !s.done() && count < 50; {
			fields, blank, err := s.record(true)
			if err != nil {
				break
			}
			if blank {
				continue
			}
			count++
			if width == 0 {
				width = len(fields)
			}
			if width > 1 && len(fields) == width {
				score++
			}
		}
		if score > bestScore {
			best, bestScore = delim, score
		}
	}
	return best
}

func uniqueKeys(headers []string) []string {
	keys := make([]string, 0, len(headers))
	used := map[string]bool{}
	for i, header := range headers {
		base := strings.TrimSpace(header)
		if base == "" {
			base = fmt.Sprintf("column_%d", i+1)
		}
		key := base
		for n := 2; used[key]; n++ {
			key = fmt.Sprintf("%s_%d", base, n)
		}
		used[key] = true
		keys = append(keys, key)
	}
	return keys
}

func parse(data []byte, o options) (*result, *failure) {
	text, encoding, err := decode(data, o.encoding)
	if err != nil {
		return nil, err
	}
	delim := o.delimiter
	if delim == 0 {
		delim = detect(text, o)
	}
	s := start(text, delim, o.skipLines)
	out := &result{Protocol: 1, Delimiter: string(delim), Encoding: encoding,
		Preamble: [][]string{}, Headers: []string{}, Rows: [][]*string{}, Lines: []int{}, Ragged: []int{}}
	width := 0
	if !o.noHeader {
		if out.Preamble, out.Headers, out.Header, err = findHeader(s, o); err != nil {
			return nil, err
		}
		width = len(out.Headers)
	}
	for !s.done() {
		line := s.line
		fields, blank, err := s.record(o.lenient)
		if err != nil {
			return nil, err
		}
		// In a one column table an empty line is a legitimate empty value.
		if blank && width != 1 {
			continue
		}
		if width == 0 {
			width = len(fields)
		}
		if len(fields) != width {
			if !o.keepRagged {
				return nil, &failure{Code: "field_count", Line: line, exit: 4,
					Message: fmt.Sprintf("expected %d fields, found %d", width, len(fields))}
			}
			out.Ragged = append(out.Ragged, line)
		}
		row := make([]*string, max(len(fields), width))
		for i := range row {
			value := ""
			if i < len(fields) {
				value = fields[i]
			}
			if o.null == nil || value != *o.null {
				row[i] = &value
			}
		}
		out.Rows = append(out.Rows, row)
		out.Lines = append(out.Lines, line)
	}
	names := out.Headers
	if o.noHeader {
		names = make([]string, width) // keys become column_1, column_2...
	}
	out.Keys = uniqueKeys(names)
	return out, nil
}
