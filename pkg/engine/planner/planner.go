package planner

import (
	"fmt"
	"sql/pkg/engine/ast"     // Updated import path
	"sql/pkg/engine/storage" // Updated import path
	
	"github.com/apache/arrow/go/v13/arrow"
)

// Planner interface for planning queries.
type Planner interface {
	Plan(ast ast.ASTNode) (QueryPlan, error)
}

type simplePlanner struct{}

// New creates a new instance of the Planner.
func New() Planner {
	return &simplePlanner{}
}

func (p *simplePlanner) Plan(node ast.ASTNode) (QueryPlan, error) {
	switch n := node.(type) {
	case *ast.StatementNode:
		return p.Plan(n.Statement)
	case *ast.SelectNode:
		return p.planSelect(n)
	default:
		return nil, fmt.Errorf("unsupported AST node type: %s", node.NodeType())
	}
}

func (p *simplePlanner) planSelect(node *ast.SelectNode) (QueryPlan, error) {
	// Start with a ScanPlan or JoinPlan for the FROM clause
	var fromPlan QueryPlan
	fromPlan, err := p.planFromNode(*node.From)
	if err != nil {
		return nil, fmt.Errorf("failed to plan FROM clause: %w", err)
	}

	// Apply WHERE clause as a FilterPlan
	var filterPlan QueryPlan
	if node.Where != nil {
		filterExpr, err := p.convertToFilterExpr(node.Where)
		if err != nil {
			return nil, fmt.Errorf("failed to convert WHERE clause: %w", err)
		}
		filterPlan = &FilterPlan{
			Input:  fromPlan,
			Filter: filterExpr,
		}
	} else {
		filterPlan = fromPlan
	}

	// Apply projections as a ProjectPlan
	projectionColumns := make([]string, len(node.Projections))
	for i, proj := range node.Projections {
		if colNode, ok := proj.(*ast.ColumnNode); ok {
			projectionColumns[i] = colNode.Name
		} else {
			return nil, fmt.Errorf("unsupported projection type: %s", proj.NodeType())
		}
	}
	projectPlan := &ProjectPlan{
		Input:   filterPlan,
		Columns: projectionColumns,
	}

	return projectPlan, nil
}

