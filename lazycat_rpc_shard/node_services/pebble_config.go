package node_services

import (
	"github.com/cockroachdb/pebble"
	"github.com/cockroachdb/pebble/bloom"
)

type PebbleConfig struct {
	StoragePath  string
	CacheSize    int64
	MemTableSize uint64
	MaxOpenFiles int
	DisableWAL   bool
	EnableSync   bool
}

func DefaultPebbleConfig(storagePath string) *PebbleConfig {
	return &PebbleConfig{
		StoragePath:  storagePath,
		CacheSize:    128 << 20,
		MemTableSize: 64 << 20,
		MaxOpenFiles: 1000,
		DisableWAL:   false,
		EnableSync:   true,
	}
}

func (c *PebbleConfig) ToOptions() *pebble.Options {
	opts := &pebble.Options{
		Cache:        pebble.NewCache(c.CacheSize),
		MemTableSize: c.MemTableSize,
		MaxOpenFiles: c.MaxOpenFiles,
		DisableWAL:   c.DisableWAL,
	}

	if c.EnableSync {
		opts.WALBytesPerSync = 512 << 10
		opts.BytesPerSync = 512 << 10
	}

	opts.Levels = make([]pebble.LevelOptions, 7)
	for i := range opts.Levels {
		l := &opts.Levels[i]
		l.BlockSize = 32 << 10
		l.IndexBlockSize = 256 << 10
		l.FilterPolicy = bloom.FilterPolicy(10)
		l.FilterType = pebble.TableFilter
		if i > 0 {
			l.TargetFileSize = opts.Levels[i-1].TargetFileSize * 2
		}
		l.EnsureDefaults()
	}
	opts.Levels[6].FilterPolicy = nil

	opts.EnsureDefaults()
	return opts
}
