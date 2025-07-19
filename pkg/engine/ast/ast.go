package ast

import (
	"fmt"
	"strings"
)

// ASTNode is the interface for all AST nodes.
type ASTNode interface {
	Children() []ASTNode
	NodeType() string
	ToSQL() string // Converts the AST node back to its SQL representation.
}

// StatementNode is the root node for a SQL statement.
type StatementNode struct {
	Statement ASTNode
}

func (n *StatementNode) Children() []ASTNode {
	if n.Statement != nil {
		return []ASTNode{n.Statement}
	}
	return nil
}
func (n *StatementNode) NodeType() string { return "Statement" }
func (n *StatementNode) ToSQL() string {
	if n.Statement != nil {
		return n.Statement.ToSQL()
	}
	return ""
}

// SelectNode represents a SELECT statement.
type SelectNode struct {
	Projections []ASTNode
	From        *ASTNode
	Where       ASTNode // can be nil
}

func (n *SelectNode) Children() []ASTNode {
	children := make([]ASTNode, 0, len(n.Projections)+1)
	children = append(children, n.Projections...)
	if n.From != nil {
		children = append(children, *n.From)
	}
	if n.Where != nil {
		children = append(children, n.Where)
	}
	return children
}
func (n *SelectNode) NodeType() string { return "Select" }
func (n *SelectNode) ToSQL() string {
	projections := make([]string, len(n.Projections))
	for i, p := range n.Projections {
		projections[i] = p.ToSQL()
	}
	sql := fmt.Sprintf("SELECT %s FROM %s", strings.Join(projections, ", "), (*n.From).ToSQL())
	if n.Where != nil {
		sql += fmt.Sprintf(" WHERE %s", n.Where.ToSQL())
	}
	return sql
}

// TableNode represents a table reference.
type TableNode struct {
	Name  string
	Alias string
}

func (n *TableNode) Children() []ASTNode { return nil }
func (n *TableNode) NodeType() string    { return "Table" }
func (n *TableNode) ToSQL() string {
	if n.Alias != "" {
		return fmt.Sprintf("%s AS %s", n.Name, n.Alias)
	}
	return n.Name
}

// ColumnNode represents a column or expression.
type ColumnNode struct {
	Table string
	Name  string
}

func (n *ColumnNode) Children() []ASTNode { return nil }
func (n *ColumnNode) NodeType() string    { return "Column" }
func (n *ColumnNode) ToSQL() string {
	if n.Table != "" {
		return fmt.Sprintf("%s.%s", n.Table, n.Name)
	}
	return n.Name
}

// LiteralNode represents a literal value (e.g., number, string).
type LiteralNode struct {
	Value interface{}
}

func (n *LiteralNode) Children() []ASTNode { return nil }
func (n *LiteralNode) NodeType() string    { return "Literal" }
func (n *LiteralNode) ToSQL() string {
	switch v := n.Value.(type) {
	case string:
		return fmt.Sprintf("'%s'", v)
	default:
		return fmt.Sprintf("%v", v)
	}
}

// ComparisonNode represents a comparison operation (e.g., col = 1).
type ComparisonNode struct {
	Left     ASTNode
	Operator ComparisonOp
	Right    ASTNode
}

func (n *ComparisonNode) Children() []ASTNode {
	return []ASTNode{n.Left, n.Right}
}
func (n *ComparisonNode) NodeType() string { return "Comparison" }
func (n *ComparisonNode) ToSQL() string {
	return fmt.Sprintf("%s %s %s", n.Left.ToSQL(), n.Operator, n.Right.ToSQL())
}

// LogicalNode represents a logical operation (AND, OR).
type LogicalNode struct {
	Operator LogicalOp
	Left     ASTNode
	Right    ASTNode
}

func (n *LogicalNode) Children() []ASTNode {
	return []ASTNode{n.Left, n.Right}
}
func (n *LogicalNode) NodeType() string { return "Logical" }
func (n *LogicalNode) ToSQL() string {
	return fmt.Sprintf("(%s %s %s)", n.Left.ToSQL(), n.Operator, n.Right.ToSQL())
}

// JoinNode represents a JOIN operation in a SQL query.
type JoinNode struct {
	Left      *TableNode // Left table in the JOIN
	Right     *TableNode // Right table in the JOIN
	Condition ASTNode    // Join condition (e.g., col1 = col2)
	JoinType  JoinType   // Type of JOIN (INNER, LEFT, RIGHT, FULL)
}

func (n *JoinNode) Children() []ASTNode {
	children := []ASTNode{n.Left, n.Right}
	if n.Condition != nil {
		children = append(children, n.Condition)
	}
	return children
}
func (n *JoinNode) NodeType() string { return "Join" }
func (n *JoinNode) ToSQL() string {
	sql := fmt.Sprintf("%s %s JOIN %s ON %s", n.Left.ToSQL(), n.JoinType, n.Right.ToSQL(), n.Condition.ToSQL())
	return sql
}

// JoinType defines supported JOIN types.
type JoinType string

const (
	InnerJoin JoinType = "INNER"
	LeftJoin  JoinType = "LEFT"
	RightJoin JoinType = "RIGHT"
	FullJoin  JoinType = "FULL"
)

// ComparisonOp defines supported comparison operators.
type ComparisonOp string

const (
	EqOp  ComparisonOp = "="
	NeqOp ComparisonOp = "!="
	LtOp  ComparisonOp = "<"
	LteOp ComparisonOp = "<="
	GtOp  ComparisonOp = ">"
	GteOp ComparisonOp = ">="
)

// LogicalOp defines supported logical operators.
type LogicalOp string

const (
	AndOp LogicalOp = "AND"
	OrOp  LogicalOp = "OR"
)
