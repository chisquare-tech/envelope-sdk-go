// Sends one message and prints its id. With a test key (env_test_…) the
// message is captured, not delivered: see it in the dashboard's Messages.
//
//	ENVELOPE_API_KEY=env_test_… ENVELOPE_FROM=hello@yourdomain.com ENVELOPE_TO=you@example.com go run ./examples/send
package main

import (
	"context"
	"fmt"
	"os"

	envelope "github.com/chisquare-tech/envelope-sdk-go"
)

func main() {
	var opts []envelope.Option
	if u := os.Getenv("ENVELOPE_BASE_URL"); u != "" {
		opts = append(opts, envelope.WithBaseURL(u))
	}
	c := envelope.New(os.Getenv("ENVELOPE_API_KEY"), opts...)
	res, err := c.Messages.Send(context.Background(), &envelope.MessagesSendRequest{
		From:    os.Getenv("ENVELOPE_FROM"),
		To:      []string{os.Getenv("ENVELOPE_TO")},
		Subject: "Hello from the Go SDK",
		Text:    "Sent with envelope-sdk-go.",
	}, &envelope.MessagesSendParams{IdempotencyKey: os.Getenv("ENVELOPE_IDEMPOTENCY_KEY")})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(res.ID)
}
