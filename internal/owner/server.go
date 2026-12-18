package owner

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"net/http"
	"rochain/internal/integrity"
	"strconv"
	"strings"
	"sync"
	"time"
)

const Host = "127.0.0.1:18742"
const Path = "/rochain/admin"

//go:embed web/*
var web embed.FS

type console struct {
	stagingHost    string
	staging        bool
	access         func(*http.Request) bool
	db             *pgxpool.Pool
	key            [32]byte
	mu             sync.Mutex
	token          string
	expires, reset time.Time
	attempts       int
	lastLogin      int64
}

func Handler(db *pgxpool.Pool, digest [32]byte) http.Handler { return &console{db: db, key: digest} }

// Staging uses a SELECT-only role. Access is validated on every request,
// including scripts, styles and the initial HTML.
func Staging(db *pgxpool.Pool, access func(*http.Request) bool, host string) http.Handler {
	if access == nil || host == "" || strings.ContainsAny(host, "/:@?# ") {
		panic("Access verifier required")
	}
	return &console{db: db, staging: true, access: access, stagingHost: host}
}
func (c *console) authenticate(w http.ResponseWriter, r *http.Request, route string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if route == "login" {
		if now.After(c.reset) {
			c.reset = now.Add(time.Minute)
			c.attempts = 0
		}
		if c.attempts >= 10 {
			w.WriteHeader(429)
			return false
		}
		var in struct{ Code string }
		if decode(r, &in) == nil {
			stamp, sig, _ := strings.Cut(in.Code, ".")
			ms, err := strconv.ParseInt(stamp, 10, 64)
			raw, bad := hex.DecodeString(sig)
			mac := hmac.New(sha256.New, c.key[:])
			mac.Write([]byte(stamp))
			if err == nil && bad == nil && ms > c.lastLogin && ms <= now.UnixMilli() && ms > now.Add(-time.Minute).UnixMilli() && hmac.Equal(raw, mac.Sum(nil)) {
				c.lastLogin = ms
				c.attempts = 0
				c.token = rand.Text() + rand.Text()
				c.expires = now.Add(30 * time.Minute)
				json.NewEncoder(w).Encode(map[string]string{"token": c.token})
				return false
			}
		}
		c.attempts++
		w.WriteHeader(401)
		return false
	}
	if c.token == "" || !now.Before(c.expires) || subtle.ConstantTimeCompare([]byte("Bearer "+c.token), []byte(r.Header.Get("Authorization"))) != 1 {
		w.WriteHeader(401)
		return false
	}
	if route == "logout" {
		c.token = ""
		w.WriteHeader(204)
		return false
	}
	return true
}
func decode(r *http.Request, v any) error {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return invalid
	}
	return nil
}
func (c *console) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self' data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	host, origin, env := Host, "http://"+Host, "development"
	if c.staging {
		host, origin, env = c.stagingHost, "https://"+c.stagingHost, "staging"
		if r.Host != host || !c.access(r) {
			w.WriteHeader(403)
			return
		}
	}
	if r.Host != host || r.URL.RawPath != "" || r.URL.RawQuery != "" {
		http.NotFound(w, r)
		return
	}
	if r.Method == "GET" {
		var name string
		switch r.URL.Path {
		case "/":
			if !c.staging {
				http.NotFound(w, r)
				return
			}
			http.Redirect(w, r, Path+"/", http.StatusFound)
			return
		case Path, Path + "/":
			name = "index.html"
			h.Set("Content-Type", "text/html; charset=utf-8")
		case Path + "/app.js":
			name = "app.js"
			h.Set("Content-Type", "text/javascript")
		case Path + "/style.css":
			name = "style.css"
			h.Set("Content-Type", "text/css")
		default:
			http.NotFound(w, r)
			return
		}
		data, _ := web.ReadFile("web/" + name)
		if c.staging && name == "index.html" {
			data = []byte(strings.Replace(string(data), "<html lang=\"en\">", "<html lang=\"en\" data-staging>", 1))
		}
		w.Write(data)
		return
	}
	if r.Method != "POST" || r.Header.Get("Origin") != origin || r.Header.Get("Content-Type") != "application/json" {
		w.WriteHeader(403)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	h.Set("Content-Type", "application/json")
	route := r.URL.Path
	if len(route) <= len(Path)+1 || route[:len(Path)+1] != Path+"/" {
		w.WriteHeader(404)
		return
	}
	route = route[len(Path)+1:]
	if c.staging {
		switch route {
		case "economies", "snapshot", "browse", "check":
		default:
			w.WriteHeader(403)
			return
		}
	} else if !c.authenticate(w, r, route) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	var q request
	if decode(r, &q) != nil {
		w.WriteHeader(400)
		return
	}
	var out any
	var err error
	if route == "economies" {
		var list []byte
		err = c.db.QueryRow(ctx, "SELECT coalesce(json_agg(economy_id ORDER BY economy_id),'[]') FROM economies WHERE environment=$1 AND ($1='development' OR economy_id='rochain_stage')", env).Scan(&list)
		out = json.RawMessage(list)
	} else {
		var allowed bool
		if q.Economy == "" || (c.staging && q.Economy != "rochain_stage") || c.db.QueryRow(ctx, "SELECT environment=$2 FROM economies WHERE economy_id=$1", q.Economy, env).Scan(&allowed) != nil || !allowed {
			w.WriteHeader(403)
			return
		}
		switch route {
		case "browse":
			out, err = c.browse(ctx, q)
		case "snapshot":
			out, err = c.read(ctx, q)
		case "check":
			err = integrity.CheckEnvironment(ctx, c.db, q.Economy, env)
			if err == nil {
				err = c.verifyStreams(ctx, q.Economy)
			}
			out = map[string]bool{"verified": err == nil}
		case "change":
			out, err = c.change(ctx, q)
		default:
			w.WriteHeader(404)
			return
		}
	}
	if err != nil {
		if err == invalid {
			w.WriteHeader(409)
		} else {
			w.WriteHeader(503)
		}
		return
	}
	json.NewEncoder(w).Encode(out)
}
