# Independent checkpoint verification

Migration 0010 stores signed batches in a local PostgreSQL mock. No public chain, wallet, network submission or external fee is involved. The mock shares the database's failure domain. Independent review requires a reviewer to keep their own trusted key and previously accepted checkpoint.

## Run a private worker

Configure one [worker](../internal/checkpoint/worker.go) per economy and ledger stream. Supply a persistent Ed25519 signing key from a trusted service. Never ship it to a reviewer, game server or client.

```go
w := checkpoint.Worker{
    DB: db, Economy: economy, Stream: "market/trades", Key: key,
}
err := w.Run(ctx, 30*time.Second)
```

Run this in a separate process or supervised goroutine. A tick replays the full private stream and checks earlier batches before signing up to 256 new event hashes. This favors reviewability at sandbox scale. No request waits for the worker. Inspect w.Status for published and pending event counts. A missing stream has no head yet. Alert on worker exit, invalid history or persistent backlog. Pause by cancelling the worker context. On recovery restart with the same key. Duplicate range inserts cannot replace an existing batch.

For a manual tick use w.Step(ctx). An empty batch means no new publication. For existing batches read local_checkpoints.batch privately by economy, stream and sequence range, then JSON-decode into checkpoint.Batch. Call batch.Prove(sequence) and JSON-encode the resulting proof. Release only the proof to an authorized reviewer. Keep the mapping, database rows, orders, payloads, player IDs and issuer credentials private. Opaque channel hashes can be guessed from known names. Review linkability and timing leakage before any public use.

## Verify offline

Build the [verifier](../backend/cmd/verifyproof) from the kit root with Go on PATH. After building, the binary needs no database or network. Pin the public key, channel, prior anchor, sequence and expected event hash from trusted records outside the supplied proof.

```powershell
go build -buildvcs=false -o verifyproof.exe ./backend/cmd/verifyproof
Get-Content -Raw proof.json | .\verifyproof.exe $publicHex $channel 0 - $sequence $eventHash
```

Use 0 and a dash only for the first range. For the next range supply the prior accepted Last value and the link printed by the verifier. A nonzero exit means reject. Check the requested sequence independently. Do not advance the anchor on error. For more proofs in the same batch retain the same prior anchor.

## Encoding and guarantees

- SHA-256 digests are lowercase hex. Hash each UTF-8 leaf as `rochain/leaf/v1|sequence|eventHash` with decimal sequence. Hash parents as `rochain/node/v1|left|right`. Duplicate the final node on odd levels. Derive sibling direction from the zero-based offset.
- Sign the bytes of `rochain/manifest/v1|` followed by compact JSON of Header in field order Channel, First, Last, Previous, Root. Link the next range using SHA-256 of `rochain/link/v1|` followed by compact Signed JSON, including the base64 signature. See [the implementation](../internal/checkpoint/proof.go).

- **Inclusion** proves the expected digest belongs to a signed range. **Completeness** requires consecutive linked ranges through an independently retained head plus comparison with the underlying stream. A hidden tail or omitted stream can escape a single proof. **Valid issuance** separately requires replay and verification of budgets, rewards, authority and custody.

## External publication remains disabled

The network allowlist is empty. The per-submission and daily fee ceilings are both zero. Before changing either, approve a named network and chain ID, independent archival access, a privacy review, numerical caps, an explicit finality rule and an incident owner. Reject unknown chains and unpriced submissions. Require two independent observers to agree on canonical finalized inclusion. Never label a pending transaction final.

After a reorganization mark affected ranges pending, preserve old receipts, find the last common finalized anchor and resubmit only the identical signed manifests in order within the approved budget. Halt on a conflicting finalized root. Never reverse a player trade based on publication status.

The worker pins one key per history. For rotation pause signing, retain earlier public keys and distribute a separately authenticated handoff binding the last accepted anchor, new public key and activation sequence. Require independent approval and a verifier supporting that handoff before resuming. The local worker rejects a changed historical key. A suspected compromise requires freezing publication and auditing from the last independently retained anchor.
