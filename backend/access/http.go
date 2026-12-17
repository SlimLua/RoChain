package access

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"rochain/backend/ledger"
	"rochain/internal/coins"
)

type api struct {
	db    *pgxpool.Pool
	audit *slog.Logger
	slots chan struct{}
}

func Handler(db *pgxpool.Pool, audit io.Writer) http.Handler {
	return &api{db, slog.New(slog.NewJSONHandler(audit, nil)), make(chan struct{}, 32)}
}

type request struct {
	principal
	capability                        Capability
	secret, session, operation, value string
	input                             map[string]string
}

type response struct {
	status int
	body   any
}

func failure(status int, code string) response {
	return response{status, map[string]string{"error": code}}
}

func (a *api) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id := randomToken(16)
	w.Header().Set("X-Correlation-Id", id)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	var req request
	res := a.handle(w, r, &req)
	// Allowlisted fields only. Never serialize requests, URLs, errors or credentials.
	scope := ""
	if req.generation > 0 {
		// Only group verified bindings. Never put caller-provided identifiers in the log.
		scope = hex.EncodeToString(digest(Environment + "/" + req.Economy + "/" + req.KeyID)[:12])
	}
	a.audit.Info("access", "correlationId", id, "scope", scope, "capability", string(req.capability), "status", res.status)
	if res.status == http.StatusTooManyRequests {
		w.Header().Set("Retry-After", "60")
	}
	w.WriteHeader(res.status)
	_ = json.NewEncoder(w).Encode(res.body)
}

var (
	invalid      = failure(400, "INVALID_REQUEST")
	denied       = failure(403, "RESTRICTED")
	unavailable  = failure(503, "RETRY_LATER")
	missing      = failure(404, "NOT_AVAILABLE")
	limited      = failure(429, "RATE_LIMITED")
	legPattern   = regexp.MustCompile("^[A-Za-z0-9_-]{1,64}[.][1-9][0-9]{0,18}(,[A-Za-z0-9_-]{1,64}[.][1-9][0-9]{0,18}){0,3}$")
	tokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
)

func singleton(h http.Header, name string) string {
	v := h.Values(name)
	if len(v) != 1 {
		return ""
	}
	return v[0]
}

