//go:build rochain_staging

// Only this binary is shipped to Unraid. Never bundle the demo launcher or seed keys.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/jackc/pgx/v5/pgxpool"
	"rochain/backend"
	"rochain/backend/access"
	"rochain/internal/integrity"
	"rochain/internal/market"
	"rochain/internal/owner"
	"rochain/migrations"
)

const economy = "rochain_stage"

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	if len(os.Args) != 2 {
		return errors.New("expected one service name")
	}
	cmd := os.Args[1]
	if cmd == "probe" {
		resp, err := (&http.Client{Timeout: 3 * time.Second}).Get("http://127.0.0.1:8080/readyz")
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return errors.New("not ready")
		}
		return nil
	}
	role := map[string]string{"migrate": "postgres", "api": "rc_api", "check": "rc_reader", "admin": "rc_reader", "work": "rc_worker", "step": "rc_worker"}[cmd]
	if role == "" {
		return errors.New("invalid service")
	}
	pass, err := os.ReadFile("/run/dbpw")
	if err != nil || len(strings.TrimSpace(string(pass))) != 64 {
		return errors.New("missing database credential")
	}
	cfg, err := pgxpool.ParseConfig("host=rochain-postgres port=5432 dbname=rochain sslmode=disable user=" + role)
	if err != nil {
		return err
	}
	cfg.ConnConfig.Password = strings.TrimSpace(string(pass))
	cfg.ConnConfig.ConnectTimeout = 3 * time.Second
	cfg.MaxConns = 6
	ctx := context.Background()
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	startup, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	if cmd == "migrate" {
		n, err := migrations.Apply(startup, db)
		if err != nil {
			return err
		}
		fmt.Println("migrations applied", n)
		_, err = db.Exec(startup, "INSERT INTO economies(economy_id,display_name,environment) VALUES ($1,'RoChain Staging',$2) ON CONFLICT DO NOTHING", economy, access.Environment)
		if err != nil {
			return err
		}
	}
	ready := func(ctx context.Context) error {
		if err := migrations.Ready(ctx, db); err != nil {
			return err
		}
		var ok bool
		if err := db.QueryRow(ctx, "SELECT count(*)=1 AND bool_and(economy_id=$1 AND environment=$2) FROM economies", economy, access.Environment).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return errors.New("requires a dedicated staging database")
		}
		return nil
	}
	if err := ready(startup); err != nil {
		return err
	}
	switch cmd {
	case "migrate":
		return nil
	case "check":
		return integrity.CheckEnvironment(startup, db, economy, access.Environment)
	case "work", "step":
		for {
			step, stop := context.WithTimeout(ctx, 5*time.Second)
			worked, err := market.Step(step, db, economy)
			stop()
			if err != nil || cmd == "step" {
				return err
			}
			if !worked {
				time.Sleep(time.Second)
			}
		}
	}
	var app http.Handler
	if cmd == "api" {
		app = access.Handler(db, os.Stderr)
	} else {
		verify, err := accessVerifier()
		if err != nil {
			return err
		}
		if os.Getenv("OWNER_HOST") == "" {
			return errors.New("OWNER_HOST required")
		}
		app = owner.Staging(db, verify, os.Getenv("OWNER_HOST"))
	}
	health := backend.Handler(ready)
	srv := http.Server{Addr: ":8080", ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 18 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/readyz" || r.URL.Path == "/livez" {
				health.ServeHTTP(w, r)
				return
			}
			app.ServeHTTP(w, r)
		})}
	return srv.ListenAndServe()
}

func accessVerifier() (func(*http.Request) bool, error) {
	issuer := os.Getenv("ACCESS_ISSUER")
	audience := os.Getenv("ACCESS_AUD")
	email := os.Getenv("OWNER_EMAIL")
	if !strings.HasPrefix(issuer, "https://") || !strings.HasSuffix(issuer, ".cloudflareaccess.com") || strings.ContainsAny(strings.TrimPrefix(issuer, "https://"), "/@?#:") || len(audience) != 64 || !strings.Contains(email, "@") {
		return nil, errors.New("invalid Cloudflare Access configuration")
	}
	client := &http.Client{Timeout: 5 * time.Second}
	keys := oidc.NewRemoteKeySet(oidc.ClientContext(context.Background(), client), issuer+"/cdn-cgi/access/certs")
	verifier := oidc.NewVerifier(issuer, keys, &oidc.Config{ClientID: audience, SupportedSigningAlgs: []string{"RS256"}})
	return func(r *http.Request) bool {
		values := r.Header.Values("Cf-Access-Jwt-Assertion")
		if len(values) != 1 {
			return false
		}
		tok, err := verifier.Verify(r.Context(), values[0])
		if err != nil {
			return false
		}
		var claims struct {
			Email string
			Type  string
			Nbf   int64
		}
		return tok.Claims(&claims) == nil && claims.Type == "app" && claims.Nbf <= time.Now().Unix() && tok.Subject != "" && strings.EqualFold(email, claims.Email)
	}, nil
}
