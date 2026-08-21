package qf

// Record is an ordered set of field/value pairs. Field order is preserved
// in insertion order so tabular/CSV/TSV/JSON output matches input column
// order.
type Record struct {
	Fields []string
	Values map[string]string
}

func NewRecord() *Record {
	return &Record{Values: map[string]string{}}
}

func (r *Record) Set(field, value string) {
	if _, ok := r.Values[field]; !ok {
		r.Fields = append(r.Fields, field)
	}
	r.Values[field] = value
}

func (r *Record) Has(field string) bool {
	v, ok := r.Values[field]
	return ok && v != ""
}
