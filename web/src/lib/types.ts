// TypeScript interfaces mirroring the Go backend's JSON shapes. Field names are
// snake_case to match the API exactly (see internal/handlers/*.go). These are the
// shared contract the views build on.

/** GET /api/me — the current user profile used to gate the admin view. */
export interface User {
  id: number;
  email: string;
  is_admin: boolean;
}

/**
 * A registered passkey (GET /account/credentials item). Matches
 * internal/handlers/credentials.go `credentialView`.
 */
export interface Credential {
  id: number;
  device_name: string;
  aaguid: string;
  device_hint: string;
  sign_count: number;
  created_at: string;
  last_used_at: string | null;
}

/**
 * One audit-log row (GET /admin/audit item). Matches
 * internal/handlers/audit.go `auditRecordView`.
 */
export interface AuditEntry {
  id: number;
  actor_id: number | null;
  user_id: number | null;
  action: string;
  target_type: string | null;
  target_id: number | null;
  metadata: unknown;
  ip_address: string | null;
  created_at: string;
}

/** An admin-visible user account (GET /admin/users item). */
export interface AdminUser {
  id: number;
  email: string;
  is_admin: boolean;
  active: boolean;
  created_at: string;
  last_login_at?: string;
}

/** A runtime server setting (GET /admin/settings item). */
export interface Setting {
  key: string;
  value: string;
  updated_at?: string;
}

/**
 * A workshop interest-taxonomy row (GET /admin/interests item). Matches
 * internal/handlers/interests.go `interestView`. subscriber_count is the
 * number the admin screen exists to show: how many subscribers currently
 * have this interest selected, whether or not the interest is still active
 * (a subscriber's history with a deactivated interest still counts). slug is
 * immutable once created — the PATCH endpoint rejects a body carrying it.
 */
export interface Interest {
  id: number;
  slug: string;
  name: string;
  description?: string;
  sort_order: number;
  active: boolean;
  subscriber_count: number;
  created_at: string;
}

/**
 * A CRT-session command row (GET /admin/crt-commands item, #0393). Matches
 * internal/handlers/crt_commands.go `crtCommandView`. `output` is the raw
 * newline-separated string, not split into lines -- the admin editor is a
 * plain `<textarea>` bound directly to it. `source` is one of 'static' |
 * 'workshops' | 'list_stats' | 'interests' (internal/crt.Source*); for
 * anything but 'static', `output` is the fallback the home CRT falls back
 * to when the live fetch fails, not decoration (#0274's rule).
 */
export interface CrtCommand {
  id: number;
  slug: string;
  command: string;
  output: string;
  source: string;
  sort_order: number;
  active: boolean;
  created_at: string;
  updated_at?: string;
}

/** A subscriber's selected interest, as embedded in a Subscriber detail (GET /admin/subscribers/{id} item). */
export interface SubscriberInterestRef {
  id: number;
  slug: string;
  name: string;
}

/**
 * A mailing-list subscriber (GET /admin/subscribers[/{id}] item). Matches
 * internal/handlers/admin_subscribers.go `subscriberView` (#0032) — the field
 * set is deliberately limited to what #0075's published privacy policy
 * discloses subscribers their data includes, plus the status/unsubscribe
 * record the same policy already describes. `interests` is only populated by
 * the detail endpoint (GET .../{id}); the list endpoint omits it to avoid an
 * N+1 query per row. `email_events` is always present but empty until #0038
 * (SES bounce/complaint ingestion) lands.
 *
 * `soft_bounce_count`/`soft_bounce_threshold`/`soft_bounce_window_days`
 * (#0039, widened by #0109) are likewise populated by the detail endpoint
 * only: the count of Transient- and Undetermined-bounce `email_events` rows
 * within the currently configured window, excluding the sender-fault
 * Transient subtypes (MessageTooLarge, ContentRejected, AttachmentRejected),
 * plus the threshold/window themselves so the screen can render "N of
 * THRESHOLD in the last WINDOW days" rather than a bare number. All three
 * are present together or absent together.
 */
export interface Subscriber {
  id: number;
  email: string;
  status: string; // pending | active | unsubscribed | bounced | complained
  signup_ip?: string;
  signup_user_agent?: string;
  utm_source?: string;
  utm_medium?: string;
  utm_campaign?: string;
  created_at: string; // signup timestamp
  confirmed_at?: string;
  unsubscribed_at?: string;
  unsubscribe_source?: string;
  interests?: SubscriberInterestRef[];
  email_events: unknown[];
  soft_bounce_count?: number;
  soft_bounce_threshold?: number;
  soft_bounce_window_days?: number;
  /** The address's activity log (#0126, PRD §6.11), newest first, populated by the detail endpoint only. */
  events?: SubscriberEvent[];
  /**
   * Provenance (#0125, PRD §6.10) — always populated, list as well as
   * detail. `source` defaults to "signup_form" for a website signup.
   * `import_id`, when present, is the originating subscriber_imports batch
   * an admin can act on via POST /admin/imports/{id}/revoke.
   */
  source: string; // signup_form | import | admin_manual | api
  source_detail?: string;
  consent_basis?: string; // double_opt_in | imported_prior_consent | admin_attested
  import_id?: number;
  /** #0129's "one invitation per address, ever" marker; always absent until that issue lands a producer. */
  invited_at?: string;
}

/**
 * One subscriber_events row (#0126) — a single meaningful thing that
 * happened to an address (signup, confirmation, interest change,
 * unsubscribe, bounce, suppression, admin edit, erasure, ...). `detail` is
 * an opaque, action-specific JSON object rendered generically (or omitted)
 * rather than parsed per-action, since the closed action set already lives
 * server-side (internal/subscribers.Action) and the drawer's job is to show
 * a timeline, not re-implement that vocabulary.
 *
 * `import_id` (#0316) is this EVENT's own batch link — present on
 * `imported`/`invite_sent`/`invite_accepted`/`invite_expired`/
 * `import_revoked` rows — and is distinct from `Subscriber.import_id`
 * (top-level), which #0129 clears once the subscriber's CURRENT
 * subscription no longer derives from that batch. This field is what keeps
 * the batch reachable on the detail screen after that clear; it is history,
 * not a durable subscriber-level fact, so nothing should treat
 * `Subscriber.import_id` as equivalent to it.
 */
export interface SubscriberEvent {
  action: string;
  created_at: string;
  campaign_id?: number;
  import_id?: number;
  detail?: unknown;
}

