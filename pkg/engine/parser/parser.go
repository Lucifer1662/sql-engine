package parser

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"sql/pkg/engine/ast" // Updated import path
)

// Parser interface parses SQL queries into AST nodes.
type Parser interface {
	Parse(query string) (ast.ASTNode, error)
}

type simpleParser struct{}

func New() Parser {
	return &simpleParser{}
}

func (p *simpleParser) Parse(query string) (ast.ASTNode, error) {
	query = strings.TrimSpace(query)
	query = strings.TrimSuffix(query, ";")
	lower := strings.ToLower(query)
	if !strings.HasPrefix(lower, "select ") {
		return nil, errors.New("only SELECT statements are supported")
	}

	// Updated regex to handle JOIN clauses in the FROM section
	re := regexp.MustCompile(`(?i)^select\s+(.*?)\s+from\s+(.+?)(?:\s+where\s+(.+))?$`)
	matches := re.FindStringSubmatch(query)
	if len(matches) < 3 {
		return nil, fmt.Errorf("failed to parse SELECT statement: matched components: %v", matches)
	}

	// Parse projections
	projStr := matches[1]
	projFields := strings.Split(projStr, ",")
	projections := make([]ast.ASTNode, 0, len(projFields))
	for _, f := range projFields {
		col := strings.TrimSpace(f)
		parts := strings.Split(col, ".")
		if len(parts) == 2 {
			projections = append(projections, &ast.ColumnNode{Table: parts[0], Name: parts[1]})
		} else {
			projections = append(projections, &ast.ColumnNode{Name: col})
		}
	}

	// Parse FROM with optional JOIN
	from, err := parseFromWithJoin(matches[2])
	if err != nil {
		return nil, fmt.Errorf("failed to parse FROM/JOIN: %w, matched components: %v", err, matches)
	}

	// Parse WHERE (if present)
	var where ast.ASTNode
	if len(matches) > 3 && matches[3] != "" {
		whereStr := matches[3]
		node, err := parseWhere(whereStr)
		if err != nil {
			return nil, fmt.Errorf("failed to parse WHERE: %w, matched components: %v", err, matches)
		}
		where = node
	}

	selectNode := &ast.SelectNode{
		Projections: projections,
		From:        &from,
		Where:       where,
	}
	return &ast.StatementNode{Statement: selectNode}, nil
}

func slicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func parseComparisonExpr(expr string) (ast.ASTNode, error) {
	expr = strings.TrimSpace(expr)

	// Split by AND/OR (left-to-right, no precedence)
	tokens := splitLogical(expr)
	if len(tokens) == 1 {

		for {
			sub_tokens := splitLogical(tokens[0])
			if len(sub_tokens) > 1 || slicesEqual(sub_tokens, tokens) {
				tokens = sub_tokens
				break
			}
			tokens = sub_tokens
		}

		if len(tokens) == 1 {
			return parseComparison(tokens[0])
		}
	}

	var node ast.ASTNode
	for i := 0; i < len(tokens); i += 2 {
		// Parse the left-hand side or nested expression
		comp, err := parseComparisonExpr(tokens[i])
		if err != nil {
			return nil, err
		}
		if node == nil {
			node = comp
		} else {
			// Parse the logical operator
			op := strings.ToUpper(strings.TrimSpace(tokens[i-1]))
			node = &ast.LogicalNode{
				Operator: ast.LogicalOp(op),
				Left:     node,
				Right:    comp,
			}
		}
	}
	return node, nil
}

func parseWhere(where string) (ast.ASTNode, error) {
	where = strings.TrimSpace(where)
	return parseComparisonExpr(where)
}

func parseFromWithJoin(fromClause string) (ast.ASTNode, error) {
	// Regex to match JOIN clauses
	re := regexp.MustCompile(`(?i)([^\s]+)(?:\s+AS\s+([^\s]+))?(?:\s+(INNER|LEFT|RIGHT|FULL)?\s+JOIN\s+([^\s]+)(?:\s+AS\s+([^\s]+))?\s+ON\s+(.+))?`)
	matches := re.FindStringSubmatch(fromClause)
	if len(matches) < 2 {
		return nil, fmt.Errorf("invalid FROM/JOIN clause: matched components: %v", matches)
	}

	// Parse the left table
	left := &ast.TableNode{Name: matches[1]}
	if matches[2] != "" {
		left.Alias = matches[2]
	}

	// If no JOIN, return the single table
	if matches[3] == "" {
		return left, nil
	}

	// Parse the right table
	right := &ast.TableNode{Name: matches[4]}
	if matches[5] != "" {
		right.Alias = matches[5]
	}

	// Parse the join condition using parseComparisonExpr
	condition, err := parseComparisonExpr(matches[6])
	if err != nil {
		return nil, fmt.Errorf("invalid JOIN condition: %w, matched components: %v", err, matches)
	}

	// Determine the join type
	joinType := ast.JoinType(strings.ToUpper(matches[3]))

	// Return a JoinNode
	return &ast.JoinNode{
		Left:      left,
		Right:     right,
		Condition: condition,
		JoinType:  joinType,
	}, nil
}

