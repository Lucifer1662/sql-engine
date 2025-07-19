package parser

import (
	"reflect"
	"strings"
	"testing"
)

func TestParser_ParseInvalid(t *testing.T) {
	parser := New()

	invalidQueries := []string{
		"INSERT INTO table1 VALUES (1, 2, 3);", // Unsupported statement
		"SELECT FROM table1;",                  // Missing projections
		"SELECT col1 table1;",                  // Missing FROM keyword
		"SELECT col1 FROM;",                    // Missing table name
	}

	for _, query := range invalidQueries {
		_, err := parser.Parse(query)
		if err == nil {
			t.Errorf("expected error for invalid query '%s', but got none", query)
		}
	}
}

func TestParser_ParseAndUnparse(t *testing.T) {
	parser := New()

	tests := []struct {
		query    string
		expected string // Expected normalized SQL
	}{
		{
			query:    "SELECT col1, col2 FROM table1;",
			expected: "SELECT col1, col2 FROM table1",
		},
		{
			query:    "SELECT col1 FROM table1 WHERE col1 = 'value';",
			expected: "SELECT col1 FROM table1 WHERE col1 = 'value'",
		},
		{
			query:    "SELECT col1 FROM table1 WHERE col1 > 10 AND col2 < 20;",
			expected: "SELECT col1 FROM table1 WHERE (col1 > '10' AND col2 < '20')",
		},
		{
			query:    "SELECT col1 FROM table1 WHERE (col1 > 10 AND col2 < 20) OR (col1 < 4 AND col2 > 3);",
			expected: "SELECT col1 FROM table1 WHERE ((col1 > '10' AND col2 < '20') OR (col1 < '4' AND col2 > '3'))",
		},
		{
			query:    "SELECT col1 FROM table1 WHERE col1 = 'value' OR col2 = 'other';",
			expected: "SELECT col1 FROM table1 WHERE (col1 = 'value' OR col2 = 'other')",
		},
		{
			query:    "SELECT col1 FROM table1 INNER JOIN table2 ON table1.id = table2.id;",
			expected: "SELECT col1 FROM table1 INNER JOIN table2 ON table1.id = table2.id",
		},
		{
			query:    "SELECT col1 FROM table1 INNER JOIN table2 ON (table1.id = table2.id);",
			expected: "SELECT col1 FROM table1 INNER JOIN table2 ON table1.id = table2.id",
		},
		{
			query:    "SELECT col1 FROM table1 LEFT JOIN table2 ON table1.id = table2.id;",
			expected: "SELECT col1 FROM table1 LEFT JOIN table2 ON table1.id = table2.id",
		},
		{
			query:    "SELECT col1 FROM table1 RIGHT JOIN table2 ON table1.id = table2.id;",
			expected: "SELECT col1 FROM table1 RIGHT JOIN table2 ON table1.id = table2.id",
		},
		{
			query:    "SELECT col1 FROM table1 FULL JOIN table2 ON table1.id = table2.id;",
			expected: "SELECT col1 FROM table1 FULL JOIN table2 ON table1.id = table2.id",
		},
	}

	for _, test := range tests {
		astNode, err := parser.Parse(test.query)
		if err != nil {
			t.Errorf("unexpected error for query '%s': %v", test.query, err)
			continue
		}

		unparsed := astNode.ToSQL()
		if unparsed != test.expected {
			t.Errorf("unparsed SQL does not match expected for query '%s': got '%s', want '%s'", test.query, unparsed, test.expected)
		}
	}
}

func TestSplitLogical(t *testing.T) {
	tests := []struct {
		input    string
		expected []string
	}{
		{
			input:    "col1 > 10 AND col2 < 20",
			expected: []string{"col1 > 10", "AND", "col2 < 20"},
		},
		{
			input:    "(col1 > 10 AND col2 < 20)",
			expected: []string{"col1 > 10 AND col2 < 20"},
		},
		{
			input:    "(col1 > 10 AND col2 < 20) OR (col1 < 4 AND col2 > 3)",
			expected: []string{"(col1 > 10 AND col2 < 20)", "OR", "col1 < 4 AND col2 > 3"},
		},
		{
			input:    "col1 = 'value' OR col2 = 'other'",
			expected: []string{"col1 = 'value'", "OR", "col2 = 'other'"},
		},
		{
			input:    "(col1 > 10 AND (col2 < 20 OR col3 = 'test'))",
			expected: []string{"col1 > 10 AND (col2 < 20 OR col3 = 'test')"},
		},
		{
			input:    "col1 > 10",
			expected: []string{"col1 > 10"},
		},
	}

	for _, test := range tests {
		result := splitLogical(test.input)
		if !reflect.DeepEqual(result, test.expected) {
			t.Errorf("splitLogical failed for input '%s': got [%v], want [%s]", test.input, strings.Join(result, ", "), strings.Join(test.expected, ", "))
		}
	}
}
