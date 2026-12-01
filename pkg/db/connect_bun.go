package db

import (
	"context"
	"crypto/tls"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	"github.com/uptrace/bun/driver/pgdriver"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// Config holds the connection settings used by ConnectBun.
// It keeps only the fields ConnectBun reads.
type Config struct {
	User       string
	Password   string
	Host       string
	Port       int
	Name       string
	SSL        bool
	LogQueries bool
	PoolSize   int
	MaxConnAge time.Duration
}

// Logger is the subset of a logger interface that the query logger needs.
type Logger interface {
	Info(ctx context.Context, msg string)
}

func ConnectBun(cfg Config, tr trace.Tracer, log Logger) *bun.DB {
	var ssl *tls.Config
	if cfg.SSL {
		ssl = &tls.Config{InsecureSkipVerify: true} //nolint
	}

	pgConn := pgdriver.NewConnector(
		pgdriver.WithUser(cfg.User),
		pgdriver.WithPassword(cfg.Password),
		pgdriver.WithAddr(fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)),
		pgdriver.WithDatabase(cfg.Name),
		pgdriver.WithTLSConfig(ssl),
	)

	sqldb := sql.OpenDB(pgConn)
	sqldb.SetMaxOpenConns(cfg.PoolSize)
	sqldb.SetMaxIdleConns(cfg.PoolSize / 2)
	sqldb.SetConnMaxLifetime(cfg.MaxConnAge)

	conn := bun.NewDB(sqldb, pgdialect.New())

	if cfg.LogQueries && log != nil {
		conn.AddQueryHook(bunDBLogger{logger: log})
	}

	if tr != nil {
		conn.AddQueryHook(bunDBTracer{tracer: tr})
	}

	return conn
}

type bunDBLogger struct {
	logger Logger
}

func (h bunDBLogger) BeforeQuery(ctx context.Context, _ *bun.QueryEvent) context.Context {
	return ctx
}

func (h bunDBLogger) AfterQuery(ctx context.Context, qe *bun.QueryEvent) {
	msg := fmt.Sprintf(
		"%s %s elapsed time: %d ms",
		time.Now().Format(time.RFC3339), sqlCleanUp(qe.Query), time.Since(qe.StartTime).Milliseconds(),
	)
	h.logger.Info(ctx, msg)
}

type bunDBTracer struct {
	tracer trace.Tracer
}

func (h bunDBTracer) BeforeQuery(ctx context.Context, qe *bun.QueryEvent) context.Context {
	query := qe.Query
	operation := getFirstToken(query) // SELECT, UPDATE, BEGIN, COMMIT, etc.
	spanCtx, _ := h.tracer.Start(ctx, fmt.Sprintf("DB %s", operation),
		trace.WithAttributes(
			attribute.String("db.query.text", query),
			attribute.String("db.operation.name", operation),
			attribute.String("db.system", "postgresql")))

	return spanCtx
}

func (h bunDBTracer) AfterQuery(ctx context.Context, qe *bun.QueryEvent) {
	span := trace.SpanFromContext(ctx)
	defer span.End()

	if qe.Err != nil {
		span.SetAttributes(attribute.String("db.error", qe.Err.Error()))
		span.RecordError(qe.Err)
	} else if qe.Result != nil {
		affected, _ := qe.Result.RowsAffected()
		span.SetAttributes(attribute.Int64("db.affected", affected))
	}
}

// sqlCleanUp and getFirstToken are copied from the original pkg/db/connect_pg.go.
func sqlCleanUp(str string) string {
	str = strings.Replace(str, "\n", " ", -1)
	str = strings.Replace(str, "\t", " ", -1)

	slice := []string{}
	for _, s := range strings.Split(str, " ") {
		if s == " " {
			continue
		}
		slice = append(slice, s)
	}

	return strings.Join(slice, " ")
}

func getFirstToken(query string) string {
	query = strings.TrimSpace(query)
	firstTokenEnd := strings.Index(query, " ")
	if firstTokenEnd == -1 {
		firstTokenEnd = len(query)
	}
	firstToken := query[:firstTokenEnd]
	return firstToken
}