// splitLogical splits a WHERE clause into comparisons and logical operators.
func splitLogical(where string) []string {
	var tokens []string
	var currentToken strings.Builder
	var openParens int

	for i := 0; i < len(where); i++ {
		char := where[i]

		// Track parentheses
		if char == '(' {
			openParens++
		} else if char == ')' {
			openParens--
		}

		// Check for logical operators outside parentheses
		if openParens == 0 && (strings.HasPrefix(where[i:], "AND") || strings.HasPrefix(where[i:], "OR")) {
			// Add the current token to the tokens list
			tokens = append(tokens, strings.TrimSpace(currentToken.String()))
			currentToken.Reset()

			// Add the logical operator to the tokens list
			if strings.HasPrefix(where[i:], "AND") {
				tokens = append(tokens, "AND")
				i += 2 // Skip "AND"
			} else if strings.HasPrefix(where[i:], "OR") {
				tokens = append(tokens, "OR")
				i += 1 // Skip "OR"
			}
			continue
		}

		// Append the current character to the current token
		currentToken.WriteByte(char)
	}

	// Add the last token to the tokens list
	if currentToken.Len() > 0 {
		finalToken := strings.TrimSpace(currentToken.String())
		// Remove surrounding parentheses if they exist
		if strings.HasPrefix(finalToken, "(") && strings.HasSuffix(finalToken, ")") {
			finalToken = finalToken[1 : len(finalToken)-1]
		}

		tokens = append(tokens, finalToken)
	}

	return tokens
}

// parses a simple comparison: col = value, col > value, etc.
func parseComparison(expr string) (ast.ASTNode, error) {

	// Updated regex to handle qualified column names and comparisons
	re := regexp.MustCompile(`^\s*([a-zA-Z_][\w\.]*)\s*(=|!=|<>|<=|>=|<|>)\s*([a-zA-Z_][\w\.]*|'[^']*'|[0-9\.]+)\s*$`)
	m := re.FindStringSubmatch(expr)
	if len(m) != 4 {
		return nil, fmt.Errorf("invalid comparison: %s", expr)
	}

	left := m[1]
	op := m[2]
	right := m[3]

	// Parse the left operand
	leftParts := strings.Split(left, ".")
	var leftNode ast.ASTNode
	if len(leftParts) == 2 {
		leftNode = &ast.ColumnNode{Table: leftParts[0], Name: leftParts[1]}
	} else {
		leftNode = &ast.ColumnNode{Name: leftParts[0]}
	}

	// Parse the right operand
	var rightNode ast.ASTNode
	if strings.HasPrefix(right, "'") && strings.HasSuffix(right, "'") {
		// Literal string
		rightNode = &ast.LiteralNode{Value: right[1 : len(right)-1]}
	} else if strings.Contains(right, ".") {
		// Qualified column name
		rightParts := strings.Split(right, ".")
		if len(rightParts) == 2 {
			rightNode = &ast.ColumnNode{Table: rightParts[0], Name: rightParts[1]}
		} else {
			rightNode = &ast.ColumnNode{Name: rightParts[0]}
		}
	} else {
		// Literal number or unqualified column
		rightNode = &ast.LiteralNode{Value: right}
	}

	// Determine the comparison operator
	var opType ast.ComparisonOp
	switch op {
	case "=":
		opType = ast.EqOp
	case "!=":
		opType = ast.NeqOp
	case "<>":
		opType = ast.NeqOp
	case "<":
		opType = ast.LtOp
	case "<=":
		opType = ast.LteOp
	case ">":
		opType = ast.GtOp
	case ">=":
		opType = ast.GteOp
	default:
		return nil, fmt.Errorf("unsupported operator: %s", op)
	}

	// Return the comparison node
	return &ast.ComparisonNode{
		Left:     leftNode,
		Operator: opType,
		Right:    rightNode,
	}, nil
}
