package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"example.com/guvi-live-poll/backend/internal/auth"
	"example.com/guvi-live-poll/backend/internal/storage"
	"github.com/gin-gonic/gin"
)

type health struct {
	Service string `json:"service"`
	Status  string `json:"status"`
	Mongo   bool   `json:"mongodb"`
	Redis   bool   `json:"redis"`
	Indexes bool   `json:"indexes"`
}

func router(check func(context.Context) health) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery()) // Keep unlisted URLs out of access logs.
	if err := r.SetTrustedProxies(nil); err != nil {
		log.Fatal(err)
	}
	r.GET("/api/health", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		h := check(ctx)
		h.Service = "poll-api"
		code := http.StatusOK
		switch {
		case !h.Mongo || !h.Indexes:
			code = http.StatusServiceUnavailable
			h.Status = "unavailable"
		case !h.Redis:
			h.Status = "degraded"
		default:
			h.Status = "ok"
		}
		c.JSON(code, h)
	})
	r.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{"code": "NOT_FOUND", "message": "Unknown route"})
	})
	return r
}

// Check both dependencies in parallel so one timeout does not hide the other.
func checkStores(s *storage.Stores, ready *atomic.Bool) func(context.Context) health {
	return func(ctx context.Context) health {
		redisOK := make(chan bool, 1)
		go func() { redisOK <- s.Redis.Ping(ctx).Err() == nil }()
		ok := s.MongoPing(ctx) == nil
		return health{Mongo: ok, Redis: <-redisOK, Indexes: ready.Load()}
	}
}

func prepare(ctx context.Context, s *storage.Stores, ready *atomic.Bool) {
	for ctx.Err() == nil {
		attempt, cancel := context.WithTimeout(ctx, 8*time.Second)
		err := s.EnsureIndexes(attempt)
		cancel()
		if err == nil {
			ready.Store(true)
			log.Print("MongoDB indexes ready")
			return
		}
		log.Print(err, ". Retrying in 5 seconds.")
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func main() {
	cfg, err := settings()
	if err != nil {
		log.Fatal(err)
	}
	s, err := storage.Open()
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var ready atomic.Bool
	go prepare(ctx, s, &ready)
	r := router(checkStores(s, &ready))
	r.RemoteIPHeaders = []string{"X-Forwarded-For"}
	if err := r.SetTrustedProxies(cfg.proxies); err != nil {
		log.Fatal(err)
	}
	if err := mountWeb(r, cfg.web); err != nil {
		log.Fatal(err)
	}
	// Host probes do not consume the Redis command budget.
	r.GET("/readyz", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if !ready.Load() {
			c.Status(503)
			return
		}
		c.Status(200)
	})
	if err := auth.Register(ctx, r, s, cfg.origin, ready.Load); err != nil {
		log.Fatal(err)
	}
	srv := &http.Server{Addr: cfg.addr, Handler: r, ReadHeaderTimeout: 5 * time.Second}
	result := make(chan error, 1)
	go func() { result <- srv.ListenAndServe() }()
	log.Printf("Health check at http://%s/api/health", srv.Addr)
	select {
	case err := <-result:
		log.Fatal(err)
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}
}
