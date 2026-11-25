package sqlitedb

import (
	"context"
	"database/sql/driver"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"modernc.org/sqlite"
)

// SlowQuery is how long a statement (with reading its rows) or a commit
// may take before it is logged.
const SlowQuery = 100 * time.Millisecond

// timedConnector opens modernc connections wrapped to log slow statements.
type timedConnector struct {
	dsn  string
	name string // the file, for the log
	log  *slog.Logger
	slow time.Duration
}

func (c *timedConnector) Connect(context.Context) (driver.Conn, error) {
	raw, err := (&sqlite.Driver{}).Open(c.dsn)
	if err != nil {
		return nil, err
	}
	in, ok := raw.(innerConn)
	if !ok {
		raw.Close()
		return nil, fmt.Errorf("sqlite driver connection %T lacks the context interfaces", raw)
	}
	return &timedConn{in: in, c: c}, nil
}

func (c *timedConnector) Driver() driver.Driver { return &sqlite.Driver{} }

// note logs what took slow or longer.
func (c *timedConnector) note(ctx context.Context, what, query string, took time.Duration, err error) {
	if took < c.slow {
		return
	}
	args := []any{"db", c.name, "took", took, "sql", shortSQL(query)}
	if err != nil {
		args = append(args, "err", err)
	}
	c.log.Log(ctx, slog.LevelWarn, what, args...)
}

// shortSQL is a statement on one line, cut to a readable length.
func shortSQL(q string) string {
	q = strings.Join(strings.Fields(q), " ")
	if len(q) > 300 {
		q = q[:300] + "…"
	}
	return q
}

// innerConn is what modernc's connection implements and the wrapper passes on.
type innerConn interface {
	driver.Conn
	driver.ConnBeginTx
	driver.ConnPrepareContext
	driver.ExecerContext
	driver.QueryerContext
	driver.Pinger
	driver.SessionResetter
	driver.Validator
}

type timedConn struct {
	in innerConn
	c  *timedConnector
}

func (t *timedConn) Prepare(q string) (driver.Stmt, error) {
	return t.PrepareContext(context.Background(), q)
}

func (t *timedConn) PrepareContext(ctx context.Context, q string) (driver.Stmt, error) {
	s, err := t.in.PrepareContext(ctx, q)
	if err != nil {
		return nil, err
	}
	return &timedStmt{Stmt: s, q: q, c: t.c}, nil
}

func (t *timedConn) Close() error { return t.in.Close() }

//nolint:staticcheck // driver.Conn requires Begin; database/sql calls BeginTx
func (t *timedConn) Begin() (driver.Tx, error) {
	return t.BeginTx(context.Background(), driver.TxOptions{})
}

func (t *timedConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	start := time.Now()
	tx, err := t.in.BeginTx(ctx, opts)
	t.c.note(ctx, "slow begin (waited for a lock)", "BEGIN", time.Since(start), err)
	if err != nil {
		return nil, err
	}
	return &timedTx{Tx: tx, c: t.c}, nil
}

func (t *timedConn) Ping(ctx context.Context) error         { return t.in.Ping(ctx) }
func (t *timedConn) ResetSession(ctx context.Context) error { return t.in.ResetSession(ctx) }
func (t *timedConn) IsValid() bool                          { return t.in.IsValid() }

func (t *timedConn) ExecContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	start := time.Now()
	r, err := t.in.ExecContext(ctx, q, args)
	t.c.note(ctx, "slow query", q, time.Since(start), err)
	return r, err
}

func (t *timedConn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	start := time.Now()
	r, err := t.in.QueryContext(ctx, q, args)
	if err != nil {
		t.c.note(ctx, "slow query", q, time.Since(start), err)
		return nil, err
	}
	return &timedRows{Rows: r, ctx: ctx, q: q, start: start, c: t.c}, nil
}

type timedStmt struct {
	driver.Stmt
	q string
	c *timedConnector
}

func (s *timedStmt) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	start := time.Now()
	r, err := s.Stmt.(driver.StmtExecContext).ExecContext(ctx, args)
	s.c.note(ctx, "slow query", s.q, time.Since(start), err)
	return r, err
}

func (s *timedStmt) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	start := time.Now()
	r, err := s.Stmt.(driver.StmtQueryContext).QueryContext(ctx, args)
	if err != nil {
		s.c.note(ctx, "slow query", s.q, time.Since(start), err)
		return nil, err
	}
	return &timedRows{Rows: r, ctx: ctx, q: s.q, start: start, c: s.c}, nil
}

// timedRows times a query until its rows are closed: SQLite does much of
// a query's work while the rows are read.
type timedRows struct {
	driver.Rows
	ctx   context.Context //nolint:containedctx // the query's, for the log line at Close
	q     string
	start time.Time
	c     *timedConnector
}

func (r *timedRows) Close() error {
	err := r.Rows.Close()
	r.c.note(r.ctx, "slow query", r.q, time.Since(r.start), nil)
	return err
}

type timedTx struct {
	driver.Tx
	c *timedConnector
}

func (t *timedTx) Commit() error {
	start := time.Now()
	err := t.Tx.Commit()
	t.c.note(context.Background(), "slow commit", "COMMIT", time.Since(start), err)
	return err
}
