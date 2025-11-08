package services

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"sync"

	"github.com/DataDog/zstd"
)

// CompressionType represents the type of compression algorithm
type CompressionType int

const (
	CompressionNone CompressionType = iota
	CompressionGzip
	CompressionZstd
)

// Compressor provides compression and decompression functionality
type Compressor struct {
	compressionType CompressionType
	level           int
	gzipPool        sync.Pool
}

// NewCompressor creates a new compressor with the specified type and level
func NewCompressor(compressionType CompressionType, level int) *Compressor {
	c := &Compressor{
		compressionType: compressionType,
		level:           level,
	}

	// Initialize gzip pool for better performance
	if compressionType == CompressionGzip {
		c.gzipPool = sync.Pool{
			New: func() interface{} {
				writer, _ := gzip.NewWriterLevel(nil, level)
				return writer
			},
		}
	}

	return c
}

// Compress compresses data using the configured algorithm
func (c *Compressor) Compress(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}

	switch c.compressionType {
	case CompressionNone:
		return data, nil

	case CompressionGzip:
		return c.compressGzip(data)

	case CompressionZstd:
		return c.compressZstd(data)

	default:
		return nil, fmt.Errorf("unsupported compression type: %d", c.compressionType)
	}
}

// Decompress decompresses data using the configured algorithm
func (c *Compressor) Decompress(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}

	switch c.compressionType {
	case CompressionNone:
		return data, nil

	case CompressionGzip:
		return c.decompressGzip(data)

	case CompressionZstd:
		return c.decompressZstd(data)

	default:
		return nil, fmt.Errorf("unsupported compression type: %d", c.compressionType)
	}
}

// compressGzip compresses data using gzip
func (c *Compressor) compressGzip(data []byte) ([]byte, error) {
	var buf bytes.Buffer

	writer := c.gzipPool.Get().(*gzip.Writer)
	defer c.gzipPool.Put(writer)

	writer.Reset(&buf)
	defer writer.Close()

	if _, err := writer.Write(data); err != nil {
		return nil, fmt.Errorf("gzip write failed: %w", err)
	}

	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("gzip close failed: %w", err)
	}

	return buf.Bytes(), nil
}

// decompressGzip decompresses gzip data
func (c *Compressor) decompressGzip(data []byte) ([]byte, error) {
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("gzip reader failed: %w", err)
	}
	defer reader.Close()

	decompressed, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("gzip read failed: %w", err)
	}

	return decompressed, nil
}

// compressZstd compresses data using Zstandard
func (c *Compressor) compressZstd(data []byte) ([]byte, error) {
	compressed, err := zstd.Compress(nil, data)
	if err != nil {
		return nil, fmt.Errorf("zstd compress failed: %w", err)
	}
	return compressed, nil
}

// decompressZstd decompresses Zstandard data
func (c *Compressor) decompressZstd(data []byte) ([]byte, error) {
	decompressed, err := zstd.Decompress(nil, data)
	if err != nil {
		return nil, fmt.Errorf("zstd decompress failed: %w", err)
	}
	return decompressed, nil
}

// GetCompressionRatio calculates the compression ratio
func (c *Compressor) GetCompressionRatio(original, compressed []byte) float64 {
	if len(original) == 0 {
		return 0
	}
	return float64(len(compressed)) / float64(len(original))
}

// GetSavingsPercent calculates the space savings percentage
func (c *Compressor) GetSavingsPercent(original, compressed []byte) float64 {
	if len(original) == 0 {
		return 0
	}
	return (1.0 - float64(len(compressed))/float64(len(original))) * 100.0
}
