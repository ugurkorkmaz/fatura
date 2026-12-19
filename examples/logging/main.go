// This example shows how to attach a structured logger to the client and watch
// request/retry metadata without ever exposing credentials or tokens.
//
// It uses the test portal and allocates a temporary test user with
// LoginWithTestUser. Run it with:
//
//	go run ./examples/logging
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/ugurkorkmaz/fatura"
)

func main() {
	ctx := context.Background()
	client := fatura.NewTestClient(
		fatura.WithTimeout(30*time.Second),
		fatura.WithLogger(fatura.LoggerFunc(func(entry fatura.LogEntry) {
			log.Printf("level=%s event=%s op=%s attempt=%d status=%d duration=%s callid=%s err=%s",
				entry.Level, entry.Event, entry.Op, entry.Attempt, entry.StatusCode,
				entry.Duration, entry.CallID, entry.Error)
		})),
	)

	username, _, err := client.LoginWithTestUser(ctx)
	if err != nil {
		log.Fatalf("login failed: %v", err)
	}
	defer func() { _ = client.Logout(ctx) }()

	user, err := client.GetUser(ctx)
	if err != nil {
		log.Fatalf("GetUser: %v", err)
	}
	fmt.Printf("Logged in as %s (%s)\n", username, user.Unvan)
}
