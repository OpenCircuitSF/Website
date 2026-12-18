package handlers

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/brennanMKE/OpenCircuitSF/internal/api"
	"github.com/brennanMKE/OpenCircuitSF/internal/apitokens"
	"github.com/brennanMKE/OpenCircuitSF/internal/guideposts"
	"github.com/brennanMKE/OpenCircuitSF/internal/outreach"
)

// standalonePostAPIError is guidePostAPIError for the standalone operations:
// a missing post, or a guide post's id, is 404 standalone post (#0738).
func standalonePostAPIError(err error) error { return postAPIError(err, "standalone post") }

type listStandalonePostsIn struct {
	api.Page
	Status   *string    `json:"status,omitempty" query:"status" jsonschema:"draft, scheduled, queued, posted or failed"`
	Channel  *string    `json:"channel,omitempty" query:"channel" jsonschema:"bluesky, mastodon or discord"`
	Campaign *string    `json:"campaign,omitempty" query:"campaign" jsonschema:"only posts in this campaign"`
	From     *time.Time `json:"from,omitempty" query:"from" jsonschema:"only posts whose time (posted, else scheduled, else created) is at or after this"`
	To       *time.Time `json:"to,omitempty" query:"to" jsonschema:"only posts whose time is before this"`
}

type createStandalonePostsIn struct {
	Channels     []string `json:"channels" jsonschema:"any of bluesky, mastodon, discord; one post is made per channel"`
	Body         string   `json:"body" jsonschema:"post text, hashtags included; put {link} where the link goes (without it the link is added after a blank line)"`
	Link         string   `json:"link,omitempty" jsonschema:"optional full http or https URL the post shares"`
	TrackLink    *bool    `json:"track_link,omitempty" jsonschema:"true (the default when link is set) posts a tracked short link to it; false posts the URL as written"`
	Campaign     string   `json:"campaign,omitempty" jsonschema:"campaign slug (lowercase, digits, single hyphens); blank is posts-YYYY-MM for the current Pacific month"`
	ScheduledFor *string  `json:"scheduled_for,omitempty" jsonschema:"RFC 3339 time, at least a minute and at most a year ahead; schedules every post that is ready"`
	ImagePath    string   `json:"image_path,omitempty" jsonschema:"optional /media/… path from create_media_upload (a JPEG or PNG, ideally under 1 MB); every channel's post carries it except Discord's"`
	ImageAlt     string   `json:"image_alt,omitempty" jsonschema:"the image's description for people who can't see it, up to 1500 characters; required with image_path"`
}

// updateStandalonePostIn is updateGuidePostIn plus a standalone post's
// image (#0780).
type updateStandalonePostIn struct {
	ID           int64   `json:"id" path:"id"`
	Body         *string `json:"body,omitempty" jsonschema:"new text; {link} means the post's own short link"`
	Campaign     *string `json:"campaign,omitempty" jsonschema:"new ShortLinks campaign; only before the post has its short link"`
	ScheduledAt  *string `json:"scheduled_at,omitempty" jsonschema:"RFC 3339 time to schedule the post for"`
	HideFromFeed *bool   `json:"hide_from_feed,omitempty" jsonschema:"true takes the post off the website's Feed on every channel it went out on; false puts it back. Any status. Send it on its own"`
	ImagePath    *string `json:"image_path,omitempty" jsonschema:"a /media/… path from create_media_upload; send image_alt with it"`
	ImageAlt     *string `json:"image_alt,omitempty" jsonschema:"the image's description, up to 1500 characters; required with image_path"`
	ClearImage   bool    `json:"clear_image,omitempty" jsonschema:"true removes the post's image"`
}

func (in updateStandalonePostIn) base() updateGuidePostIn {
	return updateGuidePostIn{ID: in.ID, Body: in.Body, Campaign: in.Campaign, ScheduledAt: in.ScheduledAt, HideFromFeed: in.HideFromFeed}
}

// standaloneImageChange builds update_standalone_post's image step: nil when the
// request changes no image (#0780).
func (h *AdminGuidePostsHandler) standaloneImageChange(in updateStandalonePostIn) (*imageChange, error) {
	switch {
	case in.ClearImage && (in.ImagePath != nil || in.ImageAlt != nil):
		return nil, api.Validation(map[string]string{"clear_image": "send clear_image without image_path and image_alt"})
	case in.ClearImage:
		return &imageChange{}, nil
	case in.ImagePath == nil && in.ImageAlt != nil:
		return nil, api.Validation(map[string]string{"image_path": "send image_path with image_alt"})
	case in.ImagePath == nil:
		return nil, nil
	}
	img, err := h.checkImage(*in.ImagePath, derefOrEmpty(in.ImageAlt))
	if err != nil {
		return nil, postAPIError(err, "standalone post")
	}
	return &imageChange{image: img}, nil
}

