package repository

import (
	"context"

	"github.com/livepoll/backend/internal/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// GetAllPolls returns all polls (used for cold-start Redis rebuild).
// In production you'd paginate this; for this scale a full scan is fine.
func (r *MongoRepo) GetAllPolls(ctx context.Context) ([]*models.Poll, error) {
	cur, err := r.db.Collection("polls").Find(ctx, bson.M{},
		options.Find().SetProjection(bson.M{"_id": 1, "options": 1}),
	)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	var polls []*models.Poll
	if err = cur.All(ctx, &polls); err != nil {
		return nil, err
	}
	return polls, nil
}
