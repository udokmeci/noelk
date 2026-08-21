# data-query

CLI toolkit for analyzing logs and data files (JSON, CSV, TSV, logfmt,
whitespace-aligned tabular, and plain text) — fast, dependency-free triage
without needing a full ELK stack.

## Tools

- **`qf`** — JSON Log Filterer & Transformer. Kibana-style field filtering
  and log transformation for structured logs, from the CLI. Reads stdin (or
  a trailing file path), writes stdout, like `grep`/`jq` combined.
- **`qs`** — JSON Stats Aggregator (planned). Field-level stats aggregated
  by time interval and field value across large log files, condensed to a
  single-page summary for human/LLM triage.

See [`testdata/CASES.md`](testdata/CASES.md) for the full `qf` grammar and
worked examples.

## Install

Download a prebuilt binary from the
[latest release](../../releases/latest), or build from source:

```
go install ./cmd/qf
```

## Usage

```
cat log/*.jsonl | qf status_code>=500
grep -h status_code testdata/*.log | qf level:error -f timestamp,message
qf id>200 -f name,address -o json dataset.csv
```

## Development

```
go build ./...
go test ./...
```
