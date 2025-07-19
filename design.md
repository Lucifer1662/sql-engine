# SQL Engine Design

## Overview

This document outlines the architecture for a SQL engine with the following major components:

1. **Parser**: Converts SQL text into an abstract syntax tree (AST).
2. **Syntax Tree (AST)**: Represents the structure of the SQL query.
3. **Query Planner**: Transforms the AST into a query plan (logical/physical).
4. **Execution Engine**: Executes the query plan.
5. **Storage Layer**: Manages data storage and retrieval, using Apache Arrow as the internal data representation.

---

## Component Breakdown

### 1. Parser

- **Responsibility**: Parse SQL statements into an AST.
- **Input**: SQL query string.
- **Output**: AST representing the query structure.

**Interface:**
```go
type Parser interface {
    Parse(query string) (ASTNode, error)
}
```

### 2. Abstract Syntax Tree (AST)

- **Responsibility**: Structured, in-memory representation of the parsed SQL query.
- **Usage**: Used by the planner to generate query plans.

**Interface:**
```go
type ASTNode interface {
    // Methods to traverse or inspect the AST
    Children() []ASTNode
    NodeType() string
}
```

```go
// AST node types for basic SQL support:

// StatementNode is the root node for a SQL statement (e.g., SELECT).
type StatementNode struct {
    // The actual statement node (e.g., SelectNode).
    Statement ASTNode
}

// SelectNode represents a SELECT statement.
type SelectNode struct {
    // List of columns or expressions to project.
    Projections []ASTNode
    // The table to select from.
    From *TableNode
    // Optional WHERE clause.
    Where ASTNode // can be nil
    // Future: GroupBy, Having, OrderBy, Limit, etc.
}

// TableNode represents a table reference in the FROM clause.
type TableNode struct {
    // Table name.
    Name string
    // Optional alias for the table.
    Alias string
}

// ColumnNode represents a column or expression in SELECT or WHERE.
type ColumnNode struct {
    // Optional table name for qualified columns.
    Table string
    // Column name.
    Name string
}

// LiteralNode represents a literal value (e.g., number, string).
type LiteralNode struct {
    // The literal value.
    Value interface{}
}

// ComparisonNode represents a comparison operation (e.g., col = 1).
type ComparisonNode struct {
    // Left side of the comparison (usually a column or expression).
    Left ASTNode
    // Comparison operator (e.g., "=", "<", ">", etc.).
    Operator ComparisonOp
    // Right side of the comparison (usually a literal or column).
    Right ASTNode
}

// LogicalNode represents a logical operation (AND, OR).
type LogicalNode struct {
    // Logical operator ("AND", "OR").
    Operator LogicalOp
    // Left operand.
    Left ASTNode
    // Right operand.
    Right ASTNode
}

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
```

### 3. Query Planner

- **Responsibility**: Converts the AST into a query plan.
    - Logical plan: High-level operations (e.g., filter, project, join).
    - Physical plan: Concrete execution steps.
- **Output**: Query plan ready for execution.

**Interface:**
```go
type Planner interface {
    Plan(ast ASTNode) (QueryPlan, error)
}
```

**QueryPlan Type:**
```go
// QueryPlan represents the root of a query execution plan tree.
type QueryPlan interface {
    // Execute the plan node and return a result set.
    Execute(storage Storage) (ResultSet, error)

    // Returns the children of this plan node (for traversal/inspection).
    Children() []QueryPlan

    // Returns the type of this plan node (e.g., "Scan", "Filter", "Project", "Join").
    NodeType() string
}

// ScanPlan reads data from a table, optionally selecting specific columns.
type ScanPlan struct {
    Table   string
    Columns []string
}

// FilterPlan applies a filter expression to the input plan, returning only rows that match.
type FilterPlan struct {
    Input  QueryPlan
    Filter FilterExpr
}

// ProjectPlan selects a subset of columns from the input plan.
type ProjectPlan struct {
    Input   QueryPlan
    Columns []string
}

// JoinPlan combines rows from two input plans based on a join condition and join type.
type JoinPlan struct {
    Left      QueryPlan
    Right     QueryPlan
    Condition FilterExpr
    JoinType  JoinType
}

type JoinType string

const (
    InnerJoin JoinType = "INNER"
    LeftJoin  JoinType = "LEFT"
    RightJoin JoinType = "RIGHT"
    FullJoin  JoinType = "FULL"
)

// ResultSet represents the output of executing a query plan node.
// It encapsulates the result data and provides methods for result access.
type ResultSet interface {
    // Returns the number of rows in the result.
    NumRows() int

    // Returns the schema of the result.
    Schema() *arrow.Schema

    // Closes the result set and releases any resources.
    Close() error
}

// TableResultSet represents the result of executing a query plan node.
type TableResultSet struct {
    rows   []RowData
    schema *arrow.Schema
}

// RowData represents a single row of data
type RowData struct {
    Data map[string]interface{}
}
```

### 4. Execution Engine

- **Responsibility**: Executes the query plan.
- **Interaction**: Reads/writes data via the storage layer.

**Interface:**
```go
type Executor interface {
    Execute(plan QueryPlan) (ResultSet, error)
}
```

### 5. Storage Layer (Arrow-based)

- **Responsibility**: Stores and retrieves data.
- **Implementation**: Uses Apache Arrow as the internal dataframe representation for efficient in-memory columnar storage and processing.

**Interface:**
```go
type Storage interface {
    // Reads an entire table and returns a Table interface
    ReadTable(name string) (Table, error)
}

// Table interface for reading data with optional filtering
type Table interface {
    ReadRows(columns []string, filter FilterExpr, callback func(row Row) error) error
    Schema() *arrow.Schema
}

// Row represents a row in an Arrow RecordBatch
type Row struct {
    RecordBatch *arrow.Record
    RowIndex    int
}

// GetColumnValue retrieves the value of a column for the current row
func (r *Row) GetColumnValue(column string) interface{}

// FilterExpr is an abstract representation of a filter condition.
type FilterExpr interface {
    // Evaluates the filter on a given row.
    Evaluate(row *Row) interface{}
}

// BinaryExpr is a composite filter expression for comparisons and logical operations
type BinaryExpr struct {
    Left, Right FilterExpr
    Op          ComparisonOp
}

// LiteralExpr represents a literal value in filter expressions
type LiteralExpr struct {
    Value interface{}
}

// ColumnExpr represents a column reference in filter expressions
type ColumnExpr struct {
    Name string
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
```

---

## Data Flow

```
SQL Text
   │
   ▼
[Parser]
   │
   ▼
[AST]
   │
   ▼
[Query Planner]
   │
   ▼
[Query Plan]
   │
   ▼
[Execution Engine]
   │
   ▼
[Storage Layer (Arrow)]
   │
   ▼
[Result]
```

---

## Notes

- **Apache Arrow**: Chosen for its efficient columnar in-memory format, interoperability, and performance.
- **Extensibility**: Each layer is modular, allowing for future enhancements (e.g., optimizer, distributed execution).

---

## Next Steps

- Define interfaces for each component.
- Implement a basic parser and AST.
- Integrate Arrow for storage and data manipulation.
