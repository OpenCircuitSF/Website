package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/brennanMKE/OpenCircuitSF/internal/luma"
	"github.com/brennanMKE/OpenCircuitSF/internal/workshops"
)

// lumaFeed is the read of the Luma calendar feed the Luma route needs.
type lumaFeed interface {
	Feed(ctx context.Context) luma.Snapshot
}

// SetLuma wires the Luma calendar check (#0648); without it the route
// answers status "off".
func (h *AdminOutreachHandler) SetLuma(f lumaFeed) { h.luma = f }

type outreachLumaEventView struct {
	WorkshopID int64       `json:"workshop_id"`
	State      string      `json:"state"`
	LumaURL    *string     `json:"luma_url"`
	LumaTitle  *string     `json:"luma_title"`
	Diffs      []luma.Diff `json:"diffs"`
	Pinned     bool        `json:"pinned"`
}

type outreachLumaLeftoverView struct {
	Title    string  `json:"title"`
	StartsAt string  `json:"starts_at"`
	LumaURL  *string `json:"luma_url"`
	// SiteDraftID is the site draft this Luma event matches (#0650), or nil.
	SiteDraftID *int64 `json:"site_draft_id"`
}

type outreachLumaView struct {
	Status     luma.Status                `json:"status"`
	ReadAt     *string                    `json:"read_at"`
	LastGoodAt *string                    `json:"last_good_at"`
	Events     []outreachLumaEventView    `json:"events"`
	Leftovers  []outreachLumaLeftoverView `json:"leftovers"`
}

func rfc3339OrNil(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

func strOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// lumaWorkshopFor is the part of a dated event luma.Compare reads. The
// outreach Luma route and the #0678 coverage report both build their lists
// with it, so the two compare the same fields.
func lumaWorkshopFor(wk workshops.Workshop) luma.Workshop {
	lw := luma.Workshop{ID: wk.ID, Title: wk.Title, Start: *wk.StartsAt, End: wk.EndsAt}
	if wk.LocationAddress != nil {
		lw.Address = *wk.LocationAddress
	}
	if wk.LumaPinURL != nil {
		lw.Pin = *wk.LumaPinURL
	}
	return lw
}

// Luma handles GET /admin/outreach-luma (#0648): each upcoming published
// event's state against the Luma calendar's public feed (on Luma, differs,
// not on Luma), the fields that differ, and the Luma events that match no
// event. A pinned Luma link (#0650) pairs an event before any matching by
// date and title, and an unmatched Luma event that matches an upcoming site
// draft carries that draft's id. The server reads the feed, cached by luma.Checker; the browser never
// calls Luma. It is a route of its own, apart from Timeline, because Timeline
// makes no network call and must stay fast when Luma is slow or down.
func (h *AdminOutreachHandler) Luma(w http.ResponseWriter, r *http.Request) {
	view, err := h.lumaReport(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// lumaReport is Luma without the transport (#0698).
func (h *AdminOutreachHandler) lumaReport(ctx context.Context) (outreachLumaView, error) {
	view := outreachLumaView{Status: luma.StatusOff, Events: []outreachLumaEventView{}, Leftovers: []outreachLumaLeftoverView{}}
	if h.luma == nil {
		return view, nil
	}
	snap := h.luma.Feed(ctx)
	view.Status, view.LastGoodAt = snap.Status, rfc3339OrNil(snap.LastGoodAt)
	if snap.Status != luma.StatusOK {
		return view, nil
	}
	view.ReadAt = rfc3339OrNil(snap.ReadAt)
	now := h.now()
	upcoming, _, err := h.ws.ListVisible(ctx, now)
	if err != nil {
		return outreachLumaView{}, err
	}
	var list []luma.Workshop
	for _, wk := range upcoming {
		if wk.Status != workshops.StatusPublished || wk.StartsAt == nil {
			continue
		}
		list = append(list, lumaWorkshopFor(wk))
	}
	results, left := luma.Compare(list, snap.Events, now)
	for _, res := range results {
		ev := outreachLumaEventView{WorkshopID: res.WorkshopID, State: res.State, Diffs: res.Diffs}
		if res.Event != nil {
			ev.LumaURL, ev.LumaTitle = strOrNil(res.Event.URL), strOrNil(res.Event.Summary)
		}
		ev.Pinned = res.Pinned
		view.Events = append(view.Events, ev)
	}
	all, err := h.ws.List(ctx)
	if err != nil {
		return outreachLumaView{}, err
	}
	var drafts []luma.Workshop
	for _, wk := range all {
		if wk.Status == workshops.StatusDraft && wk.StartsAt != nil && !wk.StartsAt.Before(now) {
			drafts = append(drafts, lumaWorkshopFor(wk))
		}
	}
	for _, l := range luma.MatchDrafts(left, drafts) {
		lv := outreachLumaLeftoverView{Title: l.Summary, StartsAt: l.Start.UTC().Format(time.RFC3339), LumaURL: strOrNil(l.URL)}
		if l.DraftID != 0 {
			id := l.DraftID
			lv.SiteDraftID = &id
		}
		view.Leftovers = append(view.Leftovers, lv)
	}
	return view, nil
}