func (a *api) handle(w http.ResponseWriter, r *http.Request, q *request) response {
	select {
	case a.slots <- struct{}{}:
		defer func() { <-a.slots }()
	default:
		return limited
	}
	if len(r.RequestURI) > 256 || r.URL.RawQuery != "" || r.URL.ForceQuery || r.URL.RawPath != "" || len(r.Header) > 48 {
		return invalid
	}
	parts := strings.Split(r.URL.Path, "/")
	if len(parts) < 5 || parts[1] != "v1" || parts[2] != "economies" {
		return missing
	}
	q.Economy = parts[3]
	var fields []string
	switch {
	case len(parts) == 7 && parts[4] == "market" && r.Method == "POST":
		q.capability, q.value, q.operation = Market, parts[5], parts[6]
		switch q.value {
		case "offer":
			fields = []string{"definition", "trait", "give", "want", "recipient", "price", "policy", "ttl"}
		case "revise":
			fields = []string{"deal", "digest", "definition", "trait", "give", "want", "recipient", "price", "policy", "ttl"}
		case "auction":
			fields = []string{"definition", "trait", "give", "price", "increment", "window", "extension", "policy", "ttl"}
		case "withdraw":
			fields = []string{"deal", "digest"}
		case "accept":
			fields = []string{"deal", "digest"}
		case "bid":
			fields = []string{"deal", "digest", "price"}
		case "watch":
			fields = []string{"definition", "trait", "price", "cooldown"}
		case "mute":
			fields = []string{"watch", "muted"}
		case "remove":
			fields = []string{"watch"}
		case "chart":
			fields = []string{"definition", "trait", "interval"}
		case "place":
			fields = []string{"definition", "trait", "side", "price", "quantity", "policy", "ttl", "item", "version"}
		case "cancel":
			fields = []string{"order"}
		case "seen":
			fields = []string{"sale"}
		case "buy":
			fields = []string{"order", "item", "price", "policy"}
		case "page":
			fields = []string{"view", "cursor", "filter"}
		default:
			return missing
		}
	case len(parts) == 6 && parts[4] == "inventory" && r.Method == "POST":
		q.capability = Inventory
		q.session = singleton(r.Header, "X-RoChain-Session")
		if !tokenPattern.MatchString(q.session) {
			return denied
		}
		q.operation = parts[5]
		switch q.operation {
		case "page":
			fields = []string{"cursor", "after"}
		case "join", "sync":
			fields = []string{"cursor"}
		case "equip":
			fields = []string{"instanceId", "expectedVersion"}
		case "renew", "release":
			fields = []string{"instanceId", "leaseId"}
		case "reward":
			fields = []string{"instanceId", "leaseId", "operationId"}
		default:
			return missing
		}
	case len(parts) == 5 && parts[4] == "sessions" && r.Method == "POST":
		q.capability, fields = OpenSession, []string{"userId"}
	case len(parts) == 6 && parts[4] == "receipts" && r.Method == "GET":
		q.capability, q.operation = ReadReceipt, parts[5]
	case len(parts) == 6 && parts[4] == "counter" && r.Method == "POST":
		q.capability, q.operation, fields = IncrementCounter, parts[5], []string{"amount"}
	case len(parts) == 5 && parts[4] == "coins" && r.Method == "GET":
		q.capability = ReadCoins
	case len(parts) == 7 && parts[4] == "coins" && r.Method == "POST":
		q.operation = parts[6]
		fields = []string{"amount"}
		switch parts[5] {
		case "issue":
			q.capability = IssueCoins
		case "sink":
			q.capability = SinkCoins
		case "reserve":
			q.capability = ReserveCoins
		case "release":
			q.capability, fields = ReleaseCoins, []string{"holdId"}
		default:
			return missing
		}
	case len(parts) == 7 && parts[4] == "assets" && r.Method == "POST":
		q.operation = parts[6]
		switch parts[5] {
		case "mint":
			q.capability = MintAsset
			fields = []string{"definitionId", "definitionVersion", "sourceEvent", "rewardSlot"}
		case "burn", "quarantine":
			q.capability = BurnAsset
			if parts[5] == "quarantine" {
				q.capability = QuarantineAsset
			}
			fields = []string{"definitionId", "instanceId", "expectedVersion"}
		default:
			return missing
		}
	case len(parts) == 6 && parts[4] == "supply" && r.Method == "GET":
		if !identifier.MatchString(parts[5]) {
			return invalid
		}
		q.capability, q.value = ReadSupply, parts[5]
	case len(parts) == 5 && parts[4] == "issuer" && r.Method == "GET":
		q.capability = InspectIssuer
	case len(parts) == 5 && parts[4] == "registry" && r.Method == "GET":
		q.capability = ReadRegistry
	case len(parts) == 5 && parts[4] == "registry" && r.Method == "PUT":
		q.capability, fields = WriteRegistry, []string{"displayName"}
	default:
		return missing
	}
	switch q.capability {
	case Market, ReadReceipt, IncrementCounter, MintAsset, BurnAsset, QuarantineAsset, ReadCoins, IssueCoins, SinkCoins, ReserveCoins, ReleaseCoins:
		if q.capability != ReadCoins && !identifier.MatchString(q.operation) {
			return invalid
		}
		q.session = singleton(r.Header, "X-RoChain-Session")
		if !tokenPattern.MatchString(q.session) {
			return denied
		}
	}
	auth, ok := strings.CutPrefix(singleton(r.Header, "Authorization"), "Bearer ")
	if !ok {
		return denied
	}
	q.KeyID, q.secret, ok = strings.Cut(auth, ".")
	q.Server = singleton(r.Header, "X-RoChain-Server")
	q.Universe = singleton(r.Header, "X-RoChain-Universe")
	if !ok || !tokenPattern.MatchString(q.secret) || !q.valid() ||
		singleton(r.Header, "X-RoChain-Environment") != Environment {
		return denied
	}

	if r.ContentLength > 1024 {
		return failure(413, "TOO_LARGE")
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1024))
	if err != nil {
		var size *http.MaxBytesError
		if errors.As(err, &size) {
			return failure(413, "TOO_LARGE")
		}
		return invalid
	}
	if len(fields) == 0 {
		if len(body) != 0 {
			return invalid
		}
	} else {
		media, _, err := mime.ParseMediaType(singleton(r.Header, "Content-Type"))
		if err != nil || media != "application/json" || !utf8.Valid(body) {
			return invalid
		}
		q.input, ok = exactFields(body, fields)
		if !ok {
			return invalid
		}
		for field, value := range q.input {
			switch field {
			case "userId", "amount", "definitionVersion", "expectedVersion", "rewardSlot":
				if !decimal(value) {
					return invalid
				}
			case "give", "want":
				if !legPattern.MatchString(value) {
					return invalid
				}
			case "cursor":
				if value != "0" && !decimal(value) {
					return invalid
				}
			case "displayName":
				if strings.TrimSpace(value) == "" || utf8.RuneCountInString(value) > 100 || strings.ContainsRune(value, 0) {
					return invalid
				}
			default:
				if !identifier.MatchString(value) {
					return invalid
				}
			}
		}
		if len(fields) == 1 && q.capability != Market {
			q.value = q.input[fields[0]]
		}
		if (q.capability == IssueCoins || q.capability == SinkCoins || q.capability == ReserveCoins) && q.number("amount") > coins.MaxUnits {
			return invalid
		}
	}
	if q.capability == Market && q.value == "page" && !slices.Contains([]string{"rules", "alerts", "deals", "searches", "quote", "history", "browse", "mine", "activity"}, q.input["view"]) {
		return invalid
	}
	if strings.HasPrefix(q.operation, "mx_") || strings.HasPrefix(q.input["operationId"], "mx_") || strings.HasPrefix(q.input["holdId"], "mx_") {
		return invalid
	}
	return a.run(r.Context(), q)
}

