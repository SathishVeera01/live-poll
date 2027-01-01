// Package storage owns the two connection pools and the MongoDB indexes.
package storage

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type Stores struct {
	DB    *mongo.Database
	Redis *redis.Client
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

// Open creates reusable clients. Network availability is checked separately.
func Open() (*Stores, error) {
	ro, err := redis.ParseURL(env("REDIS_URL", "redis://127.0.0.1:6379/0"))
	if err != nil {
		return nil, errors.New("invalid REDIS_URL")
	}
	preview := os.Getenv("LOCAL_PREVIEW") == "1" && os.Getenv("RENDER") != "true" && os.Getenv("APP_ORIGIN") == "http://localhost:9090" && ro.Addr == "redis:6379"
	if !preview && ro.TLSConfig == nil && ro.Addr != "127.0.0.1:6379" && ro.Addr != "localhost:6379" {
		return nil, errors.New("use rediss:// for remote Redis")
	}
	if ro.TLSConfig != nil && ro.TLSConfig.InsecureSkipVerify {
		return nil, errors.New("Redis TLS certificate verification is required")
	}
	ro.Protocol = 2
	ro.DisableIdentity = true
	ro.ContextTimeoutEnabled = true
	ro.DialTimeout = time.Second
	ro.MaxRetries = -1
	client, err := mongo.Connect(options.Client().ApplyURI(env("MONGODB_URI", "mongodb://127.0.0.1:27017")).SetServerSelectionTimeout(3 * time.Second))
	if err != nil {
		return nil, errors.New("invalid MONGODB_URI")
	}
	return &Stores{DB: client.Database(env("MONGODB_DATABASE", "guvi_poll")), Redis: redis.NewClient(ro)}, nil
}

func (s *Stores) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	s.Redis.Close()
	s.DB.Client().Disconnect(ctx)
}

func (s *Stores) MongoPing(ctx context.Context) error {
	return s.DB.Client().Ping(ctx, readpref.Primary())
}

func (s *Stores) EnsureIndexes(ctx context.Context) error {
	indexes := []struct {
		collection string
		model      mongo.IndexModel
	}{
		{"users", mongo.IndexModel{Keys: bson.D{{Key: "emailNormalized", Value: 1}}, Options: options.Index().SetName("unique_email").SetUnique(true)}},
		{"sessions", mongo.IndexModel{Keys: bson.D{{Key: "expiresAt", Value: 1}}, Options: options.Index().SetName("session_expiry").SetExpireAfterSeconds(0)}},
		{"polls", mongo.IndexModel{Keys: bson.D{{Key: "joinCode", Value: 1}}, Options: options.Index().SetName("unique_join_code").SetSparse(true).SetUnique(true)}},
		{"polls", mongo.IndexModel{Keys: bson.D{{Key: "status", Value: 1}, {Key: "endsAt", Value: 1}}, Options: options.Index().SetName("close_schedule")}},
		{"polls", mongo.IndexModel{Keys: bson.D{{Key: "ownerId", Value: 1}, {Key: "createdAt", Value: -1}, {Key: "_id", Value: -1}}, Options: options.Index().SetName("owner_recent")}},
	}
	for _, index := range indexes {
		if _, err := s.DB.Collection(index.collection).Indexes().CreateOne(ctx, index.model); err != nil {
			return errors.New("cannot create index on " + index.collection + " (check database permissions and existing indexes)")
		}
	}
	return nil
}
