package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/pressly/goose/v3"
	"github.com/vasujain275/milo/internal/adapters/postgres/migrations"
)

const schemaLockID int64 = 824634921

const (
	schemaErrorLegacy        = "legacy"
	schemaErrorUnknown       = "unknown"
	schemaErrorUninitialized = "uninitialized"
	schemaErrorConfig        = "config"
	schemaErrorConnectivity  = "connectivity"
	schemaErrorMigration     = "migration"
)

var gooseConfigMu sync.Mutex

type schemaError struct {
	kind string
	err  error
}

func (e *schemaError) Error() string { return e.err.Error() }
func (e *schemaError) Unwrap() error { return e.err }

func schemaFailure(kind, message string, cause error) error {
	if cause != nil {
		return &schemaError{kind: kind, err: fmt.Errorf("%s: %w", message, cause)}
	}
	return &schemaError{kind: kind, err: errors.New(message)}
}

// SchemaErrorKind returns a stable, safe category for an error from PrepareSchema.
// It returns an empty string for errors not produced by PrepareSchema.
func SchemaErrorKind(err error) string {
	var schemaErr *schemaError
	if !errors.As(err, &schemaErr) {
		return ""
	}
	return schemaErr.kind
}

// PrepareSchema rejects unknown databases before applying the SIMKL schema.
func PrepareSchema(ctx context.Context, db *sql.DB, migrate bool) error {
	if db == nil {
		return schemaFailure(schemaErrorConfig, "prepare schema: database is nil", nil)
	}
	if db.Stats().MaxOpenConnections == 1 {
		return schemaFailure(schemaErrorConfig, "prepare schema: database pool must allow at least two connections", nil)
	}

	conn, err := db.Conn(ctx)
	if err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: reserve PostgreSQL connection", err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, schemaLockID); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: acquire advisory lock", err)
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = conn.ExecContext(unlockCtx, `SELECT pg_advisory_unlock($1)`, schemaLockID)
	}()

	if err := checkSearchPath(ctx, conn); err != nil {
		return err
	}
	state, err := inspectSchema(ctx, conn)
	if err != nil {
		return err
	}
	if state != schemaBlank && state != schemaPivot {
		return schemaFailure(schemaErrorUnknown, fmt.Sprintf("prepare schema: refusing database with %s; only a blank database or a supported Milo SIMKL schema is accepted", state), nil)
	}
	if state == schemaBlank && !migrate {
		return schemaFailure(schemaErrorUninitialized, "prepare schema: Milo SIMKL schema is not initialized; run `milo migrate up`", nil)
	}
	if !migrate {
		return nil
	}

	gooseConfigMu.Lock()
	defer gooseConfigMu.Unlock()
	goose.SetBaseFS(migrations.Migrations)
	goose.SetTableName("public.goose_db_version")
	if err := goose.SetDialect("postgres"); err != nil {
		return schemaFailure(schemaErrorConfig, "prepare schema: configure goose", err)
	}
	if err := goose.UpContext(ctx, db, "."); err != nil {
		return schemaFailure(schemaErrorMigration, "prepare schema: apply SIMKL migrations", err)
	}
	if err := checkSearchPath(ctx, conn); err != nil {
		return err
	}
	state, err = inspectSchema(ctx, conn)
	if err != nil {
		return err
	}
	if state != schemaPivot {
		return schemaFailure(schemaErrorMigration, fmt.Sprintf("prepare schema: migration completed but database is %s", state), nil)
	}
	return nil
}

type schemaState string

const (
	schemaBlank schemaState = "blank"
	schemaPivot schemaState = "the Milo SIMKL schema"
)

func checkSearchPath(ctx context.Context, conn *sql.Conn) error {
	var safe bool
	if err := conn.QueryRowContext(ctx, `SELECT current_schema() = 'public' AND array_to_string(current_schemas(false), ',') = 'public'`).Scan(&safe); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect PostgreSQL search_path", err)
	}
	if !safe {
		return schemaFailure(schemaErrorConfig, "prepare schema: refusing non-default search_path; set it to public only", nil)
	}
	return nil
}

func inspectSchema(ctx context.Context, conn *sql.Conn) (schemaState, error) {
	var otherSchemaObjects, publicExtraObjects, publicFunctions, publicTypes, publicExtensions int
	err := conn.QueryRowContext(ctx, `
		SELECT
	  (SELECT count(*) FROM pg_namespace n
	   WHERE n.nspname NOT IN ('public', 'information_schema') AND n.nspname NOT LIKE 'pg_%')
	+ (SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		   WHERE n.nspname NOT IN ('public', 'information_schema') AND n.nspname NOT LIKE 'pg_%'
	     AND c.relkind IN ('r', 'p', 'v', 'm', 'f', 'S', 'c'))
		+ (SELECT count(*) FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		   WHERE n.nspname NOT IN ('public', 'information_schema') AND n.nspname NOT LIKE 'pg_%')
		+ (SELECT count(*) FROM pg_type t JOIN pg_namespace n ON n.oid = t.typnamespace
		   WHERE n.nspname NOT IN ('public', 'information_schema') AND n.nspname NOT LIKE 'pg_%'
	     AND t.typtype IN ('e', 'd', 'r') AND t.typrelid = 0),
		  (SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		   WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p', 'v', 'm', 'f', 'S', 'c')
		    AND c.relname NOT IN ('milo_schema', 'goose_db_version', 'simkl_admin', 'auth_attempts', 'auth_attempts_expiry_idx', 'milo_sessions', 'simkl_invites', 'simkl_invites_expiry_idx', 'simkl_members', 'auth_attempts_invite_expiry_idx', 'simkl_library_sync', 'simkl_library_sync_pkey', 'simkl_library_items', 'simkl_library_items_pkey', 'simkl_library_items_user_type_status_idx', 'simkl_episode_operations', 'simkl_episode_operations_pkey', 'simkl_episode_operations_target_idx', 'simkl_command_confirmations', 'simkl_command_confirmations_pkey', 'simkl_command_confirmations_expiry_idx', 'simkl_watchlist_operations', 'simkl_watchlist_operations_pkey', 'simkl_watchlist_operations_account_idx', 'simkl_conversation_threads', 'simkl_conversation_threads_pkey', 'simkl_conversation_threads_simkl_user_id_id_key', 'simkl_conversation_threads_account_idx', 'simkl_conversation_turns', 'simkl_conversation_turns_pkey', 'simkl_conversation_turns_thread_idx', 'simkl_conversation_turns_lease_idx', 'simkl_conversation_proposals', 'simkl_conversation_proposals_pkey', 'simkl_conversation_proposals_simkl_user_id_id_key', 'simkl_conversation_proposals_simkl_user_id_thread_id_turn_id_key', 'simkl_conversation_proposals_simkl_user_id_thread_id_turn__fkey', 'simkl_conversation_proposals_simkl_user_id_thread_id_turn_i_key', 'simkl_conversation_proposals_expiry_idx', 'simkl_taste_preferences', 'simkl_taste_preferences_pkey', 'simkl_taste_preferences_value_idx', 'simkl_taste_preferences_account_idx', 'simkl_taste_proposals', 'simkl_taste_proposals_pkey', 'simkl_taste_proposals_simkl_user_id_thread_id_turn_id_key', 'simkl_taste_proposals_simkl_user_id_thread_id_turn_id_fkey', 'simkl_taste_proposals_expiry_idx', 'simkl_tonight_impressions', 'simkl_tonight_impressions_pkey', 'simkl_tonight_impressions_simkl_user_id_id_key', 'simkl_tonight_impressions_simkl_user_id_request_id_key', 'simkl_tonight_impressions_expiry_idx', 'simkl_tonight_impression_cards', 'simkl_tonight_impression_cards_pkey', 'simkl_tonight_impression_cards_simkl_user_id_id_key', 'simkl_tonight_impression_cards_simkl_user_id_impression_id_media_type_simkl_item_id_key', 'simkl_tonight_impression_cards_simkl_user_id_impression_id_position_key', 'simkl_recommendation_feedback', 'simkl_recommendation_feedback_pkey', 'simkl_recommendation_feedback_owner_candidate_key', 'simkl_recommendation_feedback_expiry_idx', 'simkl_recommendation_feedback_requests', 'simkl_recommendation_feedback_requests_pkey', 'simkl_recommendation_feedback_requests_expiry_idx', 'simkl_recommendation_outcomes', 'simkl_recommendation_outcomes_pkey', 'simkl_recommendation_outcomes_expiry_idx', 'simkl_tonight_impression_cards_owner_title_idx', 'simkl_tonight_ai_requests', 'simkl_tonight_ai_requests_pkey', 'simkl_tonight_ai_requests_expiry_idx')
	     AND NOT (c.relname = 'goose_db_version_id_seq' AND c.relkind = 'S' AND EXISTS (
	       SELECT 1 FROM pg_depend d
	       JOIN pg_class parent ON parent.oid = d.refobjid
	       JOIN pg_namespace parent_ns ON parent_ns.oid = parent.relnamespace
	       JOIN pg_attribute a ON a.attrelid = parent.oid AND a.attnum = d.refobjsubid
	       WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid
	         AND d.refclassid = 'pg_class'::regclass AND d.deptype IN ('a', 'i')
	         AND parent_ns.nspname = 'public' AND parent.relname = 'goose_db_version' AND a.attname = 'id'
	     ))),
		  (SELECT count(*) FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace WHERE n.nspname = 'public'),
		  (SELECT count(*) FROM pg_type t JOIN pg_namespace n ON n.oid = t.typnamespace
	   WHERE n.nspname = 'public' AND t.typtype IN ('e', 'd', 'r') AND t.typrelid = 0),
		  (SELECT count(*) FROM pg_extension e JOIN pg_namespace n ON n.oid = e.extnamespace WHERE n.nspname = 'public')
	`).Scan(&otherSchemaObjects, &publicExtraObjects, &publicFunctions, &publicTypes, &publicExtensions)
	if err != nil {
		return "", schemaFailure(schemaErrorConnectivity, "prepare schema: inspect database objects", err)
	}

	var markerExists, gooseExists bool
	if err := conn.QueryRowContext(ctx, `
		SELECT to_regclass('public.milo_schema') IS NOT NULL,
		       to_regclass('public.goose_db_version') IS NOT NULL
	`).Scan(&markerExists, &gooseExists); err != nil {
		return "", schemaFailure(schemaErrorConnectivity, "prepare schema: inspect schema markers", err)
	}
	if otherSchemaObjects != 0 || publicExtraObjects != 0 || publicFunctions != 0 || publicTypes != 0 || publicExtensions != 0 {
		legacy, err := hasLegacySchema(ctx, conn)
		if err != nil {
			return "", schemaFailure(schemaErrorConnectivity, "prepare schema: identify legacy schema", err)
		}
		if legacy {
			return "", schemaFailure(schemaErrorLegacy, "legacy Milo schema objects are present", nil)
		}
		return "", schemaFailure(schemaErrorUnknown, fmt.Sprintf("unknown application objects are present (non-public objects: %d, public relations: %d, public routines: %d, public types: %d, public extensions: %d)", otherSchemaObjects, publicExtraObjects, publicFunctions, publicTypes, publicExtensions), nil)
	}
	if !markerExists && !gooseExists {
		return schemaBlank, nil
	}
	if !markerExists || !gooseExists {
		return "", schemaFailure(schemaErrorUnknown, "partial or ambiguous Milo schema markers are present", nil)
	}
	if err := verifyPivotMarker(ctx, conn); err != nil {
		return "", err
	}
	if err := verifyGooseHistory(ctx, conn); err != nil {
		return "", err
	}
	if err := verifyAuthSchema(ctx, conn); err != nil {
		return "", err
	}
	return schemaPivot, nil
}

