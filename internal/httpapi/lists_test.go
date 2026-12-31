package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"coffeelog/internal/store"
)

type listsResponse struct {
	Items []store.List `json:"items"`
}

type listDetail struct {
	List  store.List       `json:"list"`
	Items []store.ListItem `json:"items"`
}

func mustJSON[T any](t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) T {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d (%s)", rec.Code, wantStatus, rec.Body.String())
	}
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal %T: %v (%s)", out, err, rec.Body.String())
	}
	return out
}

func wantStatus(t *testing.T, what string, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("%s = %d, want %d (%s)", what, rec.Code, want, rec.Body.String())
	}
}

type catalogSeed struct {
	shop    store.Shop
	roaster store.Roaster
	bean    store.Bean
	item    store.MenuItem
}

func seedCatalog(t *testing.T, h http.Handler, cookie *http.Cookie) catalogSeed {
	t.Helper()
	var c catalogSeed
	c.shop = mustJSON[store.Shop](t, doJSON(t, h, http.MethodPost, "/api/v1/shops", map[string]any{
		"name": "Devocion", "city": "Brooklyn", "timezone": "America/New_York",
	}, cookie, ""), http.StatusCreated)
	c.roaster = mustJSON[store.Roaster](t, doJSON(t, h, http.MethodPost, "/api/v1/roasters", map[string]any{
		"name": "Devocion Roasters", "city": "Bogota",
	}, cookie, ""), http.StatusCreated)
	c.bean = mustJSON[store.Bean](t, doJSON(t, h, http.MethodPost, "/api/v1/beans", map[string]any{
		"roaster_id": c.roaster.ID, "name": "Toro", "status": "in_stock",
	}, cookie, ""), http.StatusCreated)
	c.item = mustJSON[store.MenuItem](t, doJSON(t, h, http.MethodPost, "/api/v1/shops/"+c.shop.ID+"/menu-items", map[string]any{
		"category": "pour_over", "name": "Finca El Para",
	}, cookie, ""), http.StatusCreated)
	return c
}

func listByKind(t *testing.T, lists []store.List, kind string) store.List {
	t.Helper()
	for _, l := range lists {
		if l.SystemKind != nil && *l.SystemKind == kind {
			return l
		}
	}
	t.Fatalf("no %s list in %+v", kind, lists)
	return store.List{}
}

func TestListsProvisionSystemListsOncePerUser(t *testing.T) {
	h, cookieA, _ := setupVisitsNotesRouter(t)

	for range 2 {
		got := mustJSON[listsResponse](t, doJSON(t, h, http.MethodGet, "/api/v1/lists", nil, cookieA, ""), http.StatusOK)
		if len(got.Items) != 3 {
			t.Fatalf("got %d lists, want the 3 system lists: %+v", len(got.Items), got.Items)
		}
		for i, want := range []struct{ kind, name string }{
			{"favorites", "Favorites"}, {"want_to_try", "Want to Try"}, {"visited", "Visited"},
		} {
			l := got.Items[i]
			if l.SystemKind == nil || *l.SystemKind != want.kind || l.Name != want.name || !l.IsSystem || l.Visibility != "private" {
				t.Fatalf("list %d = %+v, want private system list %s", i, l, want.name)
			}
			if l.OwnerDisplayName != "User A" {
				t.Fatalf("owner_display_name = %q, want User A", l.OwnerDisplayName)
			}
		}
	}
}

func TestSystemListsCannotBeRenamedOrDeleted(t *testing.T) {
	h, cookieA, _ := setupVisitsNotesRouter(t)
	lists := mustJSON[listsResponse](t, doJSON(t, h, http.MethodGet, "/api/v1/lists", nil, cookieA, ""), http.StatusOK)
	path := "/api/v1/lists/" + listByKind(t, lists.Items, "favorites").ID

	wantStatus(t, "rename system list", doJSON(t, h, http.MethodPatch, path, map[string]any{"name": "Best"}, cookieA, ""), http.StatusForbidden)
	wantStatus(t, "delete system list", doJSON(t, h, http.MethodDelete, path, nil, cookieA, ""), http.StatusForbidden)

	// Sharing a system list is still the owner's choice.
	shared := mustJSON[store.List](t, doJSON(t, h, http.MethodPatch, path, map[string]any{"visibility": "public"}, cookieA, ""), http.StatusOK)
	if shared.Visibility != "public" || shared.Name != "Favorites" {
		t.Fatalf("shared system list = %+v", shared)
	}
}

