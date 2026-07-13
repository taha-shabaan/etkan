// Package filters provides query filtering and sorting primitives.
package filters

// Op defines a filter comparison operator.
type Op string

// Filter comparison operators.
const (
	OpEq        Op = "eq"
	OpNeq       Op = "neq"
	OpGt        Op = "gt"
	OpGte       Op = "gte"
	OpLt        Op = "lt"
	OpLte       Op = "lte"
	OpLike      Op = "like"
	OpIn        Op = "in"
	OpIsNull    Op = "is_null"
	OpIsNotNull Op = "is_not_null"
)

// Direction defines sort ordering.
type Direction string

// Sort directions.
const (
	Asc  Direction = "asc"
	Desc Direction = "desc"
)

// Filter represents a single field filter.
type Filter struct {
	Field string
	Op    Op
	Value any
}

// Sort represents a single field sort directive.
type Sort struct {
	Field     string
	Direction Direction
}

// Set bundles filters and sorts for a query.
type Set struct {
	Filters []Filter
	Sorts   []Sort
}
