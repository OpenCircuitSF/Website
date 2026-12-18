// Typed fetch wrapper for the Open Circuit SF API. All requests are same-origin
// (the Vite dev server proxies /api, /auth, /account, /admin to the Go service;
// in production the Go binary serves the SPA itself), send the session cookie
// via `credentials: 'include'`, and throw a typed ApiError on a non-2xx response.

import type {
  User,
  Credential,
  AuditEntry,
  AdminUser,
  Setting,
  EventType,
  Venue,
  CadenceRule,
  CadenceRulePayload,
  Coverage,
  Interest,
  CrtCommand,
  OutreachConnections,
  ServerSettings,
  ApiToken,
  ApiTokenList,
  CreatedApiToken,
  ConnectionGroup,
  ConnectionTestResult,
  OutreachDraftAllResult,
  OutreachLinkReport,
  OutreachListingLinkReport,
  OutreachLocation,
  FlyerLinkInfo,
  FlyerRow,
  FlyerTemplate,
  FlyerTitlePosition,
  FlyerView,
  OutreachPost,
  OutreachSectionResult,
  OutreachResults,
  OutreachResultsSummary,
  OutreachSummary,
  OutreachTimeline,
  OutreachLuma,
  WorkshopOutreach,
  GuidePost,
  GuidePostCreated,
  GuidePostsList,
  GuidePostsOverview,
  Subscriber,
  SubscribersPage,
  Suppression,
  DeliverabilityListItem,
  DeliverabilityDetail,
  PublicInterest,
  ConfirmResponse,
  PreferencesResponse,
  Campaign,
  PreflightResponse,
  AudiencePreviewResponse,
  CampaignPreviewResponse,
  UpcomingEventsResponse,
  CampaignStatsResponse,
  WorkshopsListResponse,
  PublicWorkshop,
  ArchiveListResponse,
  ArchiveDetail,
  AdminWorkshop,
  AdminWorkshopsListResponse,
  WorkshopPreviewResponse,
  DashboardOverview,
  AdminBuildInfo,
  PendingListResponse,
  ResendConfirmationResponse,
  ResendInvitationResponse,
} from './types';
import type { SubscribeRequestBody, PreferencesPatchBody } from './subscribe';
import type { UnsubscribeResult } from './unsubscribe';
import { buildMediaUploadFormData } from './media';
import type {
  ServerCredentialAssertion,
  AssertionFinishPayload,
  ServerCredentialCreation,
  AttestationFinishPayload,
} from './webauthn';

/**
 * Thrown by every helper on a non-2xx response. Carries the HTTP status and, when
 * the body was JSON, its parsed shape (the API returns `{error: "..."}` on
 * failures) so callers can branch on `status` (e.g. 401 → show login) or read a
 * machine-readable `error` code.
 */
export class ApiError extends Error {
  readonly status: number;
  readonly body: unknown;

  constructor(status: number, message: string, body: unknown) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.body = body;
  }
}

/** Shape of the JSON error body the API returns on failures. */
interface ErrorBody {
  error?: string;
  message?: string;
}

async function request<T>(
  method: string,
  path: string,
  body?: unknown,
): Promise<T> {
  const init: RequestInit = {
    method,
    credentials: 'include',
    headers: { Accept: 'application/json' },
  };
  if (body !== undefined) {
    init.headers = { ...init.headers, 'Content-Type': 'application/json' };
    init.body = JSON.stringify(body);
  }

  const res = await fetch(path, init);

  // 204 No Content (and any empty body) parses to undefined.
  const text = await res.text();
  let parsed: unknown = undefined;
  if (text.length > 0) {
    try {
      parsed = JSON.parse(text);
    } catch {
      parsed = text;
    }
  }

  if (!res.ok) {
    const err = parsed as ErrorBody | undefined;
    const message = err?.error ?? err?.message ?? `HTTP ${res.status}`;
    throw new ApiError(res.status, message, parsed);
  }

  return parsed as T;
}

/** GET a JSON resource. */
export function apiGet<T>(path: string): Promise<T> {
  return request<T>('GET', path);
}

/** POST a JSON body and parse the JSON response. */
export function apiPost<T>(path: string, body?: unknown): Promise<T> {
  return request<T>('POST', path, body);
}

/** PATCH a JSON body and parse the JSON response. */
export function apiPatch<T>(path: string, body?: unknown): Promise<T> {
  return request<T>('PATCH', path, body);
}

/** PUT a JSON body and parse the JSON response. */
export function apiPut<T>(path: string, body?: unknown): Promise<T> {
  return request<T>('PUT', path, body);
}

/** DELETE a resource and parse any JSON response. */
export function apiDelete<T>(path: string): Promise<T> {
  return request<T>('DELETE', path);
}

// ── Endpoint helpers ────────────────────────────────────────────────────────
// Thin, typed wrappers over the routes the views call.

/** GET /api/me — current user profile; throws ApiError(401) when unauthenticated. */
export function getMe(): Promise<User> {
  return apiGet<User>('/api/me');
}

/** POST /auth/logout — invalidate the current session. */
export function logout(): Promise<void> {
  return apiPost<void>('/auth/logout');
}

/**
 * POST /auth/logout/all — "sign out everywhere": revokes every session for the
 * caller's account, including this one, on every device and client (browser,
 * iPhone app). It never touches enrolled passkeys — those are what the next
 * sign-in uses. Returns the number of sessions revoked.
 */
export function logoutAll(): Promise<{ message: string; revoked_count: number }> {
  return apiPost<{ message: string; revoked_count: number }>('/auth/logout/all');
}

// ── Auth ceremony (login + registration entry) ──────────────────────────────

/**
 * GET /auth/login/start — issue a WebAuthn assertion challenge. An optional
 * email narrows the prompt via `allowCredentials`; absent it the server issues a
 * discoverable (conditional-UI) challenge. The response is the
 * `CredentialAssertion` JSON (`{publicKey, mediation?}`) the browser glue
 * decodes; the shape is identical whether or not the email is registered, so it
 * never leaks account existence.
 */
export function loginStart(email?: string): Promise<ServerCredentialAssertion> {
  const trimmed = email?.trim();
  const path = trimmed
    ? `/auth/login/start?email=${encodeURIComponent(trimmed)}`
    : '/auth/login/start';
  return apiGet<ServerCredentialAssertion>(path);
}

/**
 * POST /auth/login/finish — submit the serialized assertion. On success the
 * server sets the session cookie and returns `{user_id}`; a deactivated account
 * yields ApiError(403) and any verification failure yields ApiError(401).
 */
export function loginFinish(
  assertion: AssertionFinishPayload,
): Promise<{ user_id: number }> {
  return apiPost<{ user_id: number }>('/auth/login/finish', assertion);
}

/**
 * POST /auth/register/start — submit an email to begin registration. The server
 * returns a generic `{message}` (200) whether or not the email is already
 * registered, or ApiError(403) when registration is closed.
 */
export function registerStart(email: string): Promise<{ message: string }> {
  return apiPost<{ message: string }>('/auth/register/start', { email });
}

/**
 * GET /auth/register/verify?token=… — exchange the magic-link token for
 * WebAuthn `PublicKeyCredentialCreationOptions`. Called by the register-verify
 * landing view after the SPA loads. Returns ApiError(400/401/410) for invalid
 * or expired tokens; ApiError(404) if the session challenge has expired.
 */
export function registerVerify(token: string): Promise<ServerCredentialCreation> {
  return apiGet<ServerCredentialCreation>(
    `/auth/register/verify?token=${encodeURIComponent(token)}`,
  );
}

/**
 * POST /auth/register/finish?token=…&device_name=… — submit the serialized
 * attestation to complete registration. The token and optional device_name are
 * query parameters (the handler reads them from the URL so the raw attestation
 * body is passed untouched to go-webauthn). On success the server sets the
 * session cookie and returns `{id, email, is_admin}`. Errors: 400 for
 * invalid/expired token or failed attestation.
 *
 * See: internal/handlers/auth.go (RegisterFinish).
 */
export function registerFinish(
  token: string,
  attestation: AttestationFinishPayload,
  deviceName?: string,
): Promise<{ id: number; email: string; is_admin: boolean }> {
  let path = `/auth/register/finish?token=${encodeURIComponent(token)}`;
  if (deviceName) {
    path += `&device_name=${encodeURIComponent(deviceName)}`;
  }
  return apiPost<{ id: number; email: string; is_admin: boolean }>(path, attestation);
}

/**
 * POST /auth/recover — submit an email to begin account recovery. The server
 * returns a generic `{message}` (200) whether or not the email is registered,
 * so this endpoint never leaks account existence. Called by the Login view's
 * recover sub-form.
 */
export function recoverStart(email: string): Promise<{ message: string }> {
  return apiPost<{ message: string }>('/auth/recover', { email });
}

/**
 * GET /auth/recover/verify?token=… — exchange the recovery magic-link token
 * for WebAuthn `PublicKeyCredentialCreationOptions`. Called by the
 * recover-verify landing view. The response shape is identical to
 * `registerVerify`; the helpers in `webauthn.ts` are reused verbatim.
 */
