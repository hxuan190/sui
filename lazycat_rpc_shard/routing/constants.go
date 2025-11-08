package routing

const (
	DefaultShardCount = 5

	Shard1Start = "00"
	Shard1End   = "33"

	Shard2Start = "34"
	Shard2End   = "66"

	Shard3Start = "67"
	Shard3End   = "99"

	Shard4Start = "9a"
	Shard4End   = "cc"

	Shard5Start = "cd"
	Shard5End   = "ff"

	MinShardCount = 1
	MaxShardCount = 256

	TotalPrefixes = 256
)

var DefaultShardRanges = []struct {
	ShardID uint8
	Start   string
	End     string
}{
	{0, Shard1Start, Shard1End},
	{1, Shard2Start, Shard2End},
	{2, Shard3Start, Shard3End},
	{3, Shard4Start, Shard4End},
	{4, Shard5Start, Shard5End},
}

