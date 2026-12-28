---
name: verify-wacli
description: Prove a wacli change works against the real WhatsApp SQLite store and the live triage-hub pass-through. Use after deploying a CI-built wacli binary, before marking work done.
---

# Verify wacli

Never build or run `go test` on a shared VPS; GitHub Actions runs CI and uploads the `wacli-linux-amd64` artifact.

## 1. Verify the installed binary and version

Check the deployed binary on the host running `wa-bridge`:

```sh
wacli --version
```

Pass: prints the expected build version cleanly with exit code 0.

## 2. Verify live message listing and receipt counts

Query a real direct chat containing an outgoing voice message from the store:

```sh
wacli --store ~/.wacli messages list --chat <chat-jid> --limit 10 --json
```

Pass: JSON `data.messages` includes `DeliveredTo`, `ReadBy`, and `PlayedBy` integer fields on every row, incoming rows have `0` for all three, and an outgoing voice message played by the peer has `PlayedBy >= 1`, `ReadBy >= PlayedBy`, and `DeliveredTo >= ReadBy`.

## 3. Verify single-message show agrees with list

```sh
wacli --store ~/.wacli messages show --chat <chat-jid> --id <msg-id> --json
```

Pass: `DeliveredTo`, `ReadBy`, and `PlayedBy` match the values reported by `messages list`.

## 4. Verify live hub pass-through

Read `/v1/wazig/messages?chat=<account>:<chat-jid>&limit=20` from `triage-hub` with the hub token.

Pass: HTTP 200 JSON array preserves `DeliveredTo`, `ReadBy`, and `PlayedBy` verbatim without stripping or altering counts.
