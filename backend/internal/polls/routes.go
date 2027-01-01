package polls

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/redis/go-redis/v9"
	"io"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type identity func(*gin.Context, bool) (bson.ObjectID, error)
type api struct {
	joins      *joinBudget
	wake       chan struct{}
	collection *mongo.Collection
	origin     string
	keys       keys
	identify   identity
	live       *hub
}

func Register(ctx context.Context, g *gin.RouterGroup, client *redis.Client, db *mongo.Database, origin string, identify identity) error {
	k, err := loadKeys(origin)
	if err != nil {
		return err
	}
	a := api{&joinBudget{}, make(chan struct{}, 1), db.Collection("polls"), strings.TrimRight(origin, "/"), k, identify, newHub(ctx, client, db.Collection("polls"))}
	go a.scheduler(ctx)
	g.POST("/polls", a.create)
	g.POST("/join", a.join)
	g.POST("/polls/:id/code", a.issueCode)
	g.GET("/me/polls", a.mine)
	g.GET("/me/dashboard", a.dashboard)
	g.GET("/polls/:id", a.get)
	g.GET("/polls/:id/share", a.share)
	g.GET("/polls/:id/events", a.events)
	g.POST("/polls/:id/close", a.close)
	g.POST("/polls/:id/votes", a.vote)
	g.POST("/polls/:id/votes/change", a.editVote(false))
	g.POST("/polls/:id/votes/withdraw", a.editVote(true))
	return nil
}
func reject(c *gin.Context, status int, code, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"code": code, "message": msg})
}
func unavailable(c *gin.Context) {
	reject(c, 503, "UNAVAILABLE", "Storage unavailable. Check My polls before retrying a submission.")
}
func missing(c *gin.Context) { reject(c, 404, "NOT_FOUND", "Poll not found. Check the link.") }
func decode(c *gin.Context, dst any) bool {
	d := json.NewDecoder(c.Request.Body)
	d.DisallowUnknownFields()
	if d.Decode(dst) != nil || d.Decode(new(any)) != io.EOF {
		reject(c, 400, "BAD_BODY", "Check the submitted fields.")
		return false
	}
	return true
}
func (a api) creator(c *gin.Context, touch bool) (bson.ObjectID, bool) {
	uid, err := a.identify(c, touch)
	if err != nil {
		unavailable(c)
		return uid, false
	}
	if uid.IsZero() {
		reject(c, 401, "AUTH_REQUIRED", "Please sign in again.")
		return uid, false
	}
	return uid, true
}
func (a api) respond(c *gin.Context, status int, p poll, viewer bson.ObjectID) {
	p.total()
	c.JSON(status, gin.H{"poll": p, "myChoice": p.choice(), "revision": p.revision(), "voterReady": a.keys.voter(c) != "", "isOwner": viewer == p.Owner && !viewer.IsZero(), "shareUrl": a.origin + "/p/" + p.ID})
}
func (a api) create(c *gin.Context) {
	var in draft
	if !decode(c, &in) {
		return
	}
	if err := in.validate(); err != nil {
		reject(c, 422, "INVALID_POLL", err.Error())
		return
	}
	owner, ok := a.creator(c, true)
	if !ok {
		return
	}
	p := newPoll(in.input, owner)
	p.Rules = in.Rules
	if in.Duration != nil {
		if in.EndsAt != nil || *in.Duration < 1 || *in.Duration > 525600 {
			reject(c, 422, "SCHEDULE", "Choose one timer from 1 minute to 365 days.")
			return
		}
		at := p.Created.Add(time.Duration(*in.Duration) * time.Minute)
		p.EndsAt = &at
	} else if in.EndsAt != nil {
		at := in.EndsAt.UTC().Truncate(time.Millisecond)
		if !at.After(p.Created) || at.After(p.Created.Add(365*24*time.Hour)) {
			reject(c, 422, "SCHEDULE", "Choose a future time within 365 days.")
			return
		}
		p.EndsAt = &at
	}
	if _, err := a.collection.InsertOne(c.Request.Context(), p); err != nil {
		unavailable(c)
		return
	}
	if p.EndsAt != nil {
		select {
		case a.wake <- struct{}{}:
		default:
		}
	}
	a.live.publish(p)
	a.respond(c, 201, p, owner)
}

var projection = bson.M{"voters": 0}

