package auth

import (
	"context"
	"errors"
	"os"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func idleTimeout() (time.Duration, error) {
	raw, ok := os.LookupEnv("SESSION_IDLE_MINUTES")
	if !ok {
		return 30 * time.Minute, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > int(lifetime/time.Minute) {
		return 0, errors.New("SESSION_IDLE_MINUTES must be a whole number from 1 to 10080")
	}
	return time.Duration(n) * time.Minute, nil
}

type session struct {
	UserID   bson.ObjectID `bson:"userId"`
	Last     time.Time     `bson:"lastActivityAt"`
	Minutes  int64         `bson:"idleMinutes"`
	Absolute time.Time     `bson:"expiresAt"`
}

func (s session) deadline() time.Time {
	idle := s.Last.Add(time.Duration(s.Minutes) * time.Minute)
	if idle.Before(s.Absolute) {
		return idle
	}
	return s.Absolute
}

// Every access checks both deadlines. The lifetime and idle policy are fixed
// at login. Old session documents without activity metadata fail closed.
func activeSession(id string) bson.M {
	return bson.M{
		"_id":            id,
		"lastActivityAt": bson.M{"$type": "date"},
		"expiresAt":      bson.M{"$type": "date"},
		"idleMinutes":    bson.M{"$gte": 1, "$lte": 10080},
		"$expr": bson.M{"$and": bson.A{
			bson.M{"$gt": bson.A{"$expiresAt", "$$NOW"}},
			bson.M{"$gt": bson.A{"$lastActivityAt", bson.M{"$subtract": bson.A{"$$NOW", bson.M{"$multiply": bson.A{"$idleMinutes", 60000}}}}}},
		}},
	}
}

// Reads (including automatic status checks) never write. Explicit activity
// must match the same filter inside the update, without an upsert.
func (a *API) current(c *gin.Context, touch bool) (*account, time.Time, error) {
	tok, err := c.Cookie(cookieName)
	if err != nil {
		return nil, time.Time{}, nil
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	coll := a.stores.DB.Collection("sessions")
	filter := activeSession(digest(tok))
	var s session
	if touch {
		// Batched input may have happened earlier. Never advance beyond DB time
		// or move activity backwards if another tab has already checked in.
		eventTime := bson.M{"$subtract": bson.A{"$$NOW", c.GetInt64("activityAgeMs")}}
		update := mongo.Pipeline{bson.D{{Key: "$set", Value: bson.M{"lastActivityAt": bson.M{"$max": bson.A{"$lastActivityAt", eventTime}}}}}}
		err = coll.FindOneAndUpdate(ctx, filter, update, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&s)
	} else {
		// A read-only check needs both an active session and an existing user.
		// Resolve them in one round trip, returning only the public profile.
		cur, e := coll.Aggregate(ctx, mongo.Pipeline{
			{{Key: "$match", Value: filter}},
			{{Key: "$lookup", Value: bson.M{
				"from": "users", "localField": "userId", "foreignField": "_id", "as": "profile",
			}}},
			{{Key: "$unwind", Value: "$profile"}},
			{{Key: "$project", Value: bson.M{
				"_id": 0, "lastActivityAt": 1, "idleMinutes": 1, "expiresAt": 1,
				"profile._id": 1, "profile.emailNormalized": 1,
			}}},
		})
		if e != nil {
			return nil, time.Time{}, e
		}
		defer cur.Close(ctx)
		if !cur.Next(ctx) {
			return nil, time.Time{}, cur.Err()
		}
		var result struct {
			Session session `bson:",inline"`
			Profile account `bson:"profile"`
		}
		if e := cur.Decode(&result); e != nil {
			return nil, time.Time{}, e
		}
		c.Set("sessionIdleMinutes", result.Session.Minutes)
		return &result.Profile, result.Session.deadline(), nil
	}
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, time.Time{}, nil
	}
	if err != nil {
		return nil, time.Time{}, err
	}
	var user account
	err = a.stores.DB.Collection("users").FindOne(ctx, bson.M{"_id": s.UserID}).Decode(&user)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, time.Time{}, nil
	}
	c.Set("sessionIdleMinutes", s.Minutes)
	return &user, s.deadline(), err
}
func (a *API) viewer(required, touch bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if touch {
			var input struct {
				Age int64 `json:"ageMs"`
			}
			if c.ShouldBindJSON(&input) != nil || input.Age < 0 || input.Age > 300000 {
				fail(c, 400, "ACTIVITY", "Invalid activity delay.")
				return
			}
			c.Set("activityAgeMs", input.Age)
		}
		u, end, err := a.current(c, touch)
		if err != nil {
			unavailable(c)
			return
		}
		if u == nil {
			_, err := c.Cookie(cookieName)
			if required {
				if err == nil {
					fail(c, 401, "SESSION_EXPIRED", "Your session ended. Sign in again.")
				} else {
					fail(c, 401, "AUTH_REQUIRED", "Please sign in.")
				}
				return
			}
			c.JSON(200, gin.H{"user": nil, "expired": err == nil})
			return
		}
		c.JSON(200, gin.H{"user": u, "idleMinutes": c.GetInt64("sessionIdleMinutes"), "remainingMs": max(0, time.Until(end).Milliseconds())})
	}
}
