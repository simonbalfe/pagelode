package archive

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/simonbalfe/pagelode/internal/config"
)

type Connections struct {
	Objects Objects
	DB      Database
	pool    *pgxpool.Pool
}

func Connect(ctx context.Context, configuration config.Config) (Connections, error) {
	var connections Connections
	if configuration.R2Endpoint == "" {
		return connections, nil
	}
	objects, err := NewR2(configuration.R2Endpoint, configuration.R2AccessKeyID, configuration.R2SecretAccessKey, configuration.R2Bucket)
	if err != nil {
		return connections, err
	}
	connections.Objects = objects
	if configuration.DatabaseURL == "" {
		return connections, nil
	}
	pool, err := pgxpool.New(ctx, configuration.DatabaseURL)
	if err != nil {
		return connections, fmt.Errorf("archive: connect to Postgres: %w", err)
	}
	connections.pool, connections.DB = pool, pool
	return connections, nil
}

func (c Connections) Close() {
	if c.pool != nil {
		c.pool.Close()
	}
}
