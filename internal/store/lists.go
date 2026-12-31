package store

import (
	"context"
	"time"
)

const (
	ListKindFavorites = "favorites"
	ListKindWantToTry = "want_to_try"
	ListKindVisited   = "visited"
)

// List is a Layer 2 per-user collection of catalog entities.
// System lists (Favorites, Want to Try, Visited) exist for every user; their name and
// existence are fixed, while description, visibility, and contents belong to the owner.
type List struct {
	ID               string  `json:"id"`
	OwnerID          string  `json:"owner_id"`
	OwnerDisplayName string  `json:"owner_display_name"`
	Name             string  `json:"name"`
	Description      *string `json:"description"`
	IsSystem         bool    `json:"is_system"`
	SystemKind       *string `json:"system_kind"`
	Visibility       string  `json:"visibility"`
	ItemCount        int     `json:"item_count"`
	// ContainsTarget is set only when the caller asked about a specific target.
	ContainsTarget *bool     `json:"contains_target"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// ListItem is one saved entity, hydrated with enough catalog facts to render a row.
type ListItem struct {
	ListID     string    `json:"list_id"`
	TargetType string    `json:"target_type"`
	TargetID   string    `json:"target_id"`
	Name       string    `json:"name"`
	Subtitle   *string   `json:"subtitle"`
	ShopID     *string   `json:"shop_id"` // set for menu items, which have no page of their own
	AddedAt    time.Time `json:"added_at"`
}

// ListTarget identifies a catalog entity (Entity* type) that can be saved to a list.
type ListTarget struct {
	Type string
	ID   string
}

// ListPatch holds the owner-editable list fields; nil keeps the stored value.
type ListPatch struct {
	Name           *string
	SetDescription bool // distinguishes "clear the description" from "leave it alone"
	Description    *string
	Visibility     *string
}

// ListStore isolates list persistence and enforces who may see or change a list.
//
// Every method takes the acting user. A list the user may not see yields ErrNotFound, so a
// private list cannot be told apart from a missing one; changing someone else's public list
// yields ErrNotOwner; renaming or deleting a system list yields ErrSystemList.
type ListStore interface {
	// ListVisible returns the viewer's own lists (system lists first), then lists others share.
	// It creates the viewer's system lists on first use.
	ListVisible(ctx context.Context, viewerID string, target *ListTarget) ([]List, error)
	GetList(ctx context.Context, viewerID, listID string) (*List, []ListItem, error)
	CreateList(ctx context.Context, ownerID, name string, description *string, visibility string) (*List, error)
	UpdateList(ctx context.Context, userID, listID string, patch ListPatch) (*List, error)
	DeleteList(ctx context.Context, userID, listID string) error
	AddListItem(ctx context.Context, userID, listID string, target ListTarget) error
	RemoveListItem(ctx context.Context, userID, listID string, target ListTarget) error
}
