// Package checkpoint commits to ordered ledger event hashes without exposing their payloads.
package checkpoint

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

const Limit = 256

type Header struct {
	Channel        string
	First, Last    int64
	Previous, Root string
}
type Signed struct {
	Header    Header
	Signature []byte
}
type Batch struct {
	Signed  Signed
	Records []string
}
type Proof struct {
	Signed   Signed
	Sequence int64
	Record   string
	Path     []string
}
type Anchor struct {
	Channel string
	Last    int64
	Link    string
}

var Invalid = errors.New("invalid checkpoint")

func digest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func valid(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == 32 && hex.EncodeToString(b) == s
}
func leaf(n int64, r string) string { return digest(fmt.Sprintf("rochain/leaf/v1|%d|%s", n, r)) }
func node(l, r string) string       { return digest("rochain/node/v1|" + l + "|" + r) }
func (h Header) message() []byte {
	b, _ := json.Marshal(h)
	return append([]byte("rochain/manifest/v1|"), b...)
}
func (s Signed) Anchor() Anchor {
	b, _ := json.Marshal(s)
	return Anchor{s.Header.Channel, s.Header.Last, digest("rochain/link/v1|" + string(b))}
}
func (s Signed) check(pub ed25519.PublicKey, a Anchor) error {
	h := s.Header
	if len(pub) != ed25519.PublicKeySize || !valid(h.Channel) || h.Channel != a.Channel || a.Last < 0 || h.First < 1 || h.First != a.Last+1 || h.Last < h.First || h.Last-h.First >= Limit || h.Previous != a.Link || a.Last == 0 && a.Link != "" || a.Last > 0 && !valid(a.Link) || !valid(h.Root) || !ed25519.Verify(pub, h.message(), s.Signature) {
		return Invalid
	}
	return nil
}

// Duplicate the last node on odd levels. Directions derive from sequence.
func tree(first int64, records []string, index int) (string, []string, error) {
	if index < 0 || index >= len(records) || len(records) > Limit {
		return "", nil, Invalid
	}
	level := make([]string, len(records))
	for i, r := range records {
		if !valid(r) {
			return "", nil, Invalid
		}
		level[i] = leaf(first+int64(i), r)
	}
	var path []string
	for len(level) > 1 {
		if len(level)%2 == 1 {
			level = append(level, level[len(level)-1])
		}
		path = append(path, level[index^1])
		index /= 2
		for i := 0; i < len(level); i += 2 {
			level[i/2] = node(level[i], level[i+1])
		}
		level = level[:len(level)/2]
	}
	return level[0], path, nil
}
func Build(key ed25519.PrivateKey, a Anchor, records []string) (Batch, error) {
	if len(key) != ed25519.PrivateKeySize {
		return Batch{}, Invalid
	}
	root, _, err := tree(a.Last+1, records, 0)
	if err != nil {
		return Batch{}, err
	}
	h := Header{a.Channel, a.Last + 1, a.Last + int64(len(records)), a.Link, root}
	b := Batch{Signed{h, ed25519.Sign(key, h.message())}, slices.Clone(records)}
	return b, b.Signed.check(key.Public().(ed25519.PublicKey), a)
}
func (b Batch) Prove(seq int64) (Proof, error) {
	h := b.Signed.Header
	if seq < h.First || seq > h.Last || int64(len(b.Records)) != h.Last-h.First+1 {
		return Proof{}, Invalid
	}
	i := int(seq - h.First)
	root, path, err := tree(h.First, b.Records, i)
	if err != nil || root != h.Root {
		return Proof{}, Invalid
	}
	return Proof{b.Signed, seq, b.Records[i], path}, nil
}
func (p Proof) Verify(pub ed25519.PublicKey, a Anchor, expected string) error {
	h := p.Signed.Header
	if p.Signed.check(pub, a) != nil || p.Sequence < h.First || p.Sequence > h.Last || !valid(expected) || p.Record != expected {
		return Invalid
	}
	x := leaf(p.Sequence, p.Record)
	i, n := p.Sequence-h.First, h.Last-h.First+1
	for _, s := range p.Path {
		if n <= 1 || !valid(s) {
			return Invalid
		}
		if i%2 == 1 {
			x = node(s, x)
		} else {
			if i+1 == n && s != x {
				return Invalid
			}
			x = node(x, s)
		}
		i /= 2
		n = (n + 1) / 2
	}
	if n != 1 || x != h.Root {
		return Invalid
	}
	return nil
}
