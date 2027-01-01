package polls

import (
	"crypto/rand"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// 32 symbols, 40 random bits. The code is another way to share the same URL.
const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func freshCode() string {
	var buf [8]byte
	rand.Read(buf[:])
	for i, v := range buf {
		buf[i] = alphabet[v&31]
	}
	return string(buf[:])
}

// Assign on the first owner share, including polls created before codes existed.
// Concurrent requests must converge on one code without changing the ballot version.
func (a api) issueCode(c *gin.Context) {
	uid, ok := a.creator(c, false)
	if !ok {
		return
	}
	var empty struct{}
	if !decode(c, &empty) {
		return
	}
	id := c.Param("id")
	if !validID.MatchString(id) {
		missing(c)
		return
	}
	owner := bson.M{"_id": id, "ownerId": uid}
	ctx := c.Request.Context()
	for i := 0; i < 5; i++ {
		var row struct {
			Code string `bson:"joinCode"`
		}
		err := a.collection.FindOne(ctx, owner, options.FindOne().SetProjection(bson.M{"joinCode": 1})).Decode(&row)
		if errors.Is(err, mongo.ErrNoDocuments) {
			missing(c)
			return
		}
		if err != nil {
			unavailable(c)
			return
		}
		if row.Code != "" {
			c.JSON(200, gin.H{"code": row.Code})
			return
		}
		code := freshCode()
		filter := bson.M{"_id": id, "ownerId": uid, "joinCode": bson.M{"$exists": false}}
		res, err := a.collection.UpdateOne(ctx, filter, bson.M{"$set": bson.M{"joinCode": code}})
		if mongo.IsDuplicateKeyError(err) {
			continue
		}
		if err != nil {
			unavailable(c)
			return
		}
		if res.MatchedCount == 1 {
			c.JSON(200, gin.H{"code": code})
			return
		}
	}
	unavailable(c)
}

// Bound the number of lookups per process even when Redis is down.
// A shared budget supports classrooms behind a single network address.
type joinBudget struct {
	mu    sync.Mutex
	until time.Time
	count int
}

func (b *joinBudget) allow(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !now.Before(b.until) {
		b.until = now.Add(time.Minute)
		b.count = 0
	}
	if b.count >= 300 {
		return false
	}
	b.count++
	return true
}
func (a api) join(c *gin.Context) {
	var in struct {
		Code string `json:"code"`
	}
	if !decode(c, &in) {
		return
	}
	code := strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(in.Code)))
	if len(code) != 8 || strings.Trim(code, alphabet) != "" {
		reject(c, 422, "INVALID_CODE", "Enter the eight characters of the poll code.")
		return
	}
	if !a.joins.allow(time.Now()) {
		reject(c, 429, "BUSY", "Too many code lookups. Try again in a minute or use the link.")
		return
	}
	var row struct {
		ID string `bson:"_id"`
	}
	err := a.collection.FindOne(c.Request.Context(), bson.M{"joinCode": code}, options.FindOne().SetProjection(bson.M{"_id": 1})).Decode(&row)
	if errors.Is(err, mongo.ErrNoDocuments) {
		reject(c, 404, "NOT_FOUND", "No poll matches that code. Check it with the creator.")
		return
	}
	if err != nil {
		unavailable(c)
		return
	}
	c.JSON(200, gin.H{"id": row.ID})
}
