package qf

import (
	"bytes"
	"os"
	"sort"
	"strings"
	"testing"
)

// testdataPath resolves a path relative to the repo's testdata/ directory
// (this package lives at internal/qf, testdata lives at repo root).
func testdataPath(name string) string {
	return "../../testdata/" + name
}

func run(t *testing.T, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if err := Run(args, strings.NewReader(""), &out); err != nil {
		t.Fatalf("Run(%v) error: %v", args, err)
	}
	return out.String()
}

func runStdin(t *testing.T, stdin string, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if err := Run(args, strings.NewReader(stdin), &out); err != nil {
		t.Fatalf("Run(%v) error: %v", args, err)
	}
	return out.String()
}

func lines(s string) []string {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// --- Case 1: row range ---

func TestRowRange(t *testing.T) {
	out := run(t, "1-5", testdataPath("dataset.csv"))
	got := lines(out)
	if len(got) != 6 { // header + 5 rows
		t.Fatalf("expected 6 lines (header+5), got %d:\n%s", len(got), out)
	}
	for _, id := range []string{"101", "102", "103", "104", "105"} {
		if !strings.Contains(out, id) {
			t.Errorf("expected id %s in output:\n%s", id, out)
		}
	}
	for _, id := range []string{"201", "205", "310"} {
		if strings.Contains(out, id) {
			t.Errorf("did not expect id %s in output:\n%s", id, out)
		}
	}
}

func TestPositionalFieldExists(t *testing.T) {
	// A bare number must never be mistaken for a file path (regression:
	// "qf 1" used to fall through to open a file literally named "1"
	// instead of reading stdin, since digit strings match neither the
	// row-range nor the identifier/field-name patterns). It means "the Nth
	// column exists and is set" - positional counterpart to a bare field
	// name, since digit strings can't be identifiers.
	out := runStdin(t, "a\nb\nc\n", "1", "-o", "json")
	got := lines(out)
	if len(got) != 3 {
		t.Fatalf("expected all 3 lines (each has a 1st field, \"line\"), got %d:\n%s", len(got), out)
	}

	out = runStdin(t, "id,name\n1,carol\n2,\n", "2", "-o", "json")
	got = lines(out)
	if len(got) != 1 || !strings.Contains(got[0], `"id":1`) {
		t.Fatalf("expected only the row whose 2nd column (name) is set, got:\n%s", out)
	}

	out = runStdin(t, "id,name\n1,carol\n2,\n", "!2", "-o", "json")
	got = lines(out)
	if len(got) != 1 || !strings.Contains(got[0], `"id":2`) {
		t.Fatalf("expected only the row whose 2nd column (name) is empty, got:\n%s", out)
	}
}

func TestRowRangeStdin(t *testing.T) {
	data := readFixture(t, "dataset.csv")
	out := runStdin(t, data, "1-5")
	if !strings.Contains(out, "101") || strings.Contains(out, "201") {
		t.Errorf("stdin row-range mismatch:\n%s", out)
	}
}

// --- Case 2: field filter (grep-like) ---

func TestFieldFilterGreaterThan(t *testing.T) {
	out := run(t, "status_code>200", testdataPath("dataset.csv"))
	for _, id := range []string{"103", "105", "201", "250", "310"} {
		if !strings.Contains(out, id) {
			t.Errorf("expected id %s (status_code>200) in output:\n%s", id, out)
		}
	}
	for _, id := range []string{"101", "102", "104", "205", "280"} {
		if strings.Contains(out, id) {
			t.Errorf("did not expect id %s (status_code==200) in output:\n%s", id, out)
		}
	}
}

func TestFieldFilterConsistentAcrossFormats(t *testing.T) {
	want := run(t, "id>200", testdataPath("dataset.csv"))
	for _, file := range []string{"dataset.tsv", "dataset.jsonl", "dataset.tabular.txt", "dataset.logfmt.log"} {
		got := run(t, "id>200", testdataPath(file))
		if normalizeIDs(got) != normalizeIDs(want) {
			t.Errorf("%s: id>200 result differs.\ngot:\n%s\nwant same ids as csv:\n%s", file, got, want)
		}
	}
}

// normalizeIDs extracts the set of id values seen in tabular output, so we
// can compare across formats regardless of column order/widths (different
// formats surface fields in different first-appearance order).
func normalizeIDs(tabularOut string) string {
	rows := lines(tabularOut)
	if len(rows) == 0 {
		return ""
	}
	header := strings.Fields(rows[0])
	idCol := -1
	for i, h := range header {
		if h == "ID" {
			idCol = i
			break
		}
	}
	if idCol == -1 {
		return "NO_ID_COLUMN"
	}
	var ids []string
	for _, l := range rows[1:] {
		fields := strings.Fields(l)
		if idCol < len(fields) {
			ids = append(ids, fields[idCol])
		}
	}
	sort.Strings(ids)
	return strings.Join(ids, ",")
}

// --- Case 2b: bare field exists / !field missing-or-empty ---

func TestFieldExists(t *testing.T) {
	out := run(t, "email", "-o", "json", testdataPath("optional_fields.jsonl"))
	got := lines(out)
	if len(got) != 3 {
		t.Fatalf("expected 3 records (ids 1,4,6), got %d:\n%s", len(got), out)
	}
	for _, id := range []string{`"id":1`, `"id":4`, `"id":6`} {
		if !strings.Contains(out, id) {
			t.Errorf("expected %s in output:\n%s", id, out)
		}
	}
}

func TestFieldMissing(t *testing.T) {
	out := run(t, "!email", "-o", "json", testdataPath("optional_fields.jsonl"))
	got := lines(out)
	if len(got) != 3 {
		t.Fatalf("expected 3 records (ids 2,3,5), got %d:\n%s", len(got), out)
	}
	for _, id := range []string{`"id":2`, `"id":3`, `"id":5`} {
		if !strings.Contains(out, id) {
			t.Errorf("expected %s in output:\n%s", id, out)
		}
	}
}

func TestFieldExistsMissingPartitionCSV(t *testing.T) {
	exists := run(t, "email", "-o", "csv", testdataPath("optional_fields.csv"))
	missing := run(t, "!email", "-o", "csv", testdataPath("optional_fields.csv"))
	if !strings.Contains(exists, "\n1,") || !strings.Contains(exists, "\n3,") || strings.Contains(exists, "\n2,") {
		t.Errorf("email exists mismatch:\n%s", exists)
	}
	if !strings.Contains(missing, "\n2,") || strings.Contains(missing, "\n1,") {
		t.Errorf("!email mismatch:\n%s", missing)
	}
}

// --- Case 3/4: filter + projection + output format ---

func TestFilterProjectJSON(t *testing.T) {
	out := run(t, "id>200", "-f", "name,address", "-o", "json", testdataPath("dataset.csv"))
	got := lines(out)
	if len(got) != 5 {
		t.Fatalf("expected 5 records, got %d:\n%s", len(got), out)
	}
	if !strings.HasPrefix(got[0], `{"name":`) {
		t.Errorf("expected projected JSON with only name/address, got: %s", got[0])
	}
	if strings.Contains(out, "status_code") {
		t.Errorf("status_code should not appear in projected output:\n%s", out)
	}
	if !strings.Contains(out, "Frank Wu") || !strings.Contains(out, "Jack Ferro") {
		t.Errorf("expected Frank Wu and Jack Ferro in output:\n%s", out)
	}
}

// --- Case 6: unique ---

func TestUniqueByField(t *testing.T) {
	out := run(t, "-u", "level", "-o", "csv", testdataPath("dataset.csv"))
	got := lines(out)
	if len(got) != 4 { // header + info/warn/error
		t.Fatalf("expected header+3 rows, got %d:\n%s", len(got), out)
	}
	if !strings.Contains(out, "101,") { // first "info" row kept
		t.Errorf("expected first info row (id 101) kept:\n%s", out)
	}
}

// --- Case 7: aggregate ---

func TestAggregateCount(t *testing.T) {
	out := run(t, "-a", "status_code", testdataPath("dataset.csv"))
	if !strings.Contains(out, "STATUS_CODE") || !strings.Contains(out, "COUNT") {
		t.Fatalf("expected STATUS_CODE/COUNT header:\n%s", out)
	}
	if !strings.Contains(out, "200") {
		t.Fatalf("expected 200 in aggregate output:\n%s", out)
	}
	// 200 appears 5 times in the dataset.
	for _, l := range lines(out) {
		f := strings.Fields(l)
		if len(f) == 2 && f[0] == "200" && f[1] != "5" {
			t.Errorf("expected count 5 for status_code=200, got %s", f[1])
		}
	}
}

func TestAggregateLevel(t *testing.T) {
	out := run(t, "-a", "level", testdataPath("dataset.csv"))
	counts := map[string]string{}
	for _, l := range lines(out)[1:] {
		f := strings.Fields(l)
		if len(f) == 2 {
			counts[f[0]] = f[1]
		}
	}
	want := map[string]string{"info": "6", "warn": "2", "error": "2"}
	for k, v := range want {
		if counts[k] != v {
			t.Errorf("level=%s: got count %s, want %s (all: %v)", k, counts[k], v, counts)
		}
	}
}

func TestUniqueAndAggregateConflict(t *testing.T) {
	var out bytes.Buffer
	err := Run([]string{"-u", "-a", "level", testdataPath("dataset.csv")}, strings.NewReader(""), &out)
	if err == nil {
		t.Fatal("expected error combining -u and -a, got nil")
	}
}

// --- Case 8/9: Kibana-style field:value match ---

func TestFieldValueMatch(t *testing.T) {
	out := run(t, "path:/api", "-o", "json", testdataPath("logformats/api_requests.jsonl"))
	got := lines(out)
	if len(got) != 5 {
		t.Fatalf("expected 5 /api records, got %d:\n%s", len(got), out)
	}
	if strings.Contains(out, `"path":"/health"`) || strings.Contains(out, "favicon") {
		t.Errorf("non-/api paths leaked into output:\n%s", out)
	}
}

func TestFieldValueMatchAndComparisonCombined(t *testing.T) {
	out := run(t, "path:/api", "status_code>200", "-f", "method,path,status_code", "-o", "csv",
		testdataPath("logformats/api_requests.jsonl"))
	got := lines(out)
	if len(got) != 4 { // header + 3 rows (id 4,6,8)
		t.Fatalf("expected header+3 rows, got %d:\n%s", len(got), out)
	}
	for _, want := range []string{"201", "404", "403"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected status_code %s in output:\n%s", want, out)
		}
	}
}

