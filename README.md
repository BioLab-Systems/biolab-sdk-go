# BioLab.run SDK for Go

The Go client for the [BioLab.run public API](https://docs.biolab.run/development/api/):
workspaces, projects, samples, project files and uploads, pipeline runs, events
and webhooks. Version 0.1.0. Standard library only; no dependencies.

## Install

Needs Go 1.23 or later (the list iterators are `iter.Seq2`).

```sh
go get github.com/BioLab-Systems/biolab-sdk-go
```

```go
import biolabrun "github.com/BioLab-Systems/biolab-sdk-go"
```

## Example

Error handling is left out to keep it to five lines; `doc.go` has the full
version.

```go
client, err := biolabrun.NewClient()                          // reads BIOLAB_API_KEY
page, err := client.ListWorkspaces(ctx, nil)                  // one page: page.Data, page.Next
for run, err := range client.ListRunsAll(ctx, "ws_1", "prj_1", nil) { fmt.Println(run.Ref, run.State, err) }
event, err := biolabrun.VerifyWebhook(secret, r.Header, body) // body exactly as received
fmt.Println(page.Data, event, err)
```

## The client

- `NewClient(opts ...Option)` fails at once when there is no key: pass
  `WithAPIKey`, or set `BIOLAB_API_KEY`. `WithTest()` selects
  `https://test.biolab.run/api/public/v1` and reads `BIOLAB_TEST_API_KEY`
  instead; `WithBaseURL` overrides both.
- `WithHTTPClient`, `WithTimeout` (60 s per attempt by default) and
  `WithMaxRetries` (3 by default; 0 turns retries off).
- Every method takes a `context.Context` first. There is one method per API
  operation (27), named as the operation (`ListWorkspaces`, `GetRun`,
  `RegisterSample`, …). Path parameters are arguments; query parameters and
  bodies are a struct.
- Every list method returns one `Page[T]` (`ListEvents` returns an
  `EventPage` with `Last`), and a `…All` method iterates over every item,
  following `next` as `after` until it is null.
- Records are typed structs. Fields the API may send as null are pointers;
  timestamps are kept as the API's RFC 3339 strings. Unknown fields are
  ignored.

## Errors and retries

An answer other than 2xx is an `*APIError` with `Status`, `Code`, `Message`,
`Field` and `RequestID`; reach it with `errors.As`. No answer at all (network
failure or timeout) is a `*ConnectionError`, with `Timeout` set for a timeout.
A cancelled context comes back as the context's own error.

429, 500, 502, 503 and 504 are retried for GET, PUT and DELETE, for the
operations the API documents as safe to repeat (`RegisterSample`,
`StartUpload`, `ResumeUpload`, `ConfirmUpload`), and for a POST or PATCH sent
with `biolabrun.WithIdempotencyKey(ctx, key)`. The client waits `Retry-After`
when the API sends it, otherwise 0.5 s × 2^attempt with jitter, at most 8 s.

## Files

`DownloadFile` returns the bytes of one inclusive range pinned to a
generation. `DownloadTo` and `DownloadToFile` download a whole file in ranges
of at most 16 MiB, pinned to the generation from `StatFile`, and check the
CRC32C (Castagnoli) at the end; `DownloadToFile` writes beside the destination
and renames only after the check passes. Uploads cover the three API calls
(`StartUpload`, `ResumeUpload`, `ConfirmUpload`); the PUT of the bytes to the
storage session is not in this version.

## Webhooks

`VerifyWebhook(secret, header, body, opts...)` checks the Standard Webhooks
signature (`webhook-id`, `webhook-timestamp`, `webhook-signature`, any of
several `v1,` signatures, HMAC-SHA256 with the key after `whsec_`, compared in
constant time) and rejects a timestamp more than five minutes from now
(`WithTolerance` changes that). It returns the `*WebhookEvent` or a
`*WebhookError`.

## Tests

Run these commands from the repository root. The tests start the stand-in
API, `testserver/server.py`, so they
need `python3` on the path and the whole repository checked out.

```sh
go test ./...
gofmt -l . && go vet ./...
```

## Licence

Apache-2.0; see `LICENSE`.