export function recoverVerify(token: string): Promise<ServerCredentialCreation> {
  return apiGet<ServerCredentialCreation>(
    `/auth/recover/verify?token=${encodeURIComponent(token)}`,
  );
}

/**
 * POST /auth/recover/finish?token=…&device_name=… — submit the serialized
 * attestation to complete account recovery. The token and optional device_name
 * are query parameters (the handler reads them from the URL so the raw
 * attestation body is passed untouched to go-webauthn). On success the server
 * adds the new credential to the EXISTING account, sets the session cookie,
 * and returns `{user_id}` (differs from `registerFinish` which returns
 * `{id, email, is_admin}`). Errors: 400 for invalid/expired token or failed
 * attestation.
 *
 * See: internal/handlers/auth.go (RecoverFinish), internal/auth/recovery.go
 * (FinishRecovery).
 */
export function recoverFinish(
  token: string,
  attestation: AttestationFinishPayload,
  deviceName?: string,
): Promise<{ user_id: number }> {
  let path = `/auth/recover/finish?token=${encodeURIComponent(token)}`;
  if (deviceName) {
    path += `&device_name=${encodeURIComponent(deviceName)}`;
  }
  return apiPost<{ user_id: number }>(path, attestation);
}

// ── Account (passkeys) ──────────────────────────────────────────────────────

/** GET /account/credentials — the caller's registered passkeys. */
export function listCredentials(): Promise<Credential[]> {
  return apiGet<Credential[]>('/account/credentials');
}

/** PATCH /account/credentials/{id} — rename a passkey. */
export function renameCredential(id: number, deviceName: string): Promise<Credential> {
  return apiPatch<Credential>(`/account/credentials/${id}`, { device_name: deviceName });
}

/** DELETE /account/credentials/{id} — revoke a passkey. */
export function revokeCredential(id: number): Promise<{ message: string }> {
  return apiDelete<{ message: string }>(`/account/credentials/${id}`);
}

// ── Admin ───────────────────────────────────────────────────────────────────

/** GET /admin/users — all accounts (admin only). */
export function listUsers(): Promise<{ users: AdminUser[] }> {
  return apiGet<{ users: AdminUser[] }>('/admin/users');
}

/**
 * POST /admin/users/{id}/deactivate — deactivate a non-admin user (admin only).
 * `reason` is one of the six deactivation reason values; `note` is required by
 * the server when reason is `other`. Returns the updated user.
 */
export function deactivateUser(id: number, reason: string, note: string): Promise<AdminUser> {
  return apiPost<AdminUser>(`/admin/users/${id}/deactivate`, { reason, note });
}

/**
 * POST /admin/users/{id}/reactivate — reactivate a user (admin only). `note` is
 * optional and recorded in the account.reactivated audit metadata. Returns the
 * updated user.
 */
export function reactivateUser(id: number, note: string): Promise<AdminUser> {
  return apiPost<AdminUser>(`/admin/users/${id}/reactivate`, { note });
}

/** GET /admin/settings — runtime settings (admin only). */
export function getSettings(): Promise<{ settings: Setting[] }> {
  return apiGet<{ settings: Setting[] }>('/admin/settings');
}

/** PATCH /admin/settings — update a runtime setting (admin only). */
export function updateSetting(key: string, value: string): Promise<unknown> {
  return apiPatch<unknown>('/admin/settings', { key, value });
}

/** Envelope returned by GET /admin/audit. */
export interface AuditPage {
  audit_log: AuditEntry[];
  total: number;
  page: number;
  per_page: number;
}

/**
 * GET /admin/audit — paginated audit log (admin only), newest-first. `userId`
 * narrows via `?user_id=`. `targetType`/`targetId` narrow via `?target_type=`/
 * `?target_id=` (#0114) — the pair a campaign's demoted-banner and stats
 * screen deep-link with (lib/admin.ts's `campaignAuditFilter`) to reach rows
 * a user_id filter can't, like #0045's NULL-actor `send_refused` row. Passing
 * `targetId` without `targetType` mirrors the server's 400 (see
 * internal/handlers/audit.go's List) — callers should validate with
 * `parseTargetFilter` first rather than relying on the round trip to catch it.
 */
export function listAudit(
  page = 1,
  perPage = 50,
  userId?: number,
  targetType?: string,
  targetId?: number,
): Promise<AuditPage> {
  let path = `/admin/audit?page=${page}&per_page=${perPage}`;
  if (userId !== undefined) {
    path += `&user_id=${userId}`;
  }
  if (targetType !== undefined) {
    path += `&target_type=${encodeURIComponent(targetType)}`;
  }
  if (targetId !== undefined) {
    path += `&target_id=${targetId}`;
  }
  return apiGet<AuditPage>(path);
}

// ── Admin: interests taxonomy (#0024) ────────────────────────────────────────

/** GET /admin/interests — every interest, active and inactive, with a per-interest subscriber_count (admin only). */
export function listInterests(): Promise<{ interests: Interest[] }> {
  return apiGet<{ interests: Interest[] }>('/admin/interests');
}

/**
 * POST /admin/interests — create a new interest (admin only). `slug` must be
 * lowercase and hyphenated and is immutable once created; `sortOrder`
 * defaults to 0 when omitted.
 */
export function createInterest(
  slug: string,
  name: string,
  description: string,
  sortOrder?: number,
): Promise<Interest> {
  return apiPost<Interest>('/admin/interests', {
    slug,
    name,
    description: description || undefined,
    sort_order: sortOrder,
  });
}

/**
 * PATCH /admin/interests/{id} — update an existing interest's name,
 * description, sort_order, and/or active flag (admin only). Only the fields
 * present in `fields` are changed; there is deliberately no `slug` field —
 * the server rejects a body that carries one. Setting `active: false` is how
 * the admin screen deactivates an interest (hides it from the signup form
 * while preserving subscriber_interests history); `active: true` reactivates
 * it.
 */
export function updateInterest(
  id: number,
  fields: { name?: string; description?: string; sort_order?: number; active?: boolean },
): Promise<Interest> {
  return apiPatch<Interest>(`/admin/interests/${id}`, fields);
}

/**
 * DELETE /admin/interests/{id} — permanently remove an interest (admin
 * only). The server refuses with a 409 ApiError when any subscriber is
 * associated; the caller should catch that and suggest deactivating instead.
 */
export function deleteInterest(id: number): Promise<{ message: string }> {
  return apiDelete<{ message: string }>(`/admin/interests/${id}`);
}

// ── Admin: event types (#0613) ───────────────────────────────────────────────

/** GET /admin/event-types: every type, with a per-type listing count. */
export function listEventTypes(): Promise<{ event_types: EventType[] }> {
  return apiGet<{ event_types: EventType[] }>('/admin/event-types');
}

/** POST /admin/event-types. */
export function createEventType(slug: string, name: string, sortOrder: number): Promise<EventType> {
  return apiPost<EventType>('/admin/event-types', { slug, name, sort_order: sortOrder });
}

/**
 * PATCH /admin/event-types/{id}. `is_default: true` must be sent alone, and the
 * slug cannot be changed.
 */
export function updateEventType(
  id: number,
  fields: { name?: string; sort_order?: number; enabled?: boolean; is_default?: true },
): Promise<EventType> {
  return apiPatch<EventType>(`/admin/event-types/${id}`, fields);
}

/** DELETE /admin/event-types/{id}: refused (409) when in use or the default. */
export function deleteEventType(id: number): Promise<{ message: string }> {
  return apiDelete<{ message: string }>(`/admin/event-types/${id}`);
}

// ── Admin: event cadence and coverage (#0678) ────────────────────────────────

/** GET /admin/event-cadence: every rule, active or not, by id. */
export function listCadenceRules(): Promise<{ rules: CadenceRule[] }> {
  return apiGet<{ rules: CadenceRule[] }>('/admin/event-cadence');
}

/** POST /admin/event-cadence. */
export function createCadenceRule(rule: CadenceRulePayload): Promise<CadenceRule> {
  return apiPost<CadenceRule>('/admin/event-cadence', rule);
}

/** PATCH /admin/event-cadence/{id}: replaces the whole rule. */
export function updateCadenceRule(id: number, rule: CadenceRulePayload): Promise<CadenceRule> {
  return apiPatch<CadenceRule>(`/admin/event-cadence/${id}`, rule);
}

/** DELETE /admin/event-cadence/{id}. */
export function deleteCadenceRule(id: number): Promise<{ message: string }> {
  return apiDelete<{ message: string }>(`/admin/event-cadence/${id}`);
}

/** GET /admin/event-coverage: a month's coverage report (default next month, Pacific). */
export function getEventCoverage(month?: string): Promise<Coverage> {
  const q = month ? `?month=${encodeURIComponent(month)}` : '';
  return apiGet<Coverage>(`/admin/event-coverage${q}`);
}

/** GET /admin/venues: every venue, with a per-venue listing count (#0617). */
export function listVenues(): Promise<{ venues: Venue[] }> {
  return apiGet<{ venues: Venue[] }>('/admin/venues');
}

/** POST /admin/venues. */
export function createVenue(fields: {
  name: string;
  address: string;
  note: string;
  sort_order: number;
}): Promise<Venue> {
  return apiPost<Venue>('/admin/venues', fields);
}

