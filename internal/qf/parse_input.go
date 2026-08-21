package qf

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// classifyLine cheaply guesses a single line's format from its content -
// one linear scan, no regexp, no allocation beyond the returned string.
// Order matters: logfmt is checked before csv because a logfmt line's
// quoted values may themselves contain commas.
func classifyLine(line string) string {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return ""
	}
	switch trimmed[0] {
	case '{', '[':
		return "json"
	}
	switch {
	case strings.IndexByte(line, '\t') >= 0:
		return "tsv"
	case hasLogfmtHint(line):
		return "logfmt"
	case strings.IndexByte(line, ',') >= 0:
		return "csv"
	case hasInteriorSpaceRun(line):
		return "tabular"
	default:
		return "text"
	}
}

// hasLogfmtHint reports whether line contains an identifier=value token
// (e.g. "status_code=200"), the signature of logfmt-style text.
func hasLogfmtHint(line string) bool {
	n := len(line)
	for i := 0; i < n; i++ {
		if !isIdentStart(line[i]) {
			continue
		}
		j := i + 1
		for j < n && isIdentPart(line[j]) {
			j++
		}
		if j < n && line[j] == '=' && j+1 < n && line[j+1] != ' ' {
			return true
		}
		i = j - 1 // resume scan right after the identifier
	}
	return false
}

func isIdentStart(c byte) bool {
	return c == '_' || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
}

func isIdentPart(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9')
}

// hasInteriorSpaceRun reports whether line contains a run of 2+ spaces
// with non-space characters on both sides - the signature of a
// whitespace-aligned tabular column boundary.
func hasInteriorSpaceRun(line string) bool {
	n := len(line)
	i := 0
	for i < n {
		if line[i] != ' ' {
			i++
			continue
		}
		j := i
		for j < n && line[j] == ' ' {
			j++
		}
		if j-i >= 2 && i > 0 && j < n {
			return true
		}
		i = j
	}
	return false
}

// DetectFormat guesses a whole input's format from its first non-blank
// line. Used by the -i-less bulk path (ParseInput) and by callers that
// already have the full buffer in hand.
func DetectFormat(data string) string {
	trimmed := strings.TrimSpace(data)
	if trimmed == "" {
		return "text"
	}
	firstLine := trimmed
	if idx := strings.IndexByte(trimmed, '\n'); idx >= 0 {
		firstLine = trimmed[:idx]
	}
	if k := classifyLine(firstLine); k != "" {
		return k
	}
	return "text"
}

// ParseInput parses data in the given format into an ordered list of
// records. format must already be resolved (see DetectFormat) - "auto" is
// not accepted here.
func ParseInput(data []byte, format string) ([]*Record, error) {
	switch format {
	case "json":
		return parseJSONLines(data)
	case "csv":
		return parseDelimited(data, ',')
	case "tsv":
		return parseDelimited(data, '\t')
	case "logfmt":
		return parseLogfmt(data), nil
	case "tabular":
		return parseTabular(data)
	case "text":
		return parseText(data), nil
	default:
		return nil, fmt.Errorf("unknown input format %q", format)
	}
}

func parseJSONLines(data []byte) ([]*Record, error) {
	var records []*Record
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		rec, err := parseJSONObject(line)
		if err != nil {
			return nil, err
		}
		records = append(records, rec)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return records, nil
}

func parseJSONObject(line []byte) (*Record, error) {
	dec := json.NewDecoder(bytes.NewReader(line))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return nil, fmt.Errorf("expected JSON object, got %v", tok)
	}
	rec := NewRecord()
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := keyTok.(string)
		var val interface{}
		if err := dec.Decode(&val); err != nil {
			return nil, err
		}
		rec.Set(key, jsonValueToString(val))
	}
	return rec, nil
}

func jsonValueToString(v interface{}) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case float64:
		if t == math.Trunc(t) && !math.IsInf(t, 0) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		b, _ := json.Marshal(t)
		return string(b)
	}
}

