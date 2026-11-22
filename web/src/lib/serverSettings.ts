// Pure logic for the Server settings area of admin Settings. Kept out of the
// component so it is unit-testable without a DOM.

import type { ServerSettingField, ServerSettingGroup, ServerSettingGroupName } from './types';

export const GROUP_LABELS: Record<ServerSettingGroupName, string> = {
  media: 'Media',
  email: 'Email',
  ses: 'Amazon SES',
  sending: 'Sending',
  outreach: 'Outreach',
};

export const FIELD_LABELS: Record<string, { label: string; placeholder: string; help: string }> = {
  media_dir: {
    label: 'Media directory',
    placeholder: '/var/www/media',
    help: 'Where uploaded images are written. The service must be able to write to it.',
  },
  email_from: {
    label: 'From address',
    placeholder: 'Open Circuit SF <contact@mailing.opencircuitsf.com>',
    help: 'Must be on a verified SES identity.',
  },
  email_reply_to: {
    label: 'Reply-To address',
    placeholder: 'contact@opencircuitsf.com',
    help: 'Where replies to list mail go.',
  },
  email_list_domain: {
    label: 'List-Unsubscribe domain',
    placeholder: 'lists.opencircuitsf.com',
    help: 'A subdomain whose mail is routed to SES. Never the bare domain.',
  },
  ses_sandbox: {
    label: 'SES sandbox',
    placeholder: '',
    help: 'Only changes the dashboard warning; it does not change how mail is sent.',
  },
  ses_inbound_bucket: {
    label: 'Inbound mail bucket',
    placeholder: 'opencircuitsf-inbound',
    help: 'The S3 bucket inbound unsubscribe mail is stored in.',
  },
  send_batch_size: {
    label: 'Send batch size',
    placeholder: '50',
    help: 'Recipients claimed per batch, 1 to 500.',
  },
  bluesky_card_url: {
    label: 'Bluesky card link',
    placeholder: '',
    help: 'Where the link card on a Bluesky post points. Short link: tracked by ShortLinks, but the card footer shows go.opencircuitsf.com. Event page: the card footer shows opencircuitsf.com, but clicks are not tracked.',
  },
  outreach_hashtags: {
    label: 'Outreach hashtags',
    placeholder: '#sanfrancisco #electronics',
    help: 'Appended to new drafts on their own line. Up to 6, each # followed by up to 40 letters or digits. Any case works; lowercase is the usual style (#sanfrancisco).',
  },
  outreach_channels: {
    label: 'Channels',
    placeholder: '',
    help: 'Channels outreach drafts, counts and shows. A channel that is off is left out of Draft all, the summary line, results and the hand-posted rows; its drafts are kept and return if you switch it on again. A post already scheduled or posted there stays shown, so nothing goes out unseen. Every channel starts on. Instagram, TikTok and YouTube Shorts are posted by hand.',
  },
  luma_calendar_id: {
    label: 'Luma calendar',
    placeholder: 'cal-UIMZwzLquNDI2DB',
    help: 'The Luma calendar Outreach compares events with, read from its public calendar feed. Paste the calendar id (cal-…) or its iCal link. Type off to turn the check off.',
  },
  outreach_post_hour: {
    label: 'Suggested posting hour',
    placeholder: '10',
    help: 'The hour of day (0 to 23, Pacific time) Reminder and Final posts are suggested for.',
  },
};

/** The outreach channels in display order, as internal/serversettings spells them. */
export const OUTREACH_CHANNEL_CHOICES: readonly { name: string; label: string }[] = [
  { name: 'bluesky', label: 'Bluesky' },
  { name: 'mastodon', label: 'Mastodon' },
  { name: 'discord', label: 'Discord' },
  { name: 'instagram', label: 'Instagram' },
  { name: 'tiktok', label: 'TikTok' },
  { name: 'youtube', label: 'YouTube Shorts' },
];

/** The channel names a comma list switches on, in display order; unknown entries are ignored. */
export function channelsOn(csv: string): string[] {
  const want = new Set(csv.split(',').map((s) => s.trim().toLowerCase()));
  return OUTREACH_CHANNEL_CHOICES.filter((c) => want.has(c.name)).map((c) => c.name);
}

/** The comma list after switching one channel on or off, in display order. */
export function toggleChannel(csv: string, name: string, on: boolean): string {
  const set = new Set(channelsOn(csv));
  if (on) set.add(name);
  else set.delete(name);
  return OUTREACH_CHANNEL_CHOICES.filter((c) => set.has(c.name))
    .map((c) => c.name)
    .join(',');
}