func TestCustomListCRUD(t *testing.T) {
	h, cookieA, _ := setupVisitsNotesRouter(t)

	created := mustJSON[store.List](t, doJSON(t, h, http.MethodPost, "/api/v1/lists", map[string]any{
		"name": "  Rainy day cafes ", "description": "Warm corners",
	}, cookieA, ""), http.StatusCreated)
	if created.Name != "Rainy day cafes" || created.IsSystem || created.SystemKind != nil || created.Visibility != "private" {
		t.Fatalf("created = %+v", created)
	}

	// The same name again, and a name with no ASCII letters, must not collide on slug.
	for _, name := range []string{"Rainy day cafes", "喫茶店", "カフェ", "Favorites"} {
		wantStatus(t, "create "+name, doJSON(t, h, http.MethodPost, "/api/v1/lists", map[string]any{"name": name}, cookieA, ""), http.StatusCreated)
	}

	path := "/api/v1/lists/" + created.ID
	updated := mustJSON[store.List](t, doJSON(t, h, http.MethodPatch, path, map[string]any{"name": "Rainy days"}, cookieA, ""), http.StatusOK)
	if updated.Name != "Rainy days" || updated.Description == nil || *updated.Description != "Warm corners" {
		t.Fatalf("omitted fields must be kept: %+v", updated)
	}
	cleared := mustJSON[store.List](t, doJSON(t, h, http.MethodPatch, path, map[string]any{"description": nil}, cookieA, ""), http.StatusOK)
	if cleared.Description != nil || cleared.Name != "Rainy days" {
		t.Fatalf("null description must clear it: %+v", cleared)
	}

	for what, body := range map[string]map[string]any{
		"blank name":      {"name": "   "},
		"null name":       {"name": nil},
		"long name":       {"name": strings.Repeat("a", 121)},
		"bad visibility":  {"visibility": "friends"},
		"long descripton": {"description": strings.Repeat("a", 2001)},
	} {
		wantStatus(t, "PATCH "+what, doJSON(t, h, http.MethodPatch, path, body, cookieA, ""), http.StatusUnprocessableEntity)
	}
	wantStatus(t, "POST blank name", doJSON(t, h, http.MethodPost, "/api/v1/lists", map[string]any{"name": " "}, cookieA, ""), http.StatusUnprocessableEntity)

	wantStatus(t, "delete", doJSON(t, h, http.MethodDelete, path, nil, cookieA, ""), http.StatusNoContent)
	wantStatus(t, "get deleted", doJSON(t, h, http.MethodGet, path, nil, cookieA, ""), http.StatusNotFound)
}

func TestListItemsAreHydratedAndIdempotent(t *testing.T) {
	h, cookieA, _ := setupVisitsNotesRouter(t)
	c := seedCatalog(t, h, cookieA)
	list := mustJSON[store.List](t, doJSON(t, h, http.MethodPost, "/api/v1/lists", map[string]any{"name": "Mix"}, cookieA, ""), http.StatusCreated)
	path := "/api/v1/lists/" + list.ID

	for _, tgt := range []string{"shop/" + c.shop.ID, "roaster/" + c.roaster.ID, "bean/" + c.bean.ID, "menu_item/" + c.item.ID, "shop/" + c.shop.ID} {
		wantStatus(t, "PUT "+tgt, doJSON(t, h, http.MethodPut, path+"/items/"+tgt, nil, cookieA, ""), http.StatusNoContent)
	}

	got := mustJSON[listDetail](t, doJSON(t, h, http.MethodGet, path, nil, cookieA, ""), http.StatusOK)
	if got.List.ItemCount != 4 || len(got.Items) != 4 {
		t.Fatalf("item_count = %d, items = %d, want 4 and 4", got.List.ItemCount, len(got.Items))
	}
	type view struct{ typ, name, subtitle, shopID string }
	want := []view{ // newest first; adding the shop twice must not move it
		{"menu_item", "Finca El Para", "Devocion", c.shop.ID},
		{"bean", "Toro", "Devocion Roasters", ""},
		{"roaster", "Devocion Roasters", "Bogota", ""},
		{"shop", "Devocion", "Brooklyn", ""},
	}
	deref := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	for i, it := range got.Items {
		if v := (view{it.TargetType, it.Name, deref(it.Subtitle), deref(it.ShopID)}); v != want[i] {
			t.Fatalf("item %d = %+v, want %+v", i, v, want[i])
		}
	}

	wantStatus(t, "PUT unknown target", doJSON(t, h, http.MethodPut, path+"/items/shop/nope", nil, cookieA, ""), http.StatusNotFound)
	wantStatus(t, "PUT bad type", doJSON(t, h, http.MethodPut, path+"/items/visit/x", nil, cookieA, ""), http.StatusUnprocessableEntity)
	for range 2 { // removing is idempotent, like adding
		wantStatus(t, "DELETE item", doJSON(t, h, http.MethodDelete, path+"/items/shop/"+c.shop.ID, nil, cookieA, ""), http.StatusNoContent)
	}
}

