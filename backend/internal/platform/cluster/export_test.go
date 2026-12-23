package cluster

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// testutil reaches this package, so the database test sits outside it.
var (
	StartForTest = start
	Eventually   = eventually
	PeersOf      = peersOf
)

func NewOnDatabaseForTest(pool *pgxpool.Pool, helloEvery time.Duration) *Bus {
	return newBus(postgresTransport{pool}, helloEvery)
}
