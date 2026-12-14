package api

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rs/zerolog"
	"gorm.io/gorm"
)

// Exercise the real router and database/sql pool without a running Postgres.
type healthConnector struct {
	ping func(context.Context) error
}

func (c *healthConnector) Connect(context.Context) (driver.Conn, error) {
	return healthConn{connector: c}, nil
}

func (*healthConnector) Driver() driver.Driver { return nil }

type healthConn struct {
	driver.Conn
	connector *healthConnector
}

func (healthConn) Close() error { return nil }

func (c healthConn) Ping(ctx context.Context) error {
	return c.connector.ping(ctx)
}

func TestHealthTracksDatabaseAvailability(t *testing.T) {
	connector := &healthConnector{}
	pool := sql.OpenDB(connector)
	t.Cleanup(func() { pool.Close() })
	logger := zerolog.Nop()
	db := &gorm.DB{Config: &gorm.Config{ConnPool: pool}}
	router := NewRouter(db, &logger, "").GetEngine()

	for _, tc := range []struct {
		name   string
		err    error
		code   int
		status string
	}{
		{"connected", nil, http.StatusOK, "ok"},
		{"disconnected", errors.New("internal connection details"), http.StatusServiceUnavailable, "unavailable"},
		{"timeout", context.DeadlineExceeded, http.StatusServiceUnavailable, "unavailable"},
		{"recovered", nil, http.StatusOK, "ok"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			connector.ping = func(ctx context.Context) error {
				if _, ok := ctx.Deadline(); !ok {
					t.Error("database check has no deadline")
				}
				return tc.err
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
			var body map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if rec.Code != tc.code || body["status"] != tc.status || body["database"] != tc.status {
				t.Errorf("got %d %s, want %d with status and database %q", rec.Code, rec.Body, tc.code, tc.status)
			}
			if tc.err != nil && body["message"] != "Database unavailable" {
				t.Errorf("unexpected public error message: %q", body["message"])
			}
		})
	}
}
