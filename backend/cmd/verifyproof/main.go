// Offline verifier. Trust inputs must come from outside the proof.
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"rochain/internal/checkpoint"
	"strconv"
)

func main() {
	if len(os.Args) != 7 {
		fmt.Fprintln(os.Stderr, "verifyproof PUBLIC_HEX CHANNEL PRIOR_LAST PRIOR_LINK_OR_DASH SEQUENCE EVENT_HASH < proof.json")
		os.Exit(2)
	}
	pub, e1 := hex.DecodeString(os.Args[1])
	last, e2 := strconv.ParseInt(os.Args[3], 10, 64)
	seq, e3 := strconv.ParseInt(os.Args[5], 10, 64)
	link := os.Args[4]
	if link == "-" {
		link = ""
	}
	a := checkpoint.Anchor{Channel: os.Args[2], Last: last, Link: link}
	var p checkpoint.Proof
	d := json.NewDecoder(io.LimitReader(os.Stdin, 65536))
	d.DisallowUnknownFields()
	if e1 != nil || e2 != nil || e3 != nil || d.Decode(&p) != nil || d.Decode(new(any)) != io.EOF || seq != p.Sequence || p.Verify(pub, a, os.Args[6]) != nil {
		fmt.Fprintln(os.Stderr, "invalid proof")
		os.Exit(1)
	}
	fmt.Println("verified", p.Signed.Anchor().Link)
}