// --- Case 11: raw text passthrough (no fields) ---

func TestFreeformTextRowRangeVerbatim(t *testing.T) {
	out := run(t, "1-3", testdataPath("freeform.log"))
	got := lines(out)
	if len(got) != 3 {
		t.Fatalf("expected 3 verbatim lines, got %d:\n%q", len(got), out)
	}
	if got[0] != "2026-08-21 09:00:01 server started on port 8080" {
		t.Errorf("expected first line verbatim (no header row consumed), got: %q", got[0])
	}
}

// --- format detection sanity across all fixtures ---

func TestDetectFormat(t *testing.T) {
	cases := map[string]string{
		"dataset.csv":                     "csv",
		"dataset.tsv":                     "tsv",
		"dataset.jsonl":                   "json",
		"dataset.tabular.txt":             "tabular",
		"dataset.logfmt.log":              "logfmt",
		"freeform.log":                    "text",
		"logformats/nginx_json.log":       "json",
		"logformats/docker_json.log":      "json",
		"logformats/app_structured.jsonl": "json",
		"logformats/api_requests.jsonl":   "json",
		"logformats/apache_common.log":    "text",
		"logformats/apache_combined.log":  "text",
	}
	for file, want := range cases {
		data := readFixture(t, file)
		got := DetectFormat(data)
		if got != want {
			t.Errorf("DetectFormat(%s) = %q, want %q", file, got, want)
		}
	}
}

