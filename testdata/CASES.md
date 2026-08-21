# qf test cases

Working spec + worked examples for `qf`, derived from conversation. Grammar
below is what the test fixtures in this directory assume; revise here first
if the real grammar diverges once `qf` is implemented.

## I/O model

`qf` is a Unix filter: reads from **stdin**, writes to **stdout**. The file
path shown throughout this doc (`qf status_code>200 dataset.csv`) is just a
convenience for the last argument — everything below works identically as:

```
cat dataset.csv | qf status_code>200
cat log/** | qf status=500
```

Since stdin has no filename/extension to infer format from, `qf` auto-detects
input format from content (first line starts with `{`/`[` → JSON; header
row + delimiter sniffing → CSV/TSV; otherwise logfmt/tabular/plain-text
heuristics). `-i json|csv|tsv|tabular|logfmt` overrides auto-detection when
it's ambiguous or wrong, symmetric to the `-o` output-format flag.

## Grammar summary

- `qf <row-range> file`  — e.g. `1-5` (two numbers joined by `-`). Positional
  line/record window, 1-indexed, inclusive. Header row (CSV/TSV/tabular) is
  not counted as row 1.
- `qf <N> file` — a **single bare number** (e.g. `qf 5`) is not a row
  selector — it's the positional counterpart to the bare-field exists check
  below: keeps records where the **Nth column** (1-indexed, by field
  position) exists and has a value. `qf !5` is the complement (missing or
  empty). This exists because a pure digit string can never be a field name
  (identifiers can't start with a digit), so `qf` needs some way to express
  "exists" positionally instead of by name — e.g. against logfmt/tabular
  input piped through something that strips the header.
- `qf <field><op><value> file` — e.g. `status_code>200`, `id>200`. Behaves like
  `grep`: streams through the input and drops any line/record that doesn't
  match. Ops: `>` `<` `>=` `<=` `=` `!=`. `field` must be a name that already
  exists on the record (JSON key, CSV/TSV/tabular header, or logfmt key).
- `qf <field>:<value> file` — Kibana-style field match (KQL-like): keeps
  lines/records where `field` contains/equals `value`, drops the rest. Same
  grep-like semantics as the comparison operators above, just a match
  instead of `>`/`<`/`=`. e.g. `path:/api` keeps records whose `path` field
  contains `/api`. `field` must already exist as a named field on the
  record — same requirement as the comparison filters. `qf` does not parse
  raw unstructured text itself; a format with no native fields (Apache CLF,
  syslog) has to be normalized to structured JSON first (see "Well-known log
  formats" below) before field or `field:value` filters apply to it.
- `qf <field> file` — bare field name, no operator: keeps records where
  `field` exists **and** has a value (non-empty string, not null). Drops
  records where the field is absent, `null`, or `""`.
- `qf !<field> file` — negation of the above: keeps records where `field` is
  either missing entirely or present-but-empty (`null`/`""`). Complementary
  to the bare-field case — together they partition every record.
- `-f field1,field2` — re-creates each output line/record with only the
  listed fields, in that order. Combines with a filter expression, e.g.
  `qf id>200 -f name,address file`.
- `-o json|tsv|csv` — output format. **Default output is tabular** (aligned
  columns, human-readable) regardless of input format; pass `-o` to get
  machine-readable JSON/TSV/CSV instead.
- `-s field` — sort output by `field`, ascending.
- `-u [field1,field2]` — unique/dedupe rows. No args = dedupe whole
  line/record. With args = dedupe by that field-combination, keep first
  occurrence.
- `-a field` — aggregate: count occurrences per distinct value of `field`
  (like `sort | uniq -c` grouped by field). Output: `field, count` pairs.

## Canonical dataset

Same 10 logical records, same field names (`id, timestamp, name, address,
status_code, level`), expressed in every structured format so the same
queries are comparable side by side:

| file | format |
|---|---|
| `dataset.csv` | CSV, header row |
| `dataset.tsv` | TSV, header row |
| `dataset.jsonl` | JSON Lines, one object per line |
| `dataset.tabular.txt` | whitespace-aligned table, header row, last column may contain spaces |
| `dataset.logfmt.log` | logfmt (`key=value` pairs) — structured, but text, no header |
| `optional_fields.jsonl` | JSON Lines, same field sometimes missing/null/empty | 
| `optional_fields.csv` | CSV, same field sometimes empty (CSV can't represent "missing key") |

Rows (id, status_code):
`101/200, 102/200, 103/404, 104/200, 105/500, 201/301, 205/200, 250/403, 280/200, 310/502`

Unstructured (no native field names — need `:s` grok extraction or plain
line-range/grep):

| file | format |
|---|---|
| `freeform.log` | free-form prose log lines, no fields at all |

## Worked cases (structured formats)

Run against `dataset.csv`, `dataset.tsv`, `dataset.jsonl`,
`dataset.tabular.txt`, `dataset.logfmt.log` — same result set on all five,
only serialization differs.

### 1. Row range
```
qf 1-5 dataset.csv
cat dataset.csv | qf 1-5          # equivalent, stdin form
```
→ records id 101, 102, 103, 104, 105 (first 5 data rows), tabular output.

### 2. Field filter (grep-like)
```
qf status_code>200 dataset.csv
```
→ keeps only non-passing-through 200: id 103 (404), 105 (500), 201 (301),
250 (403), 310 (502). Rows with status_code == 200 (101,102,104,205,280) are
dropped, same as `grep` dropping non-matching lines.

```
qf id>200 dataset.csv
```
→ keeps id 201, 205, 250, 280, 310.

### 2b. Field exists / has value

Run against `optional_fields.jsonl` (id/name always present; `email` is
present+non-empty on 1, 4, 6; empty string on 2; `null` on 5; the key is
missing entirely on 3):

```
qf email optional_fields.jsonl
```
→ keeps id 1, 4, 6 (email present and non-empty). Drops 2 (`""`), 3
(missing key), 5 (`null`).

```
qf !email optional_fields.jsonl
```
→ the complement: keeps id 2, 3, 5. Drops 1, 4, 6.

On `optional_fields.csv` (id 2 has an empty `email` column, every row has
all 3 columns since CSV can't omit a column mid-row — there's no way to
represent "key missing" in CSV/TSV, only "empty"):
```
qf email optional_fields.csv    → keeps id 1, 3
qf !email optional_fields.csv   → keeps id 2
```

### 3. Filter + field projection
```
qf id>200 -f name,address dataset.csv
```
→ same 5 rows as above, but each line re-created with only `name` and
`address`:
```
NAME        ADDRESS
Frank Wu    46 Maple Dr, Springfield
Grace Kim   19 Willow Way, Shelbyville
Hank Osei   64 Spruce St, Ogdenville
Ivy Novak   31 Aspen Ln, Capital City
Jack Ferro  8 Poplar Pl, North Haverbrook
```
(tabular by default; add `-o json` / `-o csv` / `-o tsv` for machine output)

### 4. Explicit output format
```
qf id>200 -f name,address -o json dataset.tsv
```
→ same 5 records, e.g.
```json
{"name":"Frank Wu","address":"46 Maple Dr, Springfield"}
{"name":"Grace Kim","address":"19 Willow Way, Shelbyville"}
...
```
Input format (tsv) and output format (json) are independent — `qf` reads any
supported input and writes any supported output.

### 5. Sort
```
qf -s id dataset.jsonl
```
→ all 10 records, ascending by `id` (already sorted in this fixture, but
proves stability against out-of-order input — see logfmt file, which is in
timestamp order that happens to match id order too; a shuffled fixture
should be added once `qf` exists to prove sort actually reorders).

### 6. Unique
```
qf -u level dataset.csv
```
→ one row per distinct `level` (info, warn, error), first occurrence kept:
id 101 (info), 103 (warn), 105 (error).

### 7. Aggregate / count
```
qf -a status_code dataset.csv
```
→ counts per distinct status_code:
```
STATUS_CODE  COUNT
200          5
404          1
500          1
301          1
403          1
502          1
```

```
qf -a level dataset.csv
```
→
```
LEVEL  COUNT
info   6
warn   2
error  2
```

## Worked cases (tabular-specific)

`dataset.tabular.txt` has no comma/tab delimiter — columns are
whitespace-aligned, and the last column (`ADDRESS`) is free text that itself
contains spaces/commas. Parsing must split on the first N-1 whitespace runs
and treat the remainder of the line as the last field (same trick `ps aux`
uses for its `COMMAND` column). All 7 cases above apply unchanged once that
split is done.

## Worked cases (Kibana-style `field:value` match)

Run against `logformats/api_requests.jsonl` (structured JSON, has a `path`
field — a typical REST API access log).

### 8. Field match
```
qf path:/api logformats/api_requests.jsonl
```
→ keeps records whose `path` contains `/api`, drops the rest: id 1, 2, 4, 6,
8 (`/api/orders`, `/api/users/42`, `/api/orders`, `/api/orders/99`,
`/api/users/7`). Drops id 3 (`/health`), 5 (`/static/logo.png`), 7
(`/favicon.ico`).

### 9. Field match combined with a comparison filter + projection
```
qf path:/api status_code>200 -f method,path,status_code logformats/api_requests.jsonl
```
→ both conditions apply (AND): only `/api` paths with status_code>200:
```
METHOD  PATH             STATUS_CODE
POST    /api/orders      201
GET     /api/orders/99   404
DELETE  /api/users/7     403
```
(exact multi-condition AND/OR syntax is one of the open questions below —
this fixture assumes space-separated conditions AND together, mirroring how
`1-5` and `status_code>200` would combine.)

### 10. Field match on a differently-shaped structured log
```
qf request:GET -f remote_addr,status logformats/nginx_json.log
```
→ same `field:value` mechanism against the nginx JSON access log's
`request` field (contains, so it matches the `GET ...` requests and skips
the one `POST /checkout` line):
```
REMOTE_ADDR  STATUS
10.0.0.101   200
10.0.0.102   200
10.0.0.103   404
10.0.0.104   200
10.0.0.201   301
10.0.0.205   200
10.0.0.250   403
10.0.0.280   200
10.0.0.310   502
```

### 11. Plain line range on free-form text (no fields at all)
```
qf 1-3 freeform.log
```
→ first 3 lines verbatim, no field parsing attempted (nothing to extract a
grok pattern from without a known format):
```
2026-08-21 09:00:01 server started on port 8080
2026-08-21 09:00:05 accepted connection from 10.0.0.12
2026-08-21 09:00:10 warning: slow query took 2.3s
```

## Well-known log formats included

| file | format | queryable by `qf` directly? |
|---|---|---|
| `logformats/apache_common.log` | Apache/NCSA Common Log Format | no — normalize first |
| `logformats/apache_combined.log` | Apache/Nginx Combined Log Format | no — normalize first |
| `logformats/syslog_rfc3164.log` | BSD syslog (RFC 3164) | no — normalize first |
| `logformats/syslog_rfc5424.log` | Syslog (RFC 5424, structured) | no — normalize first |
| `logformats/nginx_json.log` | Nginx JSON access log | yes — native JSON keys |
| `logformats/docker_json.log` | Docker `json-file` log driver | yes — native JSON keys |
| `logformats/app_structured.jsonl` | generic structured app log (zap/bunyan-style) | yes — native JSON keys |
| `logformats/api_requests.jsonl` | generic REST API access log | yes — native JSON keys |

`qf` only ever reads structured input (JSON/CSV/TSV/tabular-with-header/
logfmt) — it has no built-in grok/pattern engine. The JSON-native formats
work directly: `qf status>200 logformats/nginx_json.log`, same as the
CSV/JSON dataset cases above. The plain-text formats (Apache CLF/Combined,
syslog) have no native fields, so they must be normalized to JSON first —
that's what the Logstash filters below are for.

## Matching Logstash filters (normalize raw text → JSON for `qf`)

`testdata/logstash/*.conf` — standard grok filters for the plain-text
formats above (`%{COMMONAPACHELOG}`, `%{COMBINEDAPACHELOG}`,
`%{SYSLOGLINE}`, `%{SYSLOG5424LINE}`, `kv` for logfmt, `json` for the
JSON-native ones, mostly as pass-through/reference). Pipe the raw log
through Logstash (or any other grok-capable preprocessor) with the matching
`.conf`, emit JSON, then hand that to `qf` — the intended workflow for
formats `qf` can't parse on its own.

## Open questions (not yet resolved, flagged for follow-up)

- `-s` descending sort syntax unspecified (`-s -id`? separate `-r` flag?).
- `-u` combined with `-a` in the same invocation — undefined.
- Whether `-f` on JSON output nests unknown/extra fields or drops them
  silently.
- Multiple filter conditions in one invocation (case 9: `path:/api
  status_code>200`) — assumed AND, unconfirmed. No OR syntax defined yet.
- `field:value` match semantics: substring/contains (assumed here, case 8/10)
  vs. exact match vs. Kibana's real KQL behavior (analyzed match on text
  fields, exact on keyword fields).
- stdin format auto-detection heuristics are unspecified beyond "JSON if it
  starts with `{`/`[`" — CSV vs TSV vs tabular vs logfmt sniffing rules
  (and what happens when a single header/delimiter line is ambiguous, e.g.
  a tabular file whose only column happens to contain a comma) still need
  a concrete algorithm, or we just require `-i` whenever it's not JSON.
- whether `qf` accepts multiple trailing file args (like `grep file1 file2`)
  or only ever a single file-or-stdin.
