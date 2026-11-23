// Admin workshop CRUD API (#0051; PRD §5.2, §6.2, §8): create, edit, list,
// and delete workshops. Backed by internal/workshops.Store.
//
// # Why PATCH alone drives every status transition
//
// Unlike AdminCampaignsHandler, PRD §8's route table gives workshops no
// dedicated /publish, /unpublish, or /cancel sub-routes — only
// `GET/POST/PATCH/DELETE /admin/workshops[/{id}]`. Patch therefore accepts an
// optional `status` field and is the sole path to published/canceled; see
// internal/workshops/store.go's package doc comment for exactly what each
// transition does to published_at. Create never accepts status — every new
// workshop starts in 'draft' (workshops.Store.Create's own contract).
//
// # Cache invalidation (#0051's own acceptance criterion, and carried in
// from #0073's review, binding on this issue)
//
// Every mutation (Create, Patch, Delete) calls invalidator.Invalidate()
// AFTER the store write commits, so a stale title/summary/cover-image never
// lingers in internal/seo's per-path meta cache or the sitemap past the
// mutation itself — #0073's review made this explicit and testable
// (issues/0051.md's carried-in section). A nil invalidator (test-only; every
// production call site in cmd/opencircuit/main.go passes a real *seo.Site)
// simply skips the call — *seo.Site.Invalidate is safe to call even while
// its WorkshopSource is nil (it only clears caches, see
// internal/seo/seo.go/sitemap.go), so production always passes the real
// *seo.Site regardless of whether the real WorkshopSource has been wired in
// yet (#0054's job — see internal/seo/workshop.go's doc comment). The method
// was named InvalidateWorkshops until #0325 renamed it, and the interface
// holding it (seoCacheInvalidator, below) was named workshopCacheInvalidator
// until #0335 made the same correction one level up: since #0319 this same
// invalidator interface, and the SAME *seo.Site instance passed here, is
// also what AdminCampaignArchiveHandler (admin_campaign_archive.go) calls
// for the campaign archive toggle, and what internal/mailing.Worker calls
// (through that package's own ArchiveCacheInvalidator seam) for the send
// worker's archive-publish transition — see those files' own doc comments.
package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/brennanMKE/OpenCircuitSF/internal/api"
	"github.com/brennanMKE/OpenCircuitSF/internal/audit"
	"github.com/brennanMKE/OpenCircuitSF/internal/luma"
	"github.com/brennanMKE/OpenCircuitSF/internal/mailing"
	"github.com/brennanMKE/OpenCircuitSF/internal/middleware"
	"github.com/brennanMKE/OpenCircuitSF/internal/workshops"
)

// workshopStore is the behavior AdminWorkshopsHandler needs from the data
// layer. *workshops.Store (#0051) satisfies it.
type workshopStore interface {
	List(ctx context.Context) ([]workshops.Workshop, error)
	GetByID(ctx context.Context, id int64) (workshops.Workshop, error)
	Create(ctx context.Context, in workshops.CreateInput) (workshops.Workshop, error)
	Update(ctx context.Context, id int64, in workshops.UpdateInput) (workshops.Workshop, error)
	Delete(ctx context.Context, id int64) error
}

// seoCacheInvalidator is the narrow seam over *seo.Site's Invalidate method
// (named InvalidateWorkshops until #0325) — a local interface (rather than
// importing internal/seo directly) so this package's tests can supply a
// fake that counts calls without constructing a real Site. *seo.Site
// satisfies it. Named workshopCacheInvalidator until #0335, back when this
// handler's own workshop mutations (Create, Patch, Delete) were its only
// caller; it clears internal/seo's per-path meta cache and sitemap cache
// regardless of what mutated. As of #0335 there are three callers, all
// through the SAME *seo.Site instance (cmd/opencircuit/seo_wiring_test.go
// proves the instance identity): this handler's own workshop mutations
// (#0051), AdminCampaignArchiveHandler's campaign archive toggle
// (admin_campaign_archive.go, #0319), and internal/mailing.Worker's own
// archive-publish transition, via that package's own ArchiveCacheInvalidator
// seam (#0319).
type seoCacheInvalidator interface {
	Invalidate()
}

// announceCampaignStore is the narrow write Announce (admin_workshop_announce.go,
// #0056) needs from internal/mailing.CampaignStore: the same Create call
// AdminCampaignsHandler.Create makes for a hand-composed campaign, so the
// row Announce produces is indistinguishable from one composed by hand
// except for the WorkshopID link and its pre-filled content.
// *mailing.CampaignStore satisfies it.
type announceCampaignStore interface {
	Create(ctx context.Context, in mailing.CampaignInput) (mailing.Campaign, error)
}

// AdminWorkshopsHandler serves the admin-only workshop CRUD routes (PRD
// §5.2/§6.2/§8; #0051):
//
//	GET    /admin/workshops      — list every workshop (any status), newest-created first
//	POST   /admin/workshops      — create a new draft workshop (server-generated slug)
//	GET    /admin/workshops/{id} — one workshop, with its interest_ids
//	PATCH  /admin/workshops/{id} — content edit and/or status transition (see doc comment above)
//	DELETE /admin/workshops/{id} — hard delete, refused (409) when an email_campaign still references it
//
// All routes MUST be mounted behind middleware.RequireSession then
// middleware.RequireAdmin, exactly like every other admin handler — see
// cmd/opencircuit/main.go's adminRoutes.
type AdminWorkshopsHandler struct {
	store       workshopStore
	invalidator seoCacheInvalidator // nil disables cache invalidation (test-only — see doc comment above)
	// campaigns backs Announce (admin_workshop_announce.go, #0056) — nil
	// disables that one route's write (test-only; every production call
	// site passes a real *mailing.CampaignStore, see NewAdminWorkshopsHandler's
	// doc comment).
	campaigns announceCampaignStore
	auditor   *audit.Logger
	// baseURL backs Announce's link to the workshop's own page
	// (admin_workshop_announce.go, #0145) — config.Config.BaseURL, the
	// same value AdminCampaignPreviewHandler and mailing.SendStore build
	// unsubscribe/manage links from. An empty baseURL (test-only; every
	// production call site passes cfg.BaseURL) produces a relative
	// "/events/{slug}" link rather than panicking.
	baseURL string
	// cadence is the #0678 event coverage service, whose admin routes
	// mountAndServe registers alongside /admin/workshops (SetCadence). nil
	// omits them.
	cadence *EventCadenceHandler
}