/**
 * PATCH /admin/venues/{id}. A blank address or note clears it. `is_default: true`
 * must be sent alone, and the server refuses it for a disabled venue.
 */
export function updateVenue(
  id: number,
  fields: {
    name?: string;
    address?: string;
    note?: string;
    sort_order?: number;
    enabled?: boolean;
    is_default?: true;
  },
): Promise<Venue> {
  return apiPatch<Venue>(`/admin/venues/${id}`, fields);
}

/** DELETE /admin/venues/{id}: refused (409) when in use or the default. */
export function deleteVenue(id: number): Promise<{ message: string }> {
  return apiDelete<{ message: string }>(`/admin/venues/${id}`);
}

// ── Admin: CRT session commands (#0393) ──────────────────────────────────────

/** GET /admin/crt-commands — every command row, active and inactive (admin only). */
export function listCrtCommands(): Promise<{ commands: CrtCommand[] }> {
  return apiGet<{ commands: CrtCommand[] }>('/admin/crt-commands');
}

/**
 * POST /admin/crt-commands — create a new command row (admin only). `slug`
 * must be lowercase and hyphenated and is immutable once created; `source`
 * defaults to 'static' when omitted; `sortOrder` defaults to 0.
 */
export function createCrtCommand(
  slug: string,
  command: string,
  output: string,
  source?: string,
  sortOrder?: number,
): Promise<CrtCommand> {
  return apiPost<CrtCommand>('/admin/crt-commands', {
    slug,
    command,
    output,
    source: source || undefined,
    sort_order: sortOrder,
  });
}

/**
 * PATCH /admin/crt-commands/{id} — update an existing row's command, output,
 * source, sort_order, and/or active flag (admin only). Only the fields
 * present in `fields` are changed; there is deliberately no `slug` field —
 * the server rejects a body that carries one, mirroring updateInterest.
 */
export function updateCrtCommand(
  id: number,
  fields: { command?: string; output?: string; source?: string; sort_order?: number; active?: boolean },
): Promise<CrtCommand> {
  return apiPatch<CrtCommand>(`/admin/crt-commands/${id}`, fields);
}

/** DELETE /admin/crt-commands/{id} — permanently remove a command row (admin only). */
export function deleteCrtCommand(id: number): Promise<{ message: string }> {
  return apiDelete<{ message: string }>(`/admin/crt-commands/${id}`);
}

// ── Admin: subscribers screen (#0032) ────────────────────────────────────────

/** Filters/paging accepted by GET /admin/subscribers. */
export interface ListSubscribersParams {
  status?: string;
  interestId?: number;
  q?: string;
  page?: number;
  perPage?: number;
}

/**
 * GET /admin/subscribers — paginated, filterable, searchable (admin only).
 * `counts` in the response reflects the WHOLE table, not just the current
 * filter/page, so the header block stays stable while an admin filters.
 */
export function listSubscribers(params: ListSubscribersParams = {}): Promise<SubscribersPage> {
  const sp = new URLSearchParams();
  if (params.status) sp.set('status', params.status);
  if (params.interestId) sp.set('interest_id', String(params.interestId));
  if (params.q) sp.set('q', params.q);
  sp.set('page', String(params.page ?? 1));
  sp.set('per_page', String(params.perPage ?? 25));
  return apiGet<SubscribersPage>(`/admin/subscribers?${sp.toString()}`);
}

/**
 * GET /admin/subscribers/{id} — detail view: consent evidence (signup IP,
 * user agent, both timestamps), selected interests, and email event history
 * (admin only). `email_events` is always `[]` until #0038 lands.
 */
export function getSubscriber(id: number): Promise<Subscriber> {
  return apiGet<Subscriber>(`/admin/subscribers/${id}`);
}

/** Response shape shared by suppress and clear-complaint. */
export interface SubscriberActionResult {
  subscriber: Subscriber;
  message: string;
}

/**
 * POST /admin/subscribers/{id}/suppress — manual suppress with a required
 * note (admin only). Calls the store's Unsubscribe (source: admin) AND, as
 * of #0033, writes a real suppressions-table row (reason: manual) — a future
 * resignup by this address is blocked at #0026's send gate, not just marked
 * unsubscribed. `no_op` is true when the target had already complained,
 * since Unsubscribe is a guaranteed no-op on a complained row (AGENTS.md
 * §9) — the caller must show that rather than imply the subscriber's status
 * changed; it is independent of `suppression_added` (the suppressions-table
 * write still happens even when `no_op` is true).
 */
export function suppressSubscriber(
  id: number,
  note: string,
): Promise<SubscriberActionResult & { no_op: boolean; suppression_added: boolean }> {
  return apiPost<SubscriberActionResult & { no_op: boolean; suppression_added: boolean }>(
    `/admin/subscribers/${id}/suppress`,
    { note },
  );
}

/**
 * POST /admin/subscribers/{id}/clear-complaint — the sole sanctioned exit
 * from `complained` (admin only). The server answers 409 (ApiError) if the
 * target isn't currently complained; the caller should only offer this
 * action on complained rows in the first place. Resulting status is
 * `unsubscribed`, not `active` — clearing a complaint does not by itself
 * re-establish double opt-in consent. Removes the `complaint`
 * suppressions-table row ONLY (#0100) — any other reason (for example a
 * hard bounce) survives and keeps the address blocked at #0026's send gate;
 * `message` names any surviving reason.
 */
export function clearSubscriberComplaint(id: number): Promise<SubscriberActionResult> {
  return apiPost<SubscriberActionResult>(`/admin/subscribers/${id}/clear-complaint`);
}

/**
 * POST /admin/subscribers — manual add (admin only). Still requires double
 * opt-in: a brand-new address lands `pending` with a confirmation email
 * queued, never `active` directly. `interests` are slugs, matching the
 * public signup form; `note` is optional operator context recorded in the
 * audit log.
 */
export function createSubscriber(
  email: string,
  interests: string[],
  note: string,
): Promise<SubscriberActionResult> {
  return apiPost<SubscriberActionResult>('/admin/subscribers', {
    email,
    interests,
    note: note || undefined,
  });
}

// ── Admin: pending-subscriber screen (#0128) ─────────────────────────────────

/**
 * GET /admin/subscribers/pending — unconfirmed signups, sortable by age
 * (admin only). `oldestFirst` defaults true (the screen's default view,
 * matching #0128's own criterion) and maps to `sort=age_asc` /
 * `sort=age_desc`.
 */
export function listPendingSubscribers(oldestFirst = true): Promise<PendingListResponse> {
  const sp = new URLSearchParams();
  sp.set('sort', oldestFirst ? 'age_asc' : 'age_desc');
  return apiGet<PendingListResponse>(`/admin/subscribers/pending?${sp.toString()}`);
}

/**
 * POST /admin/subscribers/{id}/resend-confirmation — mints a fresh token,
 * extends the expiry, and re-enqueues a confirmation email (admin only).
 * The server answers 429 (ApiError) when the per-subscriber cooldown is
 * still active and 409 when the address is suppressed or the subscriber is
 * no longer pending — callers should surface `err.message` for both rather
 * than inventing their own copy, since the server's message already names
 * the reason.
 */
export function resendConfirmation(id: number): Promise<ResendConfirmationResponse> {
  return apiPost<ResendConfirmationResponse>(`/admin/subscribers/${id}/resend-confirmation`);
}

/**
 * POST /admin/subscribers/{id}/resend-invitation — #0312: re-sends an
 * import invitation (never the generic confirmation), at most once per
 * address ever — the bounded, user-approved deviation from PRD §6.10.1
 * recorded in issues/0312.md's "Decision" section. The server answers 409
 * when the row is not an unaccepted invitation, the owning import has been
 * revoked, the one-ever re-send has already been used, the address is
 * suppressed, or physical_address is unset (an advisory pre-check, not the
 * §9 gate itself — see that handler's own doc comment); 429 when the
 * cooldown is active. Callers should surface `err.message` for all of
 * these rather than inventing their own copy.
 */
export function resendInvitation(id: number): Promise<ResendInvitationResponse> {
  return apiPost<ResendInvitationResponse>(`/admin/subscribers/${id}/resend-invitation`);
}

// ── Admin subscriber import (#0125, PRD §6.10) ───────────────────────────────
// The one pair of endpoints in this file that is NOT JSON: the upload is
// multipart/form-data (a file plus form fields), so these bypass `request`
// entirely rather than force the file through JSON.stringify.

/** One subscriber_imports row, as returned by preview/commit/revoke. */
export interface ImportRecord {
  id: number;
  source: string;
  source_detail?: string;
  consent_mode: string; // prior_consent | invite — see CONSENT_MODES (admin.ts)
  consent_note: string;
  collected_at: string; // YYYY-MM-DD
  filename?: string;
  row_count: number;
  inserted_count: number;
  skipped_count: number;
  /** #0129: always present; only ever non-zero for consent_mode=invite. */
  invited_count: number;
  confirmed_count: number;
  status: string; // committed | revoked
  revoked_at?: string;
  revoked_reason?: string;
  created_at: string;
}