func (a *api) run(ctx context.Context, q *request) response {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var result response
	err := ledger.Transact(ctx, a.db, func(tx pgx.Tx) error {
		err := q.authorize(ctx, tx, q.secret, q.capability)
		if err == nil {
			result, err = q.execute(ctx, tx)
		}
		// Commit quota for valid credentials even when the requested action is denied.
		switch {
		case errors.Is(err, ErrDenied):
			result = denied
		case errors.Is(err, errLimited):
			result = limited
		case errors.Is(err, ledger.ErrConflict):
			result = failure(409, "INTENT_CONFLICT")
		case (q.capability == ReadReceipt || q.capability == ReadRegistry || q.capability == WriteRegistry || q.capability == ReadSupply) && errors.Is(err, pgx.ErrNoRows):
			result = missing
		default:
			return err
		}
		return nil
	})
	if errors.Is(err, ledger.ErrUnknownOutcome) {
		return failure(503, "UNKNOWN_OUTCOME")
	}
	if err != nil {
		return unavailable
	}
	return result
}

// Require all declared string fields exactly once, in any order.
func exactFields(b []byte, fields []string) (map[string]string, bool) {
	d := json.NewDecoder(bytes.NewReader(b))
	begin, err := d.Token()
	if err != nil || begin != json.Delim('{') {
		return nil, false
	}
	out := make(map[string]string, len(fields))
	for d.More() {
		key, err := d.Token()
		name, ok := key.(string)
		if err != nil || !ok || !slices.Contains(fields, name) {
			return nil, false
		}
		if _, duplicate := out[name]; duplicate {
			return nil, false
		}
		value, err := d.Token()
		s, ok := value.(string)
		if err != nil || !ok {
			return nil, false
		}
		out[name] = s
	}
	end, err := d.Token()
	if err != nil || end != json.Delim('}') {
		return nil, false
	}
	_, err = d.Token()
	return out, len(out) == len(fields) && err == io.EOF
}