func TestListsReportWhetherTheyContainATarget(t *testing.T) {
	h, cookieA, _ := setupVisitsNotesRouter(t)
	c := seedCatalog(t, h, cookieA)
	lists := mustJSON[listsResponse](t, doJSON(t, h, http.MethodGet, "/api/v1/lists", nil, cookieA, ""), http.StatusOK)
	if lists.Items[0].ContainsTarget != nil {
		t.Fatalf("contains_target must be null when no target was asked about")
	}
	fav := listByKind(t, lists.Items, "favorites")
	wantStatus(t, "PUT item", doJSON(t, h, http.MethodPut, "/api/v1/lists/"+fav.ID+"/items/shop/"+c.shop.ID, nil, cookieA, ""), http.StatusNoContent)

	got := mustJSON[listsResponse](t, doJSON(t, h, http.MethodGet, "/api/v1/lists?target_type=shop&target_id="+c.shop.ID, nil, cookieA, ""), http.StatusOK)
	for _, l := range got.Items {
		if l.ContainsTarget == nil || *l.ContainsTarget != (l.ID == fav.ID) {
			t.Fatalf("list %s contains_target = %v", l.Name, l.ContainsTarget)
		}
	}
	wantStatus(t, "target_type alone", doJSON(t, h, http.MethodGet, "/api/v1/lists?target_type=shop", nil, cookieA, ""), http.StatusUnprocessableEntity)
	wantStatus(t, "bad target_type", doJSON(t, h, http.MethodGet, "/api/v1/lists?target_type=visit&target_id=x", nil, cookieA, ""), http.StatusUnprocessableEntity)
}

func TestListIsolationBetweenUsers(t *testing.T) {
	h, cookieA, cookieB := setupVisitsNotesRouter(t)
	c := seedCatalog(t, h, cookieA)
	private := mustJSON[store.List](t, doJSON(t, h, http.MethodPost, "/api/v1/lists", map[string]any{"name": "Secret"}, cookieA, ""), http.StatusCreated)
	public := mustJSON[store.List](t, doJSON(t, h, http.MethodPost, "/api/v1/lists", map[string]any{"name": "Shared", "visibility": "public"}, cookieA, ""), http.StatusCreated)

	attempts := func(id string) map[string]*httptest.ResponseRecorder {
		p := "/api/v1/lists/" + id
		return map[string]*httptest.ResponseRecorder{
			"PATCH":       doJSON(t, h, http.MethodPatch, p, map[string]any{"name": "Mine now"}, cookieB, ""),
			"DELETE":      doJSON(t, h, http.MethodDelete, p, nil, cookieB, ""),
			"PUT item":    doJSON(t, h, http.MethodPut, p+"/items/shop/"+c.shop.ID, nil, cookieB, ""),
			"DELETE item": doJSON(t, h, http.MethodDelete, p+"/items/shop/"+c.shop.ID, nil, cookieB, ""),
		}
	}
	// A private list is indistinguishable from one that does not exist.
	wantStatus(t, "GET private", doJSON(t, h, http.MethodGet, "/api/v1/lists/"+private.ID, nil, cookieB, ""), http.StatusNotFound)
	for what, rec := range attempts(private.ID) {
		wantStatus(t, what+" private", rec, http.StatusNotFound)
	}
	// A public list is readable, never writable.
	wantStatus(t, "GET public", doJSON(t, h, http.MethodGet, "/api/v1/lists/"+public.ID, nil, cookieB, ""), http.StatusOK)
	for what, rec := range attempts(public.ID) {
		wantStatus(t, what+" public", rec, http.StatusForbidden)
	}

	rec := doJSON(t, h, http.MethodGet, "/api/v1/lists", nil, cookieB, "")
	got := mustJSON[listsResponse](t, rec, http.StatusOK)
	if strings.Contains(rec.Body.String(), "Secret") {
		t.Fatalf("private list leaked: %s", rec.Body.String())
	}
	if len(got.Items) != 4 || got.Items[3].ID != public.ID || got.Items[3].OwnerDisplayName != "User A" {
		t.Fatalf("want B's own 3 system lists, then A's shared list: %+v", got.Items)
	}
}

func TestDeletingMenuItemRemovesItFromLists(t *testing.T) {
	h, cookieA, _ := setupVisitsNotesRouter(t)
	c := seedCatalog(t, h, cookieA)
	list := mustJSON[store.List](t, doJSON(t, h, http.MethodPost, "/api/v1/lists", map[string]any{"name": "Drinks"}, cookieA, ""), http.StatusCreated)
	path := "/api/v1/lists/" + list.ID
	wantStatus(t, "PUT item", doJSON(t, h, http.MethodPut, path+"/items/menu_item/"+c.item.ID, nil, cookieA, ""), http.StatusNoContent)
	wantStatus(t, "DELETE menu item", doJSON(t, h, http.MethodDelete, "/api/v1/menu-items/"+c.item.ID, nil, cookieA, ""), http.StatusNoContent)

	got := mustJSON[listDetail](t, doJSON(t, h, http.MethodGet, path, nil, cookieA, ""), http.StatusOK)
	if got.List.ItemCount != 0 || len(got.Items) != 0 {
		t.Fatalf("deleted menu item still listed: %+v", got)
	}
}