/** POST /admin/subscribers/import/preview's response body. */
export interface ImportPreviewResult {
  checksum: string;
  row_count: number;
  new_count: number;
  duplicate_count: number;
  suppressed_count: number;
  malformed_count: number;
  sample_new?: string[];
  sample_duplicate?: string[];
  sample_suppressed?: string[];
  sample_malformed?: string[];
  unknown_interest_slugs?: string[];
}

/** POST /admin/subscribers/import's response body. */
export interface ImportCommitResult {
  import: ImportRecord;
}

/** POST /admin/imports/{id}/revoke's response body. */
export interface ImportRevokeResult {
  import: ImportRecord;
  revoked_count: number;
  no_op: boolean;
}

/** Fields common to preview and commit — see admin.ts's ImportFormFields. */
export interface ImportUploadFields {
  file: File;
  source: string;
  sourceDetail: string;
  consentMode: string;
  consentNote: string;
  collectedAt: string; // YYYY-MM-DD
  emailColumn: number;
  interestColumn?: number;
  /** commit only; omitted for preview. */
  checksum?: string;
}

function importFormData(fields: ImportUploadFields): FormData {
  const fd = new FormData();
  fd.set('file', fields.file, fields.file.name);
  fd.set('source', fields.source);
  fd.set('source_detail', fields.sourceDetail);
  fd.set('consent_mode', fields.consentMode);
  fd.set('consent_note', fields.consentNote);
  fd.set('collected_at', fields.collectedAt);
  fd.set('email_column', String(fields.emailColumn));
  if (fields.interestColumn !== undefined) fd.set('interest_column', String(fields.interestColumn));
  if (fields.checksum) fd.set('checksum', fields.checksum);
  return fd;
}

/** Shared multipart POST — mirrors `request`'s error handling exactly (a
 * non-2xx response throws a typed ApiError), but never sets Content-Type
 * itself: the browser sets the multipart boundary that header requires,
 * which a hand-set `multipart/form-data` header would be missing. */
async function postMultipart<T>(path: string, fd: FormData): Promise<T> {
  const res = await fetch(path, { method: 'POST', credentials: 'include', headers: { Accept: 'application/json' }, body: fd });
  const text = await res.text();
  let parsed: unknown = undefined;
  if (text.length > 0) {
    try {
      parsed = JSON.parse(text);
    } catch {
      parsed = text;
    }
  }
  if (!res.ok) {
    const err = parsed as ErrorBody | undefined;
    const message = err?.error ?? err?.message ?? `HTTP ${res.status}`;
    throw new ApiError(res.status, message, parsed);
  }
  return parsed as T;
}

/**
 * POST /admin/subscribers/import/preview — dry run, writes nothing. Returns
 * a checksum the caller must resubmit unchanged to importCommit, tying the
 * commit request back to these exact file bytes (#0125's "the file cannot
 * change between preview and commit").
 */
export function importPreview(fields: Omit<ImportUploadFields, 'checksum'>): Promise<ImportPreviewResult> {
  return postMultipart<ImportPreviewResult>('/admin/subscribers/import/preview', importFormData(fields));
}

/**
 * POST /admin/subscribers/import — commit. `fields.checksum` MUST be the
 * value `importPreview` returned; the server answers 409 (ApiError) if it
 * does not match a fresh hash of the resubmitted file.
 */
export function importCommit(fields: ImportUploadFields): Promise<ImportCommitResult> {
  return postMultipart<ImportCommitResult>('/admin/subscribers/import', importFormData(fields));
}

/**
 * POST /admin/imports/{id}/revoke — moves every still-active subscriber
 * from this batch to unsubscribed and marks the import row revoked.
 * Revoking an already-revoked import is a no-op (`no_op: true`), not an
 * error.
 */
export function revokeImport(id: number, reason: string): Promise<ImportRevokeResult> {
  return apiPost<ImportRevokeResult>(`/admin/imports/${id}/revoke`, { reason });
}

// ── Admin image upload (#0433, reopening #0153) ──────────────────────────────
// Also multipart, like the import pair above — one file, no other fields.
// See web/src/lib/media.ts for the pre-check/error-message decisions kept
// out of this file and out of WorkshopEditor.svelte.

/** POST /admin/media/upload's 200 body. */
export interface MediaUploadResult {
  /** A same-site "/media/<name>" path — paste-ready into a workshop's
   * cover_image field (internal/handlers/admin_workshops.go's
   * isSafeCoverImage always accepts it, by construction). */
  path: string;
}

/**
 * POST /admin/media/upload — validates and EXIF-strips file server-side and
 * writes it under the configured media directory. Throws ApiError on any
 * refusal: 415 (unsupported format, including a specific message for HEIC),
 * 400 (oversize, absurd dimensions, corrupt file), 503 (uploads not
 * configured, or the media directory is not writable by the service), or
 * 507 (the media directory is out of disk space). Every one of those
 * carries its own specific `error` message — see
 * web/src/lib/media.ts's messageForUploadError for how the editor turns
 * that into copy.
 */
export function mediaUpload(file: File): Promise<MediaUploadResult> {
  return postMultipart<MediaUploadResult>('/admin/media/upload', buildMediaUploadFormData(file));
}

// ── Admin suppression-list screen (#0100) ────────────────────────────────────

/**
 * GET /admin/suppressions — every suppression row, joined to the
 * subscriber's status when one exists (`subscriber_status: null` for an
 * orphaned row — hard deletion, #0060, or a suppression added before any
 * signup). No pagination or filtering; see the server's own doc comment for
 * why.
 */
export function listSuppressions(): Promise<{ suppressions: Suppression[]; count: number }> {
  return apiGet<{ suppressions: Suppression[]; count: number }>('/admin/suppressions');
}

/** Response shape for POST /admin/suppressions/remove. */
export interface RemoveSuppressionResult {
  removed: Suppression;
  remaining: string[];
  message: string;
}

/**
 * POST /admin/suppressions/remove — reverse one (email, reason) suppression
 * with a required justification note (admin only, #0100). Removal NEVER
 * changes a subscriber's status — an address that was `unsubscribed` stays
 * `unsubscribed`; it returns only through double opt-in. The server answers
 * 409 (ApiError) when `reason` is `"complaint"` and a subscribers row still
 * exists for the address — use `clearSubscriberComplaint` instead in that
 * case (`suppressionRemovalBlocked` in lib/admin.ts pre-disables the button
 * so the UI never has to discover this after a failed request), and 404 when
 * no matching (email, reason) row exists.
 */
export function removeSuppression(
  email: string,
  reason: string,
  note: string,
): Promise<RemoveSuppressionResult> {
  return apiPost<RemoveSuppressionResult>('/admin/suppressions/remove', { email, reason, note });
}

// ── Admin deliverability screen (#0124, PRD §6.9) ────────────────────────────

/** GET /admin/deliverability — addresses with bounce activity, sorted by streak then recency. */
export function listDeliverability(): Promise<{ items: DeliverabilityListItem[] }> {
  return apiGet<{ items: DeliverabilityListItem[] }>('/admin/deliverability');
}

/**
 * GET /admin/deliverability/{email} — one address's full email_events
 * history. Answers 200 (never 404) for an address with no history at all —
 * an admin checking an arbitrary address is a normal use of this screen.
 */
export function getDeliverabilityDetail(email: string): Promise<DeliverabilityDetail> {
  return apiGet<DeliverabilityDetail>(`/admin/deliverability/${encodeURIComponent(email)}`);
}

/**
 * POST /admin/deliverability/{email}/reset-streak — an explicit, audited
 * admin override of the address's soft_bounce_streak, distinct from the
 * automatic resets a Delivery event or a suppression removal perform.
 */
export function resetSoftBounceStreak(email: string): Promise<{ email: string; reset: boolean }> {
  return apiPost<{ email: string; reset: boolean }>(
    `/admin/deliverability/${encodeURIComponent(email)}/reset-streak`,
  );
}

// ── Admin: campaign compose (#0041/#0044/#0045/#0046/#0047) ─────────────────

/** The fields POST /admin/campaigns and PATCH /admin/campaigns/{id} accept. */
export interface CampaignDraftFields {
  name?: string;
  subject?: string;
  preheader?: string;
  body_md?: string;
  audience_mode?: string;
  interest_ids?: number[];
  /**
   * #0405's opt-in newsletter-month archive-slug template, "YYYY-MM"
   * (native `<input type="month">`'s own value format — see
   * mailing.ParseNewsletterMonth's doc comment for why that's deliberately
   * the inverse of the MM-YYYY slug it produces). POST-only: the server's
   * PATCH handler has no such field at all (#0405's plan deliberately
   * rejected adding one — after creation the slug already exists, and
   * `slug` is the one way to change a minted slug; a second field for the
   * same outcome is how the two drift). decodeJSON's DisallowUnknownFields
   * means sending it through updateCampaign would fail the request, not
   * silently ignore it — callers must only ever set this on createCampaign.
   */
  newsletter_month?: string;
  /**
   * #0410's escape hatch for #0405's opt-in newsletter-month template: the
   * campaign's archive-page slug (PRD §6.8). PATCH-only — the mirror image
   * of `newsletter_month` above. `createCampaignRequest`
   * (internal/handlers/admin_campaigns.go) has no `slug` field at all, so
   * decodeJSON's DisallowUnknownFields means sending it through
   * createCampaign would fail the request outright, not silently ignore it
   * — callers must only ever set this on updateCampaign. Rejected server-side
   * with 409 if it collides with another campaign's slug
   * (`ErrCampaignSlugTaken`) or if the campaign has left `draft`
   * (`ErrCampaignSlugNotEditable`); CampaignEditor.svelte mirrors the latter
   * as an offer gate (lib/campaigns.ts's `canEditCampaignSlug`) but the
   * server enforces it regardless.
   */
  slug?: string;
}

