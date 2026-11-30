package database

import (
	"context"
	"fmt"
	"time"

	"github.com/gallerygo/backend/internal/config"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const (
	CollectionPhotoAIAnalysis  = "photo_ai_analysis"
	CollectionAIConversations  = "ai_conversations"
	CollectionAIMessages       = "ai_messages"
	CollectionAIProcessingLogs = "ai_processing_logs"
	CollectionAIUsageLogs      = "ai_usage_logs"
)

// MongoStore wraps the MongoDB v2 client and application database.
type MongoStore struct {
	Client *mongo.Client
	DB     *mongo.Database
}

// NewMongoStore connects to MongoDB Atlas, verifies connectivity, and ensures required indexes.
func NewMongoStore(ctx context.Context, cfg config.MongoDBConfig) (*MongoStore, error) {
	if cfg.URI == "" {
		return nil, fmt.Errorf("MONGODB_URI is not configured")
	}

	opts := options.Client().
		ApplyURI(cfg.URI).
		SetConnectTimeout(10 * time.Second).
		SetServerSelectionTimeout(10 * time.Second)

	client, err := mongo.Connect(opts)
	if err != nil {
		return nil, fmt.Errorf("connect mongodb: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx, readpref.Primary()); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, fmt.Errorf("ping mongodb: %w", err)
	}

	db := client.Database(cfg.Database)
	store := &MongoStore{
		Client: client,
		DB:     db,
	}

	if err := store.ensureIndexes(ctx); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, err
	}

	return store, nil
}

// Close cleanly disconnects the MongoDB client.
func (s *MongoStore) Close(ctx context.Context) error {
	if s == nil || s.Client == nil {
		return nil
	}
	return s.Client.Disconnect(ctx)
}

// Ping checks MongoDB health for readiness probes.
func (s *MongoStore) Ping(ctx context.Context) error {
	if s == nil || s.Client == nil {
		return fmt.Errorf("mongodb client is not initialized")
	}
	return s.Client.Ping(ctx, readpref.Primary())
}

func (s *MongoStore) ensureIndexes(ctx context.Context) error {
	idxCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	// photo_ai_analysis: unique per photo_id, indexed by owner_id
	_, err := s.DB.Collection(CollectionPhotoAIAnalysis).Indexes().CreateMany(idxCtx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "photo_id", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys: bson.D{{Key: "owner_id", Value: 1}, {Key: "updated_at", Value: -1}},
		},
	})
	if err != nil {
		return fmt.Errorf("create photo_ai_analysis indexes: %w", err)
	}

	// ai_conversations: indexed by owner_id + updated_at
	_, err = s.DB.Collection(CollectionAIConversations).Indexes().CreateOne(idxCtx, mongo.IndexModel{
		Keys: bson.D{{Key: "owner_id", Value: 1}, {Key: "updated_at", Value: -1}},
	})
	if err != nil {
		return fmt.Errorf("create ai_conversations indexes: %w", err)
	}

	// ai_messages: indexed by conversation_id + created_at
	_, err = s.DB.Collection(CollectionAIMessages).Indexes().CreateOne(idxCtx, mongo.IndexModel{
		Keys: bson.D{{Key: "conversation_id", Value: 1}, {Key: "created_at", Value: 1}},
	})
	if err != nil {
		return fmt.Errorf("create ai_messages indexes: %w", err)
	}

	// ai_processing_logs: TTL 90 days + photo lookup
	_, err = s.DB.Collection(CollectionAIProcessingLogs).Indexes().CreateMany(idxCtx, []mongo.IndexModel{
		{
			Keys: bson.D{{Key: "photo_id", Value: 1}, {Key: "created_at", Value: -1}},
		},
		{
			Keys:    bson.D{{Key: "created_at", Value: 1}},
			Options: options.Index().SetExpireAfterSeconds(90 * 24 * 3600),
		},
	})
	if err != nil {
		return fmt.Errorf("create ai_processing_logs indexes: %w", err)
	}

	// ai_usage_logs: owner usage + TTL 180 days
	_, err = s.DB.Collection(CollectionAIUsageLogs).Indexes().CreateMany(idxCtx, []mongo.IndexModel{
		{
			Keys: bson.D{{Key: "owner_id", Value: 1}, {Key: "created_at", Value: -1}},
		},
		{
			Keys:    bson.D{{Key: "created_at", Value: 1}},
			Options: options.Index().SetExpireAfterSeconds(180 * 24 * 3600),
		},
	})
	if err != nil {
		return fmt.Errorf("create ai_usage_logs indexes: %w", err)
	}

	return nil
}
