package telemetry

import (
	"context"
	"database/sql"
	"database/sql/driver"

	"github.com/XSAM/otelsql"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// OpenDB is sql.Open with query spans. The driver must be registered as
// usual (e.g. `_ "github.com/go-sql-driver/mysql"`).
//
// Spans are only created inside an existing trace (a request, or a span the
// service started itself), so background polling doesn't turn every query
// into its own trace. Row iteration and session-reset spans are left out.
func OpenDB(driverName, dsn string) (*sql.DB, error) {
	return otelsql.Open(driverName, dsn,
		otelsql.WithAttributes(attribute.String("db.system.name", dbSystem(driverName))),
		otelsql.WithSpanOptions(otelsql.SpanOptions{
			DisableErrSkip:       true,
			OmitConnResetSession: true,
			OmitRows:             true,
			OmitConnectorConnect: true,
			SpanFilter: func(ctx context.Context, _ otelsql.Method, _ string, _ []driver.NamedValue) bool {
				return trace.SpanContextFromContext(ctx).IsValid()
			},
		}),
	)
}

func dbSystem(driverName string) string {
	switch driverName {
	case "mysql":
		// MariaDB speaks the MySQL protocol; that's all the driver knows.
		return "mysql"
	default:
		return driverName
	}
}
