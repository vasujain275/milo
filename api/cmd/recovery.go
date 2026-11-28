package main

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/env"
)

func runAdminRecovery() error {
	databaseURL := env.GetString("DATABASE_URL", "")
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return errors.New("DATABASE_URL is invalid; check its format (credentials redacted)")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := postgres.PrepareSchema(ctx, db, false); err != nil {
		return errors.New(schemaFailureReason(err))
	}
	config := auth.Config{
		ClientID:        env.GetString("SIMKL_CLIENT_ID", ""),
		ClientSecret:    env.GetString("SIMKL_CLIENT_SECRET", ""),
		RedirectURL:     env.GetString("SIMKL_REDIRECT_URL", ""),
		TokenEncryptKey: env.GetString("SIMKL_TOKEN_ENCRYPTION_KEY", ""),
		SetupCredential: env.GetString("SIMKL_SETUP_CREDENTIAL", ""),
	}
	if err := config.ValidateBase(); err != nil {
		return err
	}
	handler, err := auth.NewHandler(db, config)
	if err != nil {
		return err
	}
	return runAdminRecoveryFlow(handler, os.Stdin, os.Stdout)
}

type adminRecoveryFlow interface {
	BeginRecovery(context.Context) (string, error)
	WaitRecovery(context.Context, io.Writer) error
}

func runAdminRecoveryFlow(handler adminRecoveryFlow, input io.Reader, output io.Writer) error {
	fmt.Fprintln(output, "This transfers the one Instance Admin role and ends every current Milo session.")
	fmt.Fprint(output, "Type yes to continue: ")
	answer, err := bufio.NewReader(input).ReadString('\n')
	if err != nil {
		return err
	}
	if strings.TrimSpace(answer) != "yes" {
		return errors.New("recovery cancelled")
	}
	attemptCtx, cancelAttempt := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancelAttempt()
	authorizationURL, err := handler.BeginRecovery(attemptCtx)
	if err != nil {
		return errors.New("unable to start recovery; another recovery may already be active")
	}
	fmt.Fprintln(output, "Open this SIMKL authorization URL in a trusted browser:")
	fmt.Fprintln(output, authorizationURL)
	return handler.WaitRecovery(attemptCtx, output)
}
