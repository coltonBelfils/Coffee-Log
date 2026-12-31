package httpapi

import (
	"io/fs"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"coffeelog/internal/auth"
	"coffeelog/internal/media"
	"coffeelog/internal/places"
	"coffeelog/internal/service"
	"coffeelog/internal/store"
)

// Dependencies supplies collaborators for the HTTP router.
type Dependencies struct {
	AppName      string
	DB           Pinger
	Auth         *auth.Service
	Passkeys     *auth.PasskeyService
	Shops        *service.ShopService
	Catalog      *service.CatalogService
	Menu         store.MenuStore
	Reviews      store.ReviewStore
	Visits       store.VisitStore
	Notes        store.NoteStore
	Lists        store.ListStore
	Revisions    store.RevisionStore
	Search       store.SearchStore
	Places       *places.Registry
	Photos       store.PhotoStore
	Blobs        media.BlobStore
	WebAssets    fs.FS
	CookieSecure bool
	Logger       *slog.Logger
}

// Server owns the HTTP handler dependencies.
type Server struct {
	appName      string
	db           Pinger
	auth         *auth.Service
	passkeys     *auth.PasskeyService
	shops        *service.ShopService
	catalog      *service.CatalogService
	menu         store.MenuStore
	reviews      store.ReviewStore
	visits       store.VisitStore
	notes        store.NoteStore
	lists        store.ListStore
	revisions    store.RevisionStore
	search       store.SearchStore
	places       *places.Registry
	photos       store.PhotoStore
	blobs        media.BlobStore
	cookieSecure bool
	logger       *slog.Logger
}