/** GET /admin/campaigns — every campaign, newest first (admin only). */
export function listCampaigns(): Promise<{ campaigns: Campaign[] }> {
  return apiGet<{ campaigns: Campaign[] }>('/admin/campaigns');
}

/** GET /admin/campaigns/{id} — one campaign (admin only). */
export function getCampaign(id: number): Promise<Campaign> {
  return apiGet<Campaign>(`/admin/campaigns/${id}`);
}

/**
 * POST /admin/campaigns — create a new draft campaign (admin only). `name`,
 * `subject`, and `body_md` are required by the server; `audience_mode`
 * defaults to `any_of` when omitted.
 */
export function createCampaign(fields: CampaignDraftFields): Promise<Campaign> {
  return apiPost<Campaign>('/admin/campaigns', fields);
}

/**
 * PATCH /admin/campaigns/{id} — content-only edit (admin only). Every field
 * is optional; an omitted key is left alone server-side, and an explicit
 * `''` on `preheader` clears it (#0139 — CampaignEditor.svelte's saveDraft
 * always sends `''` rather than omitting the key when it's blank). There is
 * deliberately no `status` field — the server never changes status via this
 * route (see `sendCampaign`/`cancelCampaign`). The server answers 409 unless
 * the campaign is currently `draft` or `scheduled` (`canEditCampaign`). `slug`
 * (#0410) carries its own stricter rule on top of that: unless the value sent
 * back is unchanged, the server answers 409 unless the campaign is currently
 * `draft` (`canEditCampaignSlug`), and a distinct 409 if the slug collides
 * with another campaign's.
 */
export function updateCampaign(id: number, fields: CampaignDraftFields): Promise<Campaign> {
  return apiPatch<Campaign>(`/admin/campaigns/${id}`, fields);
}

/**
 * GET /admin/campaigns/{id}/audience — the live recipient count for the
 * campaign's CURRENTLY SAVED audience_mode/interest_ids (admin only). Never
 * materializes anything (#0044's own contract) — safe to call on every
 * checkbox change. Throws ApiError(409) for an empty interest set under
 * any_of/all_of or an unknown mode; lib/audience.ts's `audienceErrorMessage`
 * reads that verbatim.
 */
export function getCampaignAudience(id: number): Promise<AudiencePreviewResponse> {
  return apiGet<AudiencePreviewResponse>(`/admin/campaigns/${id}/audience`);
}

/**
 * GET /admin/campaigns/{id}/preflight — a read-only, non-mutating evaluation
 * of #0045's send gate against the campaign's STORED row (admin only, #0047).
 * Never sends anything, never transitions the campaign, writes no audit row.
 */
export function getCampaignPreflight(id: number): Promise<PreflightResponse> {
  return apiGet<PreflightResponse>(`/admin/campaigns/${id}/preflight`);
}

/**
 * POST /admin/campaigns/{id}/preview — renders the campaign's STORED row
 * without sending anything (admin only, #0046). Accepts no body: the server
 * structurally ignores any override, so the preview always matches what a
 * send would render — see #0047's Notes on why the editor autosaves before
 * calling this.
 */
export function previewCampaign(id: number): Promise<CampaignPreviewResponse> {
  return apiPost<CampaignPreviewResponse>(`/admin/campaigns/${id}/preview`);
}

/**
 * POST /admin/campaigns/{id}/upcoming-events (#0643) — builds the month's
 * upcoming-events Markdown, making (or reusing) a newsletter ShortLink per
 * event. It never edits the campaign; the editor appends the block itself.
 */
export function addUpcomingEvents(id: number, month: string): Promise<UpcomingEventsResponse> {
  return apiPost<UpcomingEventsResponse>(`/admin/campaigns/${id}/upcoming-events`, { month });
}

/**
 * POST /admin/campaigns/{id}/test — sends one real test message to the
 * REQUESTING ADMIN'S OWN address (admin only, #0046). Accepts no body and no
 * destination — the endpoint never takes a client-supplied recipient (see
 * `#0046`'s carried-in note, `admin_campaign_preview.go`'s package doc
 * comment). Returns the updated Campaign (`test_sent_at` now set).
 */
export function testSendCampaign(id: number): Promise<Campaign> {
  return apiPost<Campaign>(`/admin/campaigns/${id}/test`);
}

/**
 * POST /admin/campaigns/{id}/send — the operator-triggered `draft|failed` →
 * `scheduled` transition (admin only, #0041/#0047). `confirmCount` is the
 * recipient count the operator typed to confirm — the server independently
 * re-verifies it against the authoritative audience count and 409s on a
 * mismatch, so a client-side check alone is never trusted. Throws
 * ApiError(409) with body `{"unmet":[...]}` when the advisory preflight gate
 * fails (see lib/preflight.ts's `parseUnmet`, which reads this exact shape
 * off `ApiError.body`), or a plain `{"error":"..."}` ApiError for any other
 * 409 (illegal transition, confirm_count mismatch, bad audience state).
 */
export function sendCampaign(id: number, confirmCount: number): Promise<Campaign> {
  return apiPost<Campaign>(`/admin/campaigns/${id}/send`, { confirm_count: confirmCount });
}

/**
 * POST /admin/campaigns/{id}/cancel — stops a `scheduled` or `sending`
 * campaign (admin only, #0041). Never recalls an already-sent message; see
 * lib/campaigns.ts's `cancelCopy` for the operator-facing distinction.
 */
export function cancelCampaign(id: number): Promise<Campaign> {
  return apiPost<Campaign>(`/admin/campaigns/${id}/cancel`);
}

/**
 * POST /admin/campaigns/{id}/resume — #0124's circuit-breaker recovery
 * path: `paused_delivery_health` -> `scheduled`. `confirmSubject` is the
 * campaign's own subject, typed back by the operator — the server
 * independently re-verifies it against the stored row and 400s on a
 * mismatch (admin_campaigns.go's Resume), so lib/campaigns.ts's
 * `resumeSubjectMatches` client-side check is an offer gate only, never
 * trusted on its own.
 */
export function resumeCampaign(id: number, confirmSubject: string): Promise<Campaign> {
  return apiPost<Campaign>(`/admin/campaigns/${id}/resume`, { confirm_subject: confirmSubject });
}

/**
 * DELETE /admin/campaigns/{id} (#0411, admin only) — permanently removes a
 * `draft` campaign and frees its archive slug for reuse. The server
 * answers 409 (`mailing.ErrCampaignNotDeletable`) for every other status —
 * callers must handle that as a real, expected outcome (mirrors
 * `deleteWorkshop`'s own doc comment for `workshops.ErrHasCampaigns`), not
 * a generic error toast.
 */
export function deleteCampaign(id: number): Promise<{ message: string }> {
  return apiDelete<{ message: string }>(`/admin/campaigns/${id}`);
}

/**
 * GET /admin/campaigns/{id}/stats — the per-campaign outcome screen (admin
 * only, #0049): counts by send status, bounce/complaint counts reconciled
 * from email_events, and failed sends with their error messages. Read-only;
 * writes no audit row (matches getCampaignPreflight/getCampaignAudience).
 */
export function getCampaignStats(id: number): Promise<CampaignStatsResponse> {
  return apiGet<CampaignStatsResponse>(`/admin/campaigns/${id}/stats`);
}

/** GET /admin/overview (#0061): the /admin landing screen's single data call. */
export function getOverview(): Promise<DashboardOverview> {
  return apiGet<DashboardOverview>('/admin/overview');
}

/** GET /admin/version (#0516): the running build's version, commit hash, and
 * schema stamp, shown on the admin overview. */
export function getAdminVersion(): Promise<AdminBuildInfo> {
  return apiGet<AdminBuildInfo>('/admin/version');
}

// ── Public mailing-list journey: signup, confirm, preferences (#0029-#0031) ──

/**
 * GET /api/interests — the public, unauthenticated active interest taxonomy
 * (#0029). Source for SubscribeForm's and PreferenceCenter's checkbox grids;
 * NEVER the admin /admin/interests route, which requires a session and
 * includes deactivated interests a public form must not offer (#0024's
 * carried-in review finding).
 */
export function listPublicInterests(): Promise<{ interests: PublicInterest[] }> {
  return apiGet<{ interests: PublicInterest[] }>('/api/interests');
}

/**
 * POST /api/subscribe — double opt-in signup (#0026, #0029). The success body
 * is deliberately NOT typed/read by callers beyond a bare 2xx check — see
 * lib/subscribe.ts's onSubscribeSuccess and its doc comment for why: #0026's
 * uniform 202 means every successful branch returns an identical body, and
 * reading it here would be the one place this component could reintroduce a
 * distinction the server just eliminated.
 */