// NewAdminWorkshopsHandler constructs an AdminWorkshopsHandler. A nil
// auditor disables audit writes (matching every other admin handler's
// nil-tolerance); a nil invalidator disables the SEO/sitemap cache clear
// (test-only — see the package doc comment above). cmd/opencircuit/main.go's
// servePostgres path passes a real *seo.Site (#0054, carried in from
// #0051's review Ruling 1) built by buildSEOSite from the same workshopsStore
// this handler mutates, and threads that identical instance into
// mountAndServe too — see cmd/opencircuit/seo_wiring_test.go for the
// same-instance proof. Before #0054, this argument was a literal nil; #0051's
// review judged that safe-by-construction (the nil was never dereferenced,
// and the caches it would have invalidated held no workshop-derived bytes
// either way, since seo.NewSite's WorkshopSource was also nil at the time).
//
// campaigns (#0056) is the write side of the announce-to-list shortcut —
// *mailing.CampaignStore in production, the SAME instance
// adminCampaignsH is built from (cmd/opencircuit/main.go), so a draft
// created via Announce is created through the identical Create call path
// as one composed by hand in the campaign UI. A nil campaigns disables
// only POST /admin/workshops/{id}/announce (test-only — every production
// call site passes a real store); every other route on this handler is
// unaffected.
//
// baseURL (#0145) is config.Config.BaseURL, threaded through exactly like
// NewAdminCampaignPreviewHandler's baseURL parameter, so Announce's
// "view this workshop" link is built from the same canonical host every
// other outbound link in this codebase uses — never a hardcoded one.
func NewAdminWorkshopsHandler(store workshopStore, invalidator seoCacheInvalidator, campaigns announceCampaignStore, auditor *audit.Logger, baseURL string) *AdminWorkshopsHandler {
	return &AdminWorkshopsHandler{store: store, invalidator: invalidator, campaigns: campaigns, auditor: auditor, baseURL: baseURL}
}

func (h *AdminWorkshopsHandler) invalidate() {
	if h.invalidator != nil {
		h.invalidator.Invalidate()
	}
}

const (
	eventTypeNotFoundMessage = "that event type does not exist"
	eventTypeDisabledMessage = "that event type is disabled; choose an enabled one"
	venueNotFoundMessage     = "that venue does not exist"
	venueDisabledMessage     = "that venue is disabled; choose an enabled one"
)

// ── Response shapes ──────────────────────────────────────────────────────────