func parseDelimited(data []byte, delim rune) ([]*Record, error) {
	r := csv.NewReader(bytes.NewReader(data))
	r.Comma = delim
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	header := rows[0]
	records := make([]*Record, 0, len(rows)-1)
	for _, row := range rows[1:] {
		rec := NewRecord()
		for i, h := range header {
			val := ""
			if i < len(row) {
				val = row[i]
			}
			rec.Set(h, val)
		}
		records = append(records, rec)
	}
	return records, nil
}

func parseLogfmt(data []byte) []*Record {
	var records []*Record
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		records = append(records, parseLogfmtLine(line))
	}
	return records
}

func parseLogfmtLine(line string) *Record {
	rec := NewRecord()
	i, n := 0, len(line)
	for i < n {
		for i < n && line[i] == ' ' {
			i++
		}
		if i >= n {
			break
		}
		start := i
		for i < n && line[i] != '=' && line[i] != ' ' {
			i++
		}
		key := line[start:i]
		if key == "" {
			i++
			continue
		}
		if i < n && line[i] == '=' {
			i++
			if i < n && line[i] == '"' {
				i++
				vstart := i
				for i < n && line[i] != '"' {
					i++
				}
				rec.Set(key, line[vstart:i])
				if i < n {
					i++
				}
			} else {
				vstart := i
				for i < n && line[i] != ' ' {
					i++
				}
				rec.Set(key, line[vstart:i])
			}
		} else {
			rec.Set(key, "")
		}
	}
	return rec
}

// tabularHeader is a whitespace-aligned table's column layout: names, plus
// the byte offset each column starts at in the header line. Tools like
// `docker ps`, `ps aux`, `kubectl get` pad every row (including the header)
// to fixed column widths sized to the widest value in that column, so a
// column's start offset is stable across every row - even rows where that
// column happens to be empty. Splitting by position (see splitTabularRow)
// therefore survives empty columns that would throw off a naive
// count-the-space-runs split (e.g. docker ps rows with no PORTS mapped).
type tabularHeader struct {
	names  []string
	starts []int
}

// parseTabularHeader finds each header word's start offset. A run of 2+
// spaces separates columns; a single space keeps words in the same column
// name (e.g. "CONTAINER ID").
func parseTabularHeader(line string) tabularHeader {
	var h tabularHeader
	n := len(line)
	i := 0
	for i < n {
		for i < n && line[i] == ' ' {
			i++
		}
		if i >= n {
			break
		}
		start := i
		for i < n && line[i] != ' ' {
			i++
		}
		for i < n {
			j := i
			for j < n && line[j] == ' ' {
				j++
			}
			if j-i == 1 && j < n {
				i = j
				for i < n && line[i] != ' ' {
					i++
				}
				continue
			}
			break
		}
		h.names = append(h.names, line[start:i])
		h.starts = append(h.starts, start)
	}
	return h
}

// fitsTabularHeader reports whether line's content plausibly aligns with
// h's column boundaries: for each column after the first, either the line
// ends before that column starts (trailing columns legitimately empty), or
// the character right before it is a space (the previous column properly
// terminated there rather than bleeding across the boundary).
func fitsTabularHeader(line string, h tabularHeader) bool {
	if len(h.starts) == 0 {
		return false
	}
	for i := 1; i < len(h.starts); i++ {
		b := h.starts[i]
		if b-1 >= len(line) {
			continue
		}
		if line[b-1] != ' ' {
			return false
		}
	}
	return true
}

// splitTabularRow extracts one value per column of h from line, by
// position rather than by counting whitespace runs - see tabularHeader.
func splitTabularRow(line string, h tabularHeader) []string {
	fields := make([]string, len(h.starts))
	for i, start := range h.starts {
		if start >= len(line) {
			continue
		}
		end := len(line)
		if i+1 < len(h.starts) && h.starts[i+1] < end {
			end = h.starts[i+1]
		}
		fields[i] = strings.TrimSpace(line[start:end])
	}
	return fields
}

func parseTabular(data []byte) ([]*Record, error) {
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) == "" {
		return nil, nil
	}
	h := parseTabularHeader(lines[0])
	records := make([]*Record, 0, len(lines)-1)
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "" {
			continue
		}
		records = append(records, recordFromFields(h.names, splitTabularRow(line, h)))
	}
	return records, nil
}