/** The {pending, active, unsubscribed, bounced, complained} header block atop the subscribers list. */
export interface SubscriberStatusCounts {
  pending: number;
  active: number;
  unsubscribed: number;
  bounced: number;
  complained: number;
}

/** Envelope returned by GET /admin/subscribers. */
export interface SubscribersPage {
  subscribers: Subscriber[];
  total: number;
  page: number;
  per_page: number;
  counts: SubscriberStatusCounts;
}

/**
 * One row of GET /admin/subscribers/pending (#0128) — an unconfirmed
 * signup, with the operator-facing "why didn't they confirm?" figures
 * #0126's durable queue makes possible. Matches
 * internal/handlers/admin_pending.go's pendingSubscriberRow. `expired` and
 * `age_seconds` are computed server-side at response time (not left to the
 * client to derive from raw timestamps), so a slow-loading tab and a fast
 * one agree on whether a row reads as expired.
 */
export interface PendingSubscriber {
  id: number;
  email: string;
  confirm_sent_at: string | null;
  confirm_expires_at: string | null;
  age_seconds: number;
  expired: boolean;
  signup_ip?: string;
  utm_source?: string;
  utm_medium?: string;
  utm_campaign?: string;
  /** #0129: true for a still-pending row an import invited (rather than a website signup awaiting confirmation). */
  invited: boolean;
  /**
   * #0312: true exactly when `invited` and the row has not already used its
   * one admin re-send (`invited && invite_resent_at == null`). `invited`
   * stays true forever on an invited row; this flips to false the moment
   * the one-ever re-send is spent — use this, not `invited` alone, to
   * decide whether to render an enabled "Resend invitation" action.
   */
  invite_resend_available: boolean;
  /**
   * #0312: set once an admin has used the one invitation re-send this
   * address will ever get (the bounded, user-approved PRD §6.10.1
   * deviation — see internal/subscribers/pending.go's AdminResendInvitation
   * doc comment). Absent/undefined until then.
   */
  invite_resent_at?: string;
  /** The latest outbound_queue row's status for this address's confirmation (or, for an invited row, invitation) mail: "queued" | "sending" | "sent" | "abandoned" | "skipped" | "none" (no row exists) | "unknown" (server has no outbound_queue backing, STORAGE=json). */
  queue_state: string;
}

/** Envelope returned by GET /admin/subscribers/pending. */
export interface PendingListResponse {
  pending: PendingSubscriber[];
}

/** POST /admin/subscribers/{id}/resend-confirmation success body (#0128). Matches internal/handlers/admin_pending.go's resendConfirmationResponse. */
export interface ResendConfirmationResponse {
  id: number;
  confirm_sent_at: string;
  confirm_expires_at: string;
}

/** POST /admin/subscribers/{id}/resend-invitation success body (#0312). Matches internal/handlers/admin_pending.go's resendInvitationResponse. */
export interface ResendInvitationResponse {
  id: number;
  confirm_sent_at: string;
  confirm_expires_at: string;
  invite_resent_at: string;
}

/**
 * One row of the suppression list (GET /admin/suppressions item). Matches
 * internal/handlers/admin_suppressions.go `suppressionView` (#0100).
 * `subscriber_status` is null when no subscribers row exists for this
 * address (an orphan — hard deletion, #0060, or a suppression added before
 * any signup) — the field the two-layer picture ("blocked at the
 * suppression list, the subscriber row, or both?") is built on, and what
 * lets the client pre-disable a `complaint` removal before the server
 * 409s.
 */
export interface Suppression {
  email: string;
  reason: string; // hard_bounce | complaint | manual | repeated_soft_bounce
  note?: string;
  created_at: string;
  subscriber_status: string | null;
}

// ── Admin deliverability screen (#0124, PRD §6.9) ────────────────────────────

/**
 * One row of GET /admin/deliverability — an address with bounce activity,
 * sorted by streak then recency by the server. Matches
 * internal/handlers/admin_deliverability.go `deliverabilityListItemView`.
 */
export interface DeliverabilityListItem {
  subscriber_id: number;
  email: string;
  status: string; // pending | active | unsubscribed | bounced | complained
  soft_bounce_streak: number;
  last_bounce_at?: string;
  last_delivery_at?: string;
  suppressed: boolean;
  suppression_reasons: string[];
}

/** One email_events row on the per-address history, as returned by GET /admin/deliverability/{email}. */
export interface DeliverabilityEvent {
  event_type: string; // Bounce | Complaint | Delivery | Reject | RenderingFailure | DeliveryDelay | Send | ...
  bounce_type?: string; // Permanent | Transient | Undetermined
  bounce_subtype?: string;
  diagnostic_code?: string;
  campaign_id?: number;
  timestamp: string;
}

/** GET /admin/deliverability/{email}'s body. Matches `deliverabilityDetailResponse`. */
export interface DeliverabilityDetail {
  email: string;
  subscriber_id?: number;
  status?: string;
  soft_bounce_streak?: number;
  last_bounce_at?: string;
  last_delivery_at?: string;
  events: DeliverabilityEvent[];
}

// ── Public mailing-list journey (#0029-#0031) ────────────────────────────────

/**
 * One interest as shown to an anonymous visitor (GET /api/interests item, and
 * the active_interests list embedded in the confirm/preferences responses
 * below). Matches internal/handlers/public_interests.go's publicInterestView
 * -- deliberately narrower than Interest above: no id, active, or
 * subscriber_count, which are admin-only fields from GET /admin/interests.
 */
export interface PublicInterest {
  slug: string;
  name: string;
  description?: string;
  sort_order: number;
}

/** POST /api/subscribe/confirm success body (#0030). manage_token lets the SPA
 * show the preference center inline, already authenticated, without a second
 * confirmation email; email is unmasked here (unlike GET /api/preferences)
 * because reaching this response already proved fresh control of the
 * mailbox. Matches internal/handlers/confirm.go's confirmResponse. */
export interface ConfirmResponse {
  message: string;
  manage_token: string;
  email: string;
  interests: string[];
  active_interests: PublicInterest[];
}

// ── Admin: campaign compose (#0041/#0044/#0045/#0046/#0047) ─────────────────

/**
 * One email campaign (GET/POST/PATCH /admin/campaigns[/{id}] item). Matches
 * internal/handlers/admin_campaigns.go `campaignView`. `scheduled_at`,
 * `started_at`, `completed_at`, and `test_sent_at` are all `json:",omitempty"`
 * on the Go side, so a NULL column is an ABSENT key in the response, never a
 * present key holding `null` — see lib/campaigns.ts's
 * `wasDemotedAfterScheduling` for why this distinction is load-bearing
 * (#0041's carried-in review finding, amended by #0046's third review once
 * `test_sent_at` itself shipped).
 */
