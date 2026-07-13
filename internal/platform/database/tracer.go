package database

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	colorReset  = "\033[0m"
	colorBold   = "\033[1m"
	colorDim    = "\033[2m"
	colorRed    = "\033[31m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorCyan   = "\033[36m"
)

const (
	sqlCompactMaxLen = 220
)

type queryTraceCtxKey struct{}

type queryTraceState struct {
	start time.Time
	sql   string
}

// queryTracer implements pgx.QueryTracer for development query logging.
type queryTracer struct{}

func newQueryTracer() *queryTracer {
	return &queryTracer{}
}

// TraceQueryStart records the query start time and SQL for TraceQueryEnd.
func (t *queryTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	state := &queryTraceState{
		start: time.Now(),
		sql:   data.SQL,
	}
	return context.WithValue(ctx, queryTraceCtxKey{}, state)
}

// TraceQueryEnd prints a colorized, compact line to stderr (dev UX; args never logged).
func (t *queryTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	state, _ := ctx.Value(queryTraceCtxKey{}).(*queryTraceState)
	if state == nil {
		return
	}

	durationMS := time.Since(state.start).Milliseconds()
	name, sqlBody := extractQueryName(state.sql)
	sqlLine := compactSQL(sqlBody)
	if name == "" {
		name = "—"
	}

	durColor := durationColor(durationMS)
	tail := formatQueryTail(data)

	var b strings.Builder
	b.WriteString(colorBold)
	b.WriteString("[QUERY]")
	b.WriteString(colorReset)
	b.WriteString(" ")
	b.WriteString(colorGreen)
	b.WriteString(name)
	b.WriteString(colorReset)
	b.WriteString(" ")
	b.WriteString(colorDim)
	b.WriteString("|")
	b.WriteString(colorReset)
	b.WriteString(" ")
	b.WriteString(colorCyan)
	b.WriteString(sqlLine)
	b.WriteString(colorReset)
	b.WriteString(" ")
	b.WriteString(colorDim)
	b.WriteString("|")
	b.WriteString(colorReset)
	b.WriteString(" ")
	b.WriteString(durColor)
	fmt.Fprintf(&b, "%d", durationMS)
	b.WriteString("ms")
	b.WriteString(colorReset)
	b.WriteString(" ")
	b.WriteString(colorDim)
	b.WriteString("|")
	b.WriteString(colorReset)
	b.WriteString(" ")
	b.WriteString(tail)
	b.WriteString("\n")

	_, _ = os.Stderr.WriteString(b.String())
}

func extractQueryName(sql string) (name, rest string) {
	s := strings.TrimSpace(sql)
	s = strings.TrimPrefix(s, "\ufeff") // UTF-8 BOM, if any
	if !strings.HasPrefix(s, "-- name:") {
		return "", s
	}
	nl := strings.IndexAny(s, "\r\n")
	if nl == -1 {
		return "", s
	}
	first := strings.TrimSpace(s[:nl])
	rest = strings.TrimSpace(s[nl+1:])
	fields := strings.Fields(first)
	// e.g. "-- name: CreateSignupSession :exec"
	if len(fields) >= 3 && fields[0] == "--" && fields[1] == "name:" {
		return fields[2], rest
	}
	return "", rest
}

func compactSQL(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > sqlCompactMaxLen {
		return s[:sqlCompactMaxLen] + "..."
	}
	return s
}

func durationColor(ms int64) string {
	switch {
	case ms < 10:
		return colorGreen
	case ms < 100:
		return colorYellow
	default:
		return colorRed
	}
}

func formatQueryTail(data pgx.TraceQueryEndData) string {
	if data.Err != nil {
		return colorRed + "ERROR: " + data.Err.Error() + colorReset
	}
	n := data.CommandTag.RowsAffected()
	if n == 1 {
		return colorDim + "1 row" + colorReset
	}
	if n > 1 {
		return colorDim + fmt.Sprintf("%d rows", n) + colorReset
	}
	if tag := data.CommandTag.String(); tag != "" {
		return colorDim + tag + colorReset
	}
	return colorDim + "—" + colorReset
}