// NewRouter constructs the /api/v1 HTTP handler with logging and panic recovery.
func NewRouter(deps Dependencies) http.Handler {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	s := &Server{
		appName:      deps.AppName,
		db:           deps.DB,
		auth:         deps.Auth,
		passkeys:     deps.Passkeys,
		shops:        deps.Shops,
		catalog:      deps.Catalog,
		menu:         deps.Menu,
		reviews:      deps.Reviews,
		visits:       deps.Visits,
		notes:        deps.Notes,
		lists:        deps.Lists,
		revisions:    deps.Revisions,
		search:       deps.Search,
		places:       deps.Places,
		photos:       deps.Photos,
		blobs:        deps.Blobs,
		cookieSecure: deps.CookieSecure,
		logger:       logger,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", s.handleHealth)

	if s.auth != nil {
		mux.HandleFunc("GET /api/v1/auth/status", s.handleAuthStatus)
		mux.HandleFunc("POST /api/v1/auth/bootstrap", s.handleBootstrap)
		mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
		mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
		mux.HandleFunc("POST /api/v1/auth/refresh", s.handleRefreshToken)
		mux.HandleFunc("POST /api/v1/auth/register", s.handleRegister)
		mux.HandleFunc("GET /api/v1/auth/me", s.requireAuth(s.handleMe))
		mux.HandleFunc("GET /api/v1/auth/invites", s.requireAdmin(s.handleListInvites))
		mux.HandleFunc("POST /api/v1/auth/invites", s.requireAdmin(s.handleCreateInvite))
		mux.HandleFunc("DELETE /api/v1/auth/invites/{inviteId}", s.requireAdmin(s.handleRevokeInvite))
	}

	if s.passkeys != nil {
		mux.HandleFunc("GET /api/v1/auth/passkeys", s.requireAuth(s.handleListPasskeys))
		mux.HandleFunc("PATCH /api/v1/auth/passkeys/{credentialId}", s.requireAuth(s.handleRenamePasskey))
		mux.HandleFunc("DELETE /api/v1/auth/passkeys/{credentialId}", s.requireAuth(s.handleDeletePasskey))
		mux.HandleFunc("POST /api/v1/auth/passkeys/register/begin", s.requireAuth(s.handleBeginPasskeyRegistration))
		mux.HandleFunc("POST /api/v1/auth/passkeys/register/finish", s.requireAuth(s.handleFinishPasskeyRegistration))
		mux.HandleFunc("POST /api/v1/auth/passkeys/login/begin", s.handleBeginPasskeyLogin)
		mux.HandleFunc("POST /api/v1/auth/passkeys/login/finish", s.handleFinishPasskeyLogin)
	}

	if s.shops != nil {
		mux.HandleFunc("GET /api/v1/shops", s.requireAuth(s.handleListShops))
		mux.HandleFunc("POST /api/v1/shops", s.requireAuth(s.handleCreateShop))
		mux.HandleFunc("GET /api/v1/shops/{shopId}", s.requireAuth(s.handleGetShopDetail))
		mux.HandleFunc("PATCH /api/v1/shops/{shopId}", s.requireAuth(s.handleUpdateShop))
		mux.HandleFunc("PUT /api/v1/shops/{shopId}/hours", s.requireAuth(s.handleReplaceShopHours))
	}

	if s.catalog != nil {
		mux.HandleFunc("GET /api/v1/roasters", s.requireAuth(s.handleListRoasters))
		mux.HandleFunc("POST /api/v1/roasters", s.requireAuth(s.handleCreateRoaster))
		mux.HandleFunc("GET /api/v1/roasters/{roasterId}", s.requireAuth(s.handleGetRoasterDetail))
		mux.HandleFunc("PATCH /api/v1/roasters/{roasterId}", s.requireAuth(s.handleUpdateRoaster))

		mux.HandleFunc("GET /api/v1/beans", s.requireAuth(s.handleListBeans))
		mux.HandleFunc("POST /api/v1/beans", s.requireAuth(s.handleCreateBean))
		mux.HandleFunc("GET /api/v1/beans/{beanId}", s.requireAuth(s.handleGetBeanDetail))
		mux.HandleFunc("PATCH /api/v1/beans/{beanId}", s.requireAuth(s.handleUpdateBean))

		mux.HandleFunc("GET /api/v1/shops/{shopId}/beans", s.requireAuth(s.handleListShopBeans))
		mux.HandleFunc("POST /api/v1/shops/{shopId}/beans", s.requireAuth(s.handleLinkShopBean))
		mux.HandleFunc("PUT /api/v1/shops/{shopId}/beans/{beanId}", s.requireAuth(s.handleUpdateShopBean))
		mux.HandleFunc("DELETE /api/v1/shops/{shopId}/beans/{beanId}", s.requireAuth(s.handleRemoveShopBean))
	}

	if s.menu != nil {
		mux.HandleFunc("GET /api/v1/shops/{shopId}/menu-items", s.requireAuth(s.handleListShopMenuItems))
		mux.HandleFunc("POST /api/v1/shops/{shopId}/menu-items", s.requireAuth(s.handleCreateMenuItem))
		mux.HandleFunc("GET /api/v1/menu-items/{itemId}", s.requireAuth(s.handleGetMenuItem))
		mux.HandleFunc("PATCH /api/v1/menu-items/{itemId}", s.requireAuth(s.handleUpdateMenuItem))
		mux.HandleFunc("DELETE /api/v1/menu-items/{itemId}", s.requireAuth(s.handleDeleteMenuItem))
	}

	if s.reviews != nil {
		mux.HandleFunc("GET /api/v1/shops/{shopId}/reviews", s.requireAuth(s.handleListShopReviews))
		mux.HandleFunc("GET /api/v1/shops/{shopId}/reviews/me", s.requireAuth(s.handleGetMyShopReview))
		mux.HandleFunc("PUT /api/v1/shops/{shopId}/reviews/me", s.requireAuth(s.handleUpsertMyShopReview))
		mux.HandleFunc("DELETE /api/v1/shops/{shopId}/reviews/me", s.requireAuth(s.handleDeleteMyShopReview))

		mux.HandleFunc("GET /api/v1/beans/{beanId}/reviews", s.requireAuth(s.handleListBeanReviews))
		mux.HandleFunc("GET /api/v1/beans/{beanId}/reviews/me", s.requireAuth(s.handleGetMyBeanReview))
		mux.HandleFunc("PUT /api/v1/beans/{beanId}/reviews/me", s.requireAuth(s.handleUpsertMyBeanReview))
		mux.HandleFunc("DELETE /api/v1/beans/{beanId}/reviews/me", s.requireAuth(s.handleDeleteMyBeanReview))

		mux.HandleFunc("GET /api/v1/menu-items/{itemId}/reviews", s.requireAuth(s.handleListMenuItemReviews))
		mux.HandleFunc("GET /api/v1/menu-items/{itemId}/reviews/me", s.requireAuth(s.handleGetMyMenuItemReview))
		mux.HandleFunc("PUT /api/v1/menu-items/{itemId}/reviews/me", s.requireAuth(s.handleUpsertMyMenuItemReview))
		mux.HandleFunc("DELETE /api/v1/menu-items/{itemId}/reviews/me", s.requireAuth(s.handleDeleteMyMenuItemReview))
	}

	if s.visits != nil {
		mux.HandleFunc("GET /api/v1/visits", s.requireAuth(s.handleListMyVisits))
		mux.HandleFunc("GET /api/v1/shops/{shopId}/visits", s.requireAuth(s.handleListShopVisits))
		mux.HandleFunc("POST /api/v1/shops/{shopId}/visits", s.requireAuth(s.handleCreateVisit))
		mux.HandleFunc("PATCH /api/v1/visits/{visitId}", s.requireAuth(s.handleUpdateVisit))
		mux.HandleFunc("DELETE /api/v1/visits/{visitId}", s.requireAuth(s.handleDeleteVisit))
	}

	if s.notes != nil {
		mux.HandleFunc("GET /api/v1/notes/{targetType}/{targetId}", s.requireAuth(s.handleGetMyNote))
		mux.HandleFunc("PUT /api/v1/notes/{targetType}/{targetId}", s.requireAuth(s.handleUpsertMyNote))
		mux.HandleFunc("DELETE /api/v1/notes/{targetType}/{targetId}", s.requireAuth(s.handleDeleteMyNote))
	}

	if s.lists != nil {
		mux.HandleFunc("GET /api/v1/lists", s.requireAuth(s.handleListLists))
		mux.HandleFunc("POST /api/v1/lists", s.requireAuth(s.handleCreateList))
		mux.HandleFunc("GET /api/v1/lists/{listId}", s.requireAuth(s.handleGetList))
		mux.HandleFunc("PATCH /api/v1/lists/{listId}", s.requireAuth(s.handleUpdateList))
		mux.HandleFunc("DELETE /api/v1/lists/{listId}", s.requireAuth(s.handleDeleteList))
		mux.HandleFunc("PUT /api/v1/lists/{listId}/items/{targetType}/{targetId}", s.requireAuth(s.handleAddListItem))
		mux.HandleFunc("DELETE /api/v1/lists/{listId}/items/{targetType}/{targetId}", s.requireAuth(s.handleRemoveListItem))
	}

	if s.revisions != nil {
		mux.HandleFunc("GET /api/v1/shops/{shopId}/revisions", s.requireAuth(s.handleListRevisions(store.EntityShop, "shopId")))
		mux.HandleFunc("GET /api/v1/roasters/{roasterId}/revisions", s.requireAuth(s.handleListRevisions(store.EntityRoaster, "roasterId")))
		mux.HandleFunc("GET /api/v1/beans/{beanId}/revisions", s.requireAuth(s.handleListRevisions(store.EntityBean, "beanId")))
		mux.HandleFunc("GET /api/v1/menu-items/{itemId}/revisions", s.requireAuth(s.handleListRevisions(store.EntityMenuItem, "itemId")))
	}

	if s.search != nil {
		mux.HandleFunc("GET /api/v1/search", s.requireAuth(s.handleSearchCatalog))
	}

	if s.places != nil {
		mux.HandleFunc("GET /api/v1/places/search", s.requireAuth(s.handleSearchPlaces))
		mux.HandleFunc("GET /api/v1/places/{provider}/{externalId}", s.requireAuth(s.handleGetPlaceDetail))
	}

	if s.photos != nil && s.blobs != nil {
		mux.HandleFunc("POST /api/v1/photos", s.requireAuth(s.handleUploadPhoto))
		mux.HandleFunc("GET /api/v1/photos/{photoId}/file", s.requireAuth(s.handleGetPhotoFile))
		mux.HandleFunc("GET /api/v1/photos/{photoId}/thumb", s.requireAuth(s.handleGetPhotoThumb))
		mux.HandleFunc("DELETE /api/v1/photos/{photoId}", s.requireAuth(s.handleDeletePhoto))
	}

	if deps.WebAssets != nil {
		mux.Handle("/", NewSPAHandler(deps.WebAssets))
	} else {
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/not-found",
				Title:  "Not Found",
				Status: http.StatusNotFound,
				Detail: "route not found",
			})
		})
	}

	return recoverMiddleware(logger, loggingMiddleware(logger, mux))
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(p []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(p)
	r.bytes += n
	return n, err
}

func loggingMiddleware(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		logger.Info("http request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"bytes", rec.bytes,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

func recoverMiddleware(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				logger.Error("http handler panic",
					"method", r.Method,
					"path", r.URL.Path,
					"panic", rec,
					"stack", string(debug.Stack()),
				)
				WriteProblem(w, Problem{
					Type:   "https://coffeelog.local/problems/internal-error",
					Title:  "Internal Server Error",
					Status: http.StatusInternalServerError,
					Detail: "an unexpected error occurred",
				})
			}
		}()
		next.ServeHTTP(w, r)
	})
}