func (a api) load(c *gin.Context) (poll, bool) {
	var p poll
	id := c.Param("id")
	if !validID.MatchString(id) {
		missing(c)
		return p, false
	}
	err := a.collection.FindOne(c.Request.Context(), bson.M{"_id": id}, options.FindOne().SetProjection(viewerProjection(a.keys.voter(c)))).Decode(&p)
	if errors.Is(err, mongo.ErrNoDocuments) {
		missing(c)
		return p, false
	}
	if err != nil {
		unavailable(c)
		return p, false
	}
	return p, true
}
func (a api) get(c *gin.Context) {
	p, ok := a.load(c)
	if !ok {
		return
	}
	viewer, err := a.identify(c, false)
	if err != nil {
		unavailable(c)
		return
	}
	if a.keys.voter(c) == "" {
		a.keys.issue(c, strings.HasPrefix(a.origin, "https://"))
	}
	a.respond(c, 200, p, viewer)
}

func (a api) close(c *gin.Context) {
	uid, ok := a.creator(c, false)
	if !ok {
		return
	}
	var empty struct{}
	if !decode(c, &empty) {
		return
	}
	p, ok := a.load(c)
	if !ok {
		return
	}
	if uid != p.Owner {
		reject(c, 403, "NOT_OWNER", "Only the creator can close this poll.")
		return
	}
	// Recheck expiry before authorizing the write. Repeat ownership in the
	// database filter so an earlier read never grants write access by itself.
	uid, ok = a.creator(c, true)
	if !ok {
		return
	}
	filter := bson.M{"_id": p.ID, "ownerId": uid, "status": "open", "$or": beforeDeadline()}
	change := bson.M{"$set": bson.M{"status": "closed", "closedAt": time.Now().UTC()}, "$inc": bson.M{"version": 1}}
	err := a.collection.FindOneAndUpdate(c.Request.Context(), filter, change, options.FindOneAndUpdate().SetReturnDocument(options.After).SetProjection(viewerProjection(a.keys.voter(c)))).Decode(&p)
	if errors.Is(err, mongo.ErrNoDocuments) {
		// Another request may have already closed it. Return the final state.
		p, ok = a.load(c)
		if !ok {
			return
		}
		if p.Owner != uid {
			reject(c, 403, "NOT_OWNER", "Only the creator can close this poll.")
			return
		}
	} else if err != nil {
		unavailable(c)
		return
	} else {
		a.live.publish(p)
	}
	a.respond(c, 200, p, uid)
}

// The last owned poll's ID locates the next page boundary. Sort by time
// and ID to give ties a stable order, even if new polls arrive.
func (a api) mine(c *gin.Context) {
	uid, ok := a.creator(c, false)
	if !ok {
		return
	}
	filter := bson.M{"ownerId": uid}
	ctx := c.Request.Context()
	if cursor := c.Query("cursor"); cursor != "" {
		var anchor poll
		if !validID.MatchString(cursor) {
			reject(c, 400, "CURSOR", "Invalid cursor.")
			return
		}
		err := a.collection.FindOne(ctx, bson.M{"_id": cursor, "ownerId": uid}, options.FindOne().SetProjection(bson.M{"createdAt": 1})).Decode(&anchor)
		if errors.Is(err, mongo.ErrNoDocuments) {
			reject(c, 400, "CURSOR", "Invalid cursor.")
			return
		}
		if err != nil {
			unavailable(c)
			return
		}
		filter["$or"] = bson.A{bson.M{"createdAt": bson.M{"$lt": anchor.Created}}, bson.M{"createdAt": anchor.Created, "_id": bson.M{"$lt": cursor}}}
	}
	sort := bson.D{{Key: "createdAt", Value: -1}, {Key: "_id", Value: -1}}
	cur, err := a.collection.Find(ctx, filter, options.Find().SetSort(sort).SetLimit(21).SetProjection(projection))
	if err != nil {
		unavailable(c)
		return
	}
	defer cur.Close(ctx)
	items := []poll{}
	if err := cur.All(ctx, &items); err != nil {
		unavailable(c)
		return
	}
	next := ""
	if len(items) > 20 {
		items = items[:20]
		next = items[19].ID
	}
	for i := range items {
		items[i].total()
	}
	c.JSON(200, gin.H{"polls": items, "nextCursor": next})
}

// Sharing is a creator screen. Never grant ownership based on a browser flag.
func (a api) share(c *gin.Context) {
	uid, ok := a.creator(c, false)
	if !ok {
		return
	}
	p, ok := a.load(c)
	if !ok {
		return
	}
	if p.Owner != uid {
		reject(c, 403, "NOT_OWNER", "Only the creator can access this sharing page.")
		return
	}
	p.total()
	c.JSON(200, gin.H{"poll": p, "isOwner": true})
}
