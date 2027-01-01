package polls

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const topic = "polls.changed"

type notification struct {
	Owner   string `json:"owner"`
	ID      string `json:"id"`
	Version int64  `json:"version"`
}
type frame struct {
	Status string `json:"status"`
	Poll   *poll  `json:"poll,omitempty"`
}
type room struct {
	viewers map[chan frame]bool
	wake    chan struct{}
	stop    context.CancelFunc
	target  int64
}
type hub struct {
	ctx     context.Context
	redis   *redis.Client
	polls   *mongo.Collection
	mu      sync.Mutex
	dash    map[string]map[chan struct{}]bool
	rooms   map[string]*room
	healthy bool
	epoch   uint64
	running bool
}

func newHub(ctx context.Context, client *redis.Client, coll *mongo.Collection) *hub {
	return &hub{dash: make(map[string]map[chan struct{}]bool), ctx: ctx, redis: client, polls: coll, rooms: make(map[string]*room)}
}
func (r *room) signal() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// Only wake groups on a health transition. Epoch fences reads that began
// before a disconnect or a new subscription.
func (h *hub) health(up bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.healthy == up {
		return
	}
	h.healthy = up
	h.epoch++
	for owner := range h.dash {
		h.signalOwner(owner)
	}
	for _, r := range h.rooms {
		r.signal()
	}
}
func (h *hub) publish(p poll) {
	payload, _ := json.Marshal(notification{p.Owner.Hex(), p.ID, p.Version})
	ctx, cancel := context.WithTimeout(h.ctx, time.Second)
	defer cancel()
	if err := h.redis.Publish(ctx, topic, payload).Err(); err != nil {
		h.health(false)
	}
}
func (h *hub) listen() {
	for h.ctx.Err() == nil {
		h.mu.Lock()
		if len(h.rooms) == 0 && len(h.dash) == 0 {
			h.running = false
			h.mu.Unlock()
			return
		}
		h.mu.Unlock()
		h.subscription()
		h.health(false)
		select {
		case <-h.ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

// Probe the actual Pub/Sub path. A successful PING on another connection
// cannot prove that this subscriber is receiving messages.
func (h *hub) subscription() {
	ctx, cancel := context.WithCancel(h.ctx)
	defer cancel()
	sub := h.redis.Subscribe(ctx, topic)
	defer sub.Close()
	ack, err := sub.ReceiveTimeout(ctx, 3*time.Second)
	if err != nil {
		return
	}
	if s, ok := ack.(*redis.Subscription); !ok || s.Kind != "subscribe" {
		return
	}
	messages := make(chan string, 32)
	go func() {
		defer close(messages)
		for {
			msg, err := sub.ReceiveMessage(ctx)
			if err != nil {
				return
			}
			select {
			case messages <- msg.Payload:
			case <-ctx.Done():
				return
			}
		}
	}()
	probe := "probe:" + bson.NewObjectID().Hex()
	send := func() bool {
		c, done := context.WithTimeout(ctx, time.Second)
		defer done()
		return h.redis.Publish(c, topic, probe).Err() == nil
	}
	if !send() {
		return
	}
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	waiting := true
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			h.mu.Lock()
			idle := len(h.rooms) == 0 && len(h.dash) == 0
			h.mu.Unlock()
			if idle {
				return
			}
			if waiting || !send() {
				return
			}
			waiting = true
		case payload, ok := <-messages:
			if !ok {
				return
			}
			if payload == probe {
				waiting = false
				h.health(true)
				continue
			}
			var n notification
			if json.Unmarshal([]byte(payload), &n) != nil {
				continue
			}
			h.mu.Lock()
			h.signalOwner(n.Owner)
			if r := h.rooms[n.ID]; r != nil && n.Version > r.target {
				r.target = n.Version
				r.signal()
			}
			h.mu.Unlock()
		}
	}
}
func (h *hub) join(id string) (<-chan frame, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.rooms[id]
	if r == nil {
		ctx, cancel := context.WithCancel(h.ctx)
		r = &room{viewers: make(map[chan frame]bool), wake: make(chan struct{}, 1), stop: cancel}
		h.rooms[id] = r
		go h.run(ctx, id, r)
	}
	out := make(chan frame, 1)
	r.viewers[out] = true
	if !h.running {
		h.running = true
		go h.listen()
	}
	r.signal()
	return out, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(r.viewers, out)
		if len(r.viewers) == 0 {
			delete(h.rooms, id)
			r.stop()
		}
	}
}

// Each room has a single reader and one pending refresh, independent of
// viewer count. A slow client's buffered snapshot is replaced by the newest.
func (h *hub) run(ctx context.Context, id string, r *room) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-r.wake:
		case <-ticker.C:
		}
		h.mu.Lock()
		epoch := h.epoch
		h.mu.Unlock()
		var p poll
		read, done := context.WithTimeout(ctx, 3*time.Second)
		err := h.polls.FindOne(read, bson.M{"_id": id}, options.FindOne().SetProjection(projection)).Decode(&p)
		done()
		h.mu.Lock()
		if epoch != h.epoch {
			r.signal()
			h.mu.Unlock()
			continue
		}
		f := frame{Status: "Results unavailable"}
		if err == mongo.ErrNoDocuments {
			f.Status = "Missing"
		}
		if err == nil {
			p.total()
			f.Poll = &p
			f.Status = "Delayed"
			if h.healthy && p.Version >= r.target {
				f.Status = "Live"
			}
			if p.State == "closed" {
				f.Status = "Closed"
			}
		}
		for ch := range r.viewers {
			select {
			case <-ch:
			default:
			}
			ch <- f
		}
		h.mu.Unlock()
	}
}
