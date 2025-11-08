package node_services

import (
	"context"

	shardv1 "github.com/hxuan190/guppy_rpc/proto/shard/v1"
)

type HolderGRPCHandler struct {
	shardv1.UnimplementedHolderServiceServer
	holderSvc *HolderIndexService
}

func NewHolderGRPCHandler(holderSvc *HolderIndexService) *HolderGRPCHandler {
	return &HolderGRPCHandler{
		holderSvc: holderSvc,
	}
}

func (h *HolderGRPCHandler) GetHolderBalance(ctx context.Context, req *shardv1.GetHolderBalanceRequest) (*shardv1.GetHolderBalanceResponse, error) {
	balance, err := h.holderSvc.GetHolderBalance(ctx, req.Owner, req.CoinType)
	if err != nil {
		if err == ErrKeyNotFound {
			return &shardv1.GetHolderBalanceResponse{
				Found: false,
			}, nil
		}
		return nil, err
	}

	return &shardv1.GetHolderBalanceResponse{
		Balance: &shardv1.HolderBalance{
			Owner:        balance.Owner,
			CoinType:     balance.CoinType,
			TotalBalance: balance.TotalBalance,
			NumCoins:     balance.NumCoins,
			LastUpdated:  balance.LastUpdated,
		},
		Found: true,
	}, nil
}

func (h *HolderGRPCHandler) GetTopHolders(ctx context.Context, req *shardv1.GetTopHoldersRequest) (*shardv1.GetTopHoldersResponse, error) {
	limit := int(req.Limit)
	if limit <= 0 {
		limit = 100
	}

	holders, err := h.holderSvc.GetTopHolders(ctx, req.CoinType, limit)
	if err != nil {
		return nil, err
	}

	pbHolders := make([]*shardv1.HolderBalance, len(holders))
	for i, holder := range holders {
		pbHolders[i] = &shardv1.HolderBalance{
			Owner:        holder.Owner,
			CoinType:     holder.CoinType,
			TotalBalance: holder.TotalBalance,
			NumCoins:     holder.NumCoins,
			LastUpdated:  holder.LastUpdated,
		}
	}

	return &shardv1.GetTopHoldersResponse{
		Holders:     pbHolders,
		HasNextPage: len(holders) >= limit,
	}, nil
}

func (h *HolderGRPCHandler) GetCoinStats(ctx context.Context, req *shardv1.GetCoinStatsRequest) (*shardv1.GetCoinStatsResponse, error) {
	stats, err := h.holderSvc.GetCoinStats(ctx, req.CoinType)
	if err != nil {
		if err == ErrKeyNotFound {
			return &shardv1.GetCoinStatsResponse{
				Found: false,
			}, nil
		}
		return nil, err
	}

	return &shardv1.GetCoinStatsResponse{
		Stats: &shardv1.CoinTypeStats{
			CoinType:      stats.CoinType,
			UniqueHolders: stats.UniqueHolders,
			TotalSupply:   stats.TotalSupply,
			LastUpdated:   stats.LastUpdated,
		},
		Found: true,
	}, nil
}

func (h *HolderGRPCHandler) MayHaveCoins(ctx context.Context, req *shardv1.MayHaveCoinsRequest) (*shardv1.MayHaveCoinsResponse, error) {
	mayHave := h.holderSvc.MayHaveCoins(ctx, req.Owner, req.CoinType)
	return &shardv1.MayHaveCoinsResponse{
		MayHave: mayHave,
	}, nil
}
