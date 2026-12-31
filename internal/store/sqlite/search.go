package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"sort"

	"coffeelog/internal/store"
)

// SearchStore implements unified FTS5 search over catalog entities and public reviews only.
// Strictly private user_notes and private reviews are never queried.
type SearchStore struct {
	db *sql.DB
}

// NewSearchStore constructs a SQLite-backed SearchStore.
func NewSearchStore(db *sql.DB) *SearchStore {
	return &SearchStore{db: db}
}

type rankedSearchHit struct {
	hit  store.SearchHit
	rank float64
}

// Search queries shops_fts, roasters_fts, beans_fts, and public-only reviews_fts.
func (s *SearchStore) Search(ctx context.Context, query string, limit int) ([]store.SearchHit, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	ftsQuery := sanitizeFTSQuery(query)
	if ftsQuery == "" {
		return []store.SearchHit{}, nil
	}

	var ranked []rankedSearchHit

	queries := []struct {
		entityType string
		sql        string
	}{
		{
			entityType: store.SearchEntityShop,
			sql: `
				SELECT s.id, s.name, snippet(shops_fts, -1, '', '', '…', 12), bm25(shops_fts) AS rank
				FROM shops_fts
				JOIN shops s ON s.id = shops_fts.shop_id
				WHERE shops_fts MATCH ?
				ORDER BY rank ASC
				LIMIT ?
			`,
		},
		{
			entityType: store.SearchEntityRoaster,
			sql: `
				SELECT r.id, r.name, snippet(roasters_fts, -1, '', '', '…', 12), bm25(roasters_fts) AS rank
				FROM roasters_fts
				JOIN roasters r ON r.id = roasters_fts.roaster_id
				WHERE roasters_fts MATCH ?
				ORDER BY rank ASC
				LIMIT ?
			`,
		},
		{
			entityType: store.SearchEntityBean,
			sql: `
				SELECT b.id, b.name, snippet(beans_fts, -1, '', '', '…', 12), bm25(beans_fts) AS rank
				FROM beans_fts
				JOIN beans b ON b.id = beans_fts.bean_id
				WHERE beans_fts MATCH ?
				ORDER BY rank ASC
				LIMIT ?
			`,
		},
		{
			entityType: store.SearchEntityShopReview,
			sql: `
				SELECT rf.target_id, s.name, snippet(reviews_fts, -1, '', '', '…', 12), bm25(reviews_fts) AS rank
				FROM reviews_fts rf
				JOIN shop_reviews sr ON sr.id = rf.review_id AND rf.target_type = 'shop'
				JOIN shops s ON s.id = sr.shop_id
				WHERE reviews_fts MATCH ? AND sr.visibility = 'public'
				ORDER BY rank ASC
				LIMIT ?
			`,
		},
		{
			entityType: store.SearchEntityBeanReview,
			sql: `
				SELECT rf.target_id, b.name, snippet(reviews_fts, -1, '', '', '…', 12), bm25(reviews_fts) AS rank
				FROM reviews_fts rf
				JOIN bean_reviews br ON br.id = rf.review_id AND rf.target_type = 'bean'
				JOIN beans b ON b.id = br.bean_id
				WHERE reviews_fts MATCH ? AND br.visibility = 'public'
				ORDER BY rank ASC
				LIMIT ?
			`,
		},
	}

	for _, q := range queries {
		rows, err := s.db.QueryContext(ctx, q.sql, ftsQuery, limit)
		if err != nil {
			return nil, fmt.Errorf("fts search %s: %w", q.entityType, err)
		}
		for rows.Next() {
			var entityID, title string
			var snippet sql.NullString
			var rank float64
			if err := rows.Scan(&entityID, &title, &snippet, &rank); err != nil {
				_ = rows.Close()
				return nil, fmt.Errorf("scan fts hit %s: %w", q.entityType, err)
			}
			var snipPtr *string
			if snippet.Valid && snippet.String != "" {
				v := snippet.String
				snipPtr = &v
			}
			ranked = append(ranked, rankedSearchHit{
				hit: store.SearchHit{
					EntityType: q.entityType,
					EntityID:   entityID,
					Title:      title,
					Snippet:    snipPtr,
				},
				rank: rank,
			})
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("iterate fts hits %s: %w", q.entityType, err)
		}
		_ = rows.Close()
	}

	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].rank != ranked[j].rank {
			return ranked[i].rank < ranked[j].rank
		}
		if ranked[i].hit.EntityType != ranked[j].hit.EntityType {
			return ranked[i].hit.EntityType < ranked[j].hit.EntityType
		}
		if ranked[i].hit.Title != ranked[j].hit.Title {
			return ranked[i].hit.Title < ranked[j].hit.Title
		}
		return ranked[i].hit.EntityID < ranked[j].hit.EntityID
	})

	if len(ranked) > limit {
		ranked = ranked[:limit]
	}

	out := make([]store.SearchHit, len(ranked))
	for i, item := range ranked {
		out[i] = item.hit
	}
	return out, nil
}
