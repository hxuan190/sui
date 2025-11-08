package services

import (
	"context"
	"fmt"
	"sort"
	"sync"

	shardv1 "github.com/hxuan190/guppy_rpc/proto/shard/v1"
	"google.golang.org/grpc"
)

type HolderAggregationService struct {
	dealerSvc  *DealerService
	shardConns map[uint8]*grpc.ClientConn
	mu         sync.RWMutex
}

func NewHolderAggregationService(dealerSvc *DealerService) *HolderAggregationService {
	return &HolderAggregationService{
		dealerSvc:  dealerSvc,
		shardConns: make(map[uint8]*grpc.ClientConn),
	}
}

func (s *HolderAggregationService) AggregateHolderBalance(ctx context.Context, owner, coinType string) (*shardv1.HolderBalance, error) {
	shards := s.dealerSvc.GetAllHealthyShards()

	candidateShards := s.filterShardsByBloomFilter(ctx, shards, owner, coinType)
	if len(candidateShards) == 0 {
		candidateShards = shards
	}

	var wg sync.WaitGroup
	results := make(chan *shardv1.HolderBalance, len(candidateShards))
	errors := make(chan error, len(candidateShards))

	for _, shardID := range candidateShards {
		wg.Add(1)
		go func(sid uint8) {
			defer wg.Done()

			conn, err := s.getShardConn(sid)
			if err != nil {
				errors <- err
				return
			}

			client := shardv1.NewHolderServiceClient(conn)
			resp, err := client.GetHolderBalance(ctx, &shardv1.GetHolderBalanceRequest{
				Owner:    owner,
				CoinType: coinType,
			})
			if err != nil {
				errors <- err
				return
			}

			if resp.Found {
				results <- resp.Balance
			}
		}(shardID)
	}

	wg.Wait()
	close(results)
	close(errors)

	var totalBalance uint64
	var totalCoins uint32
	var lastUpdated uint64

	for balance := range results {
		totalBalance += balance.TotalBalance
		totalCoins += balance.NumCoins
		if balance.LastUpdated > lastUpdated {
			lastUpdated = balance.LastUpdated
		}
	}

	if totalBalance == 0 {
		return nil, fmt.Errorf("holder not found")
	}

	return &shardv1.HolderBalance{
		Owner:        owner,
		CoinType:     coinType,
		TotalBalance: totalBalance,
		NumCoins:     totalCoins,
		LastUpdated:  lastUpdated,
	}, nil
}

func (s *HolderAggregationService) filterShardsByBloomFilter(ctx context.Context, shards []uint8, owner, coinType string) []uint8 {
	var wg sync.WaitGroup
	var mu sync.Mutex
	candidateShards := make([]uint8, 0, len(shards))

	for _, shardID := range shards {
		wg.Add(1)
		go func(sid uint8) {
			defer wg.Done()

			conn, err := s.getShardConn(sid)
			if err != nil {
				return
			}

			client := shardv1.NewHolderServiceClient(conn)
			resp, err := client.MayHaveCoins(ctx, &shardv1.MayHaveCoinsRequest{
				Owner:    owner,
				CoinType: coinType,
			})
			if err != nil {
				return
			}

			if resp.MayHave {
				mu.Lock()
				candidateShards = append(candidateShards, sid)
				mu.Unlock()
			}
		}(shardID)
	}

	wg.Wait()
	return candidateShards
}

func (s *HolderAggregationService) AggregateTopHolders(ctx context.Context, coinType string, limit int) ([]*shardv1.HolderBalance, error) {
	shards := s.dealerSvc.GetAllHealthyShards()

	var wg sync.WaitGroup
	results := make(chan []*shardv1.HolderBalance, len(shards))
	errors := make(chan error, len(shards))

	for _, shardID := range shards {
		wg.Add(1)
		go func(sid uint8) {
			defer wg.Done()

			conn, err := s.getShardConn(sid)
			if err != nil {
				errors <- err
				return
			}

			client := shardv1.NewHolderServiceClient(conn)
			resp, err := client.GetTopHolders(ctx, &shardv1.GetTopHoldersRequest{
				CoinType: coinType,
				Limit:    int32(limit),
			})
			if err != nil {
				errors <- err
				return
			}

			results <- resp.Holders
		}(shardID)
	}

	wg.Wait()
	close(results)
	close(errors)

	holderMap := make(map[string]*shardv1.HolderBalance)

	for holders := range results {
		for _, holder := range holders {
			if existing, ok := holderMap[holder.Owner]; ok {
				existing.TotalBalance += holder.TotalBalance
				existing.NumCoins += holder.NumCoins
				if holder.LastUpdated > existing.LastUpdated {
					existing.LastUpdated = holder.LastUpdated
				}
			} else {
				holderMap[holder.Owner] = holder
			}
		}
	}

	merged := make([]*shardv1.HolderBalance, 0, len(holderMap))
	for _, holder := range holderMap {
		merged = append(merged, holder)
	}

	sort.Slice(merged, func(i, j int) bool {
		return merged[i].TotalBalance > merged[j].TotalBalance
	})

	if len(merged) > limit {
		merged = merged[:limit]
	}

	return merged, nil
}

func (s *HolderAggregationService) AggregateCoinStats(ctx context.Context, coinType string) (*shardv1.CoinTypeStats, error) {
	shards := s.dealerSvc.GetAllHealthyShards()

	var wg sync.WaitGroup
	results := make(chan *shardv1.CoinTypeStats, len(shards))
	errors := make(chan error, len(shards))

	for _, shardID := range shards {
		wg.Add(1)
		go func(sid uint8) {
			defer wg.Done()

			conn, err := s.getShardConn(sid)
			if err != nil {
				errors <- err
				return
			}

			client := shardv1.NewHolderServiceClient(conn)
			resp, err := client.GetCoinStats(ctx, &shardv1.GetCoinStatsRequest{
				CoinType: coinType,
			})
			if err != nil {
				errors <- err
				return
			}

			if resp.Found {
				results <- resp.Stats
			}
		}(shardID)
	}

	wg.Wait()
	close(results)
	close(errors)

	var uniqueHolders uint64
	var totalSupply uint64
	var lastUpdated uint64

	for stats := range results {
		uniqueHolders += stats.UniqueHolders
		totalSupply += stats.TotalSupply
		if stats.LastUpdated > lastUpdated {
			lastUpdated = stats.LastUpdated
		}
	}

	return &shardv1.CoinTypeStats{
		CoinType:      coinType,
		UniqueHolders: uniqueHolders,
		TotalSupply:   totalSupply,
		LastUpdated:   lastUpdated,
	}, nil
}

func (s *HolderAggregationService) getShardConn(shardID uint8) (*grpc.ClientConn, error) {
	s.mu.RLock()
	if conn, ok := s.shardConns[shardID]; ok {
		s.mu.RUnlock()
		return conn, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()

	if conn, ok := s.shardConns[shardID]; ok {
		return conn, nil
	}

	address, err := s.dealerSvc.GetShardAddress(shardID)
	if err != nil {
		return nil, fmt.Errorf("failed to get shard address for %d: %w", shardID, err)
	}
	if address == "" {
		return nil, fmt.Errorf("shard %d not found", shardID)
	}

	conn, err := grpc.Dial(address, grpc.WithInsecure())
	if err != nil {
		return nil, fmt.Errorf("failed to connect to shard %d: %w", shardID, err)
	}

	s.shardConns[shardID] = conn
	return conn, nil
}

func (s *HolderAggregationService) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, conn := range s.shardConns {
		conn.Close()
	}
	s.shardConns = make(map[uint8]*grpc.ClientConn)
	return nil
}