// parseText treats every line as an opaque, unstructured record with a
// single "line" field - no header, no field extraction. Used for raw log
// formats qf can't parse on its own (see testdata/CASES.md).
func parseText(data []byte) []*Record {
	var records []*Record
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	for _, line := range lines {
		records = append(records, textRecord(line))
	}
	return records
}

func textRecord(line string) *Record {
	rec := NewRecord()
	rec.Set("line", line)
	return rec
}

func recordFromFields(header, values []string) *Record {
	rec := NewRecord()
	for i, h := range header {
		val := ""
		if i < len(values) {
			val = values[i]
		}
		rec.Set(h, val)
	}
	return rec
}

// splitCSVLine parses a single CSV/TSV line into fields, respecting quotes.
func splitCSVLine(line string, delim rune) ([]string, error) {
	r := csv.NewReader(strings.NewReader(line))
	r.Comma = delim
	return r.Read()
}

// ParseStream reads r line by line, classifying and parsing each line
// independently (see classifyLine) so format can change anywhere in the
// stream - the common case is piping self-describing formats (JSON,
// logfmt, plain text) together, e.g. from grep/other filters upstream.
// Detection is O(line length) per line, no regexp, no whole-buffer read.
//
// CSV/TSV/tabular are the exception: a lone delimited-looking line can't
// be told apart from "this is the header" vs. "this is a data row" by
// content alone. To stay safe and cheap, a header for those kinds is only
// ever inferred from the very first line of the stream (the normal file
// convention) and remembered as (headerKind, header) below; any later
// line is checked against that active header FIRST (so e.g. a tabular
// row whose free-text column happens to contain a comma isn't
// mis-classified as CSV) before falling back to per-line classification.
// If you're piping in a headerless fragment (e.g. `grep ... file.csv |
// qf ...`), keep the header in the pipe (`(head -1 file.csv; grep ...
// file.csv) | qf ...`) or use -i with an explicit format.
func ParseStream(r io.Reader) ([]*Record, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var records []*Record
	var headerKind string // "" | "csv" | "tsv" | "tabular"
	var header []string
	var tabHeader tabularHeader // populated when headerKind == "tabular"
	firstLine := true

	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		isFirst := firstLine
		firstLine = false

		if trimmed[0] == '{' || trimmed[0] == '[' {
			rec, err := parseJSONObject([]byte(trimmed))
			if err != nil {
				return nil, err
			}
			records = append(records, rec)
			continue
		}

		if headerKind != "" {
			if fields, ok := fitsHeader(line, headerKind, header, tabHeader); ok {
				records = append(records, recordFromFields(header, fields))
				continue
			}
		}

		if headerKind == "" && isFirst {
			switch classifyLine(line) {
			case "tsv":
				if fields, err := splitCSVLine(line, '\t'); err == nil {
					headerKind, header = "tsv", fields
					continue
				}
			case "csv":
				if fields, err := splitCSVLine(line, ','); err == nil {
					headerKind, header = "csv", fields
					continue
				}
			case "tabular":
				tabHeader = parseTabularHeader(line)
				headerKind, header = "tabular", tabHeader.names
				continue
			case "logfmt":
				records = append(records, parseLogfmtLine(line))
				continue
			default:
				records = append(records, textRecord(line))
				continue
			}
		}

		if hasLogfmtHint(line) {
			records = append(records, parseLogfmtLine(line))
		} else {
			records = append(records, textRecord(line))
		}
	}
	return records, scanner.Err()
}

// fitsHeader reports whether line matches the given header kind, and if so
// returns its parsed field values.
func fitsHeader(line, kind string, header []string, tabHeader tabularHeader) ([]string, bool) {
	switch kind {
	case "csv":
		fields, err := splitCSVLine(line, ',')
		return fields, err == nil && len(fields) == len(header)
	case "tsv":
		fields, err := splitCSVLine(line, '\t')
		return fields, err == nil && len(fields) == len(header)
	case "tabular":
		if !fitsTabularHeader(line, tabHeader) {
			return nil, false
		}
		return splitTabularRow(line, tabHeader), true
	}
	return nil, false
}