func hasLegacySchema(ctx context.Context, conn *sql.Conn) (bool, error) {
	var found bool
	err := conn.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM pg_class c
			JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p')
			  AND c.relname = ANY($1::text[])
		)
	`, []string{
		"users", "sessions", "refresh_tokens", "provider_tokens", "oauth_states",
		"conversations", "messages", "unified_titles", "title_provider_ids", "watch_history",
		"user_preferences", "taste_quiz_responses", "title_metadata_cache", "feedback",
		"blocked_titles", "watchlist", "notification_preferences", "discover_actions",
		"provider_api_cache", "memory_facts", "memory_summaries", "memory_embeddings",
		"memory_events", "chat_session_states", "memory_proposals",
	}).Scan(&found)
	return found, err
}

func verifyPivotMarker(ctx context.Context, conn *sql.Conn) error {
	rows, err := conn.QueryContext(ctx, `
		SELECT a.attname, format_type(a.atttypid, a.atttypmod), a.attnotnull,
		       COALESCE(pg_get_expr(d.adbin, d.adrelid), ''), a.attnum
		FROM pg_attribute a
		LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
		WHERE a.attrelid = 'public.milo_schema'::regclass AND a.attnum > 0 AND NOT a.attisdropped
		ORDER BY a.attnum
	`)
	if err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect Milo marker columns", err)
	}
	type column struct {
		name, typ, defaultExpr string
		notNull                bool
	}
	var columns []column
	for rows.Next() {
		var c column
		var position int
		if err := rows.Scan(&c.name, &c.typ, &c.notNull, &c.defaultExpr, &position); err != nil {
			rows.Close()
			return schemaFailure(schemaErrorConnectivity, "prepare schema: read Milo marker columns", err)
		}
		columns = append(columns, c)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read Milo marker columns", err)
	}
	rows.Close()
	expected := []column{{"singleton", "boolean", "true", true}, {"schema_name", "text", "", true}, {"schema_version", "integer", "", true}}
	if len(columns) != len(expected) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: Milo schema marker has an unexpected shape", nil)
	}
	for i := range expected {
		if columns[i] != expected[i] {
			return schemaFailure(schemaErrorUnknown, "prepare schema: Milo schema marker has an unexpected shape", nil)
		}
	}
	constraintRows, err := conn.QueryContext(ctx, `
		SELECT contype, pg_get_constraintdef(oid)
		FROM pg_constraint WHERE conrelid = 'public.milo_schema'::regclass AND contype <> 'n'
	`)
	if err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect Milo marker constraints", err)
	}
	var constraints []string
	for constraintRows.Next() {
		var kind, definition string
		if err := constraintRows.Scan(&kind, &definition); err != nil {
			constraintRows.Close()
			return schemaFailure(schemaErrorConnectivity, "prepare schema: read Milo marker constraints", err)
		}
		constraints = append(constraints, kind+":"+definition)
	}
	if err := constraintRows.Err(); err != nil {
		constraintRows.Close()
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read Milo marker constraints", err)
	}
	constraintRows.Close()
	var version int
	if err := conn.QueryRowContext(ctx, `SELECT schema_version FROM public.milo_schema WHERE singleton`).Scan(&version); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read Milo schema version", err)
	}
	if version < 1 || version > 24 {
		return schemaFailure(schemaErrorUnknown, "prepare schema: Milo schema marker has an unsupported version", nil)
	}
	wantConstraints := map[string]bool{
		"p:PRIMARY KEY (singleton)":                             true,
		"c:CHECK (singleton)":                                   true,
		"c:CHECK ((schema_name = 'simkl'::text))":               true,
		fmt.Sprintf("c:CHECK ((schema_version = %d))", version): true,
	}
	if len(constraints) != len(wantConstraints) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: Milo schema marker constraints are incomplete", nil)
	}
	for _, constraint := range constraints {
		if !wantConstraints[constraint] {
			return schemaFailure(schemaErrorUnknown, "prepare schema: Milo schema marker constraints are unexpected", nil)
		}
	}
	var rowsFound int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM public.milo_schema WHERE singleton AND schema_name = 'simkl' AND schema_version BETWEEN 1 AND 24`).Scan(&rowsFound); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read Milo schema marker", err)
	}
	if rowsFound != 1 {
		return schemaFailure(schemaErrorUnknown, "prepare schema: Milo schema marker does not identify a supported SIMKL schema", nil)
	}
	return nil
}

func verifyGooseHistory(ctx context.Context, conn *sql.Conn) error {
	var schemaVersion int64
	if err := conn.QueryRowContext(ctx, `SELECT schema_version FROM public.milo_schema WHERE singleton`).Scan(&schemaVersion); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read schema version for Goose history", err)
	}
	rows, err := conn.QueryContext(ctx, `SELECT version_id, is_applied FROM public.goose_db_version ORDER BY id`)
	if err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read Goose history", err)
	}
	defer rows.Close()
	expected := [][2]int64{{0, 1}, {1, 1}}
	if schemaVersion == 2 {
		expected = append(expected, [2]int64{2, 1})
	}
	if schemaVersion == 3 {
		expected = append(expected, [2]int64{2, 1}, [2]int64{3, 1})
	}
	if schemaVersion == 4 {
		expected = append(expected, [2]int64{2, 1}, [2]int64{3, 1}, [2]int64{4, 1})
	}
	if schemaVersion == 5 {
		expected = append(expected, [2]int64{2, 1}, [2]int64{3, 1}, [2]int64{4, 1}, [2]int64{5, 1})
	}
	if schemaVersion == 6 {
		expected = append(expected, [2]int64{2, 1}, [2]int64{3, 1}, [2]int64{4, 1}, [2]int64{5, 1}, [2]int64{6, 1})
	}
	if schemaVersion == 7 {
		expected = append(expected, [2]int64{2, 1}, [2]int64{3, 1}, [2]int64{4, 1}, [2]int64{5, 1}, [2]int64{6, 1}, [2]int64{7, 1})
	}
	if schemaVersion == 8 {
		expected = append(expected, [2]int64{2, 1}, [2]int64{3, 1}, [2]int64{4, 1}, [2]int64{5, 1}, [2]int64{6, 1}, [2]int64{7, 1}, [2]int64{8, 1})
	}
	if schemaVersion == 9 {
		expected = append(expected, [2]int64{2, 1}, [2]int64{3, 1}, [2]int64{4, 1}, [2]int64{5, 1}, [2]int64{6, 1}, [2]int64{7, 1}, [2]int64{8, 1}, [2]int64{9, 1})
	}
	if schemaVersion == 10 {
		expected = append(expected, [2]int64{2, 1}, [2]int64{3, 1}, [2]int64{4, 1}, [2]int64{5, 1}, [2]int64{6, 1}, [2]int64{7, 1}, [2]int64{8, 1}, [2]int64{9, 1}, [2]int64{10, 1})
	}
	if schemaVersion == 11 {
		expected = append(expected, [2]int64{2, 1}, [2]int64{3, 1}, [2]int64{4, 1}, [2]int64{5, 1}, [2]int64{6, 1}, [2]int64{7, 1}, [2]int64{8, 1}, [2]int64{9, 1}, [2]int64{10, 1}, [2]int64{11, 1})
	}
	if schemaVersion == 12 {
		expected = append(expected, [2]int64{2, 1}, [2]int64{3, 1}, [2]int64{4, 1}, [2]int64{5, 1}, [2]int64{6, 1}, [2]int64{7, 1}, [2]int64{8, 1}, [2]int64{9, 1}, [2]int64{10, 1}, [2]int64{11, 1}, [2]int64{12, 1})
	}
	if schemaVersion == 13 {
		expected = append(expected, [2]int64{2, 1}, [2]int64{3, 1}, [2]int64{4, 1}, [2]int64{5, 1}, [2]int64{6, 1}, [2]int64{7, 1}, [2]int64{8, 1}, [2]int64{9, 1}, [2]int64{10, 1}, [2]int64{11, 1}, [2]int64{12, 1}, [2]int64{13, 1})
	}
	if schemaVersion == 14 {
		expected = append(expected, [2]int64{2, 1}, [2]int64{3, 1}, [2]int64{4, 1}, [2]int64{5, 1}, [2]int64{6, 1}, [2]int64{7, 1}, [2]int64{8, 1}, [2]int64{9, 1}, [2]int64{10, 1}, [2]int64{11, 1}, [2]int64{12, 1}, [2]int64{13, 1}, [2]int64{14, 1})
	}
	if schemaVersion == 15 {
		expected = append(expected, [2]int64{2, 1}, [2]int64{3, 1}, [2]int64{4, 1}, [2]int64{5, 1}, [2]int64{6, 1}, [2]int64{7, 1}, [2]int64{8, 1}, [2]int64{9, 1}, [2]int64{10, 1}, [2]int64{11, 1}, [2]int64{12, 1}, [2]int64{13, 1}, [2]int64{14, 1}, [2]int64{15, 1})
	}
	if schemaVersion == 16 {
		expected = append(expected, [2]int64{2, 1}, [2]int64{3, 1}, [2]int64{4, 1}, [2]int64{5, 1}, [2]int64{6, 1}, [2]int64{7, 1}, [2]int64{8, 1}, [2]int64{9, 1}, [2]int64{10, 1}, [2]int64{11, 1}, [2]int64{12, 1}, [2]int64{13, 1}, [2]int64{14, 1}, [2]int64{15, 1}, [2]int64{16, 1})
	}
	if schemaVersion == 17 {
		expected = append(expected, [2]int64{2, 1}, [2]int64{3, 1}, [2]int64{4, 1}, [2]int64{5, 1}, [2]int64{6, 1}, [2]int64{7, 1}, [2]int64{8, 1}, [2]int64{9, 1}, [2]int64{10, 1}, [2]int64{11, 1}, [2]int64{12, 1}, [2]int64{13, 1}, [2]int64{14, 1}, [2]int64{15, 1}, [2]int64{16, 1}, [2]int64{17, 1})
	}
	if schemaVersion >= 18 && schemaVersion <= 24 {
		for version := int64(2); version <= schemaVersion; version++ {
			expected = append(expected, [2]int64{version, 1})
		}
	}
	for _, want := range expected {
		if !rows.Next() {
			return schemaFailure(schemaErrorUnknown, "prepare schema: Goose history does not match the SIMKL foundation", nil)
		}
		var version int64
		var applied bool
		if err := rows.Scan(&version, &applied); err != nil {
			return schemaFailure(schemaErrorConnectivity, "prepare schema: read Goose history", err)
		}
		gotApplied := int64(0)
		if applied {
			gotApplied = 1
		}
		if version != want[0] || gotApplied != want[1] {
			return schemaFailure(schemaErrorUnknown, "prepare schema: Goose history does not match the SIMKL foundation", nil)
		}
	}
	if rows.Next() {
		return schemaFailure(schemaErrorUnknown, "prepare schema: Goose history contains unexpected versions", nil)
	}
	if err := rows.Err(); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read Goose history", err)
	}
	return nil
}

