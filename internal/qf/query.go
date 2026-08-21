package qf

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Condition is a single filter test, e.g. "status_code>200", "path:/api",
// "email" (exists), "!email" (missing/empty), "5" (5th column exists,
// positional since a bare number can't be a field name).
type Condition struct {
	Field string
	Op    string // ">=" "<=" "!=" ":" ">" "<" "=" "exists" "missing"
	Value string
	Index int // 1-based positional field reference; used when Field == ""
}

// Query is the parsed form of a qf command line.
type Query struct {
	RowStart, RowEnd int // 1-indexed inclusive; RowStart==0 means unset
	Conditions       []Condition
	ProjectFields    []string
	OutputFormat     string
	InputFormat      string
	SortField        string
	UniqueFields     []string
	UniqueAll        bool
	AggregateField   string
	FilePath         string
}

var identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
var fieldListRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(,[A-Za-z_][A-Za-z0-9_]*)*$`)
var rowRangeRe = regexp.MustCompile(`^(\d+)-(\d+)$`)
var positionalRe = regexp.MustCompile(`^\d+$`)

// conditionOps is checked in order: longer/more-specific operators first
// so ">=" isn't mistaken for ">", and "=" (which is a substring of all the
// others) is tried last.
var conditionOps = []string{">=", "<=", "!=", ":", ">", "<", "="}

func ParseArgs(args []string) (*Query, error) {
	q := &Query{}
	i := 0
	for i < len(args) {
		a := args[i]
		switch a {
		case "-f":
			v, next, err := flagValue(args, i)
			if err != nil {
				return nil, err
			}
			q.ProjectFields = strings.Split(v, ",")
			i = next
			continue
		case "-o":
			v, next, err := flagValue(args, i)
			if err != nil {
				return nil, err
			}
			q.OutputFormat = v
			i = next
			continue
		case "-i":
			v, next, err := flagValue(args, i)
			if err != nil {
				return nil, err
			}
			q.InputFormat = v
			i = next
			continue
		case "-s":
			v, next, err := flagValue(args, i)
			if err != nil {
				return nil, err
			}
			q.SortField = v
			i = next
			continue
		case "-a":
			v, next, err := flagValue(args, i)
			if err != nil {
				return nil, err
			}
			q.AggregateField = v
			i = next
			continue
		case "-u":
			i++
			if i < len(args) && fieldListRe.MatchString(args[i]) {
				q.UniqueFields = strings.Split(args[i], ",")
				i++
			} else {
				q.UniqueAll = true
			}
			continue
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			return nil, fmt.Errorf("unknown flag %q", a)
		}
		if m := rowRangeRe.FindStringSubmatch(a); m != nil {
			q.RowStart, _ = strconv.Atoi(m[1])
			q.RowEnd, _ = strconv.Atoi(m[2])
			i++
			continue
		}
		if positionalRe.MatchString(a) {
			// A bare number ("1", "42") is never a valid field name
			// (identifiers can't start with a digit) or file path we'd
			// want to guess at, so it always means "the Nth column exists
			// and has a value" - positional counterpart to the bare-field
			// exists check below, since digit strings can't be identifiers.
			idx, _ := strconv.Atoi(a)
			q.Conditions = append(q.Conditions, Condition{Op: "exists", Index: idx})
			i++
			continue
		}
		if strings.HasPrefix(a, "!") {
			field := a[1:]
			if positionalRe.MatchString(field) {
				idx, _ := strconv.Atoi(field)
				q.Conditions = append(q.Conditions, Condition{Op: "missing", Index: idx})
				i++
				continue
			}
			if !identRe.MatchString(field) {
				return nil, fmt.Errorf("invalid field %q", field)
			}
			q.Conditions = append(q.Conditions, Condition{Field: field, Op: "missing"})
			i++
			continue
		}
		if cond, ok := parseCondition(a); ok {
			q.Conditions = append(q.Conditions, cond)
			i++
			continue
		}
		if identRe.MatchString(a) {
			q.Conditions = append(q.Conditions, Condition{Field: a, Op: "exists"})
			i++
			continue
		}
		if q.FilePath != "" {
			return nil, fmt.Errorf("multiple file paths not supported: %q and %q", q.FilePath, a)
		}
		q.FilePath = a
		i++
	}
	return q, nil
}

func flagValue(args []string, i int) (string, int, error) {
	if i+1 >= len(args) {
		return "", 0, fmt.Errorf("%s requires a value", args[i])
	}
	return args[i+1], i + 2, nil
}

func parseCondition(a string) (Condition, bool) {
	for _, op := range conditionOps {
		idx := strings.Index(a, op)
		if idx <= 0 {
			continue
		}
		field := a[:idx]
		if !identRe.MatchString(field) {
			continue
		}
		value := a[idx+len(op):]
		return Condition{Field: field, Op: op, Value: value}, true
	}
	return Condition{}, false
}
