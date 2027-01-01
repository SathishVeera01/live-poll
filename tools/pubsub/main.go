// This isolated probe never touches application keys or poll channels.
package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

func options(raw string) (*redis.Options, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "rediss" || !strings.HasSuffix(strings.ToLower(u.Hostname()), ".upstash.io") || u.User == nil || u.Port() == "" || u.RawQuery != "" {
		return nil, errors.New("Use the native rediss:// connection URL from Upstash with a port and no query parameters.")
	}
	o, err := redis.ParseURL(raw)
	if err != nil || o.Password == "" {
		return nil, errors.New("Invalid Redis connection URL.")
	}
	o.TLSConfig = &tls.Config{ServerName: u.Hostname(), MinVersion: tls.VersionTLS12}
	o.Protocol = 2
	o.DisableIdentity = true
	o.ContextTimeoutEnabled = true
	return o, nil
}

func roundTrip(o *redis.Options) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client := redis.NewClient(o)
	defer client.Close()
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return errors.New("random token unavailable")
	}
	ch := "guvi.probe." + hex.EncodeToString(nonce)
	payload := "check-" + ch
	sub := client.Subscribe(ctx, ch)
	defer sub.Close()
	ack, err := sub.ReceiveTimeout(ctx, 6*time.Second)
	a, ok := ack.(*redis.Subscription)
	if err != nil || !ok || a.Kind != "subscribe" || a.Channel != ch {
		return errors.New("subscription acknowledgement failed")
	}
	// PubSub holds a dedicated connection. Publish uses a second connection.
	if err := client.Publish(ctx, ch, payload).Err(); err != nil {
		return errors.New("publish failed")
	}
	raw, err := sub.ReceiveTimeout(ctx, 6*time.Second)
	msg, ok := raw.(*redis.Message)
	if err != nil || !ok || msg.Channel != ch || msg.Payload != payload {
		return errors.New("matching message not received")
	}
	return nil
}

func main() {
	o, err := options(os.Getenv("REDIS_URL"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	for i := 1; i <= 2; i++ {
		start := time.Now()
		if err := roundTrip(o); err != nil {
			fmt.Fprintln(os.Stderr, "FAIL:", err)
			os.Exit(1)
		}
		fmt.Printf("PASS %d/2 | TLS, subscribed, published and received | %s\n", i, time.Since(start).Round(time.Millisecond))
	}
}