export const PRECEDENCE_NOTE =
  'A value saved here overrides the matching environment variable. Clear a saved value to fall back to the environment variable or the default.';
export const RESTART_NOTE = 'Takes effect after the service restarts (for example, at the next deploy).';
export const PENDING_NOTE = 'Saved. The running service still uses the previous value until it restarts.';
export const LIVE_NOTE = 'Takes effect immediately.';

/** How a section's saved changes take effect. */
export type ApplyKind = 'immediate' | 'deploy' | 'mixed';

/** Words for the section badge. */
export function applyBadgeText(kind: ApplyKind): string {
  return kind === 'immediate' ? 'Applies immediately' : kind === 'deploy' ? 'Applies at next deploy' : 'Some fields apply at next deploy';
}

/** One badge for a section: all live, all restart-bound, or a mix. */
export function applyKind(fields: readonly { restart_required: boolean }[]): ApplyKind {
  const n = fields.filter((f) => f.restart_required).length;
  return n === 0 ? 'immediate' : n === fields.length ? 'deploy' : 'mixed';
}

/** The starting draft for a group: saved values only, everything else blank. */
export function initialDraft(group: ServerSettingGroup): Record<string, string> {
  const draft: Record<string, string> = {};
  for (const f of group.fields) {
    draft[f.key] = f.source === 'database' ? f.value : '';
  }
  return draft;
}

/**
 * The PATCH values for a group's edited draft. A field is sent when its
 * trimmed draft differs from the starting one; blank means clear, and is only
 * sent when there is a saved value to clear.
 */
export function buildPatch(group: ServerSettingGroup, draft: Record<string, string>): Record<string, string> {
  const start = initialDraft(group);
  const patch: Record<string, string> = {};
  for (const f of group.fields) {
    const typed = String(draft[f.key] ?? '').trim();
    if (typed === (start[f.key] ?? '')) continue;
    if (typed === '' && f.source !== 'database') continue;
    patch[f.key] = typed;
  }
  return patch;
}

/** A client-side hint mirroring the server's rules. The server stays authoritative. */
export function fieldHint(key: string, value: string): string | null {
  const v = String(value ?? '').trim();
  if (v === '') return null;
  switch (key) {
    case 'media_dir':
      return !v.startsWith('/') || v.replace(/\/+$/, '') === ''
        ? 'Must be an absolute directory path other than /.'
        : null;
    case 'send_batch_size': {
      const n = Number(v);
      return /^\d+$/.test(v) && n >= 1 && n <= 500 ? null : 'Must be a whole number from 1 to 500.';
    }
    case 'outreach_post_hour': {
      const n = Number(v);
      return /^\d+$/.test(v) && n >= 0 && n <= 23 ? null : 'Must be a whole hour from 0 to 23.';
    }
    case 'outreach_channels':
      return channelsOn(v).length > 0 ? null : 'Turn on at least one channel.';
    case 'luma_calendar_id':
      return lumaCalendarOK(v) ? null : 'Must be a Luma calendar id (cal-…), its iCal link, or off.';
    case 'outreach_hashtags': {
      const tags = v.split(/\s+/);
      return tags.length <= 6 && tags.every((x) => /^#[\p{L}\p{N}]{1,40}$/u.test(x) && /\p{L}/u.test(x))
        ? null
        : 'Up to 6 hashtags, each # followed by up to 40 letters or digits (not digits alone).';
    }
    case 'email_list_domain':
      return v.replace(/\.$/, '').split('.').length >= 3
        ? null
        : 'Must be a mail subdomain such as lists.example.org, never a bare domain.';
    default:
      return null;
  }
}

/** Whether a field is currently saved and therefore clearable. */
export function isSaved(f: ServerSettingField): boolean {
  return f.source === 'database';
}

const LUMA_CALENDAR_ID = /^cal-[A-Za-z0-9]{4,64}$/;

/** Mirrors internal/serversettings: "off", a calendar id, or a link whose id parameter is one (#0648). */
function lumaCalendarOK(v: string): boolean {
  if (v.toLowerCase() === 'off' || LUMA_CALENDAR_ID.test(v)) return true;
  if (!/^http/i.test(v)) return false;
  try {
    return LUMA_CALENDAR_ID.test(new URL(v).searchParams.get('id') ?? '');
  } catch {
    return false;
  }
}