// standalonePostOps are the seven /api/v1/standalone-posts operations
// (#0738). They share guide posts' scopes and the admin handler's
// transport-free methods; every id-based one refuses a guide post.
func standalonePostOps(h *AdminGuidePostsHandler) []api.Operation {
	return []api.Operation{
		api.Define(api.Operation{
			Name: "list_standalone_posts", Method: http.MethodGet, Path: "/api/v1/standalone-posts",
			Scope:       apitokens.ScopeGuidePostsRead,
			Summary:     "List standalone posts (not about an event or a guide), newest first, filtered by status, channel, campaign or time.",
			Description: "Times have a Pacific offset. Results are in get_post_performance with kind standalone. on_feed and feed_url say whether a sent post shows on the website's Feed.",
		}, func(ctx context.Context, in listStandalonePostsIn) (api.List[guidePostV1], error) {
			return h.listStandalonePostsV1(ctx, in)
		}),
		api.Define(api.Operation{
			Name: "create_standalone_posts", Method: http.MethodPost, Path: "/api/v1/standalone-posts",
			Scope:            apitokens.ScopeGuidePostsWrite,
			Summary:          "Create one standalone draft per channel, with free text, an optional link (tracked short link or as written) and an optional image, and optionally schedule them all.",
			Description:      "Every field is checked first, including each channel's length limit with the link and hashtags counted, and a problem creates nothing. After that, one channel failing (a short link or schedule step) does not undo the other; see each result.",
			Idempotency:      true,
			Status:           http.StatusCreated,
			MayBeUnavailable: true,
			PublicEffect:     "with scheduled_for, the posts go out publicly on Bluesky, Mastodon or Discord at that time" + feedEffect,
		}, func(ctx context.Context, in createStandalonePostsIn) (createGuidePostsOut, error) {
			return h.createStandalonePostsV1(ctx, "create_standalone_posts", in)
		}),
		api.Define(api.Operation{
			Name: "update_standalone_post", Method: http.MethodPatch, Path: "/api/v1/standalone-posts/{id}",
			Scope:            apitokens.ScopeGuidePostsWrite,
			Summary:          "Change a draft or scheduled standalone post's body, campaign, image or schedule, or hide a standalone post from the website's Feed.",
			Description:      "Steps run in the order campaign, body, image, schedule. hide_from_feed goes on its own and works on a posted post too.",
			MayBeUnavailable: true,
			PublicEffect:     "a scheduled_at here makes the post go out publicly at that time" + feedEffect + "; hide_from_feed changes the website's Feed right away",
		}, func(ctx context.Context, in updateStandalonePostIn) (guideposts.Post, error) {
			change, err := h.standaloneImageChange(in)
			if err != nil {
				return guideposts.Post{}, err
			}
			p, err := h.updateGuidePostV1(ctx, guideposts.KindStandalone, in.base(), change)
			return postInPacific(p), err
		}),
		api.Define(api.Operation{
			Name: "schedule_standalone_post", Method: http.MethodPost, Path: "/api/v1/standalone-posts/{id}/schedule",
			Scope:            apitokens.ScopeGuidePostsWrite,
			Summary:          "Schedule a standalone post to go out at a time; a tracked draft gets its short link first.",
			MayBeUnavailable: true,
			PublicEffect:     "posts publicly to Bluesky, Mastodon or Discord at scheduled_at" + feedEffect,
		}, func(ctx context.Context, in scheduleGuidePostIn) (guideposts.Post, error) {
			at, reason := parseScheduleAt(in.ScheduledAt, h.now())
			if reason != "" {
				return guideposts.Post{}, api.Validation(map[string]string{"scheduled_at": reason})
			}
			if err := h.requireKind(ctx, in.ID, guideposts.KindStandalone); err != nil {
				return guideposts.Post{}, standalonePostAPIError(err)
			}
			p, err := h.schedule(ctx, "", nil, in.ID, at)
			return postInPacific(p), standalonePostAPIError(err)
		}),
		api.Define(api.Operation{
			Name: "unschedule_standalone_post", Method: http.MethodPost, Path: "/api/v1/standalone-posts/{id}/unschedule",
			Scope:   apitokens.ScopeGuidePostsWrite,
			Summary: "Return a scheduled standalone post to draft.",
		}, func(ctx context.Context, in guidePostIDIn) (guideposts.Post, error) {
			if err := h.requireKind(ctx, in.ID, guideposts.KindStandalone); err != nil {
				return guideposts.Post{}, standalonePostAPIError(err)
			}
			p, err := h.unschedule(ctx, "", nil, in.ID)
			return postInPacific(p), standalonePostAPIError(err)
		}),
		api.Define(api.Operation{
			Name: "send_standalone_post", Method: http.MethodPost, Path: "/api/v1/standalone-posts/{id}/send",
			Scope:            apitokens.ScopeGuidePostsWrite,
			Summary:          "Send a standalone post now, or retry a failed one; the publisher posts it shortly.",
			Status:           http.StatusAccepted,
			MayBeUnavailable: true,
			PublicEffect:     "posts publicly to Bluesky, Mastodon or Discord right away" + feedEffect,
		}, func(ctx context.Context, in guidePostIDIn) (guideposts.Post, error) {
			if err := h.requireKind(ctx, in.ID, guideposts.KindStandalone); err != nil {
				return guideposts.Post{}, standalonePostAPIError(err)
			}
			p, err := h.queueNow(ctx, "", nil, in.ID)
			return postInPacific(p), standalonePostAPIError(err)
		}),
		api.Define(api.Operation{
			Name: "delete_standalone_post", Method: http.MethodDelete, Path: "/api/v1/standalone-posts/{id}",
			Scope:       apitokens.ScopeGuidePostsWrite,
			Summary:     "Delete a draft standalone post.",
			Description: "Only drafts; unschedule a scheduled post first. Its short link, if any, stays in ShortLinks.",
			Destructive: true,
		}, func(ctx context.Context, in guidePostIDIn) (deletedV1, error) {
			if err := h.requireKind(ctx, in.ID, guideposts.KindStandalone); err != nil {
				return deletedV1{}, standalonePostAPIError(err)
			}
			if err := h.deletePost(ctx, "", nil, in.ID, true); err != nil {
				return deletedV1{}, standalonePostAPIError(err)
			}
			return deletedV1{ID: in.ID, Deleted: true}, nil
		}),
	}
}

