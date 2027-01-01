package polls

import (
	"context"
	"errors"
	"log"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Check database time in the same write as the ballot, even after downtime.
func beforeDeadline() bson.A {
	return bson.A{bson.M{"endsAt": nil}, bson.M{"$expr": bson.M{"$gt": bson.A{"$endsAt", "$$NOW"}}}}
}

// A single sleeper per process. Recheck periodically for schedules added by peers.
func (a api) scheduler(ctx context.Context) {
	for ctx.Err() == nil {
		wait, err := a.nextClose(ctx)
		if err != nil && ctx.Err() == nil {
			log.Print("Schedule check unavailable, retrying")
			wait = 5 * time.Second
		}
		timer := time.NewTimer(min(wait, 30*time.Second))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-a.wake:
			timer.Stop()
		case <-timer.C:
		}
	}
}

func (a api) nextClose(parent context.Context) (time.Duration, error) {
	ctx, cancel := context.WithTimeout(parent, 4*time.Second)
	defer cancel()
	var p poll
	err := a.collection.FindOne(ctx, bson.M{"status": "open", "endsAt": bson.M{"$type": "date"}}, options.FindOne().SetSort(bson.D{{Key: "endsAt", Value: 1}}).SetProjection(bson.M{"endsAt": 1})).Decode(&p)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return 30 * time.Second, nil
	}
	if err != nil {
		return 0, err
	}
	if wait := time.Until(*p.EndsAt); wait > 0 {
		return wait, nil
	}
	filter := bson.M{"_id": p.ID, "status": "open", "$expr": bson.M{"$lte": bson.A{"$endsAt", "$$NOW"}}}
	change := bson.M{"$set": bson.M{"status": "closed", "closedAt": p.EndsAt}, "$inc": bson.M{"version": 1}}
	err = a.collection.FindOneAndUpdate(ctx, filter, change, options.FindOneAndUpdate().SetReturnDocument(options.After).SetProjection(projection)).Decode(&p)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return 250 * time.Millisecond, nil
	}
	if err == nil {
		a.live.publish(p)
	}
	return 0, err
}
