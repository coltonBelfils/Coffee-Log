package store

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"
)

// EntityRevision records an immutable audit snapshot of a canonical catalog edit.
type EntityRevision struct {
	ID                   string          `json:"id"`
	EntityType           string          `json:"entity_type"`
	EntityID             string          `json:"entity_id"`
	Version              int             `json:"version"`
	ChangedBy            string          `json:"changed_by"`
	ChangedByDisplayName *string         `json:"changed_by_display_name"` // nil once the account is gone
	ChangeSummary        *string         `json:"change_summary"`
	SnapshotJSON         json.RawMessage `json:"snapshot_json"`
	CreatedAt            time.Time       `json:"created_at"`
}

// RevisionCursor encodes keyset pagination state for ListRevisions (version DESC).
type RevisionCursor struct {
	BeforeVersion int `json:"v"`
}

// EncodeRevisionCursor encodes a pagination cursor as base64url JSON.
func EncodeRevisionCursor(c *RevisionCursor) string {
	if c == nil {
		return ""
	}
	b, err := json.Marshal(c)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// DecodeRevisionCursor decodes a base64url JSON pagination cursor.
func DecodeRevisionCursor(raw string) (*RevisionCursor, error) {
	if raw == "" {
		return nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid cursor encoding: %w", err)
	}
	var c RevisionCursor
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("invalid cursor payload: %w", err)
	}
	if c.BeforeVersion < 1 {
		return nil, fmt.Errorf("incomplete cursor")
	}
	return &c, nil
}

// RevisionStore reads the audit history shared by every canonical catalog entity.
type RevisionStore interface {
	ListRevisions(ctx context.Context, entityType, entityID string, limit int, cursor *RevisionCursor) ([]EntityRevision, *RevisionCursor, error)
}
