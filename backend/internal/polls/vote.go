package polls

import (
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"strings"
)

type ballot struct {
	Revision string `bson:"revision"`
	Key      string `bson:"voterKey"`
	Option   string `bson:"optionId"`
}

// Only load this browser's ballot. Voters is also excluded from JSON.
func viewerProjection(key string) bson.M {
	if key == "" {
		return projection
	}
	return bson.M{"rules": 1, "participants": 1, "ownerId": 1, "question": 1, "description": 1, "options": 1, "status": 1, "version": 1, "createdAt": 1, "endsAt": 1, "closedAt": 1, "voters": bson.M{"$elemMatch": bson.M{"voterKey": key}}}
}
func (p poll) choice() string {
	if len(p.Voters) == 0 {
		return ""
	}
	return p.Voters[0].Option
}
func (a api) vote(c *gin.Context) { a.mutate(c, false, false) }
func (a api) editVote(withdraw bool) gin.HandlerFunc {
	return func(c *gin.Context) { a.mutate(c, true, withdraw) }
}
func (a api) mutate(c *gin.Context, edit, withdraw bool) {
	key := a.keys.voter(c)
	if key == "" {
		reject(c, 400, "COOKIE_REQUIRED", "Allow cookies and reload the poll.")
		return
	}
	var in struct {
		Previous string `json:"previous"`
		Revision string `json:"revision"`
		Option   string `json:"optionId"`
	}
	if !decode(c, &in) {
		return
	}
	p, ok := a.load(c)
	if !ok {
		return
	}
	next, valid := p.normalize(in.Option)
	prev, oldValid := p.normalize(in.Previous)
	if (!withdraw && !valid) || (withdraw && in.Option != "") || (edit && (!oldValid || in.Revision == "" || next == prev)) || (!edit && (in.Revision != "" || in.Previous != "")) {
		reject(c, 422, "INVALID_OPTION", "Check your selections and try again.")
		return
	}
	// The document ID fixes the immutable rules. Recheck all mutable conditions
	// in this single write, including the exact receipt for a change or withdrawal.
	filter := bson.M{"_id": p.ID, "status": "open", "$or": beforeDeadline()}
	if next != "" {
		filter["options.id"] = bson.M{"$all": strings.Split(next, "")}
	}
	inc := bson.M{"version": 1}
	update := bson.M{"$inc": inc}
	revision := bson.NewObjectID().Hex()
	status := 200
	if !edit {
		status = 201
		filter["voters.voterKey"] = bson.M{"$ne": key}
		filter["voters.999"] = bson.M{"$exists": false}
		update["$push"] = bson.M{"voters": ballot{Key: key, Revision: revision, Option: next}}
		if p.counted() {
			inc["participants"] = 1
		}
	} else {
		match := bson.M{"voterKey": key, "optionId": prev, "revision": in.Revision}
		if in.Revision == "legacy" {
			match["revision"] = bson.M{"$exists": false}
		}
		filter["voters"] = bson.M{"$elemMatch": match}
		if withdraw {
			revision = ""
			update["$pull"] = bson.M{"voters": match}
			if p.counted() {
				inc["participants"] = -1
			}
		}
	}
	// Stable option indices allow a single net increment per affected count.
	guards := bson.A{}
	for i, o := range p.Options {
		delta := p.points(next, o.ID) - p.points(prev, o.ID)
		if delta == 0 {
			continue
		}
		field := fmt.Sprintf("options.%d.count", i)
		inc[field] = delta
		if delta < 0 {
			guards = append(guards, bson.M{field: bson.M{"$gte": -delta}})
		}
	}
	if len(guards) > 0 {
		filter["$and"] = guards
	}
	opts := options.FindOneAndUpdate().SetProjection(projection).SetReturnDocument(options.After)
	if edit && !withdraw {
		update["$set"] = bson.M{"voters.$[mine].optionId": next, "voters.$[mine].revision": revision}
		opts.SetArrayFilters([]any{bson.M{"mine.voterKey": key}})
	}
	var out poll
	err := a.collection.FindOneAndUpdate(c.Request.Context(), filter, update, opts).Decode(&out)
	if err == nil {
		a.live.publish(out)
		out.total()
		c.JSON(status, gin.H{"poll": out, "myChoice": next, "revision": revision})
		return
	}
	if !errors.Is(err, mongo.ErrNoDocuments) {
		reject(c, 503, "UNKNOWN", "Reload to check your vote.")
		return
	}
	current, ok := a.load(c)
	if !ok {
		return
	}
	current.total()
	switch {
	case !edit && current.choice() == next:
		c.JSON(200, gin.H{"poll": current, "myChoice": next, "revision": current.revision()})
	case !edit && current.choice() != "":
		reject(c, 409, "ALREADY_VOTED", "This browser already voted.")
	case current.State == "closed":
		reject(c, 409, "CLOSED", "Voting has ended.")
	case edit:
		reject(c, 409, "STALE", "Your vote changed elsewhere. Check the latest result.")
	default:
		reject(c, 409, "FULL", "The poll has reached 1,000 votes.")
	}
}
func (p poll) points(s, id string) int {
	i := strings.Index(s, id)
	if i < 0 {
		return 0
	}
	if p.Rules.Kind == "ranking" {
		return len(s) - i
	}
	return 1
}