export interface Campaign {
  id: number;
  name: string;
  subject: string;
  preheader?: string;
  body_md: string;
  status: string; // draft | scheduled | sending | paused_delivery_health | sent | canceled | failed
  audience_mode: string; // all | any_of | all_of | none_selected
  workshop_id?: number;
  interest_ids: number[];
  scheduled_at?: string;
  started_at?: string;
  completed_at?: string;
  test_sent_at?: string;
  created_by?: number;
  created_at: string;
  updated_at: string;
  /**
   * The campaign's permanent archive slug (#0123, PRD §6.8) -- minted at
   * draft time (never blank, unlike every field above), so the compose UI
   * can show the full future `/archive/{slug}` URL before the campaign is
   * ever sent. See lib/campaigns.ts's `archiveURL` for how CampaignEditor
   * builds the displayed URL from this field.
   */
  slug: string;
  /** email_campaigns.archive_status: pending (not sent yet) | published | withheld. */
  archive_status: string;
  archived_at?: string;
}

/**
 * One unmet pre-send requirement, as returned both by GET
 * .../campaigns/{id}/preflight's `unmet` array and by the `{"unmet":[...]}`
 * 409 body POST .../send answers when its advisory check fails. Matches
 * internal/handlers/admin_campaigns.go `campaignPreflightFailure`. `message`
 * is rendered verbatim by lib/preflight.ts's renderer — see that module's
 * doc comment for why there is no client-side code→message table.
 */
export interface UnmetRequirement {
  code: string;
  message: string;
}

/**
 * GET /admin/campaigns/{id}/preflight response. Matches
 * internal/handlers/admin_campaign_preflight.go `campaignPreflightResponse`.
 * `summary` is the server's read of the STORED row — what
 * CampaignSendDialog.svelte confirms against, never the editor's unsaved
 * buffer.
 */
export interface PreflightResponse {
  ok: boolean;
  unmet: UnmetRequirement[];
  summary: {
    subject: string;
    from: string;
    recipients: number;
  };
}

/**
 * GET /admin/campaigns/{id}/audience response. Matches
 * internal/handlers/admin_campaign_audience.go `campaignAudienceView`.
 * `sample` is capped at 20 server-side (campaignAudienceSampleLimit) — never
 * client-controlled; lib/audience.ts's `sampleCaption` derives its wording
 * from `sample.length`, not a repeated literal 20.
 */
export interface AudiencePreviewResponse {
  mode: string;
  interest_ids: number[];
  count: number;
  sample: string[];
  warnings: string[];
}

/**
 * POST /admin/campaigns/{id}/preview and POST /admin/campaigns/{id}/test both
 * respond with this shape once a send/render succeeds (Test returns the
 * updated Campaign instead — see api.ts's testSendCampaign). Matches
 * internal/handlers/admin_campaign_preview.go `campaignPreviewResponse`.
 */
export interface CampaignPreviewResponse {
  subject: string;
  html: string;
  text: string;
}

/**
 * GET /admin/campaigns/{id}/stats response (#0049, PRD §11). Matches
 * internal/handlers/admin_campaign_stats.go `campaignStatsResponse`.
 *
 * `counts` is the raw email_sends.status breakdown, all seven response
 * fields present including `bounced`/`complained` — but migration 000017
 * (as amended by #0131, widened by 000018 to add `sending`) no longer
 * admits either value into the column, so those two always read zero.
 * `reconciled` is the SEPARATE, actually-meaningful bounce/complaint count,
 * joined server-side from email_events by ses_message_id — see
 * internal/mailing/campaign_stats.go's package doc comment for why
 * `counts.bounced`/`counts.complained` read zero (nothing in this codebase
 * ever writes those two email_sends.status values, and the CHECK now
 * forbids it outright) and lib/campaignStats.ts's `buildStatBuckets` for
 * why the presentation layer substitutes `reconciled` in their place.
 */
export interface CampaignStatsResponse {
  campaign_id: number;
  status: string;
  counts: {
    queued: number;
    sending: number;
    sent: number;
    failed: number;
    bounced: number;
    complained: number;
    skipped: number;
  };
  reconciled: {
    bounced: number;
    complained: number;
  };
  failed_sends: CampaignFailedSend[];
}

/** One failed email_sends row, as listed by CampaignStatsResponse.failed_sends. */
export interface CampaignFailedSend {
  id: number;
  email: string;
  error?: string;
  attempts: number;
}

// ── Public workshops (#0051/#0053/#0054) ─────────────────────────────────────

/** One row of GET /admin/event-types (#0613), matching eventTypeView. */
export interface EventType {
  id: number;
  slug: string;
  name: string;
  enabled: boolean;
  is_default: boolean;
  sort_order: number;
  workshop_count: number;
  created_at: string;
}

/** One row of GET /admin/venues (#0617), matching venueView. */
export interface Venue {
  id: number;
  name: string;
  address: string | null;
  note: string | null;
  enabled: boolean;
  is_default: boolean;
  sort_order: number;
  workshop_count: number;
  created_at: string;
  updated_at: string;
}

/** How a listing names its type on the wire (#0613). */
export interface EventTypeRef {
  slug: string;
  name: string;
  sort_order: number;
}

/**
 * One workshop as shown to an anonymous visitor (GET /api/workshops and GET
 * /api/workshops/{slug} item). Matches
 * internal/handlers/public_workshops.go's publicWorkshopView -- deliberately
 * narrower than an admin workshop view: no numeric id, the public wire
 * contract identifies a workshop by slug (same convention PublicInterest
 * follows for interests). `status` is included even though the index
 * (GET /api/workshops) only ever contains 'published' rows -- the detail
 * route also serves 'canceled', and this type is shared by both callers.
 */
export interface PublicWorkshop {
  event_type: EventTypeRef;
  slug: string;
  title: string;
  summary?: string;
  body_md?: string;
  /**
   * body_md rendered server-side through goldmark (#0136 --
   * internal/handlers/admin_workshop_preview.go's renderWorkshopBodyHTML,
   * the same function POST /admin/workshops/{id}/preview renders through).
   * WorkshopDetail.svelte renders this directly with `{@html}` -- it never
   * runs body_md through a client-side Markdown renderer. Absent when
   * body_md is unset or renders to nothing.
   */
  body_html?: string;
  starts_at?: string;
  ends_at?: string;
  location_name?: string;
  location_address?: string;
  location_note?: string;
  capacity?: number;
  signup_url?: string;
  cover_image?: string;
  status: string; // published | canceled (draft never reaches a public route)
  interests: PublicInterest[];
}

