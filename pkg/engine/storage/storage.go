package storage

import (
	"fmt"
	"os"

	"github.com/apache/arrow/go/v13/arrow"
	"github.com/apache/arrow/go/v13/arrow/array"
	"github.com/apache/arrow/go/v13/arrow/ipc"
	"github.com/apache/arrow/go/v13/arrow/memory"
)

// Table is an interface for tables, supporting row reading with filters.
type Table interface {
	ReadRows(columns []string, filter FilterExpr, callback func(row Row) error) error
	Schema() *arrow.Schema
}

// Row represents a row in an Arrow RecordBatch.
type Row struct {
	RecordBatch *arrow.Record
	RowIndex    int
}

// GetColumnValue retrieves the value of a column for the current row.
func (r *Row) GetColumnValue(column string) interface{} {
	schema := (*r.RecordBatch).Schema()
	colIndex := schema.FieldIndices(column)
	if len(colIndex) == 0 {
		// Debug: print available columns
		fieldNames := make([]string, schema.NumFields())
		for i := 0; i < int(schema.NumFields()); i++ {
			fieldNames[i] = schema.Field(i).Name
		}
		panic(fmt.Sprintf("column '%s' not found in record batch. Available columns: %v. Schema has %d fields, Record has %d columns",
			column, fieldNames, schema.NumFields(), (*r.RecordBatch).NumCols()))
	}
	col := (*r.RecordBatch).Column(colIndex[0])
	switch col.DataType().ID() {
	case arrow.INT32:
		return col.(*array.Int32).Value(r.RowIndex)
	case arrow.STRING:
		return col.(*array.String).Value(r.RowIndex)
	default:
		panic(fmt.Sprintf("unsupported column type: %s", col.DataType().Name()))
	}
}

// InMemoryTable represents a table with data fully loaded into memory using Apache Arrow's Record type.
type InMemoryTable struct {
	name  string
	table arrow.Table
}

// NewInMemoryTable creates a new InMemoryTable.
func NewInMemoryTable(name string, table arrow.Table) *InMemoryTable {
	return &InMemoryTable{name: name, table: table}
}

func (t *InMemoryTable) Schema() *arrow.Schema {
	return t.table.Schema()
}

func (t *InMemoryTable) ReadRows(columns []string, filter FilterExpr, callback func(row Row) error) error {

	it := array.NewTableReader(t.table, t.table.NumRows()) // or batch size you prefer
	defer it.Release()

	for it.Next() {
		rec := it.Record()
		rec.Retain() // important: retain before appending

		row := Row{RecordBatch: &rec, RowIndex: 0}
		for i := 0; i < int(rec.NumRows()); i++ {
			if filter.Evaluate(&row).(bool) {
				if err := callback(row); err != nil {
					return err
				}
			}
			row.RowIndex++
		}
	}
	return nil
}

// DiskTable represents a table where data is read from disk on demand.
type DiskTable struct {
	name       string
	schema     *arrow.Schema
	filePath   string
	batchSize  int // Number of rows to read at a time
	memoryPool *memory.GoAllocator
}

// NewDiskTable creates a new DiskTable.
func NewDiskTable(name string, schema *arrow.Schema, filePath string, batchSize int) *DiskTable {
	return &DiskTable{
		name:       name,
		schema:     schema,
		filePath:   filePath,
		batchSize:  batchSize,
		memoryPool: memory.NewGoAllocator(),
	}
}

func (t *DiskTable) Schema() *arrow.Schema {
	return t.schema
}

func (t *DiskTable) ReadRows(columns []string, filter FilterExpr, callback func(row Row) error) error {
	reader, err := t.openArrowFile(columns)
	if err != nil {
		return fmt.Errorf("failed to open Arrow file: %w", err)
	}
	defer reader.Close()

	for {
		record, err := reader.Read()
		if record == nil {
			return nil // End of file
		}
		if err != nil {
			return fmt.Errorf("failed to read record batch: %w", err)
		}

		// Delegate the ReadRows operation to the RecordBatch
		for i := 0; i < int(record.NumRows()); i++ {
			row := Row{RecordBatch: &record, RowIndex: i}
			if filter == nil || filter.Evaluate(&row).(bool) {
				if err := callback(row); err != nil {
					record.Release()
					return err
				}
			}
		}
		record.Release()
	}
}

func readSchemaFromFile(filePath string) (*arrow.Schema, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()

	reader, err := ipc.NewFileReader(file)
	if err != nil {
		return nil, fmt.Errorf("failed to create Arrow file reader: %w", err)
	}
	defer reader.Close()

	schema := reader.Schema()
	if schema == nil {
		return nil, fmt.Errorf("no schema found in Arrow file")
	}

	return schema, nil
}

func (t *DiskTable) openArrowFile(columns []string) (*ipc.FileReader, error) {
	// Open the Arrow file
	file, err := os.Open(t.filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}

	// For now, we'll read all columns and handle column selection at the application level
	// Column projection at the IPC level is more complex and can be added later as an optimization
	reader, err := ipc.NewFileReader(file, ipc.WithAllocator(t.memoryPool))
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("failed to create Arrow file reader: %w", err)
	}

	return reader, nil
}

type Storage interface {
	ReadTable(name string) (Table, error)
}

type StorageImpl struct {
}

func (s *StorageImpl) ReadTable(name string) (Table, error) {
	// Construct file path based on table name
	filePath := fmt.Sprintf("%s.arrow", name)

	// Read schema from the arrow file
	schema, err := readSchemaFromFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read schema for table %s: %w", name, err)
	}

	// Create and return DiskTable
	table := NewDiskTable(name, schema, filePath, 1000) // Default batch size of 1000
	return table, nil
}
