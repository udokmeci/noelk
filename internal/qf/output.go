package qf

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// outputFields returns the fields to print when -f wasn't given: the union
// of every record's fields, in order of first appearance.
func outputFields(records []*Record) []string {
	seen := map[string]bool{}
	var fields []string
	for _, r := range records {
		for _, f := range r.Fields {
			if !seen[f] {
				seen[f] = true
				fields = append(fields, f)
			}
		}
	}
	return fields
}

// resolvePositionalFields rewrites any purely-numeric entry in fields (from
// "-f 1,3") in place to the matching name from allFields, e.g. "-f 1" on a
// record with fields [id name email] becomes "-f id". Digit strings can
// never be real field names (see positionalRe), so this is unambiguous -
// same reasoning as the bare-number positional exists condition.
func resolvePositionalFields(fields, allFields []string) {
	for i, f := range fields {
		if !positionalRe.MatchString(f) {
			continue
		}
		idx, _ := strconv.Atoi(f)
		if idx >= 1 && idx <= len(allFields) {
			fields[i] = allFields[idx-1]
		}
	}
}

func writeTabular(w io.Writer, records []*Record, fields []string) error {
	if len(fields) == 1 && fields[0] == "line" {
		for _, r := range records {
			fmt.Fprintln(w, r.Values["line"])
		}
		return nil
	}
	headers := make([]string, len(fields))
	widths := make([]int, len(fields))
	for i, f := range fields {
		headers[i] = strings.ToUpper(f)
		widths[i] = len(headers[i])
	}
	for _, r := range records {
		for i, f := range fields {
			if v := r.Values[f]; len(v) > widths[i] {
				widths[i] = len(v)
			}
		}
	}
	writeRow := func(cells []string) {
		var sb strings.Builder
		for i, c := range cells {
			sb.WriteString(c)
			if i < len(cells)-1 {
				sb.WriteString(strings.Repeat(" ", widths[i]-len(c)+2))
			}
		}
		fmt.Fprintln(w, sb.String())
	}
	writeRow(headers)
	for _, r := range records {
		cells := make([]string, len(fields))
		for i, f := range fields {
			cells[i] = r.Values[f]
		}
		writeRow(cells)
	}
	return nil
}

var numericRe = regexp.MustCompile(`^-?\d+(\.\d+)?$`)

func writeJSON(w io.Writer, records []*Record, fields []string) error {
	for _, r := range records {
		var sb strings.Builder
		sb.WriteByte('{')
		for i, f := range fields {
			if i > 0 {
				sb.WriteByte(',')
			}
			kb, _ := json.Marshal(f)
			sb.Write(kb)
			sb.WriteByte(':')
			sb.WriteString(jsonValueLiteral(r.Values[f]))
		}
		sb.WriteByte('}')
		if _, err := fmt.Fprintln(w, sb.String()); err != nil {
			return err
		}
	}
	return nil
}

func jsonValueLiteral(v string) string {
	if v == "" {
		return `""`
	}
	if numericRe.MatchString(v) {
		return v
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func writeDelimited(w io.Writer, records []*Record, fields []string, delim rune) error {
	cw := csv.NewWriter(w)
	cw.Comma = delim
	if err := cw.Write(fields); err != nil {
		return err
	}
	for _, r := range records {
		row := make([]string, len(fields))
		for i, f := range fields {
			row[i] = r.Values[f]
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func aggregate(records []*Record, field string) []*Record {
	var order []string
	counts := map[string]int{}
	for _, r := range records {
		v := r.Values[field]
		if _, ok := counts[v]; !ok {
			order = append(order, v)
		}
		counts[v]++
	}
	out := make([]*Record, 0, len(order))
	for _, v := range order {
		rec := NewRecord()
		rec.Set(field, v)
		rec.Set("count", strconv.Itoa(counts[v]))
		out = append(out, rec)
	}
	return out
}

func unique(records []*Record, fields []string, all bool) []*Record {
	seen := map[string]bool{}
	var out []*Record
	for _, r := range records {
		var key string
		if all {
			var parts []string
			for _, f := range r.Fields {
				parts = append(parts, f+"="+r.Values[f])
			}
			key = strings.Join(parts, "\x1f")
		} else {
			var parts []string
			for _, f := range fields {
				parts = append(parts, r.Values[f])
			}
			key = strings.Join(parts, "\x1f")
		}
		if !seen[key] {
			seen[key] = true
			out = append(out, r)
		}
	}
	return out
}

func sortRecords(records []*Record, field string) {
	sort.SliceStable(records, func(i, j int) bool {
		vi, vj := records[i].Values[field], records[j].Values[field]
		fi, ei := strconv.ParseFloat(vi, 64)
		fj, ej := strconv.ParseFloat(vj, 64)
		if ei == nil && ej == nil {
			return fi < fj
		}
		return vi < vj
	})
}