/**
 * GET /api/workshops response (#0051, #0053). Matches
 * internal/handlers/public_workshops.go's workshopsListResponsePublic:
 * published workshops split into upcoming (chronological) and past (reverse
 * chronological) relative to the server's clock.
 */
export interface WorkshopsListResponse {
  upcoming: PublicWorkshop[];
  past: PublicWorkshop[];
}

/**
 * One row of GET /api/archive (#0123, PRD §6.8). Matches
 * internal/handlers/public_archive.go's archiveEntryView — deliberately
 * narrow: no id, no status, no audience data, nothing from `email_sends`.
 */
export interface ArchiveEntry {
  slug: string;
  subject: string;
  preheader?: string;
  archived_at?: string;
}

/** GET /api/archive response. Matches public_archive.go's archiveListResponse. */
export interface ArchiveListResponse {
  archive: ArchiveEntry[];
}

/**
 * GET /api/archive/{slug} response (#0123). Matches public_archive.go's
 * archiveDetailView. `body_html` is `body_md` rendered server-side through
 * `mailing.RenderMarkdownHTML` -- the SAME goldmark parse the email pipeline
 * uses, through the plain web-fragment output (never the mail-client output
 * template) -- see that handler's own doc comment. ArchiveEntry.svelte
 * renders this directly with `{@html}`, the same convention
 * WorkshopDetail.svelte already uses for `body_html`.
 */
export interface ArchiveDetail {
  slug: string;
  subject: string;
  preheader?: string;
  body_html: string;
  archived_at?: string;
}

// ── Admin workshops (#0051 API, #0052 admin UI) ──────────────────────────────

/**
 * One workshop as the admin CRUD API sees it (GET/POST/PATCH
 * /admin/workshops[/{id}]) -- wider than PublicWorkshop above: carries the
 * numeric id, every status (draft/published/canceled, not just
 * published/canceled), and interest_ids as raw ids rather than embedded
 * PublicInterest objects (the admin screen resolves those against the
 * interests list it already loads for the taxonomy section -- see
 * lib/admin.ts). Matches
 * internal/handlers/admin_workshops.go's workshopView.
 */
export interface AdminWorkshop {
  event_type_id: number;
  event_type: EventTypeRef;
  /** Null means no location. The location_* fields are read from this venue (#0617). */
  venue_id: number | null;
  id: number;
  slug: string;
  title: string;
  summary?: string;
  body_md?: string;
  starts_at?: string;
  ends_at?: string;
  location_name?: string;
  location_address?: string;
  location_note?: string;
  capacity?: number;
  signup_url?: string;
  cover_image?: string;
  /** The cover's alt text (#0572). */
  cover_alt?: string | null;
  /** #0650: the pinned Luma event link; absent or null when unset. */
  luma_pin_url?: string | null;
  status: string; // draft | published | canceled
  published_at?: string;
  interest_ids: number[];
  created_at: string;
  updated_at: string;
}

/** GET /admin/workshops response. Matches admin_workshops.go's workshopsListResponse. */
export interface AdminWorkshopsListResponse {
  workshops: AdminWorkshop[];
}

/**
 * POST /admin/workshops/{id}/preview response (#0136). Matches
 * internal/handlers/admin_workshop_preview.go's workshopPreviewResponse --
 * deliberately narrower than CampaignPreviewResponse above: a workshop page
 * has no subject line and no plain-text alternative to render, only the one
 * HTML fragment WorkshopEditor.svelte's preview pane shows.
 */
export interface WorkshopPreviewResponse {
  html: string;
}

/** GET/PATCH /api/preferences body (#0031). email is masked
 * ("b•••••n@gmail.com") except when the SPA already holds the unmasked
 * address from a fresh ConfirmResponse (see PreferenceCenter.svelte).
 * unsubscribed is true only on a successful "Unsubscribe from everything"
 * PATCH; no_op is true only when that same PATCH found the row already
 * complained (Store.Unsubscribe's documented no-op case) — unsubscribed is
 * false in that case, and PreferenceCenter.svelte must not treat it as a
 * success (#0031 review finding 2). Matches
 * internal/handlers/preferences.go's preferencesResponse. no_op is always
 * present (#0093: the server used to tag it `omitempty`, the one field this
 * type had that AdminSubscribers' SubscriberActionResult-and-no_op shape and
 * UnsubscribeResult's no_op did not — both of those were always required).
 */
export interface PreferencesResponse {
  message?: string;
  email: string;
  status: string;
  interests: string[];
  active_interests: PublicInterest[];
  unsubscribed: boolean;
  no_op: boolean;
}

/**
 * GET /admin/version (#0516): the running binary's build identity — the same
 * version/commitHash variables cmd/opencircuit's --version output reads —
 * plus the database's schema_migrations stamp. schema_version/schema_dirty
 * are absent under STORAGE=json (no schema_migrations there); commit_hash
 * "unknown" is the honest ldflags-less build, passed through verbatim.
 */
export interface AdminBuildInfo {
  version: string;
  commit_hash: string;
  commit_hash_short: string;
  schema_version?: number;
  schema_dirty?: boolean;
}

/**
 * GET /admin/overview (#0061): the /admin landing screen's single data call.
 * Matches internal/handlers/admin_dashboard.go's dashboardOverviewResponse
 * exactly — see that file's package doc comment for why every figure here
 * is one aggregate query, not a loop.
 */
export interface DashboardOverview {
  subscribers: DashboardSubscribers;
  interests: DashboardInterestRow[];
  recent_campaigns: DashboardCampaignRow[];
  /** Absent (undefined) when no campaign is currently mid-send. */
  sending_campaign?: DashboardCampaignRow;
  /** Absent (undefined) when the server has no outbound_queue backing (STORAGE=json). */
  outbound_queue?: DashboardOutboundQueue;
  warnings: DashboardWarnings;
}

/**
 * The transactional-mail queue depth (#0126, PRD §6.11) — confirmation,
 * registration, recovery, and every other outbound_queue kind combined.
 * oldest_queued_age_seconds is 0 when queued is 0.
 */
