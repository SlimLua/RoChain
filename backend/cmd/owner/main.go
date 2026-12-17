// Local owner console. Never attach this development listener to a tunnel.
package main

import (
	"context"
	"encoding/hex"
	"log"
	"net/http"
	"os"
	"rochain/backend"
	"rochain/internal/owner"
	"time"
)

func main() {
	digest, err := hex.DecodeString(os.Getenv("ROCHAIN_OWNER_DIGEST"))
	if err != nil || len(digest) != 32 {
		log.Fatal("Missing launcher credential")
	}
	db, err := backend.Open(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	srv := http.Server{Addr: owner.Host, Handler: owner.Handler(db, [32]byte(digest)), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 6 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	log.Fatal(srv.ListenAndServe())
}