func (h *AdminGuidePostsHandler) listStandalonePostsV1(ctx context.Context, in listStandalonePostsIn) (api.List[guidePostV1], error) {
	bad := map[string]string{}
	if in.Status != nil && !slices.Contains(guidePostStatuses, *in.Status) {
		bad["status"] = "must be one of " + strings.Join(guidePostStatuses, ", ")
	}
	if in.Channel != nil && !slices.Contains(outreach.AutomaticChannelNames(), *in.Channel) {
		bad["channel"] = "must be one of " + strings.Join(outreach.AutomaticChannelNames(), ", ")
	}
	if in.From != nil && in.To != nil && !in.From.Before(*in.To) {
		bad["to"] = "must be after from"
	}
	if len(bad) > 0 {
		return api.List[guidePostV1]{}, api.Validation(bad)
	}
	all, err := h.store.List(ctx)
	if err != nil {
		return api.List[guidePostV1]{}, err
	}
	var items []guideposts.Post
	for _, p := range all {
		switch {
		case p.Kind != guideposts.KindStandalone,
			in.Status != nil && p.Status != *in.Status,
			in.Channel != nil && p.Channel != *in.Channel,
			in.Campaign != nil && p.CampaignSlug != *in.Campaign,
			in.From != nil && guidePostTime(p).Before(*in.From),
			in.To != nil && !guidePostTime(p).Before(*in.To):
			continue
		}
		items = append(items, postInPacific(p))
	}
	slices.SortFunc(items, func(a, b guideposts.Post) int {
		switch {
		case a.ID > b.ID:
			return -1
		case a.ID < b.ID:
			return 1
		}
		return 0
	})
	rows, err := h.withFeed(ctx, items)
	if err != nil {
		return api.List[guidePostV1]{}, err
	}
	return paginate(rows, in.Page,
		func(p guidePostV1) guidePostCursor { return guidePostCursor{ID: p.ID} },
		func(p guidePostV1, c guidePostCursor) bool { return p.ID < c.ID })
}