export function subscribe(body: SubscribeRequestBody): Promise<unknown> {
  return apiPost<unknown>('/api/subscribe', body);
}

/**
 * POST /api/subscribe/confirm — completes double opt-in (#0030). Throws
 * ApiError(400) for an unknown, expired, replayed, or complained-locked
 * token; the SPA (ConfirmSubscription.svelte) renders one friendly,
 * non-technical state for all of those rather than asserting which one
 * occurred, since the server itself cannot always tell them apart (see
 * confirm.go's package doc comment).
 */
export function confirmSubscription(token: string): Promise<ConfirmResponse> {
  return apiPost<ConfirmResponse>('/api/subscribe/confirm', { token });
}

/**
 * GET /api/preferences?token=... — the preference center's read (#0031).
 * Email always comes back masked; throws ApiError(404) for an invalid,
 * unknown, or rotated token, which PreferenceCenter.svelte renders as a
 * neutral "this link doesn't work, subscribe again" state rather than the
 * generic NotFound view.
 */
export function getPreferences(token: string): Promise<PreferencesResponse> {
  return apiGet<PreferencesResponse>(`/api/preferences?token=${encodeURIComponent(token)}`);
}

/**
 * PATCH /api/preferences — replaces the interest set, OR (when the body
 * carries `unsubscribe: true`) performs the separate, explicitly-labelled
 * "Unsubscribe from everything" action (#0031). See lib/subscribe.ts's
 * buildSaveInterestsPatch / buildUnsubscribeEverythingPatch for the two
 * request shapes this accepts.
 */
export function patchPreferences(body: PreferencesPatchBody): Promise<PreferencesResponse> {
  return apiPatch<PreferencesResponse>('/api/preferences', body);
}

// ── Public workshops (#0051, #0053) ─────────────────────────────────────────

/**
 * GET /api/workshops — the public, unauthenticated workshop index (#0051,
 * #0053): published workshops split into upcoming and past, relative to the
 * server's clock. Source for WorkshopsIndex.svelte's two sections and
 * Home.svelte's "next up" cards (lib/workshops.ts's `nextWorkshops`).
 * Draft and canceled workshops never appear here — see the handler's own
 * doc comment (internal/handlers/public_workshops.go) for why that is
 * narrower than the detail route.
 */
export function listPublicWorkshops(): Promise<WorkshopsListResponse> {
  return apiGet<WorkshopsListResponse>('/api/workshops');
}

/**
 * GET /api/workshops/{slug} — one workshop for the detail page (#0054,
 * PRD §7.3). Serves published AND canceled workshops (#0051's review
 * Ruling 2: "a canceled workshop stays visible with a clear cancellation
 * notice — people who saw the announcement will come looking, and a 404
 * tells them nothing"); a draft, or a slug with no matching row, both throw
 * ApiError(404) with a byte-identical body, so WorkshopDetail.svelte cannot
 * distinguish "exists but unpublished" from "never existed" and renders one
 * neutral not-found state for both. The /events/{slug} path itself is
 * always a KNOWN route (handlers.WorkshopDetailSlug matches on shape alone),
 * so the SPA still serves 200 and this component's own not-found state is
 * what the visitor sees — this route never falls through to the generic
 * NotFound view.
 */
export function getPublicWorkshop(slug: string): Promise<PublicWorkshop> {
  return apiGet<PublicWorkshop>(`/api/workshops/${encodeURIComponent(slug)}`);
}

/**
 * GET /api/archive — the public campaign archive index (#0123, PRD §6.8):
 * every SENT, published campaign, reverse chronological. Withheld and
 * unsent campaigns never appear here — see public_archive.go's own doc
 * comment.
 */
export function listArchive(): Promise<ArchiveListResponse> {
  return apiGet<ArchiveListResponse>('/api/archive');
}

/**
 * GET /api/archive/{slug} — one campaign's public web content (#0123). A
 * campaign that hasn't sent yet, or an unknown slug, both throw
 * ApiError(404), indistinguishably (public_archive.go's own doc comment).
 * A withheld campaign throws ApiError(410) — ArchiveEntry.svelte renders a
 * distinct "no longer available" state for that case, not the generic
 * not-found one, since it is a different fact (a deliberate retraction, not
 * "never existed").
 */
export function getArchiveEntry(slug: string): Promise<ArchiveDetail> {
  return apiGet<ArchiveDetail>(`/api/archive/${encodeURIComponent(slug)}`);
}

/**
 * POST /api/unsubscribe?token=... — the browser-driven confirm click on
 * /unsubscribe (#0034, #0036, PRD §6.5 path 1). This is the SAME route the
 * List-Unsubscribe header points a mail provider's automated POST at; a
 * person clicking the confirm button on the SPA's /unsubscribe view is the
 * other caller. Always resolves at 200 -- the server never distinguishes a
 * valid, unknown, expired, replayed, or already-complained token by status
 * code, only by the `message`/`no_op` fields in the body (see
 * internal/handlers/unsubscribe.go's package doc comment) -- so there is no
 * ApiError branch for a caller to catch here beyond an actual network
 * failure. `token` is passed through even when null/absent: the server's
 * missing-token branch answers the same neutral 200, so this view has
 * nothing to validate client-side (see lib/unsubscribe.ts's extractToken).
 */
export function unsubscribeOneClick(token: string | null): Promise<UnsubscribeResult> {
  const path = token ? `/api/unsubscribe?token=${encodeURIComponent(token)}` : '/api/unsubscribe';
  return apiPost<UnsubscribeResult>(path);
}

// ── Admin: workshops (#0051 API, #0052 admin UI) ─────────────────────────────

/**
 * The fields POST /admin/workshops accepts. `title` is the only field the
 * server requires (internal/handlers/admin_workshops.go's Create); a "slug"
 * field is deliberately absent here -- the server generates it, and a
 * request body carrying one is REJECTED with 400 (see that handler's
 * Create doc comment), and PATCH has no slug field at all, so nothing in
 * this module can ever send one. #0137 decided the slug stays
 * server-generated and immutable -- see lib/workshopAdmin.ts's header
 * comment for the full reasoning.
 */
export interface CreateWorkshopFields {
  event_type_id?: number;
  title: string;
  summary?: string;
  body_md?: string;
  starts_at?: string;
  ends_at?: string;
  /** Absent means the default venue on create and unchanged on patch; null means no location (#0617). */
  venue_id?: number | null;
  capacity?: number;
  signup_url?: string;
  cover_image?: string;
  /** The cover's alt text (#0572); '' clears it. */
  cover_alt?: string;
  interest_ids?: number[];
}

/**
 * The fields PATCH /admin/workshops/{id} accepts. Every field is optional --
 * an absent key leaves that column unchanged server-side (admin_workshops.go's
 * patchWorkshopRequest). `status` is the sole path to publish/unpublish/cancel
 * (workshops has no dedicated transition sub-routes, unlike campaigns).
 *
 * `capacity` is `number | null`, not `number` (#0146): the server decodes it
 * as `handlers.Optional[int]`, which reads an explicit JSON `null` as "clear
 * it" and treats the key's absence (this property simply omitted from the
 * object passed in) as "leave it alone" -- the same three-state distinction
 * every other field above gets from a plain `*T` on the Go side, which `int`
 * cannot express without this wrapper. See optional.go's doc comment.
 */
export interface PatchWorkshopFields {
  event_type_id?: number;
  title?: string;
  summary?: string;
  body_md?: string;
  starts_at?: string;
  ends_at?: string;
  /** Absent means the default venue on create and unchanged on patch; null means no location (#0617). */
  venue_id?: number | null;
  capacity?: number | null;
  signup_url?: string;
  cover_image?: string;
  /** The cover's alt text (#0572); '' clears it. */
  cover_alt?: string;
  status?: string;
  interest_ids?: number[];
  /** #0650: a Luma event link for the Luma check; '' clears it. */
  luma_pin_url?: string;
}

/** GET /admin/workshops — every workshop regardless of status, newest-created first (admin only). */
export function listAdminWorkshops(): Promise<AdminWorkshopsListResponse> {
  return apiGet<AdminWorkshopsListResponse>('/admin/workshops');
}

/** GET /admin/workshops/{id} — one workshop, with its interest_ids (admin only). */
export function getAdminWorkshop(id: number): Promise<AdminWorkshop> {
  return apiGet<AdminWorkshop>(`/admin/workshops/${id}`);
}

/** POST /admin/workshops — create a new draft workshop (admin only); the server generates the slug. */
export function createWorkshop(fields: CreateWorkshopFields): Promise<AdminWorkshop> {
  return apiPost<AdminWorkshop>('/admin/workshops', fields);
}

/**
 * PATCH /admin/workshops/{id} — content edit and/or status transition
 * (admin only). An omitted key is left alone server-side; an explicit `''`
 * on an optional string field clears it (#0139) --
 * WorkshopEditor.svelte/lib/workshopAdmin.ts's validateWorkshopForm always
 * sends the blanked-vs-unset distinction this way, never by omitting the
 * key.
 */
export function updateWorkshop(id: number, fields: PatchWorkshopFields): Promise<AdminWorkshop> {
  return apiPatch<AdminWorkshop>(`/admin/workshops/${id}`, fields);
}

