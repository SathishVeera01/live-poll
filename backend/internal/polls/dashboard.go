package polls

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Called under the hub lock. Multiple changes only queue one pending refresh.
func (h *hub) signalOwner(owner string) {
	for ch := range h.dash[owner] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}
func (h *hub) watch(owner string) (chan struct{}, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	ch := make(chan struct{}, 1)
	if h.dash[owner] == nil {
		h.dash[owner] = make(map[chan struct{}]bool)
	}
	h.dash[owner][ch] = true
	if !h.running {
		h.running = true
		go h.listen()
	}
	ch <- struct{}{}
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.dash[owner], ch)
		if len(h.dash[owner]) == 0 {
			delete(h.dash, owner)
		}
	}
}

type dashboardData struct {
	Items   []poll `bson:"items" json:"items"`
	Matches int    `bson:"matches" json:"matches"`
	Stats   struct {
		Total     int `bson:"total" json:"total"`
		Closed    int `bson:"closed" json:"closed"`
		Full      int `bson:"full" json:"full"`
		Responses int `bson:"responses" json:"responses"`
	} `bson:"stats" json:"stats"`
	Status  string `json:"status"`
	Session any    `bson:"-" json:"session,omitempty"`
}

func dashboardQuery(c *gin.Context, uid bson.ObjectID) mongo.Pipeline {
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	q := strings.TrimSpace(c.Query("q"))
	if err != nil || page < 1 || page > 1000000 || len([]rune(q)) > 200 || strings.ContainsRune(q, 0) {
		return nil
	}
	match := bson.M{}
	if q != "" {
		match["question"] = bson.Regex{Pattern: regexp.QuoteMeta(q), Options: "i"}
	}
	switch c.Query("type") {
	case "":
	case "single", "multi", "schedule", "rating", "ranking":
		match["category"] = c.Query("type")
	default:
		return nil
	}
	switch c.Query("state") {
	case "":
	case "open", "closed", "full":
		match["effective"] = c.Query("state")
	default:
		return nil
	}
	field, dir := "createdAt", -1
	switch c.Query("sort") {
	case "", "newest":
	case "oldest":
		dir = 1
	case "most":
		field = "responses"
	case "fewest":
		field, dir = "responses", 1
	default:
		return nil
	}
	eq := func(x, y string) bson.M { return bson.M{"$eq": bson.A{x, y}} }
	cond := func(test, yes, no any) bson.M { return bson.M{"$cond": bson.A{test, yes, no}} }
	schedule := bson.M{"$in": bson.A{"$rules.format", bson.A{"date", "datetime-local", "time", "weekday"}}}
	category := cond(eq("$rules.kind", "rating"), "rating", cond(eq("$rules.kind", "ranking"), "ranking", cond(schedule, "schedule", cond(bson.M{"$gt": bson.A{"$rules.max", 1}}, "multi", "single"))))
	ended := bson.M{"$or": bson.A{eq("$status", "closed"), bson.M{"$and": bson.A{bson.M{"$eq": bson.A{bson.M{"$type": "$endsAt"}, "date"}}, bson.M{"$lte": bson.A{"$endsAt", "$$NOW"}}}}}}
	effective := cond(ended, "closed", cond(bson.M{"$gte": bson.A{"$responses", 1000}}, "full", "open"))
	stats := bson.M{"_id": nil, "total": bson.M{"$sum": 1}, "responses": bson.M{"$sum": "$responses"}}
	for _, key := range []string{"closed", "full"} {
		stats[key] = bson.M{"$sum": cond(eq("$effective", key), 1, 0)}
	}
	return mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"ownerId": uid}}},
		{{Key: "$set", Value: bson.M{"responses": bson.M{"$size": bson.M{"$ifNull": bson.A{"$voters", bson.A{}}}}}}},
		{{Key: "$unset", Value: "voters"}},
		{{Key: "$set", Value: bson.M{"category": category, "effective": effective}}},
		{{Key: "$facet", Value: bson.M{
			"stats":   bson.A{bson.M{"$group": stats}},
			"matches": bson.A{bson.M{"$match": match}, bson.M{"$count": "n"}},
			"items":   bson.A{bson.M{"$match": match}, bson.M{"$sort": bson.D{{Key: field, Value: dir}, {Key: "_id", Value: dir}}}, bson.M{"$skip": (page - 1) * 20}, bson.M{"$limit": 20}},
		}}},
		{{Key: "$set", Value: bson.M{"stats": bson.M{"$first": "$stats"}, "matches": bson.M{"$first": "$matches.n"}}}},
	}
}
func (a api) dashboard(c *gin.Context) {
	uid, err := a.identify(c, false)
	if err != nil {
		unavailable(c)
		return
	}
	query := dashboardQuery(c, uid)
	if query == nil {
		reject(c, 400, "FILTER", "Check filters.")
		return
	}
	ctx := c.Request.Context()
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-store, no-transform")
	c.Header("X-Accel-Buffering", "no")
	send := func(v any) bool {
		b, _ := json.Marshal(v)
		ctl := http.NewResponseController(c.Writer)
		ctl.SetWriteDeadline(time.Now().Add(5 * time.Second))
		defer ctl.SetWriteDeadline(time.Time{})
		_, err := fmt.Fprintf(c.Writer, "data: %s\n\n", b)
		return err == nil && ctl.Flush() == nil
	}
	if uid.IsZero() {
		send(gin.H{"status": "Expired"})
		return
	}
	ch, leave := a.live.watch(uid.Hex())
	defer leave()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	var lastRead time.Time
	var lastEpoch uint64
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.live.ctx.Done():
			return
		case <-ticker.C:
		case <-ch:
		}
		// Deliver the first snapshot and subscription transitions immediately.
		// During a burst, bound query frequency instead of delaying each vote.
		a.live.mu.Lock()
		epoch := a.live.epoch
		a.live.mu.Unlock()
		if wait := 120*time.Millisecond - time.Since(lastRead); wait > 0 && epoch == lastEpoch {
			select {
			case <-ctx.Done():
				return
			case <-a.live.ctx.Done():
				return
			case <-time.After(wait):
			}
			// Changes already queued will be covered by this fresh read.
			select {
			case <-ch:
			default:
			}
			a.live.mu.Lock()
			epoch = a.live.epoch
			a.live.mu.Unlock()
		}
		lastRead, lastEpoch = time.Now(), epoch
		read, cancel := context.WithTimeout(ctx, 4*time.Second)
		cur, err := a.collection.Aggregate(read, query)
		var data dashboardData
		if err == nil {
			if cur.Next(read) {
				err = cur.Decode(&data)
			} else {
				err = mongo.ErrNoDocuments
			}
			cur.Close(read)
		}
		cancel()
		if err != nil {
			if !send(gin.H{"status": "Reconnecting"}) {
				return
			}
			continue
		}
		// Revalidate before every delivery. Background reads never extend the session.
		current, err := a.identify(c, false)
		if err != nil {
			return
		}
		if current != uid {
			send(gin.H{"status": "Expired"})
			return
		}
		for i := range data.Items {
			data.Items[i].total()
		}
		data.Status = "Delayed"
		a.live.mu.Lock()
		if a.live.healthy && epoch == a.live.epoch {
			data.Status = "Live"
		}
		a.live.mu.Unlock()
		// Use the second check, after the query, so the first frame also
		// carries the current deadline without a separate /creator request.
		data.Session, _ = c.Get("dashboardSession")
		if !send(data) {
			return
		}
	}
}
