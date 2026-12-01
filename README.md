# envelope-sdk-go

The Envelope API for Go: send and receive mail, inboxes, domains, webhooks.

```sh
go get github.com/chisquare-tech/envelope-sdk-go
```

```go
c := envelope.New(os.Getenv("ENVELOPE_API_KEY"))
res, err := c.Messages.Send(ctx, &envelope.MessagesSendRequest{
	From: "hello@yourdomain.com", To: []string{"ada@example.com"},
	Subject: "Hello", Text: "Sent with Envelope.",
}, &envelope.MessagesSendParams{IdempotencyKey: orderID})
```

Verify a webhook: `ev, err := envelope.VerifyWebhook(body, r.Header.Get(envelope.SignatureHeader), secret, 0)`.

Example: `go run ./examples/send`. Tests: `go test ./...`.

## Webhooks

Every delivery is signed in the `Envelope-Signature` header: `t=<unix>,v1=<hex HMAC-SHA256 of "<t>.<raw body>">`. While a secret is being rotated there is one `v1` per secret. Verify against the raw body, before parsing it; deliveries more than 5 minutes old are refused as replays. Deliveries are at least once: use the event `id` to drop repeats.

## Errors and lists

A failed request raises an error carrying the HTTP status, the API's stable `code` (`not_found`, `rate_limited`…), the message, and `Retry-After` on 429 and 503. Lists that page return the items with a next cursor; pass it back as `cursor` for the next page.

## Generated

The operations and types are generated from the API's OpenAPI document and event catalog (`openapi/v1.json`, `openapi/events.json` in envelope-gox-apps, `cmd/gensdk`). Do not edit generated files; regenerate them.

Reference: https://envelope.mx/docs/api