/**
 * DELETE /admin/workshops/{id} (admin only). The server answers 409 when an
 * email_campaign still references this workshop (workshops.ErrHasCampaigns)
 * -- callers must handle that status as a real, expected outcome (see
 * WorkshopEditor.svelte), not a generic error toast.
 */
export function deleteWorkshop(id: number): Promise<{ message: string }> {
  return apiDelete<{ message: string }>(`/admin/workshops/${id}`);
}

/**
 * POST /admin/workshops/{id}/announce (#0056, admin only) — the
 * announce-to-list shortcut: creates and returns a new `draft` campaign
 * pre-filled from this workshop (subject, body, and interest targeting).
 * Never sends anything -- the returned campaign is exactly as editable as
 * one composed by hand in the Campaigns tab, and a repeat call creates a
 * SEPARATE draft rather than reusing/overwriting the first one.
 */
export function announceWorkshop(id: number): Promise<Campaign> {
  return apiPost<Campaign>(`/admin/workshops/${id}/announce`);
}

/**
 * POST /admin/workshops/{id}/preview (#0136, admin only) — renders the
 * workshop's STORED body_md through goldmark, mirroring previewCampaign
 * above. Accepts no body: the server structurally ignores any override
 * (there is no decodeJSON call in the handler at all), so the preview
 * always matches what publishing would render — see
 * WorkshopEditor.svelte's own comment on why it fetches this after Save
 * rather than rendering the unsaved buffer client-side.
 */
export function previewWorkshop(id: number): Promise<WorkshopPreviewResponse> {
  return apiPost<WorkshopPreviewResponse>(`/admin/workshops/${id}/preview`);
}

// ── Outreach (#0544) ────────────────────────────────────────────────────────

/** GET /admin/workshops/{id}/outreach — the panel view (always 200 for a known workshop). */
export function getWorkshopOutreach(workshopId: number): Promise<WorkshopOutreach> {
  return apiGet<WorkshopOutreach>(`/admin/workshops/${workshopId}/outreach`);
}

/** POST /admin/workshops/{id}/outreach — ensure the ShortLinks campaign and start outreach. */
export function startOutreach(workshopId: number): Promise<WorkshopOutreach> {
  return apiPost<WorkshopOutreach>(`/admin/workshops/${workshopId}/outreach`);
}

/** POST /admin/workshops/{id}/outreach/hand-links — make missing hand-posted links, and a draft with each where the wave is written (#0623). */
export function ensureOutreachHandLinks(workshopId: number): Promise<OutreachLinkReport> {
  return apiPost<OutreachLinkReport>(`/admin/workshops/${workshopId}/outreach/hand-links`);
}

/** POST /admin/workshops/{id}/outreach/listing-links — make the event's link for one listing site, once (#0758). */
export function ensureOutreachListingLink(workshopId: number, source: string): Promise<OutreachListingLinkReport> {
  return apiPost<OutreachListingLinkReport>(`/admin/workshops/${workshopId}/outreach/listing-links`, { source });
}

/** POST /admin/workshops/{id}/outreach/draft-all — draft every empty cell; never overwrites a post. */
export function draftAllOutreach(workshopId: number, waves: string[] = []): Promise<OutreachDraftAllResult> {
  // Announce is always drafted; `waves` adds the optional Reminder / Last call (#0574).
  return waves.length === 0
    ? apiPost<OutreachDraftAllResult>(`/admin/workshops/${workshopId}/outreach/draft-all`)
    : apiPost<OutreachDraftAllResult>(`/admin/workshops/${workshopId}/outreach/draft-all`, { waves });
}

/** POST /admin/workshops/{id}/outreach/reset (#0592) — remove the posts and flyers; 409 once anything is public. */
export function resetOutreach(workshopId: number): Promise<WorkshopOutreach> {
  return apiPost<WorkshopOutreach>(`/admin/workshops/${workshopId}/outreach/reset`);
}

/** GET /admin/outreach — every workshop that has outreach. */
/** `enabled_channels` (#0588) is the channels switched on in Settings. */
export function listOutreach(): Promise<{ outreach: OutreachSummary[]; enabled_channels?: string[] }> {
  return apiGet<{ outreach: OutreachSummary[]; enabled_channels?: string[] }>('/admin/outreach');
}

/** GET /admin/outreach-timeline (#0646): published events in the next 30 days with their posts. */
export function getOutreachTimeline(): Promise<OutreachTimeline> {
  return apiGet<OutreachTimeline>('/admin/outreach-timeline');
}

/**
 * GET /admin/outreach-luma (#0648): each upcoming published event against the
 * Luma calendar. The server reads Luma's feed; the browser never calls Luma.
 */
export function getOutreachLuma(): Promise<OutreachLuma> {
  return apiGet<OutreachLuma>('/admin/outreach-luma');
}

/** GET /admin/workshops/{id}/outreach/results — clicks from ShortLinks (#0546). Always 200 for a known workshop; `status` says whether the numbers are real. */
export function getWorkshopOutreachResults(workshopId: number): Promise<OutreachResults> {
  return apiGet<OutreachResults>(`/admin/workshops/${workshopId}/outreach/results`);
}

/** GET /admin/outreach-results — one row per workshop with outreach (#0546). */
export function listOutreachResults(): Promise<OutreachResultsSummary> {
  return apiGet<OutreachResultsSummary>('/admin/outreach-results');
}

/** POST /admin/outreach/{id}/posts — create a draft; an omitted body is generated server-side. */
export function createOutreachPost(
  outreachId: number,
  channel: string,
  wave: string,
  body?: string,
): Promise<OutreachPost> {
  return apiPost<OutreachPost>(`/admin/outreach/${outreachId}/posts`, body === undefined ? { channel, wave } : { channel, wave, body });
}

/** PATCH /admin/outreach-posts/{id} — edit the body, or regenerate it from the workshop. */
export function updateOutreachPost(id: number, change: { body: string; customized?: boolean } | { regenerate: true }): Promise<OutreachPost> {
  return apiPatch<OutreachPost>(`/admin/outreach-posts/${id}`, change);
}

/** PATCH /admin/outreach-posts/{id} (#0750): the same for an event's wave. */
export function setOutreachPostFeedHidden(id: number, hidden: boolean): Promise<OutreachPost> {
  return apiPatch<OutreachPost>(`/admin/outreach-posts/${id}`, { hide_from_feed: hidden });
}

/** POST /admin/outreach-posts/{id}/prepare — create the tracked short link (idempotent). */
export function prepareOutreachPost(id: number): Promise<OutreachPost> {
  return apiPost<OutreachPost>(`/admin/outreach-posts/${id}/prepare`);
}

/** POST /admin/outreach-posts/{id}/posted — record that the post went out, with an optional URL. */
export function markOutreachPosted(id: number, remoteUrl?: string): Promise<OutreachPost> {
  return apiPost<OutreachPost>(`/admin/outreach-posts/${id}/posted`, remoteUrl ? { remote_url: remoteUrl } : {});
}

/** POST /admin/outreach-posts/{id}/unmark (#0588) — take back a Mark posted on a hand-posted channel. */
export function unmarkOutreachPosted(id: number): Promise<OutreachPost> {
  return apiPost<OutreachPost>(`/admin/outreach-posts/${id}/unmark`);
}

/** POST /admin/outreach-posts/{id}/takedown (#0604) — delete a posted automatic post from its network and return it to draft. A post already deleted by hand counts as deleted. */
export function takedownOutreachPost(id: number): Promise<OutreachPost> {
  return apiPost<OutreachPost>(`/admin/outreach-posts/${id}/takedown`);
}

/** POST /admin/outreach-posts/{id}/send — Post now, or Retry for a failed post (#0545). */
export function sendOutreachPost(id: number): Promise<OutreachPost> {
  return apiPost<OutreachPost>(`/admin/outreach-posts/${id}/send`);
}

/** POST /admin/workshops/{id}/outreach/schedule — one time for a whole section's automatic posts (#0640); all or nothing on the server. */
export function scheduleOutreachSection(workshopId: number, wave: string, scheduledAt: string): Promise<OutreachSectionResult> {
  return apiPost<OutreachSectionResult>(`/admin/workshops/${workshopId}/outreach/schedule`, { wave, scheduled_at: scheduledAt });
}

/** POST /admin/workshops/{id}/outreach/unschedule — every scheduled automatic post of a section back to draft (#0640). */
export function unscheduleOutreachSection(workshopId: number, wave: string): Promise<OutreachSectionResult> {
  return apiPost<OutreachSectionResult>(`/admin/workshops/${workshopId}/outreach/unschedule`, { wave });
}

/** DELETE /admin/outreach-posts/{id} — delete a post that has not been posted. */
export function deleteOutreachPost(id: number): Promise<unknown> {
  return apiDelete<unknown>(`/admin/outreach-posts/${id}`);
}

// ── Outreach locations (#0548) ──────────────────────────────────────────────

/** GET /admin/outreach-locations — every saved flyer location. */
export function listOutreachLocations(): Promise<{ locations: OutreachLocation[] }> {
  return apiGet<{ locations: OutreachLocation[] }>('/admin/outreach-locations');
}