func verifyAuthSchema(ctx context.Context, conn *sql.Conn) error {
	var version int
	if err := conn.QueryRowContext(ctx, `SELECT schema_version FROM public.milo_schema WHERE singleton`).Scan(&version); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read schema version for auth tables", err)
	}
	var authTables int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relkind IN ('r','p') AND c.relname IN ('simkl_admin','auth_attempts','milo_sessions','simkl_invites','simkl_members')`).Scan(&authTables); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect auth tables", err)
	}
	if (version == 1 && authTables != 0) || (version == 2 && authTables != 3) || (version >= 3 && authTables != 5) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: auth tables do not match the Milo schema version", nil)
	}
	if version == 1 {
		return nil
	}
	type column struct{ table, name, typ, nullable string }
	expected := map[string]column{}
	add := func(table string, values ...column) {
		for _, value := range values {
			value.table = table
			expected[table+"."+value.name] = value
		}
	}
	add("simkl_admin",
		column{name: "singleton", typ: "bool", nullable: "NO"},
		column{name: "simkl_user_id", typ: "int8", nullable: "NO"},
		column{name: "access_token_ciphertext", typ: "text", nullable: "NO"},
		column{name: "refresh_token_ciphertext", typ: "text", nullable: "NO"},
		column{name: "access_expires_at", typ: "timestamptz", nullable: "NO"},
		column{name: "updated_at", typ: "timestamptz", nullable: "NO"},
	)
	if version >= 15 {
		add("simkl_admin", column{name: "taste_memory_enabled", typ: "bool", nullable: "NO"})
	}
	add("auth_attempts",
		column{name: "id", typ: "uuid", nullable: "NO"}, column{name: "state_hash", typ: "bytea", nullable: "NO"},
		column{name: "device_challenge", typ: "text", nullable: "NO"}, column{name: "device_verifier_ciphertext", typ: "text", nullable: "YES"},
		column{name: "mode", typ: "text", nullable: "NO"}, column{name: "status", typ: "text", nullable: "NO"},
		column{name: "authorization_code_ciphertext", typ: "text", nullable: "YES"}, column{name: "simkl_user_id", typ: "int8", nullable: "YES"},
		column{name: "created_at", typ: "timestamptz", nullable: "NO"},
		column{name: "expires_at", typ: "timestamptz", nullable: "NO"},
	)
	if version >= 3 {
		add("auth_attempts", column{name: "invite_id", typ: "uuid", nullable: "YES"})
		add("simkl_invites",
			column{name: "id", typ: "uuid", nullable: "NO"}, column{name: "code_hash", typ: "bytea", nullable: "NO"},
			column{name: "status", typ: "text", nullable: "NO"}, column{name: "expires_at", typ: "timestamptz", nullable: "NO"},
			column{name: "created_at", typ: "timestamptz", nullable: "NO"}, column{name: "used_at", typ: "timestamptz", nullable: "YES"},
			column{name: "used_by", typ: "int8", nullable: "YES"}, column{name: "revoked_at", typ: "timestamptz", nullable: "YES"},
		)
		add("simkl_members",
			column{name: "simkl_user_id", typ: "int8", nullable: "NO"}, column{name: "name", typ: "text", nullable: "NO"},
			column{name: "access_token_ciphertext", typ: "text", nullable: "YES"}, column{name: "refresh_token_ciphertext", typ: "text", nullable: "YES"},
			column{name: "access_expires_at", typ: "timestamptz", nullable: "YES"}, column{name: "status", typ: "text", nullable: "NO"},
			column{name: "invite_id", typ: "uuid", nullable: "NO"}, column{name: "created_at", typ: "timestamptz", nullable: "NO"},
			column{name: "updated_at", typ: "timestamptz", nullable: "NO"}, column{name: "revoked_at", typ: "timestamptz", nullable: "YES"},
		)
		if version >= 15 {
			add("simkl_members", column{name: "taste_memory_enabled", typ: "bool", nullable: "NO"})
		}
	}
	add("milo_sessions",
		column{name: "token_hash", typ: "bytea", nullable: "NO"}, column{name: "simkl_user_id", typ: "int8", nullable: "NO"},
		column{name: "created_at", typ: "timestamptz", nullable: "NO"}, column{name: "expires_at", typ: "timestamptz", nullable: "NO"},
		column{name: "revoked_at", typ: "timestamptz", nullable: "YES"},
	)
	tables := []string{"simkl_admin", "auth_attempts", "milo_sessions"}
	if version >= 3 {
		tables = append(tables, "simkl_invites", "simkl_members")
	}
	rows, err := conn.QueryContext(ctx, `SELECT table_name,column_name,udt_name,is_nullable FROM information_schema.columns WHERE table_schema='public' AND table_name = ANY($1::text[])`, tables)
	if err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect auth table columns", err)
	}
	seen := make(map[string]bool, len(expected))
	for rows.Next() {
		var got column
		if err := rows.Scan(&got.table, &got.name, &got.typ, &got.nullable); err != nil {
			rows.Close()
			return schemaFailure(schemaErrorConnectivity, "prepare schema: read auth table columns", err)
		}
		key := got.table + "." + got.name
		want, ok := expected[key]
		if !ok || want != got || seen[key] {
			rows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: auth table columns do not match the supported schema", nil)
		}
		seen[key] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read auth table columns", err)
	}
	rows.Close()
	if len(seen) != len(expected) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: auth table columns are incomplete", nil)
	}
	expectedConstraints := map[string]string{
		"simkl_admin.simkl_admin_pkey":               "p:primarykeysingleton",
		"simkl_admin.simkl_admin_simkl_user_id_key":  "u:uniquesimkl_user_id",
		"simkl_admin.simkl_admin_singleton_check":    "c:checksingleton",
		"auth_attempts.auth_attempts_pkey":           "p:primarykeyid",
		"auth_attempts.auth_attempts_state_hash_key": "u:uniquestate_hash",
		"auth_attempts.auth_attempts_mode_check":     "c:checkmode=anyarray['login'::text,'setup'::text,'recovery'::text]",
		"auth_attempts.auth_attempts_status_check":   "c:checkstatus=anyarray['pending'::text,'callback_received'::text,'processing'::text,'complete'::text,'denied'::text,'cancelled'::text,'expired'::text]",
		"milo_sessions.milo_sessions_pkey":           "p:primarykeytoken_hash",
	}
	if version >= 3 {
		expectedConstraints["auth_attempts.auth_attempts_mode_check"] = "c:checkmode=anyarray['login'::text,'setup'::text,'recovery'::text,'invite'::text]"
		expectedConstraints["auth_attempts.auth_attempts_invite_id_fkey"] = "f:foreignkeyinvite_idreferencessimkl_invitesid"
		expectedConstraints["simkl_invites.simkl_invites_pkey"] = "p:primarykeyid"
		expectedConstraints["simkl_invites.simkl_invites_code_hash_key"] = "u:uniquecode_hash"
		expectedConstraints["simkl_invites.simkl_invites_status_check"] = "c:checkstatus=anyarray['active'::text,'used'::text,'revoked'::text]"
		expectedConstraints["simkl_members.simkl_members_pkey"] = "p:primarykeysimkl_user_id"
		expectedConstraints["simkl_members.simkl_members_invite_id_key"] = "u:uniqueinvite_id"
		expectedConstraints["simkl_members.simkl_members_invite_id_fkey"] = "f:foreignkeyinvite_idreferencessimkl_invitesid"
		expectedConstraints["simkl_members.simkl_members_status_check"] = "c:checkstatus=anyarray['active'::text,'revoked'::text]"
		expectedConstraints["simkl_members.simkl_members_check"] = "c:checkstatus='active'::textandaccess_token_ciphertextisnotnullandrefresh_token_ciphertextisnotnullandaccess_expires_atisnotnullandrevoked_atisnullorstatus='revoked'::textandaccess_token_ciphertextisnullandrefresh_token_ciphertextisnullandaccess_expires_atisnullandrevoked_atisnotnull"
	}
	constraintTables := []string{"public.simkl_admin", "public.auth_attempts", "public.milo_sessions"}
	if version >= 3 {
		constraintTables = append(constraintTables, "public.simkl_invites", "public.simkl_members")
	}
	constraintRows, err := conn.QueryContext(ctx, `SELECT c.conrelid::regclass::text,c.conname,c.contype,pg_get_constraintdef(c.oid) FROM pg_constraint c WHERE c.connamespace='public'::regnamespace AND c.contype <> 'n' AND c.conrelid = ANY($1::regclass[])`, constraintTables)
	if err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect auth constraints", err)
	}
	seenConstraints := make(map[string]bool, len(expectedConstraints))
	for constraintRows.Next() {
		var table, name, kind, definition string
		if err := constraintRows.Scan(&table, &name, &kind, &definition); err != nil {
			constraintRows.Close()
			return schemaFailure(schemaErrorConnectivity, "prepare schema: read auth constraints", err)
		}
		key := strings.TrimPrefix(table, "public.") + "." + name
		got := kind + ":" + normalizeSchemaExpression(definition)
		if expectedConstraints[key] != got || seenConstraints[key] {
			constraintRows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: auth constraints do not match the supported schema", nil)
		}
		seenConstraints[key] = true
	}
	if err := constraintRows.Err(); err != nil {
		constraintRows.Close()
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read auth constraints", err)
	}
	constraintRows.Close()
	if len(seenConstraints) != len(expectedConstraints) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: auth constraints are incomplete", nil)
	}
	expectedIndexes := map[string]struct {
		table  string
		unique bool
	}{
		"simkl_admin_pkey":              {"simkl_admin", true},
		"simkl_admin_simkl_user_id_key": {"simkl_admin", true},
		"auth_attempts_pkey":            {"auth_attempts", true},
		"auth_attempts_state_hash_key":  {"auth_attempts", true},
		"auth_attempts_expiry_idx":      {"auth_attempts", false},
		"auth_recovery_single_open_idx": {"auth_attempts", true},
		"milo_sessions_pkey":            {"milo_sessions", true},
	}
	indexTables := []string{"simkl_admin", "auth_attempts", "milo_sessions"}
	if version >= 3 {
		expectedIndexes["auth_attempts_invite_expiry_idx"] = struct {
			table  string
			unique bool
		}{"auth_attempts", false}
		expectedIndexes["simkl_invites_pkey"] = struct {
			table  string
			unique bool
		}{"simkl_invites", true}
		expectedIndexes["simkl_invites_code_hash_key"] = struct {
			table  string
			unique bool
		}{"simkl_invites", true}
		expectedIndexes["simkl_invites_expiry_idx"] = struct {
			table  string
			unique bool
		}{"simkl_invites", false}
		expectedIndexes["simkl_members_pkey"] = struct {
			table  string
			unique bool
		}{"simkl_members", true}
		expectedIndexes["simkl_members_invite_id_key"] = struct {
			table  string
			unique bool
		}{"simkl_members", true}
		indexTables = append(indexTables, "simkl_invites", "simkl_members")
	}
	indexRows, err := conn.QueryContext(ctx, `SELECT t.relname,idx.relname,i.indisunique,i.indisvalid,i.indisready,pg_get_indexdef(i.indexrelid),COALESCE(pg_get_expr(i.indpred,i.indrelid),'') FROM pg_index i JOIN pg_class idx ON idx.oid=i.indexrelid JOIN pg_class t ON t.oid=i.indrelid JOIN pg_namespace n ON n.oid=t.relnamespace WHERE n.nspname='public' AND t.relname = ANY($1::text[])`, indexTables)
	if err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect auth indexes", err)
	}
	seenIndexes := make(map[string]bool, len(expectedIndexes))
	for indexRows.Next() {
		var table, name, definition, predicate string
		var unique, valid, ready bool
		if err := indexRows.Scan(&table, &name, &unique, &valid, &ready, &definition, &predicate); err != nil {
			indexRows.Close()
			return schemaFailure(schemaErrorConnectivity, "prepare schema: read auth indexes", err)
		}
		want, ok := expectedIndexes[name]
		if !ok || want.table != table || want.unique != unique || !valid || !ready || seenIndexes[name] {
			indexRows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: auth indexes do not match the supported schema", nil)
		}
		if name == "auth_attempts_expiry_idx" && (!strings.Contains(definition, "(expires_at)") || predicate != "") {
			indexRows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: auth expiry index is unexpected", nil)
		}
		if name == "auth_attempts_invite_expiry_idx" && (!strings.Contains(definition, "(invite_id, expires_at)") || predicate != "") {
			indexRows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: invite attempt index is unexpected", nil)
		}
		if name == "simkl_invites_expiry_idx" && (!strings.Contains(definition, "(expires_at)") || predicate != "") {
			indexRows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: invite expiry index is unexpected", nil)
		}
		if name == "auth_recovery_single_open_idx" && (!strings.Contains(definition, "(mode)") || normalizeSchemaExpression(predicate) != "mode='recovery'::textandstatus=anyarray['pending'::text,'callback_received'::text,'processing'::text]") {
			indexRows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: recovery serialization index is missing or unexpected", nil)
		}
		seenIndexes[name] = true
	}
	if err := indexRows.Err(); err != nil {
		indexRows.Close()
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read auth indexes", err)
	}
	indexRows.Close()
	if len(seenIndexes) != len(expectedIndexes) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: auth indexes are incomplete", nil)
	}
	if version >= 4 {
		return verifyLibrarySchema(ctx, conn, version)
	}
	return nil
}

func verifyLibrarySchema(ctx context.Context, conn *sql.Conn, version int) error {
	var tableCount int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relkind IN ('r','p') AND c.relname IN ('simkl_library_sync','simkl_library_items')`).Scan(&tableCount); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect library tables", err)
	}
	if tableCount != 2 {
		return schemaFailure(schemaErrorUnknown, "prepare schema: library tables do not match the Milo schema version", nil)
	}
	type column struct{ table, name, typ, nullable string }
	expected := map[string]column{}
	add := func(table string, values ...column) {
		for _, value := range values {
			value.table = table
			expected[table+"."+value.name] = value
		}
	}
	add("simkl_library_sync",
		column{name: "simkl_user_id", typ: "int8", nullable: "NO"},
		column{name: "activity_cursor", typ: "timestamptz", nullable: "YES"},
		column{name: "last_success_at", typ: "timestamptz", nullable: "YES"},
		column{name: "last_attempt_at", typ: "timestamptz", nullable: "YES"},
		column{name: "retry_at", typ: "timestamptz", nullable: "YES"},
		column{name: "updated_at", typ: "timestamptz", nullable: "NO"},
	)
	if version >= 13 {
		add("simkl_library_sync", column{name: "account_tier", typ: "text", nullable: "NO"})
	}
	if version >= 6 {
		add("simkl_library_sync", column{name: "projection_dirty", typ: "bool", nullable: "NO"})
	}
	add("simkl_library_items",
		column{name: "simkl_user_id", typ: "int8", nullable: "NO"},
		column{name: "media_type", typ: "text", nullable: "NO"},
		column{name: "simkl_item_id", typ: "int8", nullable: "NO"},
		column{name: "title", typ: "text", nullable: "NO"},
		column{name: "status", typ: "text", nullable: "NO"},
		column{name: "updated_at", typ: "timestamptz", nullable: "NO"},
	)
	if version >= 5 {
		add("simkl_library_items",
			column{name: "last_watched_at", typ: "timestamptz", nullable: "YES"},
			column{name: "next_watch_marker", typ: "text", nullable: "YES"},
			column{name: "next_watch_state", typ: "text", nullable: "NO"},
			column{name: "next_watch_title", typ: "text", nullable: "YES"},
			column{name: "next_watch_season", typ: "int4", nullable: "YES"},
			column{name: "next_watch_number", typ: "int4", nullable: "YES"},
			column{name: "next_watch_numbering", typ: "text", nullable: "YES"},
			column{name: "next_watch_air_date", typ: "date", nullable: "YES"},
		)
	}
	if version >= 12 {
		add("simkl_library_items", column{name: "poster_url", typ: "text", nullable: "YES"})
	}
	if version >= 17 {
		add("simkl_library_sync", column{name: "ratings_projected_at", typ: "timestamptz", nullable: "YES"})
		add("simkl_library_items", column{name: "user_rating", typ: "int2", nullable: "YES"})
	}
	rows, err := conn.QueryContext(ctx, `SELECT table_name,column_name,udt_name,is_nullable FROM information_schema.columns WHERE table_schema='public' AND table_name = ANY($1::text[])`, []string{"simkl_library_sync", "simkl_library_items"})
	if err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect library columns", err)
	}
	seen := make(map[string]bool, len(expected))
	for rows.Next() {
		var got column
		if err := rows.Scan(&got.table, &got.name, &got.typ, &got.nullable); err != nil {
			rows.Close()
			return schemaFailure(schemaErrorConnectivity, "prepare schema: read library columns", err)
		}
		key := got.table + "." + got.name
		if want, ok := expected[key]; !ok || want != got || seen[key] {
			rows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: library columns do not match the supported schema", nil)
		}
		seen[key] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read library columns", err)
	}
	rows.Close()
	if len(seen) != len(expected) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: library columns are incomplete", nil)
	}
	expectedConstraints := map[string]string{
		"simkl_library_sync.simkl_library_sync_pkey":                  "p:primarykeysimkl_user_id",
		"simkl_library_sync.simkl_library_sync_simkl_user_id_check":   "c:checksimkl_user_id>0",
		"simkl_library_items.simkl_library_items_pkey":                "p:primarykeysimkl_user_id,media_type,simkl_item_id",
		"simkl_library_items.simkl_library_items_simkl_user_id_check": "c:checksimkl_user_id>0",
		"simkl_library_items.simkl_library_items_media_type_check":    "c:checkmedia_type=anyarray['movie'::text,'show'::text,'anime'::text]",
		"simkl_library_items.simkl_library_items_simkl_item_id_check": "c:checksimkl_item_id>0",
		"simkl_library_items.simkl_library_items_status_check":        "c:checkstatus=anyarray['watching'::text,'completed'::text,'plantowatch'::text,'hold'::text,'dropped'::text]",
	}
	if version >= 5 {
		expectedConstraints["simkl_library_items.simkl_library_items_next_watch_state_check"] = "c:checknext_watch_state=anyarray['ready'::text,'no_eligible_episode'::text,'unsupported'::text]"
		expectedConstraints["simkl_library_items.simkl_library_items_next_watch_numbering_check"] = "c:checknext_watch_numbering=anyarray['season'::text,'absolute'::text]"
		expectedConstraints["simkl_library_items.simkl_library_items_next_watch_ready_check"] = "c:checknext_watch_state<>'ready'::textornext_watch_markerisnotnullandnext_watch_numberisnotnullandnext_watch_number>0andnext_watch_numberingisnotnullandnext_watch_numbering='absolute'::textornext_watch_numbering='season'::textandnext_watch_seasonisnotnullandnext_watch_season>0"
	}
	if version >= 13 {
		expectedConstraints["simkl_library_sync.simkl_library_sync_account_tier_check"] = "c:checkaccount_tier=anyarray['free'::text,'pro'::text,'vip'::text,'unknown'::text]"
	}
	if version >= 17 {
		expectedConstraints["simkl_library_items.simkl_library_items_user_rating_check"] = "c:checkuser_rating>=1anduser_rating<=10"
	}
	constraintRows, err := conn.QueryContext(ctx, `SELECT c.conrelid::regclass::text,c.conname,c.contype,pg_get_constraintdef(c.oid) FROM pg_constraint c WHERE c.connamespace='public'::regnamespace AND c.contype <> 'n' AND c.conrelid = ANY($1::regclass[])`, []string{"public.simkl_library_sync", "public.simkl_library_items"})
	if err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect library constraints", err)
	}
	seenConstraints := make(map[string]bool, len(expectedConstraints))
	for constraintRows.Next() {
		var table, name, kind, definition string
		if err := constraintRows.Scan(&table, &name, &kind, &definition); err != nil {
			constraintRows.Close()
			return schemaFailure(schemaErrorConnectivity, "prepare schema: read library constraints", err)
		}
		key := strings.TrimPrefix(table, "public.") + "." + name
		got := kind + ":" + normalizeSchemaExpression(definition)
		if expectedConstraints[key] != got || seenConstraints[key] {
			constraintRows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: library constraints do not match the supported schema", nil)
		}
		seenConstraints[key] = true
	}
	if err := constraintRows.Err(); err != nil {
		constraintRows.Close()
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read library constraints", err)
	}
	constraintRows.Close()
	if len(seenConstraints) != len(expectedConstraints) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: library constraints are incomplete", nil)
	}
	expectedIndexes := map[string]struct {
		table  string
		unique bool
	}{
		"simkl_library_sync_pkey":                  {"simkl_library_sync", true},
		"simkl_library_items_pkey":                 {"simkl_library_items", true},
		"simkl_library_items_user_type_status_idx": {"simkl_library_items", false},
	}
	indexRows, err := conn.QueryContext(ctx, `SELECT t.relname,idx.relname,i.indisunique,i.indisvalid,i.indisready,pg_get_indexdef(i.indexrelid),COALESCE(pg_get_expr(i.indpred,i.indrelid),'') FROM pg_index i JOIN pg_class idx ON idx.oid=i.indexrelid JOIN pg_class t ON t.oid=i.indrelid JOIN pg_namespace n ON n.oid=t.relnamespace WHERE n.nspname='public' AND t.relname = ANY($1::text[])`, []string{"simkl_library_sync", "simkl_library_items"})
	if err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect library indexes", err)
	}
	seenIndexes := make(map[string]bool, len(expectedIndexes))
	for indexRows.Next() {
		var table, name, definition, predicate string
		var unique, valid, ready bool
		if err := indexRows.Scan(&table, &name, &unique, &valid, &ready, &definition, &predicate); err != nil {
			indexRows.Close()
			return schemaFailure(schemaErrorConnectivity, "prepare schema: read library indexes", err)
		}
		want, ok := expectedIndexes[name]
		if !ok || want.table != table || want.unique != unique || !valid || !ready || seenIndexes[name] {
			indexRows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: library indexes do not match the supported schema", nil)
		}
		if name == "simkl_library_items_user_type_status_idx" && (!strings.Contains(definition, "(simkl_user_id, media_type, status)") || predicate != "") {
			indexRows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: library lookup index is unexpected", nil)
		}
		seenIndexes[name] = true
	}
	if err := indexRows.Err(); err != nil {
		indexRows.Close()
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read library indexes", err)
	}
	indexRows.Close()
	if len(seenIndexes) != len(expectedIndexes) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: library indexes are incomplete", nil)
	}
	if version >= 6 {
		if err := verifyEpisodeOperationSchema(ctx, conn); err != nil {
			return err
		}
	}
	if version >= 7 {
		if err := verifyCommandConfirmationSchema(ctx, conn); err != nil {
			return err
		}
	}
	if version >= 8 {
		if err := verifyWatchlistOperationSchema(ctx, conn); err != nil {
			return err
		}
	}
	if version >= 9 {
		if err := verifyConversationThreadSchema(ctx, conn); err != nil {
			return err
		}
		if version >= 10 {
			if err := verifyConversationProposalSchema(ctx, conn); err != nil {
				return err
			}
			if version >= 14 {
				if err := verifyTastePreferenceSchema(ctx, conn); err != nil {
					return err
				}
				if version >= 16 {
					if version >= 17 {
						if err := verifyTasteProposalSchema(ctx, conn); err != nil {
							return err
						}
						if version >= 19 {
							return verifyTonightPickSchema(ctx, conn, int(version))
						}
						return nil
					}
					return verifyTasteProposalSchema(ctx, conn)
				}
				return nil
			}
			return nil
		}
		var proposals int
		if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_class WHERE relnamespace='public'::regnamespace AND relkind IN ('r','p') AND relname='simkl_conversation_proposals'`).Scan(&proposals); err != nil {
			return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect conversation proposals", err)
		}
		if proposals != 0 {
			return schemaFailure(schemaErrorUnknown, "prepare schema: conversation proposal table is unexpected", nil)
		}
		return nil
	}
	var conversationTables int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relkind IN ('r','p') AND c.relname = ANY($1::text[])`, []string{"simkl_conversation_threads", "simkl_conversation_turns"}).Scan(&conversationTables); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect conversation tables", err)
	}
	if conversationTables != 0 {
		return schemaFailure(schemaErrorUnknown, "prepare schema: conversation tables are unexpected for this schema version", nil)
	}
	var watchlistTables int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relkind IN ('r','p') AND c.relname='simkl_watchlist_operations'`).Scan(&watchlistTables); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect watchlist operation table", err)
	}
	if watchlistTables != 0 {
		return schemaFailure(schemaErrorUnknown, "prepare schema: watchlist operation table is unexpected for this schema version", nil)
	}
	if version >= 7 {
		return nil
	}
	var commandTables int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relkind IN ('r','p') AND c.relname='simkl_command_confirmations'`).Scan(&commandTables); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect command confirmation table", err)
	}
	if commandTables != 0 {
		return schemaFailure(schemaErrorUnknown, "prepare schema: command confirmation table is unexpected for this schema version", nil)
	}
	if version >= 6 {
		return nil
	}
	var operationTables int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relkind IN ('r','p') AND c.relname='simkl_episode_operations'`).Scan(&operationTables); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect episode operation table", err)
	}
	if operationTables != 0 {
		return schemaFailure(schemaErrorUnknown, "prepare schema: episode operation table is unexpected for this schema version", nil)
	}
	return nil
}

func verifyEpisodeOperationSchema(ctx context.Context, conn *sql.Conn) error {
	type column struct{ name, typ, nullable string }
	wantColumns := []column{
		{name: "id", typ: "uuid", nullable: "NO"},
		{name: "simkl_user_id", typ: "int8", nullable: "NO"},
		{name: "media_type", typ: "text", nullable: "NO"},
		{name: "simkl_item_id", typ: "int8", nullable: "NO"},
		{name: "numbering", typ: "text", nullable: "NO"},
		{name: "season", typ: "int4", nullable: "YES"},
		{name: "episode_number", typ: "int4", nullable: "NO"},
		{name: "state", typ: "text", nullable: "NO"},
		{name: "verified_unwatched_at", typ: "timestamptz", nullable: "YES"},
		{name: "retry_at", typ: "timestamptz", nullable: "YES"},
		{name: "created_at", typ: "timestamptz", nullable: "NO"},
		{name: "updated_at", typ: "timestamptz", nullable: "NO"},
	}
	rows, err := conn.QueryContext(ctx, `SELECT column_name,udt_name,is_nullable FROM information_schema.columns WHERE table_schema='public' AND table_name='simkl_episode_operations' ORDER BY ordinal_position`)
	if err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect episode operation columns", err)
	}
	seen := 0
	for rows.Next() {
		var got column
		if err := rows.Scan(&got.name, &got.typ, &got.nullable); err != nil {
			rows.Close()
			return schemaFailure(schemaErrorConnectivity, "prepare schema: read episode operation columns", err)
		}
		if seen >= len(wantColumns) || got != wantColumns[seen] {
			rows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: episode operation columns do not match the supported schema", nil)
		}
		seen++
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read episode operation columns", err)
	}
	rows.Close()
	if seen != len(wantColumns) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: episode operation columns are incomplete", nil)
	}
	wantConstraints := map[string]string{
		"simkl_episode_operations_pkey":                 "p:primarykeyid",
		"simkl_episode_operations_simkl_user_id_check":  "c:checksimkl_user_id>0",
		"simkl_episode_operations_media_type_check":     "c:checkmedia_type=anyarray['show'::text,'anime'::text]",
		"simkl_episode_operations_simkl_item_id_check":  "c:checksimkl_item_id>0",
		"simkl_episode_operations_numbering_check":      "c:checknumbering=anyarray['season'::text,'absolute'::text]",
		"simkl_episode_operations_episode_number_check": "c:checkepisode_number>0",
		"simkl_episode_operations_state_check":          "c:checkstate=anyarray['accepted'::text,'already_watched'::text,'rejected'::text,'temporarily_unavailable'::text,'uncertain'::text]",
		"simkl_episode_operations_target_check":         "c:checkmedia_type='show'::textandnumbering='season'::textandseasonisnotnullandseason>0ormedia_type='anime'::textandnumbering='absolute'::textandseasonisnull",
	}
	constraintRows, err := conn.QueryContext(ctx, `SELECT conname,contype,pg_get_constraintdef(oid) FROM pg_constraint WHERE connamespace='public'::regnamespace AND conrelid='public.simkl_episode_operations'::regclass AND contype <> 'n'`)
	if err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect episode operation constraints", err)
	}
	seenConstraints := 0
	for constraintRows.Next() {
		var name, kind, definition string
		if err := constraintRows.Scan(&name, &kind, &definition); err != nil {
			constraintRows.Close()
			return schemaFailure(schemaErrorConnectivity, "prepare schema: read episode operation constraints", err)
		}
		if want, ok := wantConstraints[name]; !ok || want != kind+":"+normalizeSchemaExpression(definition) {
			constraintRows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: episode operation constraints do not match the supported schema", nil)
		}
		seenConstraints++
	}
	if err := constraintRows.Err(); err != nil {
		constraintRows.Close()
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read episode operation constraints", err)
	}
	constraintRows.Close()
	if seenConstraints != len(wantConstraints) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: episode operation constraints are incomplete", nil)
	}
	var indexCount int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_index i JOIN pg_class t ON t.oid=i.indrelid JOIN pg_namespace n ON n.oid=t.relnamespace WHERE n.nspname='public' AND t.relname='simkl_episode_operations'`).Scan(&indexCount); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect episode operation indexes", err)
	}
	if indexCount != 2 {
		return schemaFailure(schemaErrorUnknown, "prepare schema: episode operation indexes are incomplete", nil)
	}
	var targetIndex string
	if err := conn.QueryRowContext(ctx, `SELECT pg_get_indexdef(i.indexrelid) FROM pg_index i JOIN pg_class idx ON idx.oid=i.indexrelid WHERE idx.relname='simkl_episode_operations_target_idx' AND i.indisunique AND i.indisvalid AND i.indisready`).Scan(&targetIndex); err != nil {
		return schemaFailure(schemaErrorUnknown, "prepare schema: episode operation target index is invalid", err)
	}
	if normalizeSchemaExpression(targetIndex) != "createuniqueindexsimkl_episode_operations_target_idxonpublic.simkl_episode_operationsusingbtreesimkl_user_id,media_type,simkl_item_id,numbering,coalesceseason,0,episode_number" {
		return schemaFailure(schemaErrorUnknown, "prepare schema: episode operation target index is unexpected", nil)
	}
	return nil
}

