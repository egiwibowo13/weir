package audit

import (
	"context"
	"encoding/csv"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	exportPage = 1000
	// exportPageTimeout replaces the request deadline, which a large export
	// would outlive.
	exportPageTimeout = 30 * time.Second
	// exportWriteTimeout is how long a client may take to accept one batch. The
	// server has no write timeout of its own.
	exportWriteTimeout = 30 * time.Second
)

var exportColumns = []string{
	"time", "event_id", "seq", "kind", "application", "api_key", "end_user_hash", "data_class", "decision",
	"detected", "output_detected", "matched_rules", "policy_version", "mode", "route", "model", "provider",
	"tokens_in", "tokens_out", "cost_usd", "latency_weir_ms", "latency_model_ms", "status_code", "error_code",
	"warnings", "action", "target_type", "target_id", "admin",
}

// exportEvents streams every event that matches the filters as CSV. A failure
// after the first page cuts the connection, so that a short file is not taken
// for a whole one.
func (m *Module) exportEvents(w http.ResponseWriter, r *http.Request) {
	f, invalid := parseFilter(r.URL.Query())
	if invalid != nil {
		writeInvalid(w, invalid)
		return
	}
	at := newest()
	page := func() ([]eventDetail, *position, error) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), exportPageTimeout)
		defer cancel()
		rows, next, err := m.search(ctx, f, at, exportPage)
		if err != nil {
			return nil, nil, err
		}
		events, err := m.describe(ctx, rows)
		return events, next, err
	}

	events, next, err := page()
	if err != nil {
		m.fail(w, r, "audit events could not be exported", err)
		return
	}
	// A writer without deadlines, as in some tests, is written to without one.
	conn := http.NewResponseController(w)
	extend := func() { _ = conn.SetWriteDeadline(time.Now().Add(exportWriteTimeout)) }
	// The end of the answer is sent within the deadline, which is then lifted so
	// that the next request on the connection does not inherit it.
	defer func() {
		_ = conn.Flush()
		_ = conn.SetWriteDeadline(time.Time{})
	}()
	extend()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="weir_activity.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	// The mark lets spreadsheets read the file as UTF 8.
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return
	}
	out := csv.NewWriter(w)
	if err := out.Write(exportColumns); err != nil {
		return
	}
	for {
		extend()
		for _, ev := range events {
			if err := out.Write(csvRecord(ev)); err != nil {
				return
			}
		}
		out.Flush()
		if out.Error() != nil || next == nil {
			return // a write error means that the client has left
		}
		at = *next
		if events, next, err = page(); err != nil {
			m.logFailure(r, "audit export was cut short", err)
			panic(http.ErrAbortHandler)
		}
	}
}

// csvRecord is one line, in the order of exportColumns.
func csvRecord(ev eventDetail) []string {
	record := []string{
		ev.TS.Format(time.RFC3339Nano), ev.ID, strconv.FormatInt(ev.Seq, 10), ev.Kind,
		deref(ev.Application), deref(ev.APIKey), deref(ev.EndUserHash), deref(ev.DataClass), deref(ev.Decision),
		countsText(ev.Detections), countsText(ev.OutputDetections), strings.Join(ev.MatchedRules, "; "),
		integer(ev.PolicyVersion), deref(ev.Mode), deref(ev.RouteName), deref(ev.Model), deref(ev.Provider),
		integer(ev.TokensIn), integer(ev.TokensOut), deref(ev.CostUSD), integer(ev.LatencyWeirMs),
		integer(ev.LatencyModelMs), integer(ev.StatusCode), deref(ev.ErrorCode), strings.Join(ev.Warnings, "; "),
		deref(ev.Action), deref(ev.TargetType), deref(ev.TargetID), deref(ev.Admin),
	}
	for i := range record {
		record[i] = safeCell(record[i])
	}
	return record
}

// safeCell stops a spreadsheet from running a value as a formula, by putting a
// quote in front of anything that could start one.
func safeCell(s string) string {
	if strings.HasPrefix(s, "\t") || strings.HasPrefix(s, "\r") || strings.HasPrefix(s, "\n") {
		return "'" + s
	}
	trimmed := strings.TrimSpace(s)
	for _, lead := range []string{"=", "+", "-", "@", "＝", "＋", "－", "＠"} {
		if strings.HasPrefix(trimmed, lead) {
			return "'" + s
		}
	}
	return s
}

func countsText(detections []Detection) string {
	parts := make([]string, len(detections))
	for i, d := range detections {
		parts[i] = d.Type + ":" + strconv.Itoa(d.Count)
	}
	return strings.Join(parts, "; ")
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func integer(n *int32) string {
	if n == nil {
		return ""
	}
	return strconv.FormatInt(int64(*n), 10)
}