// --- mid-stream format changes (per-line detection) ---

func TestMixedJSONAndTextStream(t *testing.T) {
	// Docker-style output: mostly JSON, occasional plain-text noise line
	// with no fields at all (e.g. entrypoint script chatter).
	stdin := `starting container entrypoint...
{"id":1,"level":"info","msg":"ready"}
{"id":2,"level":"error","msg":"boom"}
plain text noise line with no fields
{"id":3,"level":"info","msg":"ready"}
`
	out := runStdin(t, stdin, "level:error", "-o", "json")
	got := lines(out)
	if len(got) != 1 || !strings.Contains(got[0], `"id":2`) {
		t.Fatalf("expected exactly the level=error JSON record, got:\n%s", out)
	}
}

func TestMixedStreamRowRangeCountsEveryLine(t *testing.T) {
	// Row range operates on stream position regardless of per-line format.
	stdin := `plain text line one
{"id":1,"level":"info"}
plain text line three
`
	out := runStdin(t, stdin, "1-2", "-o", "json")
	got := lines(out)
	if len(got) != 2 {
		t.Fatalf("expected 2 records (json output, no header line), got %d:\n%s", len(got), out)
	}
	if !strings.Contains(got[0], "plain text line one") || !strings.Contains(got[1], `"id":1`) {
		t.Fatalf("unexpected records selected:\n%s", out)
	}
}

func TestHeaderOnlyInferredFromFirstLine(t *testing.T) {
	// Documents the known limitation: a lone CSV-shaped line with no
	// preceding header (e.g. piped from `grep pattern file.csv`) is
	// indistinguishable from a header by content alone, so it gets taken
	// as the header and no data record is produced. This is the safe
	// default (never silently misreads a header row as data), but it
	// means headerless CSV/TSV/tabular fragments need the header
	// preserved in the pipe, or -i with an explicit format.
	lone := `103,2026-08-21T09:00:10Z,Carol Diaz,"5 Pine Rd, Ogdenville",404,warn`
	out := runStdin(t, lone, "-o", "json")
	if strings.TrimSpace(out) != "" {
		t.Fatalf("expected the lone CSV-shaped line to be swallowed as a header (no data rows), got:\n%s", out)
	}
}

func readFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(testdataPath(name))
	if err != nil {
		t.Fatalf("reading fixture %s: %v", name, err)
	}
	return string(b)
}
