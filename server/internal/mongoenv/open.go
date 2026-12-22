package mongoenv

import (
	"context"
	"fmt"
	"os"

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Open connects to URI and pings it. The database is MONGODB_DATABASE, or closer_demo
// when that is empty. The second result disconnects.
func Open(ctx context.Context) (*mongo.Database, func(), error) {
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(URI()))
	if err != nil {
		return nil, nil, fmt.Errorf("mongo connect: %w", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		_ = client.Disconnect(ctx)
		return nil, nil, fmt.Errorf("mongo ping: %w", err)
	}
	name := os.Getenv("MONGODB_DATABASE")
	if name == "" {
		name = "closer_demo"
	}
	return client.Database(name), func() { _ = client.Disconnect(ctx) }, nil
}
