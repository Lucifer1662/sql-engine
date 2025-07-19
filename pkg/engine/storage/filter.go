package storage

import (
	"fmt"
)

// FilterExpr is an abstract representation of a filter condition.
type FilterExpr interface {
	Evaluate(row *Row) interface{}
}

// BinaryExpr is a composite filter expression.
type BinaryExpr struct {
	Left, Right FilterExpr
	Op          ComparisonOp
}

func (e *BinaryExpr) Evaluate(row *Row) interface{} {
	left := e.Left.Evaluate(row)
	right := e.Right.Evaluate(row)

	switch e.Op {
	case OpEq:
		return left == right
	case OpNeq:
		return left != right
	case OpLt, OpLte, OpGt, OpGte:
		switch leftTyped := left.(type) {
		case int32:
			if rightTyped, ok := right.(int32); ok {
				switch e.Op {
				case OpLt:
					return leftTyped < rightTyped
				case OpLte:
					return leftTyped <= rightTyped
				case OpGt:
					return leftTyped > rightTyped
				case OpGte:
					return leftTyped >= rightTyped
				}
			}
		case float64:
			if rightTyped, ok := right.(float64); ok {
				switch e.Op {
				case OpLt:
					return leftTyped < rightTyped
				case OpLte:
					return leftTyped <= rightTyped
				case OpGt:
					return leftTyped > rightTyped
				case OpGte:
					return leftTyped >= rightTyped
				}
			}
		default:
			panic(fmt.Sprintf("unsupported comparison types: %T and %T", left, right))
		}
	case OpAnd, OpOr:
		leftBool, leftOk := left.(bool)
		rightBool, rightOk := right.(bool)
		if leftOk && rightOk {
			switch e.Op {
			case OpAnd:
				return leftBool && rightBool
			case OpOr:
				return leftBool || rightBool
			}
		}
		panic(fmt.Sprintf("unsupported logical operation types: %T and %T", left, right))
	default:
		panic(fmt.Sprintf("unsupported operator: %s", e.Op))
	}
	return false
}

type LiteralExpr struct {
	Value interface{}
}

func (e *LiteralExpr) Evaluate(row *Row) interface{} {
	return e.Value
}

type ColumnExpr struct {
	Name string
}

func (e *ColumnExpr) Evaluate(row *Row) interface{} {
	return row.GetColumnValue(e.Name)
}

type ComparisonOp string

const (
	OpEq  ComparisonOp = "="
	OpNeq ComparisonOp = "!="
	OpLt  ComparisonOp = "<"
	OpLte ComparisonOp = "<="
	OpGt  ComparisonOp = ">"
	OpGte ComparisonOp = ">="
	OpAnd ComparisonOp = "AND"
	OpOr  ComparisonOp = "OR"
)