// createStandalonePostsV1 validates every field, then makes one standalone
// draft per channel in request order and schedules each that is ready (a
// tracked post needs its short link; an untracked or link-less one is always
// ready). Like createGuidePostsV1, a failure after validation affects only
// its own channel.
func (h *AdminGuidePostsHandler) createStandalonePostsV1(ctx context.Context, opName string, in createStandalonePostsIn) (createGuidePostsOut, error) {
	bad := map[string]string{}
	link := strings.TrimSpace(in.Link)
	tracked := link != ""
	if in.TrackLink != nil {
		if *in.TrackLink && link == "" {
			bad["track_link"] = "needs a link"
		}
		tracked = tracked && *in.TrackLink
	}
	if link != "" {
		if _, err := guideposts.NormalizeLinkURL(link); err != nil {
			bad["link"] = err.Error()
		}
	}
	var channels []string
	switch {
	case len(in.Channels) == 0:
		bad["channels"] = "must list any of bluesky, mastodon, discord"
	default:
		seen := map[string]bool{}
		for i, c := range in.Channels {
			key := "channels." + strconv.Itoa(i)
			switch {
			case !slices.Contains(outreach.AutomaticChannelNames(), c):
				bad[key] = fmt.Sprintf("%q is not a channel; use bluesky, mastodon or discord", c)
			case seen[c]:
				bad[key] = c + " is listed twice"
			default:
				seen[c] = true
				channels = append(channels, c)
			}
		}
	}
	body, berr := "", error(nil)
	if bad["link"] == "" {
		if body, berr = guideposts.StandaloneBody(in.Body, link, tracked); berr != nil {
			_, _, msg := guidePostErrInfo(berr)
			bad["body"] = msg
		}
	}
	for _, c := range channels {
		ch, _ := outreach.ChannelByName(c)
		if !h.configured(c) {
			bad["channels."+c] = ch.Label + " is not connected"
		}
		if body != "" && berr == nil {
			if err := guideposts.ValidateStandalone(ch, body, tracked); err != nil {
				bad["body."+c] = err.Error()
			}
		}
	}
	if strings.TrimSpace(in.Campaign) != "" {
		if _, err := guideposts.NormalizeCampaignSlug(in.Campaign); err != nil {
			_, _, msg := guidePostErrInfo(err)
			bad["campaign"] = msg
		}
	}
	var at time.Time
	if in.ScheduledFor != nil {
		var reason string
		if at, reason = parseScheduleAt(*in.ScheduledFor, h.now()); reason != "" {
			bad["scheduled_for"] = reason
		}
	}
	var img *guideposts.Image
	if strings.TrimSpace(in.ImagePath) != "" || strings.TrimSpace(in.ImageAlt) != "" {
		var err error
		if img, err = h.checkImage(in.ImagePath, in.ImageAlt); err != nil {
			_, field, msg := guidePostErrInfo(err)
			bad[field] = msg
		}
	}
	if len(bad) > 0 {
		return createGuidePostsOut{}, api.Validation(bad)
	}

	out := createGuidePostsOut{Results: []channelResultV1{}}
	var firstErr error
	created := 0
	group := guideposts.NewPostGroup() // one feed item across the channels (#0744)
	for _, c := range channels {
		res := channelResultV1{Channel: c}
		resp, err := h.createStandaloneDraft(ctx, "", nil, group, c, in.Body, link, tracked, in.Campaign, img)
		if err != nil {
			mapped := standalonePostAPIError(err)
			if firstErr == nil {
				firstErr = mapped
			}
			d := api.AsError(opName, mapped).Body().Error
			res.Error = &d
			out.Results = append(out.Results, res)
			continue
		}
		created++
		p := postInPacific(resp.Post)
		res.Post, res.LinkError = &p, resp.LinkError
		if in.ScheduledFor != nil {
			if resp.Post.Tracked && resp.Post.ShortURL == nil {
				msg := "the post has no short link yet"
				res.ScheduleError = &msg
			} else if sp, err := h.schedule(ctx, "", nil, p.ID, at); err != nil {
				msg := api.AsError(opName, standalonePostAPIError(err)).Message
				res.ScheduleError = &msg
			} else {
				sp = postInPacific(sp)
				res.Post = &sp
			}
		}
		out.Results = append(out.Results, res)
	}
	if created == 0 && firstErr != nil {
		return createGuidePostsOut{}, firstErr
	}
	return out, nil
}
