package ledger

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"strconv"
)

const (
	Version = 1
	genesis = "0000000000000000000000000000000000000000000000000000000000000000"
)

// v1 frames every UTF-8 field (including the domain) with its u32 big-endian
// byte count. Terms are in the action's documented order, never raw wire JSON.
func hash(domain string, fields ...string) string {
	h := sha256.New()
	for _, s := range append([]string{domain}, fields...) {
		var n [4]byte
		binary.BigEndian.PutUint32(n[:], uint32(len(s)))
		h.Write(n[:])
		h.Write([]byte(s))
	}
	return hex.EncodeToString(h.Sum(nil))
}

type Command struct {
	Economy, Operation, Action string
	Actor                      int64
	Terms                      []string
}

func (c Command) Digest() string {
	fields := []string{c.Economy, c.Operation, strconv.FormatInt(c.Actor, 10), c.Action}
	return hash("rochain/intent/v1", append(fields, c.Terms...)...)
}

// Body uses a fixed field order and only string values in the result map.
// The exact compact JSON bytes are persisted, independent of JSONB formatting.
type Body struct {
	Action     string            `json:"action"`
	Terms      []string          `json:"terms"`
	IntentHash string            `json:"intentHash"`
	Result     map[string]string `json:"result"`
}

type Event struct {
	Economy, Stream, ID, Transaction string
	Version                          int
	Sequence                         int64
	Previous, PayloadHash, Hash      string
	Payload                          json.RawMessage
}

func (e Event) digest() string {
	return hash("rochain/event/v1", strconv.Itoa(e.Version), e.Economy, e.Stream,
		strconv.FormatInt(e.Sequence, 10), e.ID, e.Transaction, e.Previous, e.PayloadHash)
}
