package storage

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/apache/arrow/go/v13/arrow"
	"github.com/apache/arrow/go/v13/arrow/array"
	"github.com/apache/arrow/go/v13/arrow/ipc"
	"github.com/apache/arrow/go/v13/arrow/memory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTableWithFilter(t *testing.T) {
	// Create a memory allocator
	pool := memory.NewGoAllocator()

	// Define schema
	fields := []arrow.Field{
		{Name: "col1", Type: arrow.PrimitiveTypes.Int32},
		{Name: "col2", Type: arrow.BinaryTypes.String},
	}
	schema := arrow.NewSchema(fields, nil)

	// Create columns
	builder1 := array.NewInt32Builder(pool)
	builder2 := array.NewStringBuilder(pool)

	builder1.AppendValues([]int32{1, 2, 3, 4}, nil)
	builder2.AppendValues([]string{"a", "b", "c", "d"}, nil)

	col1 := builder1.NewArray()
	col2 := builder2.NewArray()

	// Create a RecordBatch from the columns
	record := array.NewRecord(schema, []arrow.Array{col1, col2}, int64(col1.Len()))

	// Create a Table from the RecordBatch
	tableData := array.NewTableFromRecords(schema, []arrow.Record{record})

	// Create Table
	table := NewInMemoryTable("test_table", tableData)

	// Define a filter: col1 > 2
	filter := &BinaryExpr{
		Left:  &ColumnExpr{Name: "col1"},
		Op:    OpGt,
		Right: &LiteralExpr{Value: int32(2)},
	}

	rows_read := []Row{}

	table.ReadRows([]string{"col1", "col2"}, filter, func(row Row) error {
		rows_read = append(rows_read, row)
		return nil
	})

	assert.Equal(t, 2, len(rows_read), "Expected 2 rows to match the filter")
	assert.Equal(t, int32(3), rows_read[0].GetColumnValue("col1"), "Expected first row col1 to be 3")
	assert.Equal(t, "c", rows_read[0].GetColumnValue("col2"), "Expected first row col2 to be 'c'")
	assert.Equal(t, int32(4), rows_read[1].GetColumnValue("col1"), "Expected second row col1 to be 4")
	assert.Equal(t, "d", rows_read[1].GetColumnValue("col2"), "Expected second row col2 to be 'd'")

	// Cleanup
	col1.Release()
	col2.Release()
	builder1.Release()
	builder2.Release()
	record.Release()
	tableData.Release()
}

func TestDiskTableWithFilter(t *testing.T) {
	// Create a temporary arrow file for testing
	tempDir := t.TempDir()
	filePath := filepath.Join(tempDir, "test_table.arrow")
	
	// Create test data and write to arrow file
	createTestArrowFile(t, filePath)
	
	// Create DiskTable
	schema, err := readSchemaFromFile(filePath)
	require.NoError(t, err, "Failed to read schema from test file")
	
	table := NewDiskTable("test_table", schema, filePath, 100)
	
	// Define a filter: age > 25
	filter := &BinaryExpr{
		Left:  &ColumnExpr{Name: "age"},
		Op:    OpGt,
		Right: &LiteralExpr{Value: int32(25)},
	}
	
	type RowData struct {
		ID   int32
		Name string
		Age  int32
	}
	
	var filteredRows []RowData
	err = table.ReadRows(nil, filter, func(row Row) error {
		// Copy the data immediately while the record is still valid
		rowData := RowData{
			ID:   row.GetColumnValue("id").(int32),
			Name: row.GetColumnValue("name").(string),
			Age:  row.GetColumnValue("age").(int32),
		}
		filteredRows = append(filteredRows, rowData)
		return nil
	})
	require.NoError(t, err, "Failed to read rows from DiskTable")
	
	// Verify results - should only get rows where age > 25
	require.Equal(t, 2, len(filteredRows), "Expected 2 rows to match the filter")
	
	// Check first filtered row (id=2, name="Bob", age=30)
	assert.Equal(t, int32(2), filteredRows[0].ID)
	assert.Equal(t, "Bob", filteredRows[0].Name)
	assert.Equal(t, int32(30), filteredRows[0].Age)
	
	// Check second filtered row (id=3, name="Charlie", age=35)
	assert.Equal(t, int32(3), filteredRows[1].ID)
	assert.Equal(t, "Charlie", filteredRows[1].Name)
	assert.Equal(t, int32(35), filteredRows[1].Age)
}

func createTestArrowFile(t *testing.T, filePath string) {
	pool := memory.NewGoAllocator()
	
	// Define schema
	fields := []arrow.Field{
		{Name: "id", Type: arrow.PrimitiveTypes.Int32},
		{Name: "name", Type: arrow.BinaryTypes.String},
		{Name: "age", Type: arrow.PrimitiveTypes.Int32},
	}
	schema := arrow.NewSchema(fields, nil)
	
	// Create test data
	idBuilder := array.NewInt32Builder(pool)
	nameBuilder := array.NewStringBuilder(pool)
	ageBuilder := array.NewInt32Builder(pool)
	
	// Add test records: some will match filter (age > 25), some won't
	idBuilder.AppendValues([]int32{1, 2, 3, 4}, nil)
	nameBuilder.AppendValues([]string{"Alice", "Bob", "Charlie", "David"}, nil)
	ageBuilder.AppendValues([]int32{20, 30, 35, 22}, nil) // Bob(30) and Charlie(35) should match filter
	
	idArray := idBuilder.NewArray()
	nameArray := nameBuilder.NewArray()
	ageArray := ageBuilder.NewArray()
	
	// Create record batch
	record := array.NewRecord(schema, []arrow.Array{idArray, nameArray, ageArray}, int64(idArray.Len()))
	
	// Write to file
	file, err := os.Create(filePath)
	require.NoError(t, err, "Failed to create test arrow file")
	defer file.Close()
	
	writer, err := ipc.NewFileWriter(file, ipc.WithSchema(schema))
	require.NoError(t, err, "Failed to create arrow file writer")
	defer writer.Close()
	
	err = writer.Write(record)
	require.NoError(t, err, "Failed to write record to arrow file")
	
	// Cleanup
	idArray.Release()
	nameArray.Release()
	ageArray.Release()
	idBuilder.Release()
	nameBuilder.Release()
	ageBuilder.Release()
	record.Release()
}
