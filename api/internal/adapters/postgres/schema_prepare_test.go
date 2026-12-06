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
	"github.com/pressly/goose/v3"
	"github.com/vasujain275/milo/internal/adapters/postgres/migrations"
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
		var schemaVersion, receiptTableCount int
		if err := db.QueryRow(`SELECT schema_version FROM public.milo_schema WHERE singleton`).Scan(&schemaVersion); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(`SELECT count(*) FROM pg_class WHERE relnamespace='public'::regnamespace AND relkind IN ('r','p') AND relname='simkl_tonight_ai_requests'`).Scan(&receiptTableCount); err != nil {
			t.Fatal(err)
		}
		if schemaVersion != 24 || receiptTableCount != 1 {
			t.Fatalf("prepared schema version=%d Tonight AI receipt tables=%d, want 24/1", schemaVersion, receiptTableCount)
		}
	})

	t.Run("version 12 verifies and upgrades to version 13", func(t *testing.T) {
		db, _ := testDatabase(t, adminURL)
		goose.SetBaseFS(migrations.Migrations)
		goose.SetTableName("public.goose_db_version")
		if err := goose.SetDialect("postgres"); err != nil {
			t.Fatal(err)
		}
		if err := goose.UpToContext(context.Background(), db, ".", 12); err != nil {
			t.Fatalf("prepare schema at version 12: %v", err)
		}
		if err := PrepareSchema(context.Background(), db, false); err != nil {
			t.Fatalf("verify previous version 12 schema: %v", err)
		}
		if err := PrepareSchema(context.Background(), db, true); err != nil {
			t.Fatalf("upgrade version 12 schema: %v", err)
		}
		if err := PrepareSchema(context.Background(), db, false); err != nil {
			t.Fatalf("verify upgraded version 13 schema: %v", err)
		}
	})

	t.Run("version 13 taste preferences migrate up and down", func(t *testing.T) {
		db, _ := testDatabase(t, adminURL)
		goose.SetBaseFS(migrations.Migrations)
		goose.SetTableName("public.goose_db_version")
		if err := goose.SetDialect("postgres"); err != nil {
			t.Fatal(err)
		}
		if err := goose.UpToContext(context.Background(), db, ".", 13); err != nil {
			t.Fatalf("prepare schema at version 13: %v", err)
		}
		if err := PrepareSchema(context.Background(), db, false); err != nil {
			t.Fatalf("verify version 13 schema: %v", err)
		}
		if err := PrepareSchema(context.Background(), db, true); err != nil {
			t.Fatalf("upgrade version 13 schema: %v", err)
		}
		if err := PrepareSchema(context.Background(), db, false); err != nil {
			t.Fatalf("verify upgraded version 14 schema: %v", err)
		}
		if err := goose.DownToContext(context.Background(), db, ".", 13); err != nil {
			t.Fatalf("roll back taste preference migration: %v", err)
		}
		var version, tableCount int
		if err := db.QueryRow(`SELECT schema_version FROM public.milo_schema WHERE singleton`).Scan(&version); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(`SELECT count(*) FROM pg_class WHERE relnamespace='public'::regnamespace AND relkind IN ('r','p') AND relname='simkl_taste_preferences'`).Scan(&tableCount); err != nil {
			t.Fatal(err)
		}
		if version != 13 || tableCount != 0 {
			t.Fatalf("after migration rollback version=%d table count=%d, want 13/0", version, tableCount)
		}
		if err := PrepareSchema(context.Background(), db, false); err != nil {
			t.Fatalf("verify rolled-back version 13 schema: %v", err)
		}
	})

	t.Run("version 14 taste memory migrate up and down", func(t *testing.T) {
		db, _ := testDatabase(t, adminURL)
		goose.SetBaseFS(migrations.Migrations)
		goose.SetTableName("public.goose_db_version")
		if err := goose.SetDialect("postgres"); err != nil {
			t.Fatal(err)
		}
		if err := goose.UpToContext(context.Background(), db, ".", 14); err != nil {
			t.Fatalf("prepare schema at version 14: %v", err)
		}
		if err := PrepareSchema(context.Background(), db, false); err != nil {
			t.Fatalf("verify version 14 schema: %v", err)
		}
		if _, err := db.Exec(`INSERT INTO public.simkl_admin(simkl_user_id,access_token_ciphertext,refresh_token_ciphertext,access_expires_at) VALUES(9001,'access','refresh',now()+interval '1 day')`); err != nil {
			t.Fatal(err)
		}
		inviteID := "00000000-0000-0000-0000-000000000014"
		if _, err := db.Exec(`INSERT INTO public.simkl_invites(id,code_hash,status,expires_at) VALUES($1,decode('14','hex'),'used',now()+interval '1 day')`, inviteID); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO public.simkl_members(simkl_user_id,name,status,invite_id,access_token_ciphertext,refresh_token_ciphertext,access_expires_at) VALUES(9002,'fixture member','active',$1,'access','refresh',now()+interval '1 day')`, inviteID); err != nil {
			t.Fatal(err)
		}
		var adminID int64
		if err := db.QueryRow(`SELECT simkl_user_id FROM public.simkl_admin WHERE singleton`).Scan(&adminID); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO public.simkl_taste_preferences(id,simkl_user_id,admin_user_id,scope,preference_key,value,polarity,source) VALUES(gen_random_uuid(),$1,$1,'all','genre','drama','like','user_explicit')`, adminID); err != nil {
			t.Fatal(err)
		}
		if err := PrepareSchema(context.Background(), db, true); err != nil {
			t.Fatalf("upgrade version 14 schema: %v", err)
		}
		var enabled bool
		if err := db.QueryRow(`SELECT taste_memory_enabled FROM public.simkl_admin WHERE singleton`).Scan(&enabled); err != nil || enabled {
			t.Fatalf("new taste memory default = %v, err=%v; want false", enabled, err)
		}
		if err := db.QueryRow(`SELECT taste_memory_enabled FROM public.simkl_members WHERE simkl_user_id=9002`).Scan(&enabled); err != nil || enabled {
			t.Fatalf("new member taste memory default = %v, err=%v; want false", enabled, err)
		}
		if err := PrepareSchema(context.Background(), db, false); err != nil {
			t.Fatalf("verify version 15 schema: %v", err)
		}
		if err := goose.DownToContext(context.Background(), db, ".", 14); err != nil {
			t.Fatalf("roll back taste memory migration: %v", err)
		}
		var version, preferences int
		if err := db.QueryRow(`SELECT schema_version FROM public.milo_schema WHERE singleton`).Scan(&version); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(`SELECT count(*) FROM public.simkl_taste_preferences WHERE simkl_user_id=$1`, adminID).Scan(&preferences); err != nil {
			t.Fatal(err)
		}
		if version != 14 || preferences != 1 {
			t.Fatalf("after migration rollback version=%d preferences=%d, want 14/1", version, preferences)
		}
		if err := PrepareSchema(context.Background(), db, false); err != nil {
			t.Fatalf("verify rolled-back version 14 schema: %v", err)
		}
		if err := PrepareSchema(context.Background(), db, true); err != nil {
			t.Fatalf("reapply taste memory migration: %v", err)
		}
		if err := db.QueryRow(`SELECT taste_memory_enabled FROM public.simkl_admin WHERE singleton`).Scan(&enabled); err != nil || enabled {
			t.Fatalf("reapplied taste memory default = %v, err=%v; want false", enabled, err)
		}
	})

	t.Run("version 17 hard taste avoid migrates up and down", func(t *testing.T) {
		db, _ := testDatabase(t, adminURL)
		goose.SetBaseFS(migrations.Migrations)
		goose.SetTableName("public.goose_db_version")
		if err := goose.SetDialect("postgres"); err != nil {
			t.Fatal(err)
		}
		if err := goose.UpToContext(context.Background(), db, ".", 17); err != nil {
			t.Fatalf("prepare schema at version 17: %v", err)
		}
		if err := PrepareSchema(context.Background(), db, false); err != nil {
			t.Fatalf("verify version 17 schema: %v", err)
		}
		if _, err := db.Exec(`INSERT INTO public.simkl_admin(simkl_user_id,access_token_ciphertext,refresh_token_ciphertext,access_expires_at) VALUES(9001,'access','refresh',now()+interval '1 day')`); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO public.simkl_taste_preferences(id,simkl_user_id,admin_user_id,scope,preference_key,value,polarity,source) VALUES(gen_random_uuid(),9001,9001,'all','genre','drama','avoid','user_explicit')`); err != nil {
			t.Fatal(err)
		}
		if err := PrepareSchema(context.Background(), db, true); err != nil {
			t.Fatalf("upgrade version 17 schema: %v", err)
		}
		var hard bool
		if err := db.QueryRow(`SELECT hard FROM public.simkl_taste_preferences LIMIT 1`).Scan(&hard); err != nil {
			t.Fatalf("read migrated hard preference: %v", err)
		}
		if hard {
			t.Fatal("existing preferences must migrate as soft")
		}
		if err := PrepareSchema(context.Background(), db, false); err != nil {
			t.Fatalf("verify version 18 schema: %v", err)
		}
		if err := goose.DownToContext(context.Background(), db, ".", 17); err != nil {
			t.Fatalf("roll back hard avoid migration: %v", err)
		}
		var hardColumns int
		if err := db.QueryRow(`SELECT count(*) FROM information_schema.columns WHERE table_schema='public' AND table_name='simkl_taste_preferences' AND column_name='hard'`).Scan(&hardColumns); err != nil {
			t.Fatal(err)
		}
		if hardColumns != 0 {
			t.Fatalf("hard column remains after rollback: %d", hardColumns)
		}
	})

	t.Run("version 18 tonight pick persistence migrates up and down", func(t *testing.T) {
		db, _ := testDatabase(t, adminURL)
		goose.SetBaseFS(migrations.Migrations)
		goose.SetTableName("public.goose_db_version")
		if err := goose.SetDialect("postgres"); err != nil {
			t.Fatal(err)
		}
		if err := goose.UpToContext(context.Background(), db, ".", 18); err != nil {
			t.Fatalf("prepare schema at version 18: %v", err)
		}
		if err := PrepareSchema(context.Background(), db, false); err != nil {
			t.Fatalf("verify version 18 schema: %v", err)
		}
		if _, err := db.Exec(`INSERT INTO public.simkl_admin(simkl_user_id,access_token_ciphertext,refresh_token_ciphertext,access_expires_at) VALUES(9001,'access','refresh',now()+interval '1 day')`); err != nil {
			t.Fatal(err)
		}
		if err := PrepareSchema(context.Background(), db, true); err != nil {
			t.Fatalf("upgrade version 18 schema: %v", err)
		}
		if err := PrepareSchema(context.Background(), db, false); err != nil {
			t.Fatalf("verify version 21 schema: %v", err)
		}
		const impressionID = "00000000-0000-0000-0000-000000000019"
		const requestID = "00000000-0000-0000-0000-000000000029"
		const cardID = "00000000-0000-0000-0000-000000000039"
		if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impressions(id,simkl_user_id,admin_user_id,request_id,request_fingerprint,controls,response,taste_profile_used) VALUES($1,9001,9001,$2,decode(repeat('ab',32),'hex'),'{}','{}',false)`, impressionID, requestID); err != nil {
			t.Fatalf("insert owner impression: %v", err)
		}
		if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impression_cards(id,simkl_user_id,impression_id,media_type,simkl_item_id,position,card) VALUES($1,9001,$2,'movie',42,0,'{}')`, cardID, impressionID); err != nil {
			t.Fatalf("insert typed candidate card: %v", err)
		}
		const discoverID = "00000000-0000-0000-0000-000000000089"
		if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impressions(id,simkl_user_id,admin_user_id,request_id,request_fingerprint,controls,response,taste_profile_used,source) VALUES($1,9001,9001,'00000000-0000-0000-0000-000000000059',decode(repeat('ef',32),'hex'),'{}','{}',false,'discover')`, discoverID); err != nil {
			t.Fatalf("insert Discover impression: %v", err)
		}
		if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impression_cards(id,simkl_user_id,impression_id,media_type,simkl_item_id,position,card) VALUES('00000000-0000-0000-0000-000000000069',9001,$1,'anime',43,11,'{}')`, discoverID); err != nil {
			t.Fatalf("insert bounded Discover card: %v", err)
		}
		var source string
		if err := db.QueryRow(`SELECT source FROM public.simkl_tonight_impressions WHERE id=$1`, impressionID).Scan(&source); err != nil || source != "tonight" {
			t.Fatalf("legacy impression source=%q err=%v, want tonight", source, err)
		}
		var expiresAt time.Time
		if err := db.QueryRow(`SELECT expires_at FROM public.simkl_tonight_impressions WHERE id=$1`, impressionID).Scan(&expiresAt); err != nil {
			t.Fatal(err)
		}
		if expiresAt.Before(time.Now().Add(29*24*time.Hour)) || expiresAt.After(time.Now().Add(31*24*time.Hour)) {
			t.Fatalf("generated expiry is %v, want about 30 days from creation", expiresAt)
		}
		if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impressions(id,simkl_user_id,admin_user_id,request_id,request_fingerprint,controls,response,taste_profile_used,created_at,expires_at) VALUES('00000000-0000-0000-0000-000000000099',9001,9001,'00000000-0000-0000-0000-000000000109',decode(repeat('cd',32),'hex'),'{}','{}',false,now()-interval '31 days',now()-interval '1 day')`); err != nil {
			t.Fatalf("insert expired impression fixture: %v", err)
		}
		if _, err := db.Exec(`DELETE FROM public.simkl_tonight_impressions WHERE simkl_user_id=9001 AND expires_at<=now()`); err != nil {
			t.Fatalf("delete expired impression: %v", err)
		}
		var expiredCount, expiredCards int
		if err := db.QueryRow(`SELECT count(*) FROM public.simkl_tonight_impressions WHERE id='00000000-0000-0000-0000-000000000099'`).Scan(&expiredCount); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(`SELECT count(*) FROM public.simkl_tonight_impression_cards WHERE id=$1`, cardID).Scan(&expiredCards); err != nil {
			t.Fatal(err)
		}
		if expiredCount != 0 || expiredCards != 1 {
			t.Fatalf("expired cleanup count=%d, live card count=%d, want 0/1", expiredCount, expiredCards)
		}
		if _, err := db.Exec(`DELETE FROM public.simkl_admin WHERE simkl_user_id=9001`); err != nil {
			t.Fatal(err)
		}
		var cascaded int
		if err := db.QueryRow(`SELECT (SELECT count(*) FROM public.simkl_tonight_impressions WHERE id=$1)+(SELECT count(*) FROM public.simkl_tonight_impression_cards WHERE id=$2)`, impressionID, cardID).Scan(&cascaded); err != nil {
			t.Fatal(err)
		}
		if cascaded != 0 {
			t.Fatalf("owner deletion left %d impression/card rows", cascaded)
		}
		if err := goose.DownToContext(context.Background(), db, ".", 18); err != nil {
			t.Fatalf("roll back tonight pick migration: %v", err)
		}
		var version, tableCount int
		if err := db.QueryRow(`SELECT schema_version FROM public.milo_schema WHERE singleton`).Scan(&version); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(`SELECT count(*) FROM pg_class WHERE relnamespace='public'::regnamespace AND relkind IN ('r','p') AND relname IN ('simkl_tonight_impressions','simkl_tonight_impression_cards')`).Scan(&tableCount); err != nil {
			t.Fatal(err)
		}
		if version != 18 || tableCount != 0 {
			t.Fatalf("after migration rollback version=%d tonight tables=%d, want 18/0", version, tableCount)
		}
		if err := PrepareSchema(context.Background(), db, false); err != nil {
			t.Fatalf("verify rolled-back version 18 schema: %v", err)
		}
	})

	t.Run("next-watch repair resets only affected accounts and retains cache", func(t *testing.T) {
		db, _ := testDatabase(t, adminURL)
		goose.SetBaseFS(migrations.Migrations)
		goose.SetTableName("public.goose_db_version")
		if err := goose.SetDialect("postgres"); err != nil {
			t.Fatal(err)
		}
		if err := goose.UpToContext(context.Background(), db, ".", 10); err != nil {
			t.Fatalf("prepare schema at version 10: %v", err)
		}
		for _, userID := range []int64{801, 802} {
			if _, err := db.Exec(`INSERT INTO public.simkl_library_sync(simkl_user_id,activity_cursor) VALUES($1,'2026-01-01T00:00:00Z')`, userID); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := db.Exec(`INSERT INTO public.simkl_library_items(simkl_user_id,media_type,simkl_item_id,title,status,next_watch_marker,next_watch_state,next_watch_season,next_watch_number,next_watch_numbering) VALUES
			(801,'show',1,'Cached unsupported','watching','S01E02','unsupported',NULL,NULL,NULL),
			(802,'show',2,'Cached ready','watching','S01E03','ready',1,3,'season')`); err != nil {
			t.Fatal(err)
		}
		if err := PrepareSchema(context.Background(), db, true); err != nil {
			t.Fatalf("apply cache repair migration: %v", err)
		}
		var repairedCursor, untouchedCursor sql.NullTime
		if err := db.QueryRow(`SELECT activity_cursor FROM public.simkl_library_sync WHERE simkl_user_id=801`).Scan(&repairedCursor); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(`SELECT activity_cursor FROM public.simkl_library_sync WHERE simkl_user_id=802`).Scan(&untouchedCursor); err != nil {
			t.Fatal(err)
		}
		if repairedCursor.Valid || !untouchedCursor.Valid {
			t.Fatalf("repair cursors: affected valid=%v, unaffected valid=%v; want false,true", repairedCursor.Valid, untouchedCursor.Valid)
		}
		var retainedTitle, retainedState string
		if err := db.QueryRow(`SELECT title,next_watch_state FROM public.simkl_library_items WHERE simkl_user_id=801 AND simkl_item_id=1`).Scan(&retainedTitle, &retainedState); err != nil {
			t.Fatal(err)
		}
		if retainedTitle != "Cached unsupported" || retainedState != "unsupported" {
			t.Fatalf("cached projection changed during repair: title=%q state=%q", retainedTitle, retainedState)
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
		if _, err := db.Exec(`ALTER TABLE public.auth_attempts DROP CONSTRAINT auth_attempts_state_hash_key`); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`ALTER TABLE public.auth_attempts ADD CONSTRAINT auth_attempts_id_key UNIQUE (id)`); err != nil {
			t.Fatal(err)
		}
		if err := PrepareSchema(context.Background(), db, false); SchemaErrorKind(err) != schemaErrorUnknown {
			t.Fatalf("expected weakened auth uniqueness to be refused, got %q (%v)", SchemaErrorKind(err), err)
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
