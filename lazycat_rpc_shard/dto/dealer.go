package dto

import "time"

type DealerRequest struct {
	ID      string   `json:"id"`
	Method  string   `json:"method"`
	Params  []string `json:"params"`
	Timeout int      `json:"timeout"`
}

type DealerResponse struct {
	ID       string      `json:"id"`
	Result   interface{} `json:"result,omitempty"`
	Error    *ErrorInfo  `json:"error,omitempty"`
	ShardID  string      `json:"shard_id"`
	Duration int64       `json:"duration_ms"`
}

type ErrorInfo struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type AggregatedResponse struct {
	ID        string                   `json:"id"`
	Results   []interface{}            `json:"results"`
	Errors    []ShardError             `json:"errors,omitempty"`
	ShardInfo map[string]*ShardMetrics `json:"shard_info"`
	TotalTime int64                    `json:"total_time_ms"`
}

type ShardError struct {
	ShardID string `json:"shard_id"`
	Error   string `json:"error"`
}

type ShardMetrics struct {
	ShardID      string    `json:"shard_id"`
	ResponseTime int64     `json:"response_time_ms"`
	Success      bool      `json:"success"`
	Timestamp    time.Time `json:"timestamp"`
}

type MultiShardRequest struct {
	ID        string              `json:"id"`
	Method    string              `json:"method"`
	ObjectIDs []string            `json:"object_ids"`
	Params    map[string][]string `json:"params"`
	Timeout   int                 `json:"timeout"`
}