export interface DashboardOutboundQueue {
  queued: number;
  sending: number;
  sent: number;
  abandoned: number;
  oldest_queued_age_seconds: number;
  /** abandoned's kind=confirmation subset (#0128) — how many pending signups never got a confirmation delivered, as opposed to abandoned's account-wide total across every kind. */
  abandoned_confirmations: number;
  /** How many outbound_queue rows reached the terminal 'skipped' state (#0380) — a message the system correctly withheld (subscriber status changed, address suppressed, or email drifted; or a queued send superseded before it was claimed). Purely informational: unlike abandoned, nothing in warnings keys off this figure. */
  skipped: number;
}

export interface DashboardSubscriberCounts {
  pending: number;
  active: number;
  unsubscribed: number;
  bounced: number;
  complained: number;
}

export interface DashboardGrowth {
  confirmed_30d: number;
  /**
   * #0305: subscribers that landed active via an import with no local
   * confirmation event, in the same trailing 30-day window. Since #0292,
   * `confirmed_30d` counts only a local double opt-in, so a prior_consent
   * import must show up here instead or it vanishes from the dashboard
   * entirely — see internal/subscribers.Store.Growth30Days' doc comment.
   */
  imported_30d: number;
  unsubscribed_30d: number;
  net_30d: number;
}

export interface DashboardSubscribers {
  counts: DashboardSubscriberCounts;
  growth_30d: DashboardGrowth;
}

export interface DashboardInterestRow {
  id: number;
  slug: string;
  name: string;
  subscriber_count: number;
}

export interface DashboardCampaignRow {
  id: number;
  name: string;
  status: string; // draft | scheduled | sending | paused_delivery_health | sent | canceled | failed
  scheduled_at?: string;
  started_at?: string;
  completed_at?: string;
}

/**
 * The "what needs attention" row. complaint_rate_pct is absent when the
 * account-wide sample is below the server's minimum-sample floor — never
 * fabricated as 0 (AGENTS.md §5: "say so in the UI rather than presenting
 * it as exact"). inbound_mail_unavailable is always true today: PRD §6.5
 * path 3 (#0058) is not built, so there is no count this figure could ever
 * report — see admin_dashboard.go's package doc comment.
 *
 * complaint_rate_review (amber, #0227) and complaint_rate_high (red) are
 * INDEPENDENT booleans, not tiers of one escalating scale: a rate above the
 * red threshold sets both true, because both consequences — AWS may
 * re-sandbox the account (review) and Gmail/Yahoo will filter mail (high)
 * — apply at once. lib/dashboard.ts's buildWarnings renders each as its
 * own distinct message.
 */
export interface DashboardWarnings {
  complaint_rate_review: boolean;
  complaint_rate_high: boolean;
  complaint_rate_pct?: number;
  complaint_sample_size: number;
  physical_address_unset: boolean;
  ses_sandbox_active: boolean;
  inbound_mail_unavailable: boolean;
  /** At least one outbound_queue row has reached the terminal 'abandoned' state (#0126). */
  outbound_queue_abandoned: boolean;
}

// ── Outreach (#0544) ─────────────────────────────────────────────────────────
// Mirrors internal/handlers/admin_outreach.go's JSON views exactly. The
// channel and wave lists come from the server; there is no local copy.

export interface OutreachChannel {
  name: string;
  label: string;
  utm_source: string;
  utm_medium: string;
  /** 0 means no limit is enforced. */
  char_limit: number;
  automatic: boolean;
  /** #0545: an automatic channel with working server credentials. When false
   * the channel behaves like a manual one. */
  configured: boolean;
  /** #0581: the public account an automatic channel posts as; empty when unknown. */
  account: string;
}

export interface OutreachWave {
  name: string;
  label: string;
  /** RFC 3339; null for announce or when the workshop has no start. */
  suggested_at: string | null;
}

export interface OutreachUtm {
  source: string;
  medium: string;
  campaign: string;
  content: string;
}

export type OutreachPostStatus = 'draft' | 'scheduled' | 'queued' | 'posted' | 'failed' | 'manual';

/** What a section schedule or unschedule did (#0640): the posts it changed, and the automatic ones it left alone with why. */
export interface OutreachSectionResult {
  posts: OutreachPost[];
  left_alone: { channel: string; channel_label: string; reason: 'posted' | 'posting_now' | 'not_connected' }[];
}

export interface OutreachPost {
  id: number;
  outreach_id: number;
  channel: string;
  wave: string;
  body: string;
  status: OutreachPostStatus;
  prepared: boolean;
  stale: boolean;
  /** #0582: hand-edited; a shared-message save leaves it alone. */
  customized: boolean;
  /** #0545: scheduled or queued while the workshop is not published. */
  held: boolean;
  short_link_key: string | null;
  short_url: string | null;
  destination_url: string;
  utm: OutreachUtm;
  scheduled_at: string | null;
  posted_at: string | null;
  remote_url: string | null;
  last_error: string | null;
  created_at: string;
  updated_at: string | null;
  /** The text Regenerate would write; only on a hand-posted post that can still change (#0635). */
  fresh_body?: string;
  /** #0750: the wave's post is kept off the website's Feed. */
  feed_hidden?: boolean;
  /** #0750: the post shows on the website's Feed, at feed_url. */
  on_feed?: boolean;
  feed_url?: string | null;
}

/** One event on the Outreach home timeline (#0646): the panel's shape, minus what needs the network. */
export type OutreachTimelineEvent = Pick<WorkshopOutreach, 'workshop' | 'outreach' | 'channels' | 'waves' | 'posts' | 'off_channels'>;
/** GET /admin/outreach-timeline: `now` is the server's clock. */
export interface OutreachTimeline {
  now: string;
  events: OutreachTimelineEvent[];
}

/** One field that differs between an event and its Luma copy (#0648), both values formatted in Pacific time. */
export interface OutreachLumaDiff {
  field: 'start' | 'end' | 'location';
  label: string;
  site: string;
  luma: string;
}
/** One upcoming published event's state against the Luma calendar (#0648). */
export interface OutreachLumaEvent {
  workshop_id: number;
  state: 'on_luma' | 'differs' | 'not_on_luma';
  luma_url: string | null;
  luma_title: string | null;
  diffs: OutreachLumaDiff[];
  /** #0650: the event carries a pinned Luma link, matched or not. */
  pinned: boolean;
}
/** A Luma event that matches no event on the site. */
export interface OutreachLumaLeftover {
  title: string;
  starts_at: string;
  luma_url: string | null;
  /** #0650: the site draft this Luma event matches, or null. */
  site_draft_id: number | null;
}
/** GET /admin/outreach-luma (#0648). Unless status is ok, events and leftovers are empty. */
export interface OutreachLuma {
  status: 'ok' | 'off' | 'unreachable' | 'malformed';
  read_at: string | null;
  last_good_at: string | null;
  events: OutreachLumaEvent[];
  leftovers: OutreachLumaLeftover[];
}