/** POST /admin/outreach-locations — create a location. */
export function createOutreachLocation(input: {
  name: string;
  code: string;
  address?: string;
  notes?: string;
  active?: boolean;
}): Promise<OutreachLocation> {
  return apiPost<OutreachLocation>('/admin/outreach-locations', input);
}

/** PATCH /admin/outreach-locations/{id} — any subset of the fields. */
export function updateOutreachLocation(
  id: number,
  patch: { name?: string; code?: string; address?: string; notes?: string; active?: boolean },
): Promise<OutreachLocation> {
  return apiPatch<OutreachLocation>(`/admin/outreach-locations/${id}`, patch);
}

/** DELETE /admin/outreach-locations/{id} — only while no flyer link uses it. */
export function deleteOutreachLocation(id: number): Promise<unknown> {
  return apiDelete<unknown>(`/admin/outreach-locations/${id}`);
}

// ── Outreach flyers (#0549) ─────────────────────────────────────────────────

/** GET /admin/outreach-flyers — every flyer, newest first. */
export function listOutreachFlyers(): Promise<{ flyers: FlyerRow[] }> {
  return apiGet<{ flyers: FlyerRow[] }>('/admin/outreach-flyers');
}

/** POST /admin/outreach-flyers — a new flyer for an outreach. */
export function createOutreachFlyer(input: {
  outreach_id: number;
  template?: FlyerTemplate;
  tagline?: string;
  photo?: string;
  focal_x?: number;
  focal_y?: number;
}): Promise<FlyerView> {
  return apiPost<FlyerView>('/admin/outreach-flyers', input);
}

/** GET /admin/outreach-flyers/{id}. */
export function getOutreachFlyer(id: number): Promise<FlyerView> {
  return apiGet<FlyerView>(`/admin/outreach-flyers/${id}`);
}

/** PATCH /admin/outreach-flyers/{id} — any subset of the design; photo "" clears it. */
export function updateOutreachFlyer(
  id: number,
  patch: {
    template?: FlyerTemplate;
    tagline?: string;
    description?: string;
    description_short?: string;
    title_position?: FlyerTitlePosition;
    photo?: string;
    focal_x?: number;
    focal_y?: number;
  },
): Promise<FlyerView> {
  return apiPatch<FlyerView>(`/admin/outreach-flyers/${id}`, patch);
}

/** PUT /admin/outreach-flyers/{id}/locations — replace the selection. */
export function setOutreachFlyerLocations(id: number, locations: { location_id: number; copies: number }[]): Promise<FlyerView> {
  return apiPut<FlyerView>(`/admin/outreach-flyers/${id}/locations`, { locations });
}

/** DELETE /admin/outreach-flyers/{id} — the shared links stay. */
export function deleteOutreachFlyer(id: number): Promise<unknown> {
  return apiDelete<unknown>(`/admin/outreach-flyers/${id}`);
}

/** POST /admin/outreach-flyers/{id}/generate — links and QR codes; resumable (see `remaining`). */
export function generateOutreachFlyer(id: number): Promise<FlyerView> {
  return apiPost<FlyerView>(`/admin/outreach-flyers/${id}/generate`);
}

/** POST /admin/outreach-flyer-links/{id}/put-up — mark a location's flyer put up (keeps the first date). */
export function markFlyerLinkPutUp(id: number): Promise<FlyerLinkInfo> {
  return apiPost<FlyerLinkInfo>(`/admin/outreach-flyer-links/${id}/put-up`);
}

/** DELETE /admin/outreach-flyer-links/{id}/put-up — undo a mis-click. */
export function clearFlyerLinkPutUp(id: number): Promise<FlyerLinkInfo> {
  return apiDelete<FlyerLinkInfo>(`/admin/outreach-flyer-links/${id}/put-up`);
}

// ── Outreach connections (#0564) ────────────────────────────────────────────

/** GET /admin/outreach-connections — state of the three groups; secrets are never included. */
export function getOutreachConnections(): Promise<OutreachConnections> {
  return apiGet<OutreachConnections>('/admin/outreach-connections');
}

/** PATCH /admin/outreach-connections — set fields, or clear one with an empty string. */
export function updateOutreachConnections(values: Record<string, string>): Promise<OutreachConnections> {
  return apiPatch<OutreachConnections>('/admin/outreach-connections', { values });
}

/** GET /admin/server-settings — the operational settings, each with its source. */
export function getServerSettings(): Promise<ServerSettings> {
  return apiGet<ServerSettings>('/admin/server-settings');
}

/** The admin's API tokens (#0652). */
export function listApiTokens(): Promise<ApiTokenList> {
  return apiGet<ApiTokenList>('/admin/api-tokens');
}

/** Creates an API token; the response's secret is shown once. A null expiresAt never expires. */
export function createApiToken(name: string, scopes: string[], expiresAt: string | null): Promise<CreatedApiToken> {
  return apiPost<CreatedApiToken>('/admin/api-tokens', { name, scopes, expires_at: expiresAt });
}

/** Revokes an API token; it stops working on its next request. */
export function revokeApiToken(id: number): Promise<{ token: ApiToken }> {
  return apiPost<{ token: ApiToken }>(`/admin/api-tokens/${id}/revoke`);
}

/** PATCH /admin/server-settings — set fields, or clear one with an empty string. */
export function updateServerSettings(values: Record<string, string>): Promise<ServerSettings> {
  return apiPatch<ServerSettings>('/admin/server-settings', { values });
}

/** POST /admin/outreach-connections/{group}/test — checks the saved values with a harmless read. */
export function testOutreachConnection(group: ConnectionGroup['name']): Promise<ConnectionTestResult> {
  return apiPost<ConnectionTestResult>(`/admin/outreach-connections/${group}/test`);
}

// ── Guide outreach (#0660) ──────────────────────────────────────────────────

/** GET /admin/guide-posts: topics, posts, channels and the defaults. */
export function listGuidePosts(): Promise<GuidePostsList> {
  return apiGet<GuidePostsList>('/admin/guide-posts');
}

/** GET /admin/guide-posts-overview: one row per guide, when it was last shared. */
export function getGuidePostsOverview(): Promise<GuidePostsOverview> {
  return apiGet<GuidePostsOverview>('/admin/guide-posts-overview');
}

/** POST /admin/guide-posts: a new draft; its short link is minted here. */
export function createGuidePost(req: {
  slug: string;
  channel: string;
  campaign: string;
  body: string;
  post_group: string;
}): Promise<GuidePostCreated> {
  return apiPost<GuidePostCreated>('/admin/guide-posts', req);
}

/** POST /admin/standalone-posts: a standalone draft (#0738); a tracked
 * link's short link is minted here. Every other action uses the
 * /admin/guide-posts/{id} helpers. */
export function createStandalonePost(req: {
  channel: string;
  body: string;
  link: string;
  track_link: boolean;
  campaign: string;
  post_group: string;
  /** #0780: a /media/ image and its alt text, both or neither. */
  image_path?: string;
  image_alt?: string;
}): Promise<GuidePostCreated> {
  return apiPost<GuidePostCreated>('/admin/standalone-posts', req);
}

/** PATCH /admin/guide-posts/{id}: edit the text. */
/** #0780: a standalone post's image change on PATCH: set it, or clear it. */
export type PostImageChange = { image_path: string; image_alt: string } | { clear_image: true };

export function updateGuidePost(id: number, body: string, image?: PostImageChange): Promise<GuidePost> {
  return apiPatch<GuidePost>(`/admin/guide-posts/${id}`, { body, ...(image ?? {}) });
}

/** PATCH /admin/guide-posts/{id} (#0750): hide the post from the website's Feed, or show it again. */
export function setGuidePostFeedHidden(id: number, hidden: boolean): Promise<GuidePost> {
  return apiPatch<GuidePost>(`/admin/guide-posts/${id}`, { hide_from_feed: hidden });
}

/** POST /admin/guide-posts/{id}/schedule. */
export function scheduleGuidePost(id: number, scheduledAt: string): Promise<GuidePost> {
  return apiPost<GuidePost>(`/admin/guide-posts/${id}/schedule`, { scheduled_at: scheduledAt });
}

/** POST /admin/guide-posts/{id}/unschedule. */
export function unscheduleGuidePost(id: number): Promise<GuidePost> {
  return apiPost<GuidePost>(`/admin/guide-posts/${id}/unschedule`);
}

/** POST /admin/guide-posts/{id}/send: post now, or retry a failed post. */
export function sendGuidePost(id: number): Promise<GuidePost> {
  return apiPost<GuidePost>(`/admin/guide-posts/${id}/send`);
}

/** POST /admin/guide-posts/{id}/again: a new draft with the same text under a campaign. */
export function copyGuidePost(id: number, campaign: string, postGroup?: string): Promise<GuidePostCreated> {
  const body = postGroup === undefined ? { campaign } : { campaign, post_group: postGroup };
  return apiPost<GuidePostCreated>(`/admin/guide-posts/${id}/again`, body);
}

/** DELETE /admin/guide-posts/{id}. */
export function deleteGuidePost(id: number): Promise<void> {
  return apiDelete<void>(`/admin/guide-posts/${id}`);
}
