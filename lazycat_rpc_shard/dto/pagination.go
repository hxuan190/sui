package dto

import (
	"encoding/base64"
	"fmt"

	"github.com/bytedance/sonic"
)

const (
	DefaultPageLimit uint64 = 50
	MaxPageLimit     uint64 = 500
)

type Cursor struct {
	ObjectID string `json:"objectId"`
	Version  uint64 `json:"version"`
}

func NewCursor(objectID string, version uint64) *Cursor {
	return &Cursor{
		ObjectID: objectID,
		Version:  version,
	}
}

func (c *Cursor) Encode() (string, error) {
	data, err := sonic.Marshal(c)
	if err != nil {
		return "", fmt.Errorf("failed to marshal cursor: %w", err)
	}
	return base64.StdEncoding.EncodeToString(data), nil
}

func DecodeCursor(encoded string) (*Cursor, error) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("failed to decode cursor: %w", err)
	}

	var cursor Cursor
	if err := sonic.Unmarshal(data, &cursor); err != nil {
		return nil, fmt.Errorf("failed to unmarshal cursor: %w", err)
	}

	return &cursor, nil
}

func (c *Cursor) String() string {
	encoded, _ := c.Encode()
	return encoded
}

type Page struct {
	Cursor *string
	Limit  uint64
}

func NewPage(cursor *string, limit *uint64) *Page {
	p := &Page{
		Cursor: cursor,
		Limit:  DefaultPageLimit,
	}

	if limit != nil {
		if *limit > MaxPageLimit {
			p.Limit = MaxPageLimit
		} else if *limit > 0 {
			p.Limit = *limit
		}
	}

	return p
}

func (p *Page) GetCursor() (*Cursor, error) {
	if p.Cursor == nil || *p.Cursor == "" {
		return nil, nil
	}
	return DecodeCursor(*p.Cursor)
}

func (p *Page) GetLimit() uint64 {
	return p.Limit
}

func (p *Page) HasCursor() bool {
	return p.Cursor != nil && *p.Cursor != ""
}

type PaginationBuilder struct {
	items       []*SuiObject
	limit       uint64
	hasNextPage bool
	nextCursor  *string
}

func NewPaginationBuilder(limit uint64) *PaginationBuilder {
	return &PaginationBuilder{
		items: make([]*SuiObject, 0, limit),
		limit: limit,
	}
}

func (b *PaginationBuilder) AddItem(item *SuiObject) {
	if uint64(len(b.items)) < b.limit {
		b.items = append(b.items, item)
	} else {
		b.hasNextPage = true
	}
}

func (b *PaginationBuilder) AddItems(items []*SuiObject) {
	for _, item := range items {
		b.AddItem(item)
	}
}

func (b *PaginationBuilder) SetNextCursor(cursor *Cursor) error {
	if cursor == nil {
		return nil
	}

	encoded, err := cursor.Encode()
	if err != nil {
		return err
	}

	b.nextCursor = &encoded
	return nil
}

func (b *PaginationBuilder) BuildObjectsResponse() *PaginatedObjectsResponse {
	return &PaginatedObjectsResponse{
		Data:        b.items,
		NextCursor:  b.nextCursor,
		HasNextPage: b.hasNextPage,
	}
}

func (b *PaginationBuilder) BuildOwnedObjectsResponse() *GetOwnedObjectsResponse {
	return &GetOwnedObjectsResponse{
		Data:        b.items,
		NextCursor:  b.nextCursor,
		HasNextPage: b.hasNextPage,
	}
}

func (b *PaginationBuilder) GetItems() []*SuiObject {
	return b.items
}

func (b *PaginationBuilder) HasNextPage() bool {
	return b.hasNextPage
}

func (b *PaginationBuilder) GetNextCursor() *string {
	return b.nextCursor
}

type PaginatedObjectsResponse struct {
	Data        []*SuiObject `json:"data"`
	NextCursor  *string      `json:"nextCursor,omitempty"`
	HasNextPage bool         `json:"hasNextPage"`
}

type GetOwnedObjectsResponse struct {
	Data        []*SuiObject `json:"data"`
	NextCursor  *string      `json:"nextCursor,omitempty"`
	HasNextPage bool         `json:"hasNextPage"`
}

type ObjectFilter struct {
	StructType string `json:"StructType,omitempty"`
	Module     string `json:"Module,omitempty"`
	Package    string `json:"Package,omitempty"`
}