export interface WorkshopOutreach {
  available: boolean;
  /** '', 'shortlinks_not_configured' or 'workshop_not_published'. */
  unavailable_reason: string;
  workshop: {
    id: number;
    slug: string;
    title: string;
    status: string;
    starts_at: string | null;
    /** #0583: what the previews draw the link card from; null when unset. */
    summary?: string | null;
    cover_image?: string | null;
    /** #0572: the cover's alt text, when the workshop exposes it. */
    cover_alt?: string | null;
    /** #0650: the pinned Luma event link, '' when unset. */
    luma_pin_url?: string;
  };
  /** #0583: which URL the Bluesky card points at. */
  bluesky_card?: 'short' | 'canonical';
  /** #0593: the host of the site's base URL, which the canonical card shows. */
  card_host?: string;
  /** #0593: true when the publisher would attach the cover as the card's picture. */
  thumb_ok?: boolean;
  /** #0601: the plain reason there is no picture, when thumb_ok is false. */
  thumb_reason?: string;
  outreach: { id: number; workshop_id: number; campaign_slug: string; created_at: string } | null;
  channels: OutreachChannel[];
  waves: OutreachWave[];
  posts: OutreachPost[];
  /** True when outreach exists and nothing for it is public (#0592); the server is the authority. */
  can_reset?: boolean;
  /** Set only on Start's response (#0568). */
  link_report?: OutreachLinkReport;
  /** #0628: every switched-off channel, in channel order. */
  off_channels?: Pick<OutreachChannel, 'name' | 'label' | 'automatic'>[];
  /** #0623: one row per switched-on hand-posted channel by wave. */
  hand_links?: OutreachHandLink[];
  /** #0623: outreach is available and a row in hand_links has no URL. */
  hand_links_pending?: boolean;
  /** #0758: one row per listing site, short_url null until made. */
  listing_links?: OutreachListingLink[];
}

/** #0758: the event's link for one listing site (Luma, Meetup, Eventbrite). */
export interface OutreachListingLink {
  source: string;
  label: string;
  short_url: string | null;
}

/** #0758: POST /admin/workshops/{id}/outreach/listing-links. */
export interface OutreachListingLinkReport {
  created: boolean;
  link: OutreachListingLink;
  failed: OutreachLinkFailure | null;
  links: OutreachListingLink[];
}

export interface OutreachHandLink {
  channel: string;
  wave: string;
  short_url: string | null;
}

export interface OutreachLinkFailure {
  kind: 'post' | 'flyer' | 'listing';
  channel?: string;
  wave?: string;
  location_id?: number;
  label: string;
  reason: string;
}

export interface OutreachLinkReport {
  created: number;
  existing: number;
  failed: OutreachLinkFailure[];
  stopped: boolean;
  /** #0623: posts the hand-links pass made alongside new links. */
  drafted?: number;
}

export interface OutreachDraftAllResult {
  created: { post_id: number; channel: string; wave: string; has_link: boolean }[];
  skipped: number;
  without_link: number;
}

export interface OutreachSummary {
  outreach_id: number;
  workshop_id: number;
  workshop_slug: string;
  workshop_title: string;
  workshop_status: string;
  campaign_slug: string;
  starts_at: string | null;
  counts: Record<string, number>;
  created_at: string;
}

/** One saved flyer location (#0548), mirroring GET /admin/outreach-locations. */
export interface OutreachLocation {
  id: number;
  name: string;
  code: string;
  address: string;
  notes: string;
  active: boolean;
  code_locked: boolean;
  code_locked_at: string | null;
  created_at: string;
  updated_at: string | null;
}

// ── Outreach results (#0546) ─────────────────────────────────────────────────

/** Why click numbers are or are not present. Anything but 'ok' means no clicks. */
export type OutreachResultsStatus =
  | 'ok'
  | 'not_configured'
  | 'not_started'
  | 'campaign_missing'
  | 'rejected'
  | 'unreachable';

export interface OutreachResultsChannel {
  name: string;
  label: string;
  clicks: number | null;
  has_daily_series: boolean;
  prepared: number;
  /** Sum of the channel's posts' latest snapshots; null when none has one (#0547). */
  reactions: OutreachReactions | null;
}

/** Engagement counts (#0547). */
export interface OutreachReactions {
  likes: number;
  reposts: number;
  replies: number;
  quotes: number;
}

/**
 * One mention, reply or quote of our accounts (#0547). `author`, `text` and
 * `url` are third-party content: render as text, and link only an https url.
 */
export interface OutreachMention {
  id: number;
  channel: string;
  kind: 'mention' | 'reply' | 'quote';
  author: string;
  text: string;
  url: string | null;
  created_at: string;
  post_id: number | null;
  wave: string | null;
  workshop_id: number | null;
  workshop_title: string | null;
}

export interface OutreachResultsPost {
  id: number;
  channel: string;
  wave: string;
  status: OutreachPostStatus;
  short_link_key: string | null;
  short_url: string | null;
  posted_at: string | null;
  remote_url: string | null;
  /** Null unless the status is 'ok' and the post has a short link. */
  clicks: number | null;
  /** The latest engagement snapshot; null until the first capture (#0547). */
  engagement: (OutreachReactions & { captured_at: string }) | null;
}

export interface OutreachResultsDay {
  date: string;
  count: number;
}

export interface OutreachResultsSeries {
  /** A channel name, or 'other'. */
  id: string;
  label: string;
  channels: string[];
  is_other: boolean;
  days: OutreachResultsDay[];
}

