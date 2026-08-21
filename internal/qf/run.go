package qf

import (
	"errors"
	"fmt"
	"io"
	"os"
)

// Run parses args (a qf command line, without argv[0]), reads input from
// file (a path in args) or stdin, and writes the query result to stdout.
func Run(args []string, stdin io.Reader, stdout io.Writer) error {
	q, err := ParseArgs(args)
	if err != nil {
		return err
	}
	if q.AggregateField != "" && (q.UniqueAll || len(q.UniqueFields) > 0) {
		return errors.New("cannot combine -u and -a")
	}

	var input io.Reader = stdin
	if q.FilePath != "" {
		f, err := os.Open(q.FilePath)
		if err != nil {
			return err
		}
		defer f.Close()
		input = f
	}

	var records []*Record
	if q.InputFormat != "" {
		// Explicit format: skip per-line classification entirely, the
		// cheapest possible path since the caller already told us the shape.
		data, err := io.ReadAll(input)
		if err != nil {
			return err
		}
		records, err = ParseInput(data, q.InputFormat)
		if err != nil {
			return err
		}
	} else {
		// No declared format: stream line by line, classifying each line
		// independently so the format can change mid-stream (e.g. input
		// piped together from multiple upstream tools). See ParseStream.
		var err error
		records, err = ParseStream(input)
		if err != nil {
			return err
		}
	}

	if q.RowStart > 0 {
		start, end := q.RowStart-1, q.RowEnd
		if start > len(records) {
			start = len(records)
		}
		if end > len(records) {
			end = len(records)
		}
		if end < start {
			end = start
		}
		records = records[start:end]
	}

	if len(q.Conditions) > 0 {
		filtered := records[:0:0]
		for _, r := range records {
			match := true
			for _, c := range q.Conditions {
				if !matchCondition(r, c) {
					match = false
					break
				}
			}
			if match {
				filtered = append(filtered, r)
			}
		}
		records = filtered
	}

	switch {
	case q.AggregateField != "":
		records = aggregate(records, q.AggregateField)
	case q.UniqueAll || len(q.UniqueFields) > 0:
		records = unique(records, q.UniqueFields, q.UniqueAll)
	}

	if q.SortField != "" {
		sortRecords(records, q.SortField)
	}

	fields := q.ProjectFields
	if len(fields) == 0 {
		if q.AggregateField != "" {
			fields = []string{q.AggregateField, "count"}
		} else {
			fields = outputFields(records)
		}
	} else {
		resolvePositionalFields(fields, outputFields(records))
	}

	outFormat := q.OutputFormat
	if outFormat == "" {
		outFormat = "tabular"
	}
	switch outFormat {
	case "tabular":
		return writeTabular(stdout, records, fields)
	case "json":
		return writeJSON(stdout, records, fields)
	case "csv":
		return writeDelimited(stdout, records, fields, ',')
	case "tsv":
		return writeDelimited(stdout, records, fields, '\t')
	default:
		return fmt.Errorf("unknown output format %q", outFormat)
	}
}
