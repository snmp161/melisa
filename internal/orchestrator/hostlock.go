package orchestrator

import (
	"context"
	"fmt"
	"net"
)

type collectionLock interface {
	Close() error
}

type noHostLock struct{}

func (noHostLock) Close() error { return nil }

func acquireHostLock() (collectionLock, error) {
	connection, err := (&net.ListenConfig{}).Listen(context.Background(), "unix", "@melisa-collection")
	if err != nil {
		return nil, fmt.Errorf("another collection is running: %w", err)
	}
	return connection, nil
}