func verifyCommandConfirmationSchema(ctx context.Context, conn *sql.Conn) error {
	type column struct{ name, typ, nullable string }
	wantColumns := []column{
		{"id", "uuid", "NO"}, {"session_token_hash", "bytea", "NO"}, {"simkl_user_id", "int8", "NO"},
		{"media_type", "text", "NO"}, {"simkl_item_id", "int8", "NO"}, {"numbering", "text", "NO"},
		{"season", "int4", "YES"}, {"episode_number", "int4", "NO"}, {"series_title", "text", "NO"},
		{"status", "text", "NO"}, {"operation_id", "uuid", "YES"}, {"expires_at", "timestamptz", "NO"},
		{"created_at", "timestamptz", "NO"},
	}
	rows, err := conn.QueryContext(ctx, `SELECT column_name,udt_name,is_nullable FROM information_schema.columns WHERE table_schema='public' AND table_name='simkl_command_confirmations' ORDER BY ordinal_position`)
	if err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect command confirmation columns", err)
	}
	seen := 0
	for rows.Next() {
		var got column
		if err := rows.Scan(&got.name, &got.typ, &got.nullable); err != nil {
			rows.Close()
			return schemaFailure(schemaErrorConnectivity, "prepare schema: read command confirmation columns", err)
		}
		if seen >= len(wantColumns) || got != wantColumns[seen] {
			rows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: command confirmation columns do not match the supported schema", nil)
		}
		seen++
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read command confirmation columns", err)
	}
	rows.Close()
	if seen != len(wantColumns) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: command confirmation columns are incomplete", nil)
	}
	wantConstraints := map[string]string{
		"simkl_command_confirmations_pkey":                    "p:primarykeyid",
		"simkl_command_confirmations_session_token_hash_fkey": "f:foreignkeysession_token_hashreferencesmilo_sessionstoken_hashondeletecascade",
		"simkl_command_confirmations_simkl_user_id_check":     "c:checksimkl_user_id>0",
		"simkl_command_confirmations_media_type_check":        "c:checkmedia_type=anyarray['show'::text,'anime'::text]",
		"simkl_command_confirmations_simkl_item_id_check":     "c:checksimkl_item_id>0",
		"simkl_command_confirmations_numbering_check":         "c:checknumbering=anyarray['season'::text,'absolute'::text]",
		"simkl_command_confirmations_episode_number_check":    "c:checkepisode_number>0",
		"simkl_command_confirmations_status_check":            "c:checkstatus=anyarray['pending'::text,'claimed'::text,'canceled'::text]",
		"simkl_command_confirmations_operation_id_fkey":       "f:foreignkeyoperation_idreferencessimkl_episode_operationsid",
		"simkl_command_confirmations_target_check":            "c:checkmedia_type='show'::textandnumbering='season'::textandseasonisnotnullandseason>0ormedia_type='anime'::textandnumbering='absolute'::textandseasonisnull",
		"simkl_command_confirmations_claim_check":             "c:checkstatus=anyarray['pending'::text,'canceled'::text]andoperation_idisnullorstatus='claimed'::textandoperation_idisnotnull",
	}
	constraintRows, err := conn.QueryContext(ctx, `SELECT conname,contype,pg_get_constraintdef(oid) FROM pg_constraint WHERE connamespace='public'::regnamespace AND conrelid='public.simkl_command_confirmations'::regclass AND contype <> 'n'`)
	if err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect command confirmation constraints", err)
	}
	seenConstraints := 0
	for constraintRows.Next() {
		var name, kind, definition string
		if err := constraintRows.Scan(&name, &kind, &definition); err != nil {
			constraintRows.Close()
			return schemaFailure(schemaErrorConnectivity, "prepare schema: read command confirmation constraints", err)
		}
		if want, ok := wantConstraints[name]; !ok || want != kind+":"+normalizeSchemaExpression(definition) {
			constraintRows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: command confirmation constraints do not match the supported schema", nil)
		}
		seenConstraints++
	}
	if err := constraintRows.Err(); err != nil {
		constraintRows.Close()
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read command confirmation constraints", err)
	}
	constraintRows.Close()
	if seenConstraints != len(wantConstraints) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: command confirmation constraints are incomplete", nil)
	}
	var indexes int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_index i JOIN pg_class t ON t.oid=i.indrelid JOIN pg_namespace n ON n.oid=t.relnamespace WHERE n.nspname='public' AND t.relname='simkl_command_confirmations'`).Scan(&indexes); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect command confirmation indexes", err)
	}
	if indexes != 2 {
		return schemaFailure(schemaErrorUnknown, "prepare schema: command confirmation indexes are incomplete", nil)
	}
	var expiryIndex string
	if err := conn.QueryRowContext(ctx, `SELECT pg_get_indexdef(i.indexrelid) FROM pg_index i JOIN pg_class idx ON idx.oid=i.indexrelid WHERE idx.relname='simkl_command_confirmations_expiry_idx' AND i.indisvalid AND i.indisready`).Scan(&expiryIndex); err != nil {
		return schemaFailure(schemaErrorUnknown, "prepare schema: command confirmation expiry index is invalid", err)
	}
	if normalizeSchemaExpression(expiryIndex) != "createindexsimkl_command_confirmations_expiry_idxonpublic.simkl_command_confirmationsusingbtreeexpires_at" {
		return schemaFailure(schemaErrorUnknown, "prepare schema: command confirmation expiry index is unexpected", nil)
	}
	return nil
}

func verifyWatchlistOperationSchema(ctx context.Context, conn *sql.Conn) error {
	var tableCount int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relkind IN ('r','p') AND c.relname='simkl_watchlist_operations'`).Scan(&tableCount); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect watchlist operation table", err)
	}
	if tableCount != 1 {
		return schemaFailure(schemaErrorUnknown, "prepare schema: watchlist operation table is missing", nil)
	}
	type column struct{ name, typ, nullable string }
	wantColumns := []column{
		{name: "id", typ: "uuid", nullable: "NO"},
		{name: "simkl_user_id", typ: "int8", nullable: "NO"},
		{name: "media_type", typ: "text", nullable: "NO"},
		{name: "simkl_item_id", typ: "int8", nullable: "NO"},
		{name: "requested_status", typ: "text", nullable: "NO"},
		{name: "expected_status", typ: "text", nullable: "YES"},
		{name: "actual_status", typ: "text", nullable: "YES"},
		{name: "state", typ: "text", nullable: "NO"},
		{name: "retry_at", typ: "timestamptz", nullable: "YES"},
		{name: "verified_unset_at", typ: "timestamptz", nullable: "YES"},
		{name: "created_at", typ: "timestamptz", nullable: "NO"},
		{name: "updated_at", typ: "timestamptz", nullable: "NO"},
	}
	rows, err := conn.QueryContext(ctx, `SELECT column_name,udt_name,is_nullable FROM information_schema.columns WHERE table_schema='public' AND table_name='simkl_watchlist_operations' ORDER BY ordinal_position`)
	if err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect watchlist operation columns", err)
	}
	seen := 0
	for rows.Next() {
		var got column
		if err := rows.Scan(&got.name, &got.typ, &got.nullable); err != nil {
			rows.Close()
			return schemaFailure(schemaErrorConnectivity, "prepare schema: read watchlist operation columns", err)
		}
		if seen >= len(wantColumns) || got != wantColumns[seen] {
			rows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: watchlist operation columns do not match the supported schema", nil)
		}
		seen++
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read watchlist operation columns", err)
	}
	rows.Close()
	if seen != len(wantColumns) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: watchlist operation columns are incomplete", nil)
	}
	wantConstraints := map[string]string{
		"simkl_watchlist_operations_pkey":                "p:primarykeyid",
		"simkl_watchlist_operations_simkl_user_id_check": "c:checksimkl_user_id>0",
		"simkl_watchlist_operations_media_type_check":    "c:checkmedia_type=anyarray['movie'::text,'show'::text,'anime'::text]",
		"simkl_watchlist_operations_simkl_item_id_check": "c:checksimkl_item_id>0",
		"simkl_watchlist_operations_state_check":         "c:checkstate=anyarray['submitting'::text,'accepted'::text,'already_set'::text,'rejected'::text,'retryable'::text,'temporarily_unavailable'::text,'uncertain'::text]",
		"simkl_watchlist_operations_status_check":        "c:checkmedia_type='movie'::textandrequested_status=anyarray['plantowatch'::text,'completed'::text,'dropped'::text]ormedia_type=anyarray['show'::text,'anime'::text]andrequested_status=anyarray['watching'::text,'plantowatch'::text,'hold'::text,'completed'::text,'dropped'::text]",
	}
	constraintRows, err := conn.QueryContext(ctx, `SELECT conname,contype,pg_get_constraintdef(oid) FROM pg_constraint WHERE connamespace='public'::regnamespace AND conrelid='public.simkl_watchlist_operations'::regclass AND contype <> 'n'`)
	if err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect watchlist operation constraints", err)
	}
	seenConstraints := map[string]bool{}
	for constraintRows.Next() {
		var name, kind, definition string
		if err := constraintRows.Scan(&name, &kind, &definition); err != nil {
			constraintRows.Close()
			return schemaFailure(schemaErrorConnectivity, "prepare schema: read watchlist operation constraints", err)
		}
		if wantConstraints[name] != kind+":"+normalizeSchemaExpression(definition) || seenConstraints[name] {
			constraintRows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: watchlist operation constraints do not match the supported schema", nil)
		}
		seenConstraints[name] = true
	}
	if err := constraintRows.Err(); err != nil {
		constraintRows.Close()
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read watchlist operation constraints", err)
	}
	constraintRows.Close()
	if len(seenConstraints) != len(wantConstraints) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: watchlist operation constraints are incomplete", nil)
	}
	wantIndexes := map[string]string{
		"simkl_watchlist_operations_pkey":            "createuniqueindexsimkl_watchlist_operations_pkeyonpublic.simkl_watchlist_operationsusingbtreeid",
		"simkl_watchlist_operations_account_idx":     "createindexsimkl_watchlist_operations_account_idxonpublic.simkl_watchlist_operationsusingbtree simkl_user_id,created_atdesc",
		"simkl_watchlist_operations_open_target_idx": "createuniqueindexsimkl_watchlist_operations_open_target_idxonpublic.simkl_watchlist_operationsusingbtreesimkl_user_id,media_type,simkl_item_idwhere",
	}
	indexRows, err := conn.QueryContext(ctx, `SELECT idx.relname,pg_get_indexdef(i.indexrelid),COALESCE(pg_get_expr(i.indpred,i.indrelid),'') FROM pg_index i JOIN pg_class idx ON idx.oid=i.indexrelid JOIN pg_class t ON t.oid=i.indrelid JOIN pg_namespace n ON n.oid=t.relnamespace WHERE n.nspname='public' AND t.relname='simkl_watchlist_operations' AND i.indisvalid AND i.indisready`)
	if err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect watchlist operation indexes", err)
	}
	seenIndexes := map[string]bool{}
	for indexRows.Next() {
		var name, definition, predicate string
		if err := indexRows.Scan(&name, &definition, &predicate); err != nil {
			indexRows.Close()
			return schemaFailure(schemaErrorConnectivity, "prepare schema: read watchlist operation indexes", err)
		}
		if wantIndexes[name] == "" || seenIndexes[name] {
			indexRows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: watchlist operation indexes do not match the supported schema", nil)
		}
		normalized := normalizeSchemaExpression(definition)
		if strings.Contains(name, "open_target") {
			if normalizeSchemaExpression(predicate) != "state=anyarray['submitting'::text,'accepted'::text,'retryable'::text,'temporarily_unavailable'::text,'uncertain'::text]" {
				indexRows.Close()
				return schemaFailure(schemaErrorUnknown, "prepare schema: open watchlist operation uniqueness is missing", nil)
			}
		} else if predicate != "" {
			indexRows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: watchlist operation index predicate is unexpected", nil)
		}
		want := strings.ReplaceAll(wantIndexes[name], " ", "")
		if strings.Contains(name, "open_target") {
			want += normalizeSchemaExpression(predicate)
		}
		if normalized != want {
			indexRows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: watchlist operation index definition is unexpected", nil)
		}
		seenIndexes[name] = true
	}
	if err := indexRows.Err(); err != nil {
		indexRows.Close()
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read watchlist operation indexes", err)
	}
	indexRows.Close()
	if len(seenIndexes) != len(wantIndexes) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: watchlist operation indexes are incomplete", nil)
	}
	return nil
}

