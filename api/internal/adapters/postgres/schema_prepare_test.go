package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// These integration checks run only against an explicitly supplied disposable
// PostgreSQL cluster. They create and drop uniquely named databases.
func TestPrepareSchemaPostgres(t *testing.T) {
	adminURL := os.Getenv("MILO_TEST_DATABASE_URL")
	if adminURL == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}

	t.Run("blank and pivot", func(t *testing.T) {
		db, _ := testDatabase(t, adminURL)
		if err := PrepareSchema(context.Background(), db, false); SchemaErrorKind(err) != schemaErrorUninitialized {
			t.Fatalf("expected uninitialized category, got %q (%v)", SchemaErrorKind(err), err)
		}
		if err := PrepareSchema(context.Background(), db, true); err != nil {
			t.Fatal(err)
		}
		if err := PrepareSchema(context.Background(), db, false); err != nil {
			t.Fatalf("verify pivot schema: %v", err)
		}
	})

	t.Run("legacy and overlapping history rejected before writes", func(t *testing.T) {
		db, _ := testDatabase(t, adminURL)
		if _, err := db.Exec(`CREATE TABLE public.users (id integer)`); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`CREATE TABLE public.goose_db_version (id serial PRIMARY KEY, version_id bigint NOT NULL, is_applied boolean NOT NULL)`); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO public.goose_db_version(version_id,is_applied) VALUES (0,true),(1,true),(2,true)`); err != nil {
			t.Fatal(err)
		}
		if err := PrepareSchema(context.Background(), db, true); SchemaErrorKind(err) != schemaErrorLegacy {
			t.Fatalf("expected legacy category, got %q (%v)", SchemaErrorKind(err), err)
		}
		var marker bool
		if err := db.QueryRow(`SELECT to_regclass('public.milo_schema') IS NOT NULL`).Scan(&marker); err != nil || marker {
			t.Fatalf("legacy database was modified (marker=%v, err=%v)", marker, err)
		}
	})

	t.Run("mixed schema rejected", func(t *testing.T) {
		db, _ := testDatabase(t, adminURL)
		if err := PrepareSchema(context.Background(), db, true); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`CREATE TABLE public.legacy_users (id integer)`); err != nil {
			t.Fatal(err)
		}
		if err := PrepareSchema(context.Background(), db, false); SchemaErrorKind(err) != schemaErrorUnknown {
			t.Fatalf("expected unknown category, got %q (%v)", SchemaErrorKind(err), err)
		}
	})

	t.Run("same-count weakened auth constraint rejected", func(t *testing.T) {
		db, _ := testDatabase(t, adminURL)
		if err := PrepareSchema(context.Background(), db, true); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`ALTER TABLE public.simkl_admin DROP CONSTRAINT simkl_admin_simkl_user_id_key`); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`ALTER TABLE public.simkl_admin ADD CONSTRAINT simkl_admin_updated_at_key UNIQUE (updated_at)`); err != nil {
			t.Fatal(err)
		}
		if err := PrepareSchema(context.Background(), db, false); SchemaErrorKind(err) != schemaErrorUnknown {
			t.Fatalf("expected weakened identity uniqueness to be refused, got %q (%v)", SchemaErrorKind(err), err)
		}
	})

	t.Run("same-count weakened invite constraint rejected", func(t *testing.T) {
		db, _ := testDatabase(t, adminURL)
		if err := PrepareSchema(context.Background(), db, true); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`ALTER TABLE public.simkl_invites DROP CONSTRAINT simkl_invites_code_hash_key`); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`ALTER TABLE public.simkl_invites ADD CONSTRAINT simkl_invites_expires_at_key UNIQUE (expires_at)`); err != nil {
			t.Fatal(err)
		}
		if err := PrepareSchema(context.Background(), db, false); SchemaErrorKind(err) != schemaErrorUnknown {
			t.Fatalf("expected weakened invite-code uniqueness to be refused, got %q (%v)", SchemaErrorKind(err), err)
		}
	})

	t.Run("objects in another user schema rejected", func(t *testing.T) {
		db, _ := testDatabase(t, adminURL)
		if _, err := db.Exec(`CREATE SCHEMA private_data`); err != nil {
			t.Fatal(err)
		}
		if err := PrepareSchema(context.Background(), db, true); SchemaErrorKind(err) != schemaErrorUnknown {
			t.Fatalf("expected unknown category, got %q (%v)", SchemaErrorKind(err), err)
		}
	})

	t.Run("orphan Goose sequence rejected", func(t *testing.T) {
		db, _ := testDatabase(t, adminURL)
		if _, err := db.Exec(`CREATE SEQUENCE public.goose_db_version_id_seq`); err != nil {
			t.Fatal(err)
		}
		if err := PrepareSchema(context.Background(), db, true); SchemaErrorKind(err) != schemaErrorUnknown {
			t.Fatalf("expected unknown category, got %q (%v)", SchemaErrorKind(err), err)
		}
	})

	t.Run("standalone composite type rejected", func(t *testing.T) {
		db, _ := testDatabase(t, adminURL)
		if _, err := db.Exec(`CREATE TYPE public.private_record AS (id integer)`); err != nil {
			t.Fatal(err)
		}
		var relationKind string
		if err := db.QueryRow(`SELECT c.relkind::text FROM pg_type t JOIN pg_class c ON c.oid = t.typrelid WHERE t.typname = 'private_record'`).Scan(&relationKind); err != nil {
			t.Fatalf("inspect standalone composite catalog entry: %v", err)
		}
		if relationKind != "c" {
			t.Fatalf("composite type relation kind = %q, want c", relationKind)
		}
		if err := PrepareSchema(context.Background(), db, true); SchemaErrorKind(err) != schemaErrorUnknown {
			t.Fatalf("expected unknown category, got %q (%v)", SchemaErrorKind(err), err)
		}
	})

	t.Run("concurrent first migration", func(t *testing.T) {
		db, dsn := testDatabase(t, adminURL)
		db2 := testDatabaseHandle(t, dsn)
		var wg sync.WaitGroup
		errs := make(chan error, 2)
		for _, candidate := range []*sql.DB{db, db2} {
			wg.Add(1)
			go func(candidate *sql.DB) {
				defer wg.Done()
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				errs <- PrepareSchema(ctx, candidate, true)
			}(candidate)
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
	})
}

func TestSchemaErrorKind(t *testing.T) {
	if got := SchemaErrorKind(nil); got != "" {
		t.Fatalf("nil error category = %q, want empty", got)
	}
	if got := SchemaErrorKind(errors.New("unrelated secret error")); got != "" {
		t.Fatalf("unrelated error category = %q, want empty", got)
	}
	const secret = "password=do-not-expose"
	err := schemaFailure(schemaErrorConnectivity, "connection failed", errors.New(secret))
	if got := SchemaErrorKind(err); got != "connectivity" {
		t.Fatalf("category = %q, want connectivity", got)
	}
	if got := SchemaErrorKind(err); strings.Contains(got, secret) {
		t.Fatalf("category exposed provider text: %q", got)
	}
	if got := SchemaErrorKind(PrepareSchema(context.Background(), nil, false)); got != "config" {
		t.Fatalf("nil database category = %q, want config", got)
	}
	db, err := sql.Open("pgx", "postgres://invalid")
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	if got := SchemaErrorKind(PrepareSchema(context.Background(), db, false)); got != "connectivity" {
		t.Fatalf("closed database category = %q, want connectivity", got)
	}
}

func testDatabase(t *testing.T, adminURL string) (*sql.DB, string) {
	t.Helper()
	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	admin := testDatabaseHandle(t, adminURL)
	name := fmt.Sprintf("milo_schema_%d", time.Now().UnixNano())
	if _, err := admin.Exec(`CREATE DATABASE "` + name + `"`); err != nil {
		t.Fatalf("create isolated test database: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(`DROP DATABASE IF EXISTS "` + name + `" WITH (FORCE)`)
	})
	u.Path = "/" + name
	dsn := u.String()
	return testDatabaseHandle(t, dsn), dsn
}

func testDatabaseHandle(t *testing.T, dsn string) *sql.DB {
	t.Helper()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Ping(); err != nil {
		db.Close()
		t.Fatalf("connect to disposable PostgreSQL: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}