/** GET /admin/workshops/{id}/outreach/results. */
export interface OutreachResults {
  status: OutreachResultsStatus;
  workshop: { id: number; slug: string; title: string; status: string; starts_at: string | null };
  campaign_slug: string | null;
  /** Half-open UTC-day window [from, to), "YYYY-MM-DD". */
  window: { from: string; to: string } | null;
  partial_last_day: boolean;
  fetched_at: string | null;
  totals: { clicks: number; excluded_bot_clicks: number; unmatched_clicks: number; flyer_clicks: number; listing_clicks?: number } | null;
  channels: OutreachResultsChannel[];
  posts: OutreachResultsPost[];
  series: OutreachResultsSeries[];
  /** One row per (workshop, location) flyer link (#0549). */
  flyer_locations: OutreachResultsFlyerLocation[];
  /** Whether `clicks_all_workshops` is real, else why every one is null. */
  flyer_all_status: OutreachResultsStatus | '';
  /** Workshop total of every post's latest snapshot; null when none (#0547). */
  reactions: OutreachReactions | null;
  /** Mentions tied to this workshop's posts, newest first (#0547). */
  mentions: OutreachMention[];
  /** #0758: one row per listing link made for the event. */
  listing_links?: { source: string; label: string; short_url: string; clicks: number | null }[];
}

/** One row of the "Flyers by location" table (#0549). A null count means ShortLinks could not say. */
export interface OutreachResultsFlyerLocation {
  link_id: number;
  location_id: number;
  name: string;
  code: string;
  short_url: string;
  put_up_at: string | null;
  clicks: number | null;
  clicks_all_workshops: number | null;
  /** #0590: workshops with a flyer link at this location; the all-workshops column shows above one. */
  workshops_at_location?: number;
}

export interface OutreachResultsSummaryRow {
  workshop_id: number;
  workshop_slug: string;
  workshop_title: string;
  starts_at: string | null;
  posts_total: number;
  posts_posted: number;
  /** #0590: channel names with a posted post, in channel order. */
  posted_channels?: string[];
  /** #0590: scheduled posts. */
  scheduled?: number;
  /** #0593: posts handed to the publisher and not yet out. */
  queued?: number;
  clicks: number | null;
  status: OutreachResultsStatus;
  reactions: OutreachReactions | null;
  /** #0758: clicks per listing site; empty while clicks are unknown. */
  listing_clicks?: { source: string; label: string; clicks: number }[];
}

/** GET /admin/outreach-results. */
export interface OutreachResultsSummary {
  status: OutreachResultsStatus;
  rows: OutreachResultsSummaryRow[];
  /** Newest mentions across every workshop, untied ones included (#0547). */
  mentions: OutreachMention[];
  /** #0588: the channels switched on in Settings. posted_channels may also name a switched-off channel that has a posted post. */
  enabled_channels?: string[];
}

// ── Outreach flyers (#0549) ──────────────────────────────────────────────────
// Mirrors internal/handlers/admin_outreach_flyers.go's JSON views.

export type FlyerTemplate = 'photo-top' | 'full-photo' | 'split';

/** The full-photo title box's placement (#0561); `auto` follows the focal point. */
export type FlyerTitlePosition = 'auto' | 'below' | 'above';

export interface FlyerRow {
  id: number;
  outreach_id: number;
  workshop_id: number;
  workshop_slug: string;
  workshop_title: string;
  photo: string | null;
  focal_x: number;
  focal_y: number;
  template: FlyerTemplate;
  tagline: string;
  description: string;
  description_short: string;
  title_position: FlyerTitlePosition;
  created_at: string;
  updated_at: string | null;
}

/** The workshop facts a flyer prints, shaped by the server. */
export interface FlyerFacts {
  title: string;
  date_line: string;
  place_line: string;
  cover_image: string | null;
  /** The workshop summary, trimmed; the default flyer description. */
  description: string;
}

/** The (workshop, location) link every flyer for that pair shares. */
export interface FlyerLinkInfo {
  id: number;
  short_link_key: string;
  short_url: string;
  has_qr: boolean;
  /** Same-origin admin endpoint, used only as an img src. */
  qr_url: string | null;
  put_up_at: string | null;
}

export interface FlyerSelection {
  location_id: number;
  name: string;
  code: string;
  address: string;
  active: boolean;
  copies: number;
  link: FlyerLinkInfo | null;
}

/** GET /admin/outreach-flyers/{id}, and the body of the writes that return it. */
export interface FlyerView {
  flyer: FlyerRow;
  facts: FlyerFacts;
  selection: FlyerSelection[];
  /** Generate only: locations still without a complete link and QR. */
  remaining?: number;
  /** Generate only: why it stopped early. */
  message?: string;
}

// ── Outreach connections ─────────────────────────────────────────────────────

/** Where a connection field's effective value comes from. */
export type ConnectionSource = 'database' | 'environment' | 'default' | 'unset';

/**
 * One connection field, mirroring GET /admin/outreach-connections. A secret
 * field carries `set` and never a value; the server has no way to send one.
 */
export type ConnectionField =
  | { key: string; env_var: string; secret: false; source: ConnectionSource; value: string }
  | { key: string; env_var: string; secret: true; source: ConnectionSource; set: boolean };

export interface ConnectionGroup {
  name: 'shortlinks' | 'bluesky' | 'mastodon' | 'discord';
  configured: boolean;
  error: string;
  fields: ConnectionField[];
}

export interface OutreachConnections {
  groups: ConnectionGroup[];
}

// ── Server settings ──────────────────────────────────────────────────────────

export type ServerSettingGroupName = 'media' | 'email' | 'ses' | 'sending' | 'outreach';

/** One server setting, mirroring GET /admin/server-settings. */
export interface ServerSettingField {
  key: string;
  env_var: string;
  source: ConnectionSource;
  value: string;
  default: string;
  restart_required: boolean;
  pending_restart: boolean;
}

export interface ServerSettingGroup {
  name: ServerSettingGroupName;
  error: string;
  fields: ServerSettingField[];
}

/** An API token as the admin list shows it (#0652). Never carries the secret. */
export interface ApiToken {
  id: number;
  name: string;
  prefix: string;
  scopes: string[];
  created_at: string;
  last_used_at: string | null;
  revoked_at: string | null;
  /** #0674: null means the token never expires. */
  expires_at: string | null;
}

export interface ApiTokenList {
  tokens: ApiToken[];
}

/** POST /admin/api-tokens's response: the secret appears here only. */
export interface CreatedApiToken {
  token: ApiToken;
  secret: string;
}

export interface ServerSettings {
  groups: ServerSettingGroup[];
}

/** POST /admin/outreach-connections/{group}/test. Always 200; `ok` says whether it worked. */
export interface ConnectionTestResult {
  ok: boolean;
  detail?: string;
  error?: string;
}