func (p *simplePlanner) planFromNode(node ast.ASTNode) (QueryPlan, error) {
	switch n := node.(type) {
	case *ast.TableNode:
		return &ScanPlan{
			Table:   n.Name,
			Columns: nil, // Initially, no column filtering
		}, nil
	case *ast.JoinNode:
		leftPlan, err := p.planFromNode(n.Left)
		if err != nil {
			return nil, fmt.Errorf("failed to plan left side of JOIN: %w", err)
		}
		rightPlan, err := p.planFromNode(n.Right)
		if err != nil {
			return nil, fmt.Errorf("failed to plan right side of JOIN: %w", err)
		}
		joinCondition, err := p.convertToFilterExpr(n.Condition)
		if err != nil {
			return nil, fmt.Errorf("failed to convert JOIN condition: %w", err)
		}
		return &JoinPlan{
			Left:      leftPlan,
			Right:     rightPlan,
			Condition: joinCondition,
			JoinType:  n.JoinType,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported FROM node type: %s", node.NodeType())
	}
}

func (p *simplePlanner) convertToFilterExpr(node ast.ASTNode) (storage.FilterExpr, error) {
	switch n := node.(type) {
	case *ast.ComparisonNode:
		leftExpr, err := p.convertToFilterExpr(n.Left)
		if err != nil {
			return nil, err
		}
		rightExpr, err := p.convertToFilterExpr(n.Right)
		if err != nil {
			return nil, err
		}
		return &storage.BinaryExpr{
			Left:  leftExpr,
			Right: rightExpr,
			Op:    storage.ComparisonOp(n.Operator),
		}, nil
	case *ast.LogicalNode:
		leftExpr, err := p.convertToFilterExpr(n.Left)
		if err != nil {
			return nil, err
		}
		rightExpr, err := p.convertToFilterExpr(n.Right)
		if err != nil {
			return nil, err
		}
		switch n.Operator {
		case ast.AndOp:
			return &storage.BinaryExpr{Left: leftExpr, Right: rightExpr, Op: storage.OpAnd}, nil
		case ast.OrOp:
			return &storage.BinaryExpr{Left: leftExpr, Right: rightExpr, Op: storage.OpOr}, nil
		default:
			return nil, fmt.Errorf("unsupported logical operator: %s", n.Operator)
		}
	case *ast.ColumnNode:
		return &storage.ColumnExpr{
			Name: n.Name,
		}, nil
	case *ast.LiteralNode:
		return &storage.LiteralExpr{
			Value: n.Value,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported filter node type: %s", node.NodeType())
	}
}

// QueryPlan represents the root of a query execution plan tree.
type QueryPlan interface {
	Execute(storage storage.Storage) (ResultSet, error)
	Children() []QueryPlan
	NodeType() string
}

// ScanPlan reads data from a table, optionally selecting specific columns.
type ScanPlan struct {
	Table   string
	Columns []string
}

func (p *ScanPlan) Children() []QueryPlan { return nil }
func (p *ScanPlan) NodeType() string      { return "Scan" }

func (p *ScanPlan) Execute(storage storage.Storage) (ResultSet, error) {
	table, err := storage.ReadTable(p.Table)
	if err != nil {
		return nil, fmt.Errorf("failed to execute ScanPlan: %w", err)
	}
	
	// Create result set with collected rows
	var rows []RowData
	err = table.ReadRows(p.Columns, nil, func(row storage.Row) error {
		// Copy row data to avoid issues with Arrow record lifecycle
		rowData := make(map[string]interface{})
		schema := table.Schema()
		for i := 0; i < int(schema.NumFields()); i++ {
			fieldName := schema.Field(i).Name
			rowData[fieldName] = row.GetColumnValue(fieldName)
		}
		rows = append(rows, RowData{Data: rowData})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to read rows: %w", err)
	}
	
	return &TableResultSet{rows: rows, schema: table.Schema()}, nil
}

// FilterPlan applies a filter expression to the input plan.
type FilterPlan struct {
	Input  QueryPlan
	Filter storage.FilterExpr
}

func (p *FilterPlan) Children() []QueryPlan { return []QueryPlan{p.Input} }
func (p *FilterPlan) NodeType() string      { return "Filter" }

func (p *FilterPlan) Execute(storage storage.Storage) (ResultSet, error) {
	// For now, we'll apply filtering directly to the storage table
	// In a more sophisticated implementation, we'd apply filtering to the input result
	if scanPlan, ok := p.Input.(*ScanPlan); ok {
		table, err := storage.ReadTable(scanPlan.Table)
		if err != nil {
			return nil, fmt.Errorf("failed to read table: %w", err)
		}
		
		var filteredRows []RowData
		err = table.ReadRows(scanPlan.Columns, p.Filter, func(row storage.Row) error {
			// Copy row data to avoid issues with Arrow record lifecycle
			rowData := make(map[string]interface{})
			schema := table.Schema()
			for i := 0; i < int(schema.NumFields()); i++ {
				fieldName := schema.Field(i).Name
				rowData[fieldName] = row.GetColumnValue(fieldName)
			}
			filteredRows = append(filteredRows, RowData{Data: rowData})
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("failed to read filtered rows: %w", err)
		}
		
		return &TableResultSet{rows: filteredRows, schema: table.Schema()}, nil
	}
	
	return nil, fmt.Errorf("FilterPlan currently only supports ScanPlan input")
}

// ProjectPlan selects a subset of columns from the input plan.
type ProjectPlan struct {
	Input   QueryPlan
	Columns []string
}

func (p *ProjectPlan) Children() []QueryPlan { return []QueryPlan{p.Input} }
func (p *ProjectPlan) NodeType() string      { return "Project" }

func (p *ProjectPlan) Execute(storage storage.Storage) (ResultSet, error) {
	// Execute the input plan to get the result set
	inputResult, err := p.Input.Execute(storage)
	if err != nil {
		return nil, fmt.Errorf("failed to execute input plan: %w", err)
	}

	// Project the specified columns from the result set
	var projectedRows []RowData
	for _, row := range inputResult.(*TableResultSet).rows {
		projectedData := make(map[string]interface{})
		for _, col := range p.Columns {
			if val, exists := row.Data[col]; exists {
				projectedData[col] = val
			}
		}
		projectedRows = append(projectedRows, RowData{Data: projectedData})
	}

	return &TableResultSet{rows: projectedRows, schema: inputResult.Schema()}, nil
}

// JoinPlan combines rows from two input plans.
type JoinPlan struct {
	Left      QueryPlan
	Right     QueryPlan
	Condition storage.FilterExpr
	JoinType  ast.JoinType
}

func (p *JoinPlan) Children() []QueryPlan { return []QueryPlan{p.Left, p.Right} }
func (p *JoinPlan) NodeType() string      { return "Join" }

func (p *JoinPlan) Execute(storage storage.Storage) (ResultSet, error) {
	// Execute the left and right input plans to get their result sets
	leftResult, err := p.Left.Execute(storage)
	if err != nil {
		return nil, fmt.Errorf("failed to execute left input plan: %w", err)
	}

	rightResult, err := p.Right.Execute(storage)
	if err != nil {
		return nil, fmt.Errorf("failed to execute right input plan: %w", err)
	}

	// Simple nested loop join implementation
	var joinedRows []RowData
	leftRows := leftResult.(*TableResultSet).rows
	rightRows := rightResult.(*TableResultSet).rows
	
	for _, leftRow := range leftRows {
		for _, rightRow := range rightRows {
			// Create combined row for condition evaluation
			combinedData := make(map[string]interface{})
			for k, v := range leftRow.Data {
				combinedData[k] = v
			}
			for k, v := range rightRow.Data {
				combinedData[k] = v
			}
			
			// Create a mock row for condition evaluation
			// Note: This is a simplified approach - a real implementation would need
			// a more sophisticated way to evaluate conditions on joined data
			combinedRow := RowData{Data: combinedData}
			
			// For now, we'll skip condition evaluation and just do a cross join
			// TODO: Implement proper join condition evaluation
			joinedRows = append(joinedRows, combinedRow)
		}
	}

	// TODO: Create proper combined schema
	return &TableResultSet{rows: joinedRows, schema: leftResult.Schema()}, nil
}

// RowData represents a single row of data
type RowData struct {
	Data map[string]interface{}
}

// ResultSet represents the output of executing a query plan node.
type ResultSet interface {
	NumRows() int
	Schema() *arrow.Schema
	Close() error
}

// TableResultSet represents the result of executing a query plan node.
type TableResultSet struct {
	rows   []RowData
	schema *arrow.Schema
}

func (r *TableResultSet) NumRows() int {
	return len(r.rows)
}

func (r *TableResultSet) Schema() *arrow.Schema {
	return r.schema
}

func (r *TableResultSet) Close() error {
	// No resources to clean up for in-memory row data
	return nil
}
