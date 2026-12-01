package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/livepoll/backend/internal/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// MongoRepo wraps a MongoDB client and exposes high-level data access methods.
type MongoRepo struct {
	db *mongo.Database
}

// NewMongoRepo creates a MongoRepo and runs index setup.
func NewMongoRepo(ctx context.Context, uri, dbName string) (*MongoRepo, error) {
	opts := options.Client().ApplyURI(uri).
		SetConnectTimeout(10 * time.Second).
		SetServerSelectionTimeout(10 * time.Second)

	client, err := mongo.Connect(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("mongo connect: %w", err)
	}
	if err = client.Ping(ctx, nil); err != nil {
		return nil, fmt.Errorf("mongo ping: %w", err)
	}

	r := &MongoRepo{db: client.Database(dbName)}
	if err = r.createIndexes(ctx); err != nil {
		return nil, fmt.Errorf("mongo indexes: %w", err)
	}
	return r, nil
}

// createIndexes sets up all required MongoDB indexes.
func (r *MongoRepo) createIndexes(ctx context.Context) error {
	// users: unique email
	_, err := r.db.Collection("users").Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "email", Value: 1}}, Options: options.Index().SetUnique(true)},
		{Keys: bson.D{{Key: "username", Value: 1}}, Options: options.Index().SetUnique(true)},
	})
	if err != nil {
		return fmt.Errorf("users index: %w", err)
	}

	// polls: by creator, TTL on expires_at (auto-delete), status
	_, err = r.db.Collection("polls").Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "creator_id", Value: 1}}},
		{Keys: bson.D{{Key: "status", Value: 1}}},
		// TTL index: automatically purge expired polls 24h after expires_at
		// so visitors shortly after expiry still see the "poll expired" state.
		{
			Keys:    bson.D{{Key: "expires_at", Value: 1}},
			Options: options.Index().SetExpireAfterSeconds(86400).SetSparse(true),
		},
	})
	if err != nil {
		return fmt.Errorf("polls index: %w", err)
	}

	// votes: compound unique (poll_id + voter_fp) prevents double votes at DB level
	_, err = r.db.Collection("votes").Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "poll_id", Value: 1},
				{Key: "voter_fp", Value: 1},
			},
			Options: options.Index().SetUnique(true),
		},
		{Keys: bson.D{{Key: "poll_id", Value: 1}}},
	})
	if err != nil {
		return fmt.Errorf("votes index: %w", err)
	}
	return nil
}

// ---- User operations ----

func (r *MongoRepo) CreateUser(ctx context.Context, u *models.User) error {
	u.ID = primitive.NewObjectID()
	u.CreatedAt = time.Now()
	u.UpdatedAt = time.Now()
	_, err := r.db.Collection("users").InsertOne(ctx, u)
	if mongo.IsDuplicateKeyError(err) {
		if strings.Contains(err.Error(), "username") {
			return ErrDuplicateUsername
		}
		return ErrDuplicateEmail
	}
	return err
}

func (r *MongoRepo) GetUserByEmail(ctx context.Context, email string) (*models.User, error) {
	var u models.User
	err := r.db.Collection("users").FindOne(ctx, bson.M{"email": email}).Decode(&u)
	if err == mongo.ErrNoDocuments {
		return nil, ErrNotFound
	}
	return &u, err
}

func (r *MongoRepo) GetUserByID(ctx context.Context, id primitive.ObjectID) (*models.User, error) {
	var u models.User
	err := r.db.Collection("users").FindOne(ctx, bson.M{"_id": id}).Decode(&u)
	if err == mongo.ErrNoDocuments {
		return nil, ErrNotFound
	}
	return &u, err
}

// ---- Poll operations ----

func (r *MongoRepo) CreatePoll(ctx context.Context, p *models.Poll) error {
	p.ID = primitive.NewObjectID()
	p.CreatedAt = time.Now()
	p.UpdatedAt = time.Now()
	_, err := r.db.Collection("polls").InsertOne(ctx, p)
	return err
}