func verifyConversationThreadSchema(ctx context.Context, conn *sql.Conn) error {
	var tableCount int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relkind IN ('r','p') AND c.relname = ANY($1::text[])`, []string{"simkl_conversation_threads", "simkl_conversation_turns"}).Scan(&tableCount); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect conversation tables", err)
	}
	if tableCount != 2 {
		return schemaFailure(schemaErrorUnknown, "prepare schema: conversation tables are incomplete", nil)
	}
	type column struct{ table, name, typ, nullable string }
	wantColumns := map[string]column{}
	add := func(table string, values ...column) {
		for _, value := range values {
			value.table = table
			wantColumns[table+"."+value.name] = value
		}
	}
	add("simkl_conversation_threads",
		column{name: "id", typ: "uuid", nullable: "NO"},
		column{name: "simkl_user_id", typ: "int8", nullable: "NO"},
		column{name: "generation", typ: "uuid", nullable: "NO"},
		column{name: "created_at", typ: "timestamptz", nullable: "NO"},
		column{name: "updated_at", typ: "timestamptz", nullable: "NO"},
		column{name: "expires_at", typ: "timestamptz", nullable: "NO"},
		column{name: "turn_count", typ: "int4", nullable: "NO"},
	)
	add("simkl_conversation_turns",
		column{name: "simkl_user_id", typ: "int8", nullable: "NO"},
		column{name: "thread_id", typ: "uuid", nullable: "NO"},
		column{name: "turn_id", typ: "uuid", nullable: "NO"},
		column{name: "request_hash", typ: "bytea", nullable: "NO"},
		column{name: "request_json", typ: "jsonb", nullable: "NO"},
		column{name: "state", typ: "text", nullable: "NO"},
		column{name: "reply", typ: "text", nullable: "YES"},
		column{name: "recommendations", typ: "jsonb", nullable: "YES"},
		column{name: "created_at", typ: "timestamptz", nullable: "NO"},
		column{name: "updated_at", typ: "timestamptz", nullable: "NO"},
		column{name: "lease_until", typ: "timestamptz", nullable: "YES"},
		column{name: "run_token", typ: "uuid", nullable: "YES"},
		column{name: "completed_at", typ: "timestamptz", nullable: "YES"},
	)
	rows, err := conn.QueryContext(ctx, `SELECT table_name,column_name,udt_name,is_nullable FROM information_schema.columns WHERE table_schema='public' AND table_name = ANY($1::text[])`, []string{"simkl_conversation_threads", "simkl_conversation_turns"})
	if err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect conversation columns", err)
	}
	seen := make(map[string]bool, len(wantColumns))
	for rows.Next() {
		var got column
		if err := rows.Scan(&got.table, &got.name, &got.typ, &got.nullable); err != nil {
			rows.Close()
			return schemaFailure(schemaErrorConnectivity, "prepare schema: read conversation columns", err)
		}
		key := got.table + "." + got.name
		if want, ok := wantColumns[key]; !ok || want != got || seen[key] {
			rows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: conversation columns do not match the supported schema", nil)
		}
		seen[key] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read conversation columns", err)
	}
	rows.Close()
	if len(seen) != len(wantColumns) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: conversation columns are incomplete", nil)
	}
	wantConstraints := map[string]string{
		"simkl_conversation_threads_pkey":                       "p:primarykeyid",
		"simkl_conversation_threads_simkl_user_id_id_key":       "u:uniquesimkl_user_id,id",
		"simkl_conversation_threads_account_check":              "c:checksimkl_user_id>0",
		"simkl_conversation_threads_turn_count_check":           "c:checkturn_count>=0andturn_count<=100",
		"simkl_conversation_turns_pkey":                         "p:primarykeysimkl_user_id,thread_id,turn_id",
		"simkl_conversation_turns_account_check":                "c:checksimkl_user_id>0",
		"simkl_conversation_turns_hash_check":                   "c:checkoctet_lengthrequest_hash=32",
		"simkl_conversation_turns_state_check":                  "c:checkstate=anyarray['pending'::text,'completed'::text,'failed'::text,'canceled'::text]",
		"simkl_conversation_turns_pending_shape_check":          "c:checkstate='pending'::textandlease_untilisnotnullandcompleted_atisnullorstate<>'pending'::textandlease_untilisnullandcompleted_atisnotnull",
		"simkl_conversation_turns_result_shape_check":           "c:checkstate='completed'::textandreplyisnotnullandrecommendationsisnotnullorstate<>'completed'::textandreplyisnullandrecommendationsisnull",
		"simkl_conversation_turns_simkl_user_id_thread_id_fkey": "f:foreignkeysimkl_user_id,thread_idreferencessimkl_conversation_threadssimkl_user_id,idondeletecascade",
	}
	constraintRows, err := conn.QueryContext(ctx, `SELECT conname,contype,pg_get_constraintdef(oid) FROM pg_constraint WHERE connamespace='public'::regnamespace AND conrelid = ANY($1::regclass[]) AND contype <> 'n'`, []string{"public.simkl_conversation_threads", "public.simkl_conversation_turns"})
	if err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect conversation constraints", err)
	}
	seenConstraints := map[string]bool{}
	for constraintRows.Next() {
		var name, kind, definition string
		if err := constraintRows.Scan(&name, &kind, &definition); err != nil {
			constraintRows.Close()
			return schemaFailure(schemaErrorConnectivity, "prepare schema: read conversation constraints", err)
		}
		if want, ok := wantConstraints[name]; !ok || want != kind+":"+normalizeSchemaExpression(definition) || seenConstraints[name] {
			constraintRows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: conversation constraints do not match the supported schema", nil)
		}
		seenConstraints[name] = true
	}
	if err := constraintRows.Err(); err != nil {
		constraintRows.Close()
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read conversation constraints", err)
	}
	constraintRows.Close()
	if len(seenConstraints) != len(wantConstraints) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: conversation constraints are incomplete", nil)
	}
	wantIndexes := map[string]string{
		"simkl_conversation_threads_pkey":                 "createuniqueindexsimkl_conversation_threads_pkeyonpublic.simkl_conversation_threadsusingbtreeid",
		"simkl_conversation_threads_simkl_user_id_id_key": "createuniqueindexsimkl_conversation_threads_simkl_user_id_id_keyonpublic.simkl_conversation_threadsusingbtreesimkl_user_id,id",
		"simkl_conversation_threads_account_idx":          "createindexsimkl_conversation_threads_account_idxonpublic.simkl_conversation_threadsusingbtreesimkl_user_id,updated_atdesc",
		"simkl_conversation_turns_pkey":                   "createuniqueindexsimkl_conversation_turns_pkeyonpublic.simkl_conversation_turnsusingbtreesimkl_user_id,thread_id,turn_id",
		"simkl_conversation_turns_thread_idx":             "createindexsimkl_conversation_turns_thread_idxonpublic.simkl_conversation_turnsusingbtreesimkl_user_id,thread_id,created_atdesc",
		"simkl_conversation_turns_lease_idx":              "createindexsimkl_conversation_turns_lease_idxonpublic.simkl_conversation_turnsusingbtreelease_untilwhere",
	}
	indexRows, err := conn.QueryContext(ctx, `SELECT idx.relname,pg_get_indexdef(i.indexrelid),COALESCE(pg_get_expr(i.indpred,i.indrelid),'') FROM pg_index i JOIN pg_class idx ON idx.oid=i.indexrelid JOIN pg_class t ON t.oid=i.indrelid JOIN pg_namespace n ON n.oid=t.relnamespace WHERE n.nspname='public' AND t.relname = ANY($1::text[]) AND i.indisvalid AND i.indisready`, []string{"simkl_conversation_threads", "simkl_conversation_turns"})
	if err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect conversation indexes", err)
	}
	seenIndexes := map[string]bool{}
	for indexRows.Next() {
		var name, definition, predicate string
		if err := indexRows.Scan(&name, &definition, &predicate); err != nil {
			indexRows.Close()
			return schemaFailure(schemaErrorConnectivity, "prepare schema: read conversation indexes", err)
		}
		want, ok := wantIndexes[name]
		if !ok || seenIndexes[name] {
			indexRows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: conversation indexes do not match the supported schema", nil)
		}
		normalized := normalizeSchemaExpression(definition)
		if strings.Contains(name, "lease_idx") {
			if normalizeSchemaExpression(predicate) != "state='pending'::text" {
				indexRows.Close()
				return schemaFailure(schemaErrorUnknown, "prepare schema: conversation lease index predicate is unexpected", nil)
			}
			want += normalizeSchemaExpression(predicate)
		} else if predicate != "" {
			indexRows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: conversation index predicate is unexpected", nil)
		}
		if normalized != want {
			indexRows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: conversation index definition is unexpected", nil)
		}
		seenIndexes[name] = true
	}
	if err := indexRows.Err(); err != nil {
		indexRows.Close()
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read conversation indexes", err)
	}
	indexRows.Close()
	if len(seenIndexes) != len(wantIndexes) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: conversation indexes are incomplete", nil)
	}
	return nil
}

func verifyConversationProposalSchema(ctx context.Context, conn *sql.Conn) error {
	const table = "simkl_conversation_proposals"
	var count int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_class WHERE relnamespace='public'::regnamespace AND relkind IN ('r','p') AND relname=$1`, table).Scan(&count); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect conversation proposal table", err)
	}
	if count != 1 {
		return schemaFailure(schemaErrorUnknown, "prepare schema: conversation proposal table is missing", nil)
	}
	wantColumns := map[string]string{
		"simkl_user_id": "int8:NO", "thread_id": "uuid:NO", "turn_id": "uuid:NO", "id": "uuid:NO", "session_hash": "bytea:NO", "action": "text:NO", "target": "jsonb:NO", "state": "text:NO", "operation_id": "uuid:YES", "outcome": "jsonb:YES", "expires_at": "timestamptz:NO", "created_at": "timestamptz:NO", "updated_at": "timestamptz:NO",
	}
	rows, err := conn.QueryContext(ctx, `SELECT column_name,udt_name,is_nullable FROM information_schema.columns WHERE table_schema='public' AND table_name=$1`, table)
	if err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect conversation proposal columns", err)
	}
	seen := map[string]bool{}
	for rows.Next() {
		var name, typ, nullable string
		if err := rows.Scan(&name, &typ, &nullable); err != nil {
			rows.Close()
			return schemaFailure(schemaErrorConnectivity, "prepare schema: read conversation proposal columns", err)
		}
		want, ok := wantColumns[name]
		if !ok || want != typ+":"+nullable || seen[name] {
			rows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: conversation proposal columns are unexpected", nil)
		}
		seen[name] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read conversation proposal columns", err)
	}
	rows.Close()
	if len(seen) != len(wantColumns) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: conversation proposal columns are incomplete", nil)
	}
	wantConstraints := map[string]string{
		"simkl_conversation_proposals_pkey":                               "p:primarykeysimkl_user_id,id",
		"simkl_conversation_proposals_simkl_user_id_thread_id_turn_i_key": "u:uniquesimkl_user_id,thread_id,turn_id",
		"simkl_conversation_proposals_account_check":                      "c:checksimkl_user_id>0",
		"simkl_conversation_proposals_session_hash_check":                 "c:checkoctet_lengthsession_hash=32",
		"simkl_conversation_proposals_action_check":                       "c:checkaction=anyarray['watchlist'::text,'episode_watched'::text]",
		"simkl_conversation_proposals_state_check":                        "c:checkstate=anyarray['pending'::text,'claimed'::text,'confirmed'::text,'canceled'::text,'expired'::text]",
		"simkl_conversation_proposals_operation_shape_check":              "c:checkstate=anyarray['pending'::text,'expired'::text,'canceled'::text]andoperation_idisnullorstate=anyarray['claimed'::text,'confirmed'::text]andoperation_idisnotnull",
		"simkl_conversation_proposals_simkl_user_id_thread_id_turn__fkey": "f:foreignkeysimkl_user_id,thread_id,turn_idreferencessimkl_conversation_turnssimkl_user_id,thread_id,turn_idondeletecascade",
	}
	rows, err = conn.QueryContext(ctx, `SELECT conname,contype,pg_get_constraintdef(oid) FROM pg_constraint WHERE connamespace='public'::regnamespace AND conrelid=($1::regclass) AND contype<>'n'`, "public."+table)
	if err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect conversation proposal constraints", err)
	}
	seen = map[string]bool{}
	for rows.Next() {
		var name, kind, definition string
		if err := rows.Scan(&name, &kind, &definition); err != nil {
			rows.Close()
			return schemaFailure(schemaErrorConnectivity, "prepare schema: read conversation proposal constraints", err)
		}
		want, ok := wantConstraints[name]
		if !ok || want != kind+":"+normalizeSchemaExpression(definition) || seen[name] {
			rows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: conversation proposal constraints are unexpected", nil)
		}
		seen[name] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read conversation proposal constraints", err)
	}
	rows.Close()
	if len(seen) != len(wantConstraints) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: conversation proposal constraints are incomplete", nil)
	}
	var indexOK bool
	if err := conn.QueryRowContext(ctx, `SELECT i.indisvalid AND i.indisready AND pg_get_indexdef(i.indexrelid) LIKE '%(expires_at)%' AND pg_get_expr(i.indpred,i.indrelid)='(state = ''pending''::text)' FROM pg_index i JOIN pg_class idx ON idx.oid=i.indexrelid WHERE idx.oid='public.simkl_conversation_proposals_expiry_idx'::regclass`).Scan(&indexOK); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect conversation proposal index", err)
	}
	if !indexOK {
		return schemaFailure(schemaErrorUnknown, "prepare schema: conversation proposal expiry index is unexpected", nil)
	}
	return nil
}

