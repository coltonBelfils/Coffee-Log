package httpapi_test

import (
	"net/http"
	"testing"

	"coffeelog/internal/store"
)

type revisionsResponse struct {
	Items []store.EntityRevision `json:"items"`
	Page  struct {
		NextCursor *string `json:"next_cursor"`
	} `json:"page"`
}

func TestRevisionHistoryForEveryCatalogEntity(t *testing.T) {
	h, cookieA, cookieB := setupVisitsNotesRouter(t)
	c := seedCatalog(t, h, cookieA)

	for _, tc := range []struct{ entityType, path string }{
		{"shop", "/api/v1/shops/" + c.shop.ID},
		{"roaster", "/api/v1/roasters/" + c.roaster.ID},
		{"bean", "/api/v1/beans/" + c.bean.ID},
		{"menu_item", "/api/v1/menu-items/" + c.item.ID},
	} {
		t.Run(tc.entityType, func(t *testing.T) {
			wantStatus(t, "PATCH", doJSON(t, h, http.MethodPatch, tc.path, map[string]any{
				"version": 1, "name": "Renamed", "change_summary": "New name",
			}, cookieB, ""), http.StatusOK)

			first := mustJSON[revisionsResponse](t, doJSON(t, h, http.MethodGet, tc.path+"/revisions?limit=1", nil, cookieA, ""), http.StatusOK)
			if len(first.Items) != 1 || first.Page.NextCursor == nil {
				t.Fatalf("first page = %+v", first)
			}
			r := first.Items[0]
			if r.EntityType != tc.entityType || r.Version != 2 || r.ChangeSummary == nil || *r.ChangeSummary != "New name" {
				t.Fatalf("newest revision = %+v", r)
			}
			if r.ChangedByDisplayName == nil || *r.ChangedByDisplayName != "User B" {
				t.Fatalf("changed_by_display_name = %v, want User B", r.ChangedByDisplayName)
			}
			second := mustJSON[revisionsResponse](t, doJSON(t, h, http.MethodGet, tc.path+"/revisions?limit=1&cursor="+*first.Page.NextCursor, nil, cookieA, ""), http.StatusOK)
			if len(second.Items) != 1 || second.Items[0].Version != 1 || second.Page.NextCursor != nil {
				t.Fatalf("second page = %+v", second)
			}

			wantStatus(t, "bad cursor", doJSON(t, h, http.MethodGet, tc.path+"/revisions?cursor=!!", nil, cookieA, ""), http.StatusUnprocessableEntity)
			wantStatus(t, "bad limit", doJSON(t, h, http.MethodGet, tc.path+"/revisions?limit=0", nil, cookieA, ""), http.StatusUnprocessableEntity)
			wantStatus(t, "unknown entity", doJSON(t, h, http.MethodGet, tc.path+"x/revisions", nil, cookieA, ""), http.StatusNotFound)
			wantStatus(t, "signed out", doJSON(t, h, http.MethodGet, tc.path+"/revisions", nil, nil, ""), http.StatusUnauthorized)
		})
	}
}