type workshopView struct {
	ID              int64   `json:"id"`
	Slug            string  `json:"slug"`
	Title           string  `json:"title"`
	Summary         *string `json:"summary,omitempty"`
	BodyMD          *string `json:"body_md,omitempty"`
	StartsAt        *string `json:"starts_at,omitempty"`
	EndsAt          *string `json:"ends_at,omitempty"`
	LocationName    *string `json:"location_name,omitempty"`
	LocationAddress *string `json:"location_address,omitempty"`
	LocationNote    *string `json:"location_note,omitempty"`
	Capacity        *int    `json:"capacity,omitempty"`
	SignupURL       *string `json:"signup_url,omitempty"`
	CoverImage      *string `json:"cover_image,omitempty"`
	CoverAlt        *string `json:"cover_alt,omitempty"`
	LumaPinURL      *string `json:"luma_pin_url,omitempty"`
	Status          string  `json:"status"`
	PublishedAt     *string `json:"published_at,omitempty"`
	InterestIDs     []int64 `json:"interest_ids"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
	// EventTypeID is admin-only; EventType is shared with the public view (#0613).
	EventTypeID int64            `json:"event_type_id"`
	EventType   eventTypeRefView `json:"event_type"`
	// VenueID is admin-only, and null means no location. The location_* fields
	// above are read from this venue (#0617).
	VenueID *int64 `json:"venue_id"`
}

// eventTypeRefView is how a listing names its type on the wire (#0613).
type eventTypeRefView struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	// SortOrder lets the public filter honour the admin's order (#0614).
	SortOrder int `json:"sort_order"`
}

func toWorkshopView(w workshops.Workshop) workshopView {
	ids := w.InterestIDs
	if ids == nil {
		ids = []int64{}
	}
	return workshopView{
		ID:              w.ID,
		Slug:            w.Slug,
		Title:           w.Title,
		Summary:         w.Summary,
		BodyMD:          w.BodyMD,
		StartsAt:        formatTimePtr(w.StartsAt),
		EndsAt:          formatTimePtr(w.EndsAt),
		LocationName:    w.LocationName,
		LocationAddress: w.LocationAddress,
		LocationNote:    w.LocationNote,
		Capacity:        w.Capacity,
		SignupURL:       w.SignupURL,
		CoverImage:      w.CoverImage,
		CoverAlt:        w.CoverAlt,
		LumaPinURL:      w.LumaPinURL,
		Status:          w.Status,
		PublishedAt:     formatTimePtr(w.PublishedAt),
		InterestIDs:     ids,
		CreatedAt:       w.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:       w.UpdatedAt.UTC().Format(time.RFC3339),
		EventTypeID:     w.EventTypeID,
		EventType:       eventTypeRefView{Slug: w.EventTypeSlug, Name: w.EventTypeName, SortOrder: w.EventTypeSortOrder},
		VenueID:         w.VenueID,
	}
}

type workshopsListResponse struct {
	Workshops []workshopView `json:"workshops"`
}

// ── GET /admin/workshops ─────────────────────────────────────────────────────

func (h *AdminWorkshopsHandler) List(w http.ResponseWriter, r *http.Request) {
	all, err := h.store.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	views := make([]workshopView, 0, len(all))
	for _, wk := range all {
		views = append(views, toWorkshopView(wk))
	}
	writeJSON(w, http.StatusOK, workshopsListResponse{Workshops: views})
}

// ── GET /admin/workshops/{id} ────────────────────────────────────────────────

func (h *AdminWorkshopsHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := parseWorkshopID(w, r)
	if !ok {
		return
	}
	wk, err := h.store.GetByID(r.Context(), id)
	switch {
	case err == nil:
	case errors.Is(err, workshops.ErrNotFound):
		writeError(w, http.StatusNotFound, "event not found")
		return
	default:
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, toWorkshopView(wk))
}

// ── POST /admin/workshops ────────────────────────────────────────────────────

type createWorkshopRequest struct {
	Title       string  `json:"title"`
	Summary     *string `json:"summary,omitempty"`
	BodyMD      *string `json:"body_md,omitempty"`
	StartsAt    *string `json:"starts_at,omitempty"`
	EndsAt      *string `json:"ends_at,omitempty"`
	Capacity    *int    `json:"capacity,omitempty"`
	SignupURL   *string `json:"signup_url,omitempty"`
	CoverImage  *string `json:"cover_image,omitempty"`
	CoverAlt    *string `json:"cover_alt,omitempty"`
	InterestIDs []int64 `json:"interest_ids,omitempty"`
	EventTypeID *int64  `json:"event_type_id,omitempty"`
	// VenueID absent means the default venue, null means no location, and a
	// number means that venue (#0617).
	VenueID Optional[int64] `json:"venue_id"`
}

// Create handles POST /admin/workshops. Always creates in status='draft'
// (workshops.Store.Create's own contract); the slug is server-generated from
// title (never client-supplied — see internal/workshops/store.go's doc
// comment for the collision-suffix algorithm). createWorkshopRequest below
// has no "slug" field at all, so a request body carrying one is genuinely
// REJECTED with 400 "invalid request body" — decodeJSON's
// DisallowUnknownFields treats an unrecognized "slug" key exactly like any
// other unrecognized field elsewhere in this package. (#0137 corrected this
// comment: an earlier version claimed the key was silently ignored as
// "recognized-but-unsettable"; that was never true of this struct and was
// proved false by execution — see issues/0137.md. The API's stance, decided
// there, is that a client-supplied slug should be refused outright rather
// than accepted-and-dropped, so this behavior is the intended one and is
// kept as-is. No production caller ever sends this field: the admin UI never
// includes "slug" in a create or patch payload — see
// web/src/lib/workshopAdmin.ts's header comment.)
func (h *AdminWorkshopsHandler) Create(w http.ResponseWriter, r *http.Request) {
	actor, ok := middleware.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated")
		return
	}

	var req createWorkshopRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	actorID := actor.ID
	created, err := h.createWorkshop(r.Context(), clientIP(r), &actorID, req, 0)
	if err != nil {
		writeWorkshopError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toWorkshopView(created))
}

// createWorkshop is Create without the transport (#0677): validation, the
// store write, the cache invalidation and the audit row. POST
// /admin/workshops and the v1 create_event and duplicate_event operations
// all run it, so they cannot drift. actorID is nil for an API token, and an
// empty ip falls back to api.ClientIPFromContext. A non-zero copiedFrom (the
// v1 duplicate) is recorded as the audit row's copied_from. Errors go
// through workshopErrInfo.
func (h *AdminWorkshopsHandler) createWorkshop(ctx context.Context, ip string, actorID *int64, req createWorkshopRequest, copiedFrom int64) (workshops.Workshop, error) {
	title := strings.TrimSpace(req.Title)
	if title == "" {
		return workshops.Workshop{}, &workshopFieldError{http.StatusBadRequest, "title", "title is required"}
	}
	startsAt, err := parseOptionalTime(req.StartsAt, "starts_at")
	if err != nil {
		return workshops.Workshop{}, err
	}
	endsAt, err := parseOptionalTime(req.EndsAt, "ends_at")
	if err != nil {
		return workshops.Workshop{}, err
	}
	coverImage := normalizeOptionalCampaignField(req.CoverImage)
	if coverImage != nil && !isSafeCoverImage(*coverImage) {
		return workshops.Workshop{}, &workshopFieldError{http.StatusBadRequest, "cover_image", coverImageErrorMessage}
	}
	coverAlt, ok := normalizeCoverAlt(req.CoverAlt)
	if !ok {
		return workshops.Workshop{}, &workshopFieldError{http.StatusBadRequest, "cover_alt", coverAltErrorMessage}
	}
	signupURL := normalizeOptionalCampaignField(req.SignupURL)
	if signupURL != nil && !IsSafeLinkHref(*signupURL) {
		return workshops.Workshop{}, &workshopFieldError{http.StatusBadRequest, "signup_url", signupURLErrorMessage}
	}
	if req.Capacity != nil && !isValidCapacity(*req.Capacity) {
		return workshops.Workshop{}, &workshopFieldError{http.StatusBadRequest, "capacity", capacityErrorMessage}
	}

	var venueID *int64
	if req.VenueID.Valid {
		v := req.VenueID.Value
		venueID = &v
	}

	created, err := h.store.Create(ctx, workshops.CreateInput{
		Title:        title,
		Summary:      normalizeOptionalCampaignField(req.Summary),
		BodyMD:       normalizeOptionalCampaignField(req.BodyMD),
		StartsAt:     startsAt,
		EndsAt:       endsAt,
		Capacity:     req.Capacity,
		SignupURL:    signupURL,
		CoverImage:   coverImage,
		CoverAlt:     coverAlt,
		InterestIDs:  req.InterestIDs,
		EventTypeID:  req.EventTypeID,
		VenueID:      venueID,
		DefaultVenue: !req.VenueID.Present,
	})
	if errors.Is(err, workshops.ErrTitleRequired) {
		return workshops.Workshop{}, &workshopFieldError{http.StatusBadRequest, "title", "title is required"}
	}
	if err != nil {
		return workshops.Workshop{}, err
	}

	h.invalidate()

	meta := map[string]any{
		"slug":         created.Slug,
		"title":        created.Title,
		"interest_ids": created.InterestIDs,
		"event_type":   created.EventTypeSlug,
		"venue_id":     created.VenueID,
	}
	if copiedFrom != 0 {
		meta["copied_from"] = copiedFrom
	}
	h.recordWorkshop(ctx, ip, created.ID, audit.Entry{ActorID: actorID, Action: audit.ActionWorkshopCreated, Metadata: meta})
	return created, nil
}

// recordWorkshop writes one workshop audit row, attributed to the API
// token when the call came through /api/v1 or MCP (a no-op for a session).
func (h *AdminWorkshopsHandler) recordWorkshop(ctx context.Context, ip string, id int64, e audit.Entry) {
	if h.auditor == nil {
		return
	}
	if ip == "" {
		ip = api.ClientIPFromContext(ctx)
	}
	e.TargetType = audit.TargetWorkshop
	e.TargetID = &id
	e.IP = ip
	h.auditor.Record(ctx, middleware.AttributeAPIToken(ctx, e))
}

// workshopFieldError is a validation failure found before the store is
// called: the status, the JSON field it is about, and the admin's message.
type workshopFieldError struct {
	Status  int
	Field   string
	Message string
}

func (e *workshopFieldError) Error() string { return e.Message }

// workshopErrInfo is the one table of workshop errors (#0677): the status,
// field and message for err. The admin routes write status and message;
// the v1 operations turn it into the error envelope (workshopAPIError).
// Anything unrecognised is a 500.
func workshopErrInfo(err error) (status int, field, msg string) {
	var fe *workshopFieldError
	switch {
	case errors.As(err, &fe):
		return fe.Status, fe.Field, fe.Message
	case errors.Is(err, workshops.ErrNotFound):
		return http.StatusNotFound, "", "event not found"
	case errors.Is(err, workshops.ErrTitleRequired):
		return http.StatusBadRequest, "title", "title is required"
	case errors.Is(err, workshops.ErrUnknownStatus):
		return http.StatusBadRequest, "status", "status must be one of draft, published, canceled"
	case errors.Is(err, workshops.ErrEndsBeforeStart):
		return http.StatusBadRequest, "ends_at", "ends_at must be after starts_at"
	case errors.Is(err, workshops.ErrInterestNotFound):
		return http.StatusBadRequest, "interest_ids", "one or more interest ids do not exist"
	case errors.Is(err, workshops.ErrEventTypeNotFound):
		return http.StatusBadRequest, "event_type_id", eventTypeNotFoundMessage
	case errors.Is(err, workshops.ErrEventTypeDisabled):
		return http.StatusBadRequest, "event_type_id", eventTypeDisabledMessage
	case errors.Is(err, workshops.ErrDefaultEventTypeUnset):
		return http.StatusConflict, "event_type_id", "no default event type is set; choose one on the Event types screen, or pick a type for this listing"
	case errors.Is(err, workshops.ErrVenueNotFound):
		return http.StatusBadRequest, "venue_id", venueNotFoundMessage
	case errors.Is(err, workshops.ErrVenueDisabled):
		return http.StatusBadRequest, "venue_id", venueDisabledMessage
	case errors.Is(err, workshops.ErrDefaultVenueUnset):
		return http.StatusConflict, "venue_id", "no default venue is set; choose one on the Venues screen, or pick a venue for this listing"
	}
	return http.StatusInternalServerError, "", "internal server error"
}

// writeWorkshopError writes err as the admin routes always have.
func writeWorkshopError(w http.ResponseWriter, err error) {
	status, _, msg := workshopErrInfo(err)
	writeError(w, status, msg)
}

// ── PATCH /admin/workshops/{id} ──────────────────────────────────────────────

// patchWorkshopRequest is the PATCH /admin/workshops/{id} body. Every field
// is optional; a nil pointer leaves that field unchanged. There is
// deliberately NO slug field — slug is immutable through this route (same
// reasoning as AdminInterestsHandler.Patch: a workshop's slug may already be
// shared or archived elsewhere). Status IS present here, unlike
// patchCampaignRequest — see this file's package doc comment for why
// workshops has no dedicated transition routes.
type patchWorkshopRequest struct {
	Title    *string `json:"title,omitempty"`
	Summary  *string `json:"summary,omitempty"`
	BodyMD   *string `json:"body_md,omitempty"`
	StartsAt *string `json:"starts_at,omitempty"`
	EndsAt   *string `json:"ends_at,omitempty"`
	// Capacity is Optional[int], not *int (#0146): JSON null and an absent
	// key both decode to a nil *int, so *int alone cannot tell "clear it"
	// apart from "leave it alone". See optional.go's doc comment for why
	// and how. Every other field above stays *string/*[]int64 because
	// #0139 already gave every optional string an in-band clear sentinel
	// (an explicit ""), and InterestIDs already distinguishes "absent" (nil
	// pointer) from "clear to zero interests" (a non-nil pointer to an
	// empty slice, from an explicit `[]`) without any wrapper — capacity is
	// the only field with no spare value to reuse.
	Capacity    Optional[int] `json:"capacity"`
	SignupURL   *string       `json:"signup_url,omitempty"`
	CoverImage  *string       `json:"cover_image,omitempty"`
	CoverAlt    *string       `json:"cover_alt,omitempty"`
	LumaPinURL  *string       `json:"luma_pin_url,omitempty"`
	Status      *string       `json:"status,omitempty"`
	InterestIDs *[]int64      `json:"interest_ids,omitempty"`
	EventTypeID *int64        `json:"event_type_id,omitempty"`
	// VenueID absent leaves the venue alone, null means no location, and a number
	// means that venue (#0617).
	VenueID Optional[int64] `json:"venue_id"`
}

// Patch handles PATCH /admin/workshops/{id}: loads the current row, merges
// the provided fields (including an optional status transition) onto it,
// and calls Update with the full merged value — mirrors
// AdminInterestsHandler.Patch / AdminCampaignsHandler.Patch's shared
// merge-then-call-Update shape.
func (h *AdminWorkshopsHandler) Patch(w http.ResponseWriter, r *http.Request) {
	actor, ok := middleware.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated")
		return
	}
	id, ok := parseWorkshopID(w, r)
	if !ok {
		return
	}

	var req patchWorkshopRequest
	if err := decodeJSON(w, r, &req); err != nil {
		// A missing workshop is a 404 even with a bad body, as before #0677.
		if _, gerr := h.store.GetByID(r.Context(), id); gerr != nil {
			writeWorkshopError(w, gerr)
			return
		}
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	actorID := actor.ID
	_, updated, err := h.patchWorkshop(r.Context(), clientIP(r), &actorID, id, req)
	if err != nil {
		writeWorkshopError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toWorkshopView(updated))
}

// patchWorkshop is Patch without the transport (#0677): load, merge the
// provided fields (a status transition included) onto the current row,
// validate, write, invalidate and audit. PATCH /admin/workshops/{id} and
// the v1 update, publish, unpublish and cancel operations all run it. It
// returns the row before and after. Errors go through workshopErrInfo.
func (h *AdminWorkshopsHandler) patchWorkshop(ctx context.Context, ip string, actorID *int64, id int64, req patchWorkshopRequest) (before, after workshops.Workshop, err error) {
	current, err := h.store.GetByID(ctx, id)
	if err != nil {
		return workshops.Workshop{}, workshops.Workshop{}, err
	}
	fail := func(field, msg string) (workshops.Workshop, workshops.Workshop, error) {
		return workshops.Workshop{}, workshops.Workshop{}, &workshopFieldError{http.StatusBadRequest, field, msg}
	}

	title := current.Title
	if req.Title != nil {
		trimmed := strings.TrimSpace(*req.Title)
		if trimmed == "" {
			return fail("title", "title cannot be empty")
		}
		title = trimmed
	}
	summary := current.Summary
	if req.Summary != nil {
		summary = normalizeOptionalCampaignField(req.Summary)
	}
	bodyMD := current.BodyMD
	if req.BodyMD != nil {
		bodyMD = normalizeOptionalCampaignField(req.BodyMD)
	}
	startsAt := current.StartsAt
	if req.StartsAt != nil {
		parsed, err := parseOptionalTime(req.StartsAt, "starts_at")
		if err != nil {
			return workshops.Workshop{}, workshops.Workshop{}, err
		}
		startsAt = parsed
	}
	endsAt := current.EndsAt
	if req.EndsAt != nil {
		parsed, err := parseOptionalTime(req.EndsAt, "ends_at")
		if err != nil {
			return workshops.Workshop{}, workshops.Workshop{}, err
		}
		endsAt = parsed
	}
	venueID := current.VenueID
	if req.VenueID.Present {
		venueID = nil
		if req.VenueID.Valid {
			v := req.VenueID.Value
			venueID = &v
		}
	}
	capacity := current.Capacity
	switch {
	case !req.Capacity.Present:
		// key absent from the PATCH body: leave capacity alone.
	case !req.Capacity.Valid:
		capacity = nil // key present as `null`: explicit clear (#0146).
	default:
		v := req.Capacity.Value
		if !isValidCapacity(v) {
			return fail("capacity", capacityErrorMessage)
		}
		capacity = &v // key present with a value.
	}
	signupURL := current.SignupURL
	if req.SignupURL != nil {
		normalized := normalizeOptionalCampaignField(req.SignupURL)
		if normalized != nil && !IsSafeLinkHref(*normalized) {
			return fail("signup_url", signupURLErrorMessage)
		}
		signupURL = normalized
	}
	coverImage := current.CoverImage
	if req.CoverImage != nil {
		normalized := normalizeOptionalCampaignField(req.CoverImage)
		if normalized != nil && !isSafeCoverImage(*normalized) {
			return fail("cover_image", coverImageErrorMessage)
		}
		coverImage = normalized
	}
	// cover_alt (#0572): sent → normalized and length-checked. Not sent but
	// the cover changed → cleared, since alt text written for one picture
	// must not describe another.
	coverAlt := current.CoverAlt
	if req.CoverAlt != nil {
		normalized, ok := normalizeCoverAlt(req.CoverAlt)
		if !ok {
			return fail("cover_alt", coverAltErrorMessage)
		}
		coverAlt = normalized
	} else if derefOrEmpty(coverImage) != derefOrEmpty(current.CoverImage) {
		coverAlt = nil
	}
	// luma_pin_url (#0650): sent → canonicalised with luma.EventURL, or
	// cleared by "". Not sent → kept.
	lumaPin := current.LumaPinURL
	if req.LumaPinURL != nil {
		if v := strings.TrimSpace(*req.LumaPinURL); v == "" {
			lumaPin = nil
		} else if c, ok := luma.EventURL(v); ok {
			lumaPin = &c
		} else {
			return fail("luma_pin_url", lumaPinURLErrorMessage)
		}
	}
	status := current.Status
	if req.Status != nil {
		status = strings.TrimSpace(*req.Status)
	}
	interestIDs := current.InterestIDs
	if req.InterestIDs != nil {
		interestIDs = *req.InterestIDs
	}

	updated, err := h.store.Update(ctx, id, workshops.UpdateInput{
		Title:       title,
		Summary:     summary,
		BodyMD:      bodyMD,
		StartsAt:    startsAt,
		EndsAt:      endsAt,
		VenueID:     venueID,
		Capacity:    capacity,
		SignupURL:   signupURL,
		CoverImage:  coverImage,
		CoverAlt:    coverAlt,
		LumaPinURL:  lumaPin,
		Status:      status,
		InterestIDs: interestIDs,
		EventTypeID: req.EventTypeID,
	})
	if errors.Is(err, workshops.ErrTitleRequired) {
		return fail("title", "title cannot be empty")
	}
	if err != nil {
		return workshops.Workshop{}, workshops.Workshop{}, err
	}

	h.invalidate()

	action := audit.ActionWorkshopUpdated
	switch {
	case current.Status != workshops.StatusPublished && updated.Status == workshops.StatusPublished:
		action = audit.ActionWorkshopPublished
	case current.Status == workshops.StatusPublished && updated.Status == workshops.StatusDraft:
		action = audit.ActionWorkshopUnpublished
	case current.Status != workshops.StatusCanceled && updated.Status == workshops.StatusCanceled:
		action = audit.ActionWorkshopCanceled
	}
	h.recordWorkshop(ctx, ip, updated.ID, audit.Entry{ActorID: actorID, Action: action, Metadata: map[string]any{
		"slug":             updated.Slug,
		"old_status":       current.Status,
		"new_status":       updated.Status,
		"old_title":        current.Title,
		"new_title":        updated.Title,
		"old_interest_ids": current.InterestIDs,
		"new_interest_ids": updated.InterestIDs,
		"old_event_type":   current.EventTypeSlug,
		"new_event_type":   updated.EventTypeSlug,
		"old_venue_id":     current.VenueID,
		"new_venue_id":     updated.VenueID,
	}})
	return current, updated, nil
}

// ── DELETE /admin/workshops/{id} ─────────────────────────────────────────────

// Delete handles DELETE /admin/workshops/{id}. Refuses with 409 and a clear
// message when an email_campaigns row still references this workshop
// (workshops.ErrHasCampaigns, SQLSTATE 23503 on
// email_campaigns_workshop_id_fkey — #0050's Ruling 1, binding on this
// issue). Writes workshop.deleted only on an actual deletion.
func (h *AdminWorkshopsHandler) Delete(w http.ResponseWriter, r *http.Request) {
	actor, ok := middleware.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated")
		return
	}
	id, ok := parseWorkshopID(w, r)
	if !ok {
		return
	}

	// Read first so the audit metadata can record what was deleted (the
	// slug is otherwise gone once Delete succeeds) — mirrors
	// AdminInterestsHandler.Delete.
	current, err := h.store.GetByID(r.Context(), id)
	switch {
	case err == nil:
	case errors.Is(err, workshops.ErrNotFound):
		writeError(w, http.StatusNotFound, "event not found")
		return
	default:
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	err = h.store.Delete(r.Context(), id)
	switch {
	case err == nil:
	case errors.Is(err, workshops.ErrNotFound):
		writeError(w, http.StatusNotFound, "event not found")
		return
	case errors.Is(err, workshops.ErrHasCampaigns):
		writeError(w, http.StatusConflict,
			"cannot delete an event that an email campaign still references; cancel it instead")
		return
	default:
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	h.invalidate()

	if h.auditor != nil {
		actorID := actor.ID
		targetID := id
		h.auditor.Record(r.Context(), audit.Entry{
			ActorID:    &actorID,
			Action:     audit.ActionWorkshopDeleted,
			TargetType: audit.TargetWorkshop,
			TargetID:   &targetID,
			Metadata: map[string]any{
				"slug":  current.Slug,
				"title": current.Title,
			},
			IP: clientIP(r),
		})
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "event deleted"})
}

// ── shared helpers ────────────────────────────────────────────────────────────

// parseWorkshopID reads and validates the {id} path value, writing a 400 and
// returning ok=false on a missing/invalid id.
func parseWorkshopID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	raw := r.PathValue("id")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid event id")
		return 0, false
	}
	return id, true
}

// maxCoverAltChars is Mastodon's media description limit, mirrored by
// migration 000058's CHECK on workshops.cover_alt (#0572).
const maxCoverAltChars = 1500

// coverAltErrorMessage is the 400 body for an over-long cover_alt.
const coverAltErrorMessage = "cover_alt must be 1500 characters or fewer"

// lumaPinURLErrorMessage is the 400 body for a luma_pin_url that is not a
// Luma event link (#0650).
const lumaPinURLErrorMessage = "luma_pin_url must be a Luma event link, like https://luma.com/abc123"

// normalizeCoverAlt trims cover_alt (blank → nil) and reports false when it
// exceeds maxCoverAltChars runes.
func normalizeCoverAlt(p *string) (*string, bool) {
	if normalizeOptionalCampaignField(p) == nil {
		return nil, true
	}
	v := strings.TrimSpace(*p)
	if utf8.RuneCountInString(v) > maxCoverAltChars {
		return nil, false
	}
	return &v, true
}

// coverImageErrorMessage is the 400 body for a cover_image that fails
// isSafeCoverImage, shared by Create and Patch.
const coverImageErrorMessage = `cover_image must be a site-relative path starting with "/" (an absolute URL to another host is not accepted)`

// isSafeCoverImage validates cover_image AT THE API BOUNDARY (#0138, found
// by #0055's phase-3 review): the admin editor already runs an equivalent
// check client-side (web/src/lib/workshopAdmin.ts's isSafeCoverImage), but
// client-side validation doesn't protect a value that arrives by any other
// path -- a hand-crafted request, a future import route, a bug in the
// editor -- and a garbage cover_image reaches internal/seo's absoluteURL
// unvalidated, which prefixes whatever the column holds into a syntactically
// invalid `image` URL in JSON-LD (#0055) and `og:image` (#0019).
//
// The accepted set mirrors the TypeScript twin exactly, and for the same
// reason: AGENTS.md §9 ("no external CDNs ... self-contained by design") and
// PRD §6.2's own schema comment ("cover_image TEXT, -- path under /assets")
// both say a cover image belongs on THIS site, so an absolute URL to any
// other host -- which loads that host's asset (and leaks a referer) on
// every page view -- is refused outright, not merely restricted to https.
// A single leading "/" is required, and a leading "//" is rejected as
// protocol-relative (same scheme as the page, different host -- exactly as
// off-site as an absolute URL would be); a browser's URL parser treats a
// leading backslash the same as a forward slash for a special (http/https)
// base, so "\evil.host/x" and "/\evil.host/x" both normalize to that same
// "//evil.host/x" form and are caught by normalizing backslashes to
// slashes before the "//" check.
//
// Correction (#0432): the schema comment quoted above is itself wrong, and
// wrong twice over -- the real path is under /media, not /assets, and
// /assets/ is Vite's own embedded build output (see docs/media.md for why
// excluding /assets/ from the Apache proxy would cut the SPA off from its
// own JS and CSS). migrations/000020's cover_image comment is frozen
// (AGENTS.md §1) and cannot be edited to fix it, so the correction is
// recorded here and in docs/media.md; PRD.md §6.2's own copy of the comment
// was not frozen the same way, and #0438 corrected it directly, so the
// quotation above is now history rather than PRD.md's current text.
//
// #0138 bounce, finding 1: a prefix check alone isn't enough. A browser's
// URL parser deletes every ASCII tab, LF and CR from the input before
// parsing it, so e.g. "/\t/evil.host/x.jpg" doesn't start with "//" as
// written but reassembles into exactly that off-site form once the browser
// strips the control character back out. Reject the whole C0 control range
// plus DEL up front -- the same HAS_CONTROL_CHAR rule linkSafety.ts's
// IsSafeLinkHref already uses for link destinations (#0052 pass 2) --
// rather than adding a third, narrower definition of "safe URL" to this
// codebase. \x00, \x0b, \x0c and \x7f don't actually resolve off-site (a
// browser percent-encodes them into the path instead), so rejecting those
// too is defence in depth, not strictly required to close the hole.
func isSafeCoverImage(v string) bool {
	if strings.ContainsFunc(v, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return false
	}
	if !strings.HasPrefix(v, "/") {
		return false
	}
	normalized := strings.ReplaceAll(v, `\`, "/")
	return !strings.HasPrefix(normalized, "//")
}

// signupURLErrorMessage is the 400 body for a signup_url that fails
// IsSafeLinkHref, shared by Create and Patch.
const signupURLErrorMessage = `signup_url must be an http(s) URL, a mailto: link, or a same-site relative path (not a javascript:/data: scheme or a protocol-relative "//host" URL)`

// IsSafeLinkHref validates signup_url AT THE API BOUNDARY (#0152, found by
// #0138's phase-3 review while confirming the cover_image fix): the admin
// editor's own signup_url field check (web/src/lib/workshopAdmin.ts's
// isHttpUrl) is a narrower client-only convenience, but the actual safety
// gate — the one that decides whether a stored signup_url is ever allowed to
// become a rendered `href` — is #0054's hasExternalSignup
// (web/src/lib/workshopDetail.ts), which calls linkSafety.ts's
// IsSafeLinkHref. Nothing on the server enforced that same rule, so a
// javascript: (or control-character-smuggled) signup_url could be STORED by
// any caller that skips the SPA, exactly the shape #0138 closed for
// cover_image. #0152's acceptance criteria are explicit: reuse that rule,
// don't write a third, subtly different one.
//
// This is the Go twin of linkSafety.ts's IsSafeLinkHref, not of
// isSafeCoverImage: a link is a navigation the reader chooses to follow
// (unlike a cover image, which the page loads unasked), so an absolute
// http(s):// URL to ANY host stays allowed — a workshop's signup_url is
// routinely an external ticketing site (Eventbrite, a Google Form) — as does
// mailto:. What's rejected: any other scheme (javascript:, data:,
// vbscript:, ...), a protocol-relative "//host" destination and its
// backslash spellings ("\\host", "/\host", "\/host" — a browser's URL
// parser treats a leading backslash the same as a forward slash for a
// special http/https base), and — per #0138's bounced pass 1 — any
// character in the C0 control range (0x00-0x1f) or DEL (0x7f) ANYWHERE in
// the string, because a browser deletes ASCII tab/LF/CR before resolving a
// URL, so an interior control character can reassemble a dangerous
// destination that a naive prefix/scheme check would miss (e.g.
// "java<TAB>script:alert(1)" doesn't look like it has an unsafe scheme
// until the browser strips the tab back out).
//
// Trim decision (#0152, following up on #0138 pass 2's pipeline-divergence
// note): this function trims internally before testing for emptiness or a
// scheme, exactly mirroring linkSafety.ts's IsSafeLinkHref — so the value
// handed in does not need to be pre-trimmed by the caller, and neither
// Create nor Patch trims it before calling this (the same convention
// isSafeCoverImage already uses: validate the raw normalizeOptionalCampaignField
// result, let the rule itself decide what counts as "effectively blank").
// normalizeOptionalCampaignField's own pre-existing quirk — it tests
// TrimSpace(*v) == "" but returns the UNTRIMMED pointer — means a
// leading/trailing-whitespace signup_url can still be stored once it passes
// this check (e.g. " https://example.com" round-trips with its leading
// space intact). That is unchanged, pre-existing behavior shared by every
// optional campaign-style field (summary, location_name, ...), not
// something new this issue introduces, and generalizing
// normalizeOptionalCampaignField to trim was explicitly left for #0152 to
// decide, not required by it — deferred again here as out of scope; the
// rendering gate (hasExternalSignup) trims before calling IsSafeLinkHref, so
// stray whitespace never affects what's shown.
func IsSafeLinkHref(href string) bool {
	if strings.ContainsFunc(href, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return false
	}
	trimmed := strings.TrimFunc(href, isJSWhitespace)
	if trimmed == "" {
		return false
	}
	if hasURLScheme(trimmed) {
		return hasSafeLinkScheme(trimmed)
	}
	normalized := strings.ReplaceAll(trimmed, `\`, "/")
	return !strings.HasPrefix(normalized, "//")
}

// isJSWhitespace mirrors the EXACT set of codepoints JavaScript's
// String.prototype.trim() strips (ECMA-262's WhiteSpace and LineTerminator
// productions) -- deliberately not unicode.IsSpace/strings.TrimSpace, which
// disagree with it at two points, both confirmed by executing the real Go
// and TypeScript IsSafeLinkHref side by side over a codepoint sweep (#0152
// verification): unicode.IsSpace treats U+0085 (NEL) as whitespace, which
// JS's trim() does not, so "trimSpace(NEL+\"javascript:...\")" strips to a
// bare dangerous scheme and Go would (wrongly) REJECT a value TS accepts;
// and unicode.IsSpace does NOT treat U+FEFF (BOM/ZWNBSP) as whitespace,
// which JS's trim() does, so a leading BOM would (wrongly) hide a
// javascript: scheme from Go's check while TS's trim() strips it and
// correctly rejects. Either divergence would have made this "twin" not
// actually agree with the function it's a twin of, which is exactly what
// #0152's acceptance criteria rule out. Every other codepoint the two
// trim() implementations touch (tab/LF/VT/FF/CR/space/NBSP and the Unicode
// Zs separators U+1680, U+2000-U+200A, U+2028, U+2029, U+202F, U+205F,
// U+3000) already agreed and is unaffected by this switch.
func isJSWhitespace(r rune) bool {
	switch r {
	case 0x0009, 0x000A, 0x000B, 0x000C, 0x000D, 0x0020, 0x00A0, 0xFEFF,
		0x1680,
		0x2000, 0x2001, 0x2002, 0x2003, 0x2004, 0x2005, 0x2006, 0x2007, 0x2008, 0x2009, 0x200A,
		0x2028, 0x2029, 0x202F, 0x205F, 0x3000:
		return true
	default:
		return false
	}
}

// hasURLScheme reports whether s begins with an RFC 3986-shaped scheme
// (a letter, then any run of letters/digits/"+"/"-"/".", then ":") — the Go
// twin of linkSafety.ts's HAS_SCHEME regexp (/^[a-z][a-z0-9+.-]*:/i).
func hasURLScheme(s string) bool {
	if s == "" || !isASCIILetter(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if c == ':' {
			return true
		}
		if !isASCIILetter(c) && !(c >= '0' && c <= '9') && c != '+' && c != '-' && c != '.' {
			return false
		}
	}
	return false
}

func isASCIILetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// hasSafeLinkScheme reports whether s begins with "http:", "https:", or
// "mailto:", case-insensitively — the Go twin of linkSafety.ts's
// SAFE_LINK_SCHEME regexp (/^(https?|mailto):/i). Only called once
// hasURLScheme has already confirmed s has a scheme at all.
func hasSafeLinkScheme(s string) bool {
	lower := strings.ToLower(s)
	return strings.HasPrefix(lower, "http:") ||
		strings.HasPrefix(lower, "https:") ||
		strings.HasPrefix(lower, "mailto:")
}

// capacityErrorMessage is the 400 body for a capacity outside
// isValidCapacity's range, shared by Create and Patch.
const capacityErrorMessage = "capacity must be a whole number between 1 and 2147483647; to remove a capacity limit, send capacity as null (PATCH) or omit it (Create)"

// isValidCapacity reports whether v is a legal `capacity` value (#0155,
// found by #0146's phase-3 review while probing capacity with nonsense
// inputs — negative and zero capacities stored cleanly with a 200, and
// anything above 2^31-1 returned a 500 from a Postgres INT overflow instead
// of a 400).
//
// Range chosen deliberately: 1..2147483647 (INT's max, since
// migrations/000020's `capacity INT` column can hold nothing larger without
// overflowing — the very failure mode this issue closes).
//
// Zero is REJECTED, not treated as "unlimited". NULL already means "no
// capacity limit" (workshopView omits the field entirely when nil,
// `capacity,omitempty`, and nothing in this codebase ever treats a *present*
// zero specially) — a second spelling of the same idea invites exactly the
// kind of confusion this issue is about: two different wire values
// ("capacity was never set" vs "capacity is deliberately zero") that would
// mean the same thing to every reader of the data, with no way to tell them
// apart from the stored column alone. Rejecting 0 with a 400 keeps NULL as
// the single, unambiguous "no limit" representation. Whether 0 is naturally
// meaningless in this domain (nobody runs a workshop with room for nobody)
// reinforces the choice, but the wire-representation argument above is the
// deciding one even if it weren't.
func isValidCapacity(v int) bool {
	return v >= 1 && v <= 2147483647
}

// parseOptionalTime parses an optional RFC 3339 timestamp field. A nil or
// empty raw is treated as "unset" (nil, nil); a non-empty value that fails
// to parse is a 400 *workshopFieldError naming field, mirroring
// AdminCampaignsHandler.Send's scheduled_at parsing. Transport-free since
// #0677, so the admin routes and the v1 operations share it.
func parseOptionalTime(raw *string, field string) (*time.Time, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*raw))
	if err != nil {
		return nil, &workshopFieldError{http.StatusBadRequest, field, field + " must be RFC 3339"}
	}
	return &parsed, nil
}
