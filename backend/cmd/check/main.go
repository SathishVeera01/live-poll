// Command check exercises local storage without creating users or poll records.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"time"

	"example.com/guvi-live-poll/backend/internal/storage"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func run() error {
	mode := "write"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	if mode != "write" && mode != "read" {
		return errors.New("use write or read")
	}
	if os.Getenv("REDIS_URL") != "" || os.Getenv("MONGODB_URI") != "" || os.Getenv("MONGODB_DATABASE") != "" {
		return errors.New("local check requires default local connections. Use a fresh terminal without database overrides")
	}
	s, err := storage.Open()
	if err != nil {
		return err
	}
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err = s.EnsureIndexes(ctx); err != nil {
		return err
	}
	fmt.Println("PASS  MongoDB indexes")
	b := make([]byte, 16)
	if _, err = rand.Read(b); err != nil {
		return err
	}
	token := hex.EncodeToString(b)
	coll := s.DB.Collection("development_checks")
	filter := bson.M{"_id": "milestone-2"}
	if mode == "write" {
		_, err = coll.UpdateOne(ctx, filter, bson.M{"$set": bson.M{"marker": token}}, options.UpdateOne().SetUpsert(true))
		if err != nil {
			return errors.New("MongoDB write failed")
		}
	}
	var row struct {
		Marker string `bson:"marker"`
	}
	if err = coll.FindOne(ctx, filter).Decode(&row); err != nil || row.Marker == "" || (mode == "write" && row.Marker != token) {
		return errors.New("MongoDB marker missing or incorrect. Run the write check before restarting")
	}
	fmt.Println("PASS  MongoDB marker:", row.Marker)
	ch := "guvi.check." + token
	sub := s.Redis.Subscribe(ctx, ch)
	defer sub.Close()
	raw, err := sub.ReceiveTimeout(ctx, 4*time.Second)
	ack, ok := raw.(*redis.Subscription)
	if err != nil || !ok || ack.Kind != "subscribe" || ack.Channel != ch {
		return errors.New("Redis subscription failed")
	}
	if err = s.Redis.Publish(ctx, ch, token).Err(); err != nil {
		return errors.New("Redis publish failed")
	}
	raw, err = sub.ReceiveTimeout(ctx, 4*time.Second)
	msg, ok := raw.(*redis.Message)
	if err != nil || !ok || msg.Channel != ch || msg.Payload != token {
		return errors.New("Redis message missing or mismatched")
	}
	fmt.Println("PASS  Redis Pub/Sub received the exact message")
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL", err)
		os.Exit(1)
	}
}