func (r *MongoRepo) GetPoll(ctx context.Context, id primitive.ObjectID) (*models.Poll, error) {
	var p models.Poll
	err := r.db.Collection("polls").FindOne(ctx, bson.M{"_id": id}).Decode(&p)
	if err == mongo.ErrNoDocuments {
		return nil, ErrNotFound
	}
	return &p, err
}

func (r *MongoRepo) GetPollsByCreator(ctx context.Context, creatorID primitive.ObjectID) ([]*models.Poll, error) {
	cur, err := r.db.Collection("polls").Find(ctx,
		bson.M{"creator_id": creatorID},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}),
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

func (r *MongoRepo) UpdatePollStatus(ctx context.Context, id primitive.ObjectID, status models.PollStatus) error {
	_, err := r.db.Collection("polls").UpdateOne(ctx,
		bson.M{"_id": id},
		bson.M{"$set": bson.M{"status": status, "updated_at": time.Now()}},
	)
	return err
}

func (r *MongoRepo) IncrementPollTotalVotes(ctx context.Context, pollID primitive.ObjectID, by int64) (int64, error) {
	var updated models.Poll
	opts := options.FindOneAndUpdate().
		SetReturnDocument(options.After).
		SetProjection(bson.M{"total_votes": 1})
	err := r.db.Collection("polls").FindOneAndUpdate(
		ctx,
		bson.M{"_id": pollID},
		bson.M{"$inc": bson.M{"total_votes": by}, "$set": bson.M{"updated_at": time.Now()}},
		opts,
	).Decode(&updated)
	return updated.TotalVotes, err
}

func (r *MongoRepo) DeletePoll(ctx context.Context, id primitive.ObjectID) error {
	if _, err := r.db.Collection("polls").DeleteOne(ctx, bson.M{"_id": id}); err != nil {
		return err
	}
	// Clean up associated vote records so deleted polls leave no orphans.
	_, err := r.db.Collection("votes").DeleteMany(ctx, bson.M{"poll_id": id})
	return err
}

// HasVoterVoted checks MongoDB for an existing vote by this voter fingerprint.
func (r *MongoRepo) HasVoterVoted(ctx context.Context, pollID primitive.ObjectID, fp string) (bool, error) {
	count, err := r.db.Collection("votes").CountDocuments(ctx, bson.M{"poll_id": pollID, "voter_fp": fp}, options.Count().SetLimit(1))
	return count > 0, err
}

// ---- Vote operations ----

func (r *MongoRepo) CreateVote(ctx context.Context, v *models.Vote) error {
	v.ID = primitive.NewObjectID()
	v.CreatedAt = time.Now()
	_, err := r.db.Collection("votes").InsertOne(ctx, v)
	if mongo.IsDuplicateKeyError(err) {
		return ErrAlreadyVoted
	}
	return err
}

// GetVoteCountsForPoll returns option_id -> count for all votes on a poll.
// Used for cold-start Redis rebuild.
func (r *MongoRepo) GetVoteCountsForPoll(ctx context.Context, pollID primitive.ObjectID) (map[string]int64, error) {
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"poll_id": pollID}}},
		{{Key: "$unwind", Value: "$option_ids"}},
		{{Key: "$group", Value: bson.M{
			"_id":   "$option_ids",
			"count": bson.M{"$sum": 1},
		}}},
	}
	cur, err := r.db.Collection("votes").Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	counts := make(map[string]int64)
	for cur.Next(ctx) {
		var row struct {
			ID    string `bson:"_id"`
			Count int64  `bson:"count"`
		}
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		counts[row.ID] = row.Count
	}
	return counts, cur.Err()
}

// GetTotalVotesForPoll returns the number of unique voters for a poll.
func (r *MongoRepo) GetTotalVotesForPoll(ctx context.Context, pollID primitive.ObjectID) (int64, error) {
	return r.db.Collection("votes").CountDocuments(ctx, bson.M{"poll_id": pollID})
}

// Sentinel errors
var (
	ErrNotFound          = fmt.Errorf("not found")
	ErrDuplicateEmail    = fmt.Errorf("email already registered")
	ErrDuplicateUsername = fmt.Errorf("username already taken")
	ErrAlreadyVoted      = fmt.Errorf("already voted")
)