func verifyTastePreferenceSchema(ctx context.Context, conn *sql.Conn) error {
	var schemaVersion int
	if err := conn.QueryRowContext(ctx, `SELECT schema_version FROM public.milo_schema WHERE singleton`).Scan(&schemaVersion); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read schema version for taste preferences", err)
	}
	var tableCount int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relkind IN ('r','p') AND c.relname='simkl_taste_preferences'`).Scan(&tableCount); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect taste preferences", err)
	}
	if tableCount != 1 {
		return schemaFailure(schemaErrorUnknown, "prepare schema: taste preference table is missing", nil)
	}
	wantColumns := map[string][2]string{
		"id": {"uuid", "NO"}, "simkl_user_id": {"int8", "NO"},
		"admin_user_id": {"int8", "YES"}, "member_user_id": {"int8", "YES"},
		"scope": {"text", "NO"}, "preference_key": {"text", "NO"}, "value": {"text", "NO"},
		"polarity": {"text", "NO"}, "source": {"text", "NO"}, "evidence_type": {"text", "YES"},
		"evidence_id": {"int8", "YES"}, "confidence": {"float8", "YES"},
		"created_at": {"timestamptz", "NO"}, "updated_at": {"timestamptz", "NO"},
	}
	if schemaVersion >= 18 {
		wantColumns["hard"] = [2]string{"bool", "NO"}
	}
	rows, err := conn.QueryContext(ctx, `SELECT column_name,udt_name,is_nullable FROM information_schema.columns WHERE table_schema='public' AND table_name='simkl_taste_preferences'`)
	if err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect taste preference columns", err)
	}
	seen := make(map[string]bool, len(wantColumns))
	for rows.Next() {
		var name, typ, nullable string
		if err := rows.Scan(&name, &typ, &nullable); err != nil {
			rows.Close()
			return schemaFailure(schemaErrorConnectivity, "prepare schema: read taste preference columns", err)
		}
		want, ok := wantColumns[name]
		if !ok || want != [2]string{typ, nullable} || seen[name] {
			rows.Close()
			return schemaFailure(schemaErrorUnknown, "prepare schema: taste preference columns do not match the supported schema", nil)
		}
		seen[name] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return schemaFailure(schemaErrorConnectivity, "prepare schema: read taste preference columns", err)
	}
	rows.Close()
	if len(seen) != len(wantColumns) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: taste preference columns are incomplete", nil)
	}
	var requiredConstraints int
	wantConstraints := []string{
		"simkl_taste_preferences_owner_check", "simkl_taste_preferences_evidence_check", "simkl_taste_preferences_confidence_check",
		"simkl_taste_preferences_account_check", "simkl_taste_preferences_scope_check", "simkl_taste_preferences_key_check",
		"simkl_taste_preferences_value_check", "simkl_taste_preferences_polarity_check", "simkl_taste_preferences_source_check",
		"simkl_taste_preferences_admin_user_id_fkey", "simkl_taste_preferences_member_user_id_fkey",
	}
	if schemaVersion >= 18 {
		wantConstraints = append(wantConstraints, "simkl_taste_preferences_hard_check")
	}
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_constraint WHERE connamespace='public'::regnamespace AND conrelid='public.simkl_taste_preferences'::regclass AND conname = ANY($1::text[])`, wantConstraints).Scan(&requiredConstraints); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect taste preference constraints", err)
	}
	if requiredConstraints != len(wantConstraints) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: taste preference constraints are incomplete", nil)
	}
	var indexes int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_indexes WHERE schemaname='public' AND tablename='simkl_taste_preferences' AND indexname = ANY($1::text[])`, []string{"simkl_taste_preferences_pkey", "simkl_taste_preferences_value_idx", "simkl_taste_preferences_account_idx"}).Scan(&indexes); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect taste preference indexes", err)
	}
	if indexes != 3 {
		return schemaFailure(schemaErrorUnknown, "prepare schema: taste preference indexes are incomplete", nil)
	}
	return nil
}

func verifyTasteProposalSchema(ctx context.Context, conn *sql.Conn) error {
	var tables int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_class WHERE relnamespace='public'::regnamespace AND relkind IN ('r','p') AND relname='simkl_taste_proposals'`).Scan(&tables); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect taste proposals", err)
	}
	if tables != 1 {
		return schemaFailure(schemaErrorUnknown, "prepare schema: taste proposal table is missing", nil)
	}
	var indexes int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_indexes WHERE schemaname='public' AND tablename='simkl_taste_proposals' AND indexname = ANY($1::text[])`, []string{"simkl_taste_proposals_pkey", "simkl_taste_proposals_simkl_user_id_thread_id_turn_id_key", "simkl_taste_proposals_expiry_idx"}).Scan(&indexes); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect taste proposal indexes", err)
	}
	if indexes != 3 {
		return schemaFailure(schemaErrorUnknown, "prepare schema: taste proposal indexes are incomplete", nil)
	}
	return nil
}

func verifyTonightPickSchema(ctx context.Context, conn *sql.Conn, version int) error {
	tables := map[string]map[string][2]string{
		"simkl_tonight_impressions": {
			"id": {"uuid", "NO"}, "simkl_user_id": {"int8", "NO"},
			"admin_user_id": {"int8", "YES"}, "member_user_id": {"int8", "YES"},
			"request_id": {"uuid", "NO"}, "request_fingerprint": {"bytea", "NO"},
			"taste_fingerprint": {"bytea", "YES"}, "controls": {"jsonb", "NO"},
			"response": {"jsonb", "NO"}, "taste_profile_used": {"bool", "NO"},
			"refine_from_impression_id": {"uuid", "YES"}, "refine_from_candidate_id": {"uuid", "YES"},
			"created_at": {"timestamptz", "NO"}, "expires_at": {"timestamptz", "NO"},
		},
		"simkl_tonight_impression_cards": {
			"id": {"uuid", "NO"}, "simkl_user_id": {"int8", "NO"},
			"impression_id": {"uuid", "NO"}, "media_type": {"text", "NO"},
			"simkl_item_id": {"int8", "NO"}, "position": {"int2", "NO"}, "card": {"jsonb", "NO"},
		},
	}
	if version >= 20 {
		tables["simkl_tonight_impressions"]["source"] = [2]string{"text", "NO"}
	}
	if version >= 21 {
		tables["simkl_recommendation_feedback"] = map[string][2]string{
			"simkl_user_id": {"int8", "NO"}, "request_id": {"uuid", "NO"},
			"candidate_impression_id": {"uuid", "NO"}, "media_type": {"text", "NO"},
			"simkl_item_id": {"int8", "NO"}, "action": {"text", "NO"}, "reason": {"text", "YES"},
			"scope": {"text", "NO"}, "created_at": {"timestamptz", "NO"}, "expires_at": {"timestamptz", "NO"},
		}
	}
	if version >= 22 {
		tables["simkl_recommendation_feedback"]["updated_at"] = [2]string{"timestamptz", "NO"}
		tables["simkl_recommendation_feedback_requests"] = map[string][2]string{
			"simkl_user_id": {"int8", "NO"}, "request_id": {"uuid", "NO"},
			"candidate_impression_id": {"uuid", "NO"}, "operation": {"text", "NO"},
			"request_fingerprint": {"bytea", "NO"}, "response": {"jsonb", "NO"}, "expires_at": {"timestamptz", "NO"},
		}
	}
	if version >= 23 {
		tables["simkl_recommendation_outcomes"] = map[string][2]string{
			"simkl_user_id": {"int8", "NO"}, "candidate_impression_id": {"uuid", "NO"},
			"media_type": {"text", "NO"}, "simkl_item_id": {"int8", "NO"},
			"outcome_kind": {"text", "NO"}, "rating_band": {"text", "YES"},
			"observed_at": {"timestamptz", "NO"}, "expires_at": {"timestamptz", "NO"},
		}
	}
	if version >= 24 {
		tables["simkl_tonight_ai_requests"] = map[string][2]string{
			"simkl_user_id": {"int8", "NO"}, "request_id": {"uuid", "NO"},
			"request_fingerprint": {"bytea", "NO"}, "evidence_fingerprint": {"bytea", "NO"},
			"run_token": {"uuid", "NO"}, "state": {"text", "NO"}, "status": {"text", "NO"},
			"response": {"jsonb", "YES"}, "created_at": {"timestamptz", "NO"},
			"reservation_expires_at": {"timestamptz", "NO"}, "expires_at": {"timestamptz", "NO"},
		}
	}
	for table, wantColumns := range tables {
		rows, err := conn.QueryContext(ctx, `SELECT column_name,udt_name,is_nullable FROM information_schema.columns WHERE table_schema='public' AND table_name=$1`, table)
		if err != nil {
			return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect tonight pick columns", err)
		}
		seen := make(map[string]bool, len(wantColumns))
		for rows.Next() {
			var name, typ, nullable string
			if err := rows.Scan(&name, &typ, &nullable); err != nil {
				rows.Close()
				return schemaFailure(schemaErrorConnectivity, "prepare schema: read tonight pick columns", err)
			}
			want, ok := wantColumns[name]
			if !ok || want != [2]string{typ, nullable} || seen[name] {
				rows.Close()
				return schemaFailure(schemaErrorUnknown, "prepare schema: tonight pick columns do not match the supported schema", nil)
			}
			seen[name] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return schemaFailure(schemaErrorConnectivity, "prepare schema: read tonight pick columns", err)
		}
		rows.Close()
		if len(seen) != len(wantColumns) {
			return schemaFailure(schemaErrorUnknown, "prepare schema: tonight pick columns are incomplete", nil)
		}
	}
	wantConstraints := []string{
		"simkl_tonight_impressions_pkey", "simkl_tonight_impressions_request_fingerprint_check",
		"simkl_tonight_impressions_taste_fingerprint_check", "simkl_tonight_impressions_controls_check",
		"simkl_tonight_impressions_response_check", "simkl_tonight_impressions_account_check",
		"simkl_tonight_impressions_owner_check", "simkl_tonight_impressions_refinement_check",
		"simkl_tonight_impressions_admin_user_id_fkey", "simkl_tonight_impressions_member_user_id_fkey",
		"simkl_tonight_impressions_owner_id_key",
		"simkl_tonight_impression_cards_pkey", "simkl_tonight_impression_cards_media_type_check",
		"simkl_tonight_impression_cards_item_id_check", "simkl_tonight_impression_cards_position_check",
		"simkl_tonight_impression_cards_card_check", "simkl_tonight_impression_cards_account_check",
		"simkl_tonight_impression_cards_owner_impression_fkey", "simkl_tonight_impression_cards_owner_id_key",
		"simkl_tonight_impression_cards_owner_typed_item_key", "simkl_tonight_impression_cards_owner_position_key",
	}
	if version >= 20 {
		wantConstraints = append(wantConstraints, "simkl_tonight_impressions_source_check", "simkl_tonight_impressions_non_tonight_data_check", "simkl_tonight_impressions_taste_source_check", "simkl_tonight_impressions_owner_source_request_key")
	} else {
		wantConstraints = append(wantConstraints, "simkl_tonight_impressions_request_id_key")
	}
	if version >= 21 {
		wantConstraints = append(wantConstraints,
			"simkl_recommendation_feedback_pkey", "simkl_recommendation_feedback_owner_candidate_key",
			"simkl_recommendation_feedback_owner_candidate_fkey", "simkl_recommendation_feedback_owner_check",
			"simkl_recommendation_feedback_media_type_check", "simkl_recommendation_feedback_item_id_check",
			"simkl_recommendation_feedback_action_check", "simkl_recommendation_feedback_reason_check",
			"simkl_recommendation_feedback_scope_check")
	}
	if version >= 22 {
		wantConstraints = append(wantConstraints, "simkl_recommendation_feedback_requests_pkey", "simkl_recommendation_feedback_requests_operation_check", "simkl_recommendation_feedback_requests_fingerprint_check", "simkl_recommendation_feedback_requests_response_check", "simkl_recommendation_feedback_requests_owner_check", "simkl_recommendation_feedback_requests_card_fkey")
	}
	if version >= 23 {
		wantConstraints = append(wantConstraints, "simkl_recommendation_outcomes_pkey", "simkl_recommendation_outcomes_media_type_check", "simkl_recommendation_outcomes_item_id_check", "simkl_recommendation_outcomes_kind_check", "simkl_recommendation_outcomes_rating_check", "simkl_recommendation_outcomes_owner_check", "simkl_recommendation_outcomes_kind_value_check", "simkl_recommendation_outcomes_owner_card_fkey")
	}
	if version >= 24 {
		wantConstraints = append(wantConstraints, "simkl_tonight_ai_requests_fingerprint_check", "simkl_tonight_ai_requests_evidence_check", "simkl_tonight_ai_requests_state_check", "simkl_tonight_ai_requests_status_check", "simkl_tonight_ai_requests_response_check", "simkl_tonight_ai_requests_owner_check", "simkl_tonight_ai_requests_pkey", "simkl_tonight_ai_requests_state_response_check")
	}
	var constraintCount int
	constraintQuery := `SELECT count(*) FROM pg_constraint WHERE connamespace='public'::regnamespace AND conrelid IN ('public.simkl_tonight_impressions'::regclass,'public.simkl_tonight_impression_cards'::regclass) AND conname = ANY($1::text[])`
	if version >= 21 {
		constraintQuery = `SELECT count(*) FROM pg_constraint WHERE connamespace='public'::regnamespace AND (conrelid IN ('public.simkl_tonight_impressions'::regclass,'public.simkl_tonight_impression_cards'::regclass) OR conrelid='public.simkl_recommendation_feedback'::regclass) AND conname = ANY($1::text[])`
	}
	if version >= 22 {
		constraintQuery = `SELECT count(*) FROM pg_constraint WHERE connamespace='public'::regnamespace AND (conrelid IN ('public.simkl_tonight_impressions'::regclass,'public.simkl_tonight_impression_cards'::regclass) OR conrelid='public.simkl_recommendation_feedback'::regclass OR conrelid='public.simkl_recommendation_feedback_requests'::regclass) AND conname = ANY($1::text[])`
	}
	if version >= 23 {
		constraintQuery = `SELECT count(*) FROM pg_constraint WHERE connamespace='public'::regnamespace AND (conrelid IN ('public.simkl_tonight_impressions'::regclass,'public.simkl_tonight_impression_cards'::regclass) OR conrelid='public.simkl_recommendation_feedback'::regclass OR conrelid='public.simkl_recommendation_feedback_requests'::regclass OR conrelid='public.simkl_recommendation_outcomes'::regclass) AND conname = ANY($1::text[])`
	}
	if version >= 24 {
		constraintQuery = `SELECT count(*) FROM pg_constraint WHERE connamespace='public'::regnamespace AND (conrelid IN ('public.simkl_tonight_impressions'::regclass,'public.simkl_tonight_impression_cards'::regclass) OR conrelid='public.simkl_recommendation_feedback'::regclass OR conrelid='public.simkl_recommendation_feedback_requests'::regclass OR conrelid='public.simkl_recommendation_outcomes'::regclass OR conrelid='public.simkl_tonight_ai_requests'::regclass) AND conname = ANY($1::text[])`
	}
	if err := conn.QueryRowContext(ctx, constraintQuery, wantConstraints).Scan(&constraintCount); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect tonight pick constraints", err)
	}
	if constraintCount != len(wantConstraints) {
		return schemaFailure(schemaErrorUnknown, "prepare schema: tonight pick constraints are incomplete", nil)
	}
	var expiryOK bool
	if err := conn.QueryRowContext(ctx, `SELECT a.attgenerated='' AND pg_get_expr(d.adbin,d.adrelid) LIKE '%now() + ''30 days''::interval%' FROM pg_attribute a JOIN pg_attrdef d ON d.adrelid=a.attrelid AND d.adnum=a.attnum WHERE a.attrelid='public.simkl_tonight_impressions'::regclass AND a.attname='expires_at'`).Scan(&expiryOK); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect tonight pick expiry", err)
	}
	if !expiryOK {
		return schemaFailure(schemaErrorUnknown, "prepare schema: tonight pick expiry is unexpected", nil)
	}
	var indexCount int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_index WHERE indrelid IN ('public.simkl_tonight_impressions'::regclass,'public.simkl_tonight_impression_cards'::regclass)`).Scan(&indexCount); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect tonight pick indexes", err)
	}
	wantIndexCount := 8
	if version >= 23 {
		wantIndexCount++
	}
	if version >= 24 {
		var requestIndexCount int
		if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_index WHERE indrelid='public.simkl_tonight_ai_requests'::regclass`).Scan(&requestIndexCount); err != nil {
			return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect Tonight AI request indexes", err)
		}
		var requestExpiryIndexOK bool
		if err := conn.QueryRowContext(ctx, `SELECT i.indisvalid AND i.indisready AND pg_get_indexdef(i.indexrelid) LIKE '%(simkl_user_id, expires_at)%' FROM pg_index i WHERE i.indexrelid='public.simkl_tonight_ai_requests_expiry_idx'::regclass`).Scan(&requestExpiryIndexOK); err != nil {
			return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect Tonight AI request expiry index", err)
		}
		if requestIndexCount != 2 || !requestExpiryIndexOK {
			return schemaFailure(schemaErrorUnknown, "prepare schema: Tonight AI request indexes are incomplete", nil)
		}
	}
	if indexCount != wantIndexCount {
		return schemaFailure(schemaErrorUnknown, "prepare schema: tonight pick indexes are incomplete", nil)
	}
	if version >= 21 {
		var feedbackIndexCount int
		if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_index WHERE indrelid='public.simkl_recommendation_feedback'::regclass`).Scan(&feedbackIndexCount); err != nil {
			return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect recommendation feedback indexes", err)
		}
		if feedbackIndexCount != 3 {
			return schemaFailure(schemaErrorUnknown, "prepare schema: recommendation feedback indexes are incomplete", nil)
		}
	}
	if version >= 22 {
		var receiptIndexCount int
		if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_index WHERE indrelid='public.simkl_recommendation_feedback_requests'::regclass`).Scan(&receiptIndexCount); err != nil {
			return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect feedback receipt indexes", err)
		}
		var receiptExpiryIndexOK bool
		if err := conn.QueryRowContext(ctx, `SELECT i.indisvalid AND i.indisready AND pg_get_indexdef(i.indexrelid) LIKE '%(simkl_user_id, expires_at)%' FROM pg_index i WHERE i.indexrelid='public.simkl_recommendation_feedback_requests_expiry_idx'::regclass`).Scan(&receiptExpiryIndexOK); err != nil {
			return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect feedback receipt expiry index", err)
		}
		if receiptIndexCount != 2 || !receiptExpiryIndexOK {
			return schemaFailure(schemaErrorUnknown, "prepare schema: feedback receipt indexes are incomplete", nil)
		}
	}
	if version >= 23 {
		var outcomeIndexCount int
		if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_index WHERE indrelid='public.simkl_recommendation_outcomes'::regclass`).Scan(&outcomeIndexCount); err != nil {
			return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect recommendation outcome indexes", err)
		}
		var outcomeExpiryIndexOK, cardTitleIndexOK bool
		if err := conn.QueryRowContext(ctx, `SELECT i.indisvalid AND i.indisready AND pg_get_indexdef(i.indexrelid) LIKE '%(simkl_user_id, expires_at)%' FROM pg_index i WHERE i.indexrelid='public.simkl_recommendation_outcomes_expiry_idx'::regclass`).Scan(&outcomeExpiryIndexOK); err != nil {
			return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect recommendation outcome expiry index", err)
		}
		if err := conn.QueryRowContext(ctx, `SELECT i.indisvalid AND i.indisready AND pg_get_indexdef(i.indexrelid) LIKE '%(simkl_user_id, media_type, simkl_item_id)%' FROM pg_index i WHERE i.indexrelid='public.simkl_tonight_impression_cards_owner_title_idx'::regclass`).Scan(&cardTitleIndexOK); err != nil {
			return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect recommendation card title index", err)
		}
		if outcomeIndexCount != 2 || !outcomeExpiryIndexOK || !cardTitleIndexOK {
			return schemaFailure(schemaErrorUnknown, "prepare schema: recommendation outcome indexes are incomplete", nil)
		}
	}
	var expiryIndexOK bool
	if err := conn.QueryRowContext(ctx, `SELECT i.indisvalid AND i.indisready AND pg_get_indexdef(i.indexrelid) LIKE '%(simkl_user_id, expires_at)%' FROM pg_index i WHERE i.indexrelid='public.simkl_tonight_impressions_expiry_idx'::regclass`).Scan(&expiryIndexOK); err != nil {
		return schemaFailure(schemaErrorConnectivity, "prepare schema: inspect tonight pick expiry index", err)
	}
	if !expiryIndexOK {
		return schemaFailure(schemaErrorUnknown, "prepare schema: tonight pick expiry index is unexpected", nil)
	}
	return nil
}

func normalizeSchemaExpression(expression string) string {
	expression = strings.ToLower(expression)
	expression = strings.Join(strings.Fields(expression), "")
	return strings.NewReplacer(" ", "", "(", "", ")", "").Replace(expression)
}
