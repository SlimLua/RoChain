package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"rochain/internal/market"
	"rochain/internal/ops"
	"time"

	"rochain/backend"
	"rochain/backend/access"
	"rochain/internal/integrity"
	"rochain/migrations"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	usage := errors.New("usage: rochain serve|ops|migrate|seed|sandbox-keys|work <economy>|step <economy>|check <economy>")
	if len(os.Args) < 2 || ((os.Args[1] == "check" || os.Args[1] == "step" || os.Args[1] == "work") && len(os.Args) != 3) || (os.Args[1] != "check" && os.Args[1] != "step" && os.Args[1] != "work" && len(os.Args) != 2) {
		return usage
	}
	ctx := context.Background()
	db, err := backend.Open(ctx)
	if err != nil {
		return err
	}
	defer db.Close()

	if os.Args[1] == "ops" {
		var q ops.Request
		decode := json.NewDecoder(os.Stdin)
		decode.DisallowUnknownFields()
		if err := decode.Decode(&q); err != nil {
			return err
		}
		report, err := ops.Execute(ctx, db, os.Getenv("ROCHAIN_OPERATOR_KEY"), q)
		if err != nil {
			return err
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(report)
	}
	if os.Args[1] == "work" && len(os.Args) == 3 {
		for {
			step, stop := context.WithTimeout(ctx, 5*time.Second)
			worked, err := market.Step(step, db, os.Args[2])
			stop()
			if err != nil {
				return err
			}
			if !worked {
				time.Sleep(time.Second)
			}
		}
	}
	if os.Args[1] == "serve" {
		addr, err := backend.ListenAddress()
		if err != nil {
			return err
		}
		health := backend.Handler(func(ctx context.Context) error {
			return migrations.Ready(ctx, db)
		})
		protected := access.Handler(db, os.Stderr)
		srv := &http.Server{
			Addr: addr,
			Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/livez" || r.URL.Path == "/readyz" {
					health.ServeHTTP(w, r)
					return
				}
				protected.ServeHTTP(w, r)
			}),
			MaxHeaderBytes:    8192,
			ReadTimeout:       4 * time.Second,
			ReadHeaderTimeout: 3 * time.Second,
			WriteTimeout:      5 * time.Second,
			IdleTimeout:       30 * time.Second,
		}
		log.Printf("RoChain sandbox http://%s/readyz", addr)
		return srv.ListenAndServe()
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	switch os.Args[1] {
	case "step":
		worked, err := market.Step(ctx, db, os.Args[2])
		if err == nil {
			fmt.Printf("worked=%t\n", worked)
		}
		return err
	case "check":
		if err := integrity.Check(ctx, db, os.Args[2]); err != nil {
			return err
		}
		fmt.Println("integrity=ok")
	case "migrate":
		n, err := migrations.Apply(ctx, db)
		if err != nil {
			return err
		}
		fmt.Printf("applied=%d\n", n)
	case "seed":
		if err := migrations.Ready(ctx, db); err != nil {
			return err
		}
		n, err := backend.Seed(ctx, db)
		if err != nil {
			return err
		}
		fmt.Printf("seeded=%d\n", n)
	case "sandbox-keys":
		return sandboxKeys(ctx, access.Registry{DB: db})
	default:
		return usage
	}
	return nil
}