/** One event in POST /admin/campaigns/{id}/upcoming-events' answer (#0643). */
export interface UpcomingEventItem {
  workshop_id: number;
  title: string;
  url: string;
  /** "short" (a newsletter ShortLink) or "plain" (the event URL with UTM values). */
  link: 'short' | 'plain';
  reused: boolean;
  /** Why a plain link was used: no_campaign | not_configured | rejected | rate_limited | timeout | failed. Empty for a short link. */
  reason: string;
}

/** POST /admin/campaigns/{id}/upcoming-events (#0643). */
export interface UpcomingEventsResponse {
  month: string;
  label: string;
  /** The block to append to the body; "" when the month has no events. */
  markdown: string;
  events: UpcomingEventItem[];
  created: number;
  reused: number;
  fallback: number;
}

// ── Guide outreach (#0660), matching internal/handlers/admin_guide_posts.go ──

/** One topic guide as the guide-posts API sends it. */
export interface GuideTopic {
  slug: string;
  title: string;
  hook: string;
  post: string;
  url: string;
  default_body: string;
}

/** A social channel a guide post can go to. */
export interface GuidePostChannel {
  name: string;
  label: string;
  char_limit: number;
  configured: boolean;
}

/** A signup tally: requested, and how many confirmed. */
export interface GuideSignupCounts {
  requested: number;
  confirmed: number;
}

export type GuidePostStatus = 'draft' | 'scheduled' | 'queued' | 'posted' | 'failed';

/** One guide post or, since #0738, standalone post (internal/guideposts.Post). */
export interface GuidePost {
  id: number;
  /** guide: about a topic guide; standalone: not about an event or a guide (#0738). */
  kind: 'guide' | 'standalone';
  guide_slug: string;
  channel: string;
  body: string;
  /** A standalone post's link as typed; null for a guide post or a post with no link. */
  link_url: string | null;
  /** True when the post's link is a tracked short link (always, for a guide post). */
  tracked: boolean;
  destination_url: string | null;
  campaign_slug: string;
  short_link_key: string | null;
  short_url: string | null;
  status: GuidePostStatus;
  scheduled_at: string | null;
  posted_at: string | null;
  remote_id: string | null;
  remote_url: string | null;
  last_error: string | null;
  attempt_generation: number;
  created_at: string;
  updated_at: string | null;
  /** #0750: kept off the website's Feed on every channel. */
  feed_hidden?: boolean;
  /** #0780: a standalone post's uploaded /media/ image; null on a guide post. */
  image_path?: string | null;
  /** #0780: the image's alt text; null when there is no image. */
  image_alt?: string | null;
}

export type GuidePostRow = GuidePost & {
  clicks: number | null;
  signups: GuideSignupCounts | null;
  /** A posted post's latest reaction snapshot (#0708); null until captured. */
  engagement: (OutreachReactions & { captured_at: string }) | null;
  /** #0750: the post shows on the website's Feed, at feed_url. */
  on_feed?: boolean;
  feed_url?: string | null;
};

/** GET /admin/guide-posts. */
export interface GuidePostsList {
  topics: GuideTopic[];
  posts: GuidePostRow[];
  channels: GuidePostChannel[];
  post_hour: number;
  suggested_campaign: string;
  /** posts-YYYY-MM, a standalone post's default campaign (#0738). */
  suggested_standalone_campaign: string;
  clicks_error: string | null;
  signups_error: string | null;
}

/** One row of the recently-shared overview (internal/guideposts.GuideShare + signups). */
export interface GuideShare {
  slug: string;
  title: string;
  url: string;
  last_posted_at: string | null;
  last_campaign: string;
  channels: string[];
  campaigns: string[];
  posted_count: number;
  next_scheduled_at: string | null;
  clicks: number | null;
  signups: GuideSignupCounts | null;
}

/** GET /admin/guide-posts-overview. */
export interface GuidePostsOverview {
  guides: GuideShare[];
  clicks_error: string | null;
  signups_error: string | null;
}

/** POST /admin/guide-posts and …/again. */
export interface GuidePostCreated {
  post: GuidePost;
  link_error: string | null;
}

// ── Event cadence and coverage (#0678) ──────────────────────────────────────

/** One cadence rule, as GET /admin/event-cadence and v1 return it (cadenceRuleV1). */
export interface CadenceRule {
  id: number;
  name: string;
  description: string;
  event_type: { id: number; slug: string; name: string } | null;
  title_prefix: string | null;
  frequency: 'weekly' | 'monthly';
  weekday: string | null;
  per_month: number | null;
  venue: { id: number; name: string } | null;
  active: boolean;
  created_at: string;
  updated_at: string;
}

/** The body of POST /admin/event-cadence and PATCH /admin/event-cadence/{id}. */
export interface CadenceRulePayload {
  name: string;
  event_type_id?: number;
  title_prefix?: string;
  frequency: 'weekly' | 'monthly';
  weekday?: string;
  per_month?: number;
  venue_id?: number;
  active: boolean;
}

/** An event in the coverage report. starts_at is Pacific. */
export interface CoverageEvent {
  id: number;
  slug: string;
  title: string;
  status: string;
  starts_at: string;
  admin_url: string;
  public_url: string;
}

/** One active rule's result in the coverage report. */
export interface RuleCoverage {
  rule: CadenceRule;
  expected: { dates: string[]; count: number };
  events: CoverageEvent[];
  canceled: CoverageEvent[];
  drafts: CoverageEvent[];
  missing_dates: string[];
  draft_only_dates: string[];
  missing: number;
  state: 'ok' | 'drafts' | 'missing';
}

/** The coverage report's Luma comparison; the lists are empty unless status is ok. */
export interface CoverageLuma {
  status: 'ok' | 'off' | 'unreachable' | 'malformed';
  read_at: string | null;
  last_good_at: string | null;
  not_on_luma: CoverageEvent[];
  differs: {
    event: CoverageEvent;
    luma_url: string | null;
    luma_title: string | null;
    diffs: { field: string; label: string; site: string; luma: string }[];
  }[];
  only_on_luma: { title: string; starts_at: string; luma_url: string | null; site_draft_id: number | null }[];
  note: string | null;
}

/** GET /admin/event-coverage, the same JSON as v1's event_coverage. */
export interface Coverage {
  month: string;
  label: string;
  zone: string;
  from: string;
  to: string;
  rules: RuleCoverage[];
  unmatched_events: CoverageEvent[];
  luma: CoverageLuma;
  summary: { rules: number; missing: number; drafts: number; unmatched: number };
}
