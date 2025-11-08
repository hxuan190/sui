package services

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/rs/zerolog/log"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
)

type GRPCConnection struct {
	conn      *grpc.ClientConn
	shardID   uint8
	createdAt time.Time
	lastUsed  time.Time
	mu        sync.Mutex
}

func (gc *GRPCConnection) GetConn() *grpc.ClientConn {
	gc.mu.Lock()
	defer gc.mu.Unlock()
	gc.lastUsed = time.Now()
	return gc.conn
}

func (gc *GRPCConnection) Close() error {
	gc.mu.Lock()
	defer gc.mu.Unlock()
	if gc.conn != nil {
		return gc.conn.Close()
	}
	return nil
}

type GRPCPool struct {
	connections map[uint8]*GRPCConnection
	shardAddrs  map[uint8]string
	mu          sync.RWMutex
}

func NewGRPCPool(shardAddrs map[uint8]string) *GRPCPool {
	return &GRPCPool{
		connections: make(map[uint8]*GRPCConnection),
		shardAddrs:  shardAddrs,
	}
}

func (gp *GRPCPool) GetConnection(ctx context.Context, shardID uint8) (*GRPCConnection, error) {
	gp.mu.RLock()
	if conn, exists := gp.connections[shardID]; exists {
		if time.Since(conn.lastUsed) < 5*time.Minute {
			gp.mu.RUnlock()
			return conn, nil
		}
	}
	gp.mu.RUnlock()

	gp.mu.Lock()
	defer gp.mu.Unlock()

	if conn, exists := gp.connections[shardID]; exists {
		if time.Since(conn.lastUsed) < 5*time.Minute {
			return conn, nil
		}
		conn.Close()
		delete(gp.connections, shardID)
	}

	address, exists := gp.shardAddrs[shardID]
	if !exists {
		return nil, fmt.Errorf("shard %d not found", shardID)
	}

	grpcConn, err := grpc.NewClient(
		address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{
			Time:                10 * time.Second,
			Timeout:             5 * time.Second,
			PermitWithoutStream: true,
		}),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(100*1024*1024),
			grpc.MaxCallSendMsgSize(10*1024*1024),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to dial shard %d at %s: %w", shardID, address, err)
	}

	conn := &GRPCConnection{
		conn:      grpcConn,
		shardID:   shardID,
		createdAt: time.Now(),
		lastUsed:  time.Now(),
	}

	gp.connections[shardID] = conn
	return conn, nil
}

func (gp *GRPCPool) Close() {
	gp.mu.Lock()
	defer gp.mu.Unlock()

	for shardID, conn := range gp.connections {
		if err := conn.Close(); err != nil {
			log.Warn().Err(err).Uint8("shard_id", shardID).Msg("Failed to close gRPC connection")
		}
		delete(gp.connections, shardID)
	}
}
