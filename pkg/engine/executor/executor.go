package executor

import (
	"sql/pkg/engine/planner" // Updated import path
)

// Executor executes a query plan.
type Executor interface {
	Execute(plan planner.QueryPlan) (planner.ResultSet, error)
}
