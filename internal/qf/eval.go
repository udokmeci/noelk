package qf

import (
	"strconv"
	"strings"
)

// matchCondition reports whether rec satisfies cond. A comparison against a
// field the record doesn't have always fails (except "missing").
func matchCondition(rec *Record, cond Condition) bool {
	if cond.Index > 0 {
		if cond.Index > len(rec.Fields) {
			return cond.Op == "missing"
		}
		val := rec.Values[rec.Fields[cond.Index-1]]
		if cond.Op == "exists" {
			return val != ""
		}
		return val == "" // "missing"
	}
	val, ok := rec.Values[cond.Field]
	switch cond.Op {
	case "exists":
		return ok && val != ""
	case "missing":
		return !ok || val == ""
	case ":":
		return ok && strings.Contains(val, cond.Value)
	}
	if !ok {
		return false
	}
	return evalOp(cond.Op, val, cond.Value)
}

func evalOp(op, val, target string) bool {
	switch op {
	case "=":
		return val == target || numericEqual(val, target)
	case "!=":
		return !(val == target || numericEqual(val, target))
	case ">", ">=", "<", "<=":
		af, aerr := strconv.ParseFloat(val, 64)
		bf, berr := strconv.ParseFloat(target, 64)
		if aerr == nil && berr == nil {
			switch op {
			case ">":
				return af > bf
			case ">=":
				return af >= bf
			case "<":
				return af < bf
			case "<=":
				return af <= bf
			}
		}
		switch op {
		case ">":
			return val > target
		case ">=":
			return val >= target
		case "<":
			return val < target
		case "<=":
			return val <= target
		}
	}
	return false
}

func numericEqual(a, b string) bool {
	af, aerr := strconv.ParseFloat(a, 64)
	bf, berr := strconv.ParseFloat(b, 64)
	return aerr == nil && berr == nil && af == bf
}
