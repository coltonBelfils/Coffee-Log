package store

import "context"

const (
	SearchEntityShop       = "shop"
	SearchEntityRoaster    = "roaster"
	SearchEntityBean       = "bean"
	SearchEntityShopReview = "shop_review"
	SearchEntityBeanReview = "bean_review"
)

// SearchHit represents one unified FTS5 result across public catalog entities and public reviews.
// Private reviews and user_notes are never included.
type SearchHit struct {
	EntityType string  `json:"entity_type"`
	EntityID   string  `json:"entity_id"`
	Title      string  `json:"title"`
	Snippet    *string `json:"snippet"`
}

// SearchStore executes unified full-text queries across catalog entities and public reviews only.
type SearchStore interface {
	Search(ctx context.Context, query string, limit int) ([]SearchHit, error)
}
