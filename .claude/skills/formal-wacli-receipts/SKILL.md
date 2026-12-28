---
name: formal-wacli-receipts
description: Model-check message_receipts state transitions in internal/store/message_receipts.go and internal/store/messages.go. Proves per-recipient receipt ranks never regress on out-of-order WhatsApp events, PlayedBy <= ReadBy <= DeliveredTo always holds, and incoming messages always report zero counts.
---

# Formal check: wacli message receipt monotonicity

WhatsApp delivers receipt events (`delivered`, `read`, `played`) out of order and with duplicates across reconnects. `UpsertMessageReceipt` in `internal/store/message_receipts.go` guards updates by rank (`delivered=1`, `read=2`, `played=3`) and restricts writes to `from_me = 1`.

## Run it

```sh
mkdir -p /tmp/fv-wacli-receipts && cp .claude/skills/formal-wacli-receipts/receipt_monotonicity.{tla,cfg} /tmp/fv-wacli-receipts/
cd /tmp/fv-wacli-receipts && java -cp "$HOME/.local/share/tla/tla2tools.jar" tlc2.TLC -workers 1 -config receipt_monotonicity.cfg receipt_monotonicity.tla
```

Pass: `Model checking completed. No error has been found.` with zero invariant or action violations.

## What is covered

- `internal/store/message_receipts.go` `UpsertMessageReceipt`: `WHERE EXISTS (... from_me = 1)` and `ON CONFLICT DO UPDATE ... WHERE ? > CASE message_receipts.status ...`.
- `internal/store/message_receipts.go` `MessageReceipts` and `internal/store/messages.go` `receiptColumns`: counts for `DeliveredTo` (any receipt), `ReadBy` (`read` or `played`), and `PlayedBy` (`played`).

## Invariants checked

1. `IncomingAlwaysZero`: when `from_me = 0`, all three receipt counts stay `0` regardless of incoming receipt events.
2. `CountsOrdered`: `0 <= PlayedBy <= ReadBy <= DeliveredTo` holds across every reachable state.
3. `MonotonicStep`: no recipient's stored receipt rank ever moves backwards on duplicate or out-of-order events.
