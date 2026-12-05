// Homelab guides (#0759): Plex and Jellyfin verdicts, an Immich storage
// estimate and a small Syncthing sync model. Plain functions; the demos only
// draw what these return.

export type Tone = 'good' | 'meh' | 'bad';

// ---------------------------------------------------------------------------
// Part 1: Plex and Jellyfin

export type SituationId = 'tvHome' | 'phoneAway' | 'family' | 'noAccount' | 'oldTv' | 'cantPlay';
export const SITUATIONS: { id: SituationId; label: string }[] = [
  { id: 'tvHome', label: 'TV at home' },
  { id: 'phoneAway', label: 'Phone away from home' },
  { id: 'family', label: 'Family in another city' },
  { id: 'noAccount', label: 'No account with a company' },
  { id: 'oldTv', label: 'An old smart TV app' },
  { id: 'cantPlay', label: 'A file the player can’t play' },
];
export type BoxId = 'pi' | 'miniPc';
export const BOXES: { id: BoxId; label: string }[] = [
  { id: 'pi', label: 'Raspberry Pi' },
  { id: 'miniPc', label: 'Mini PC with built-in graphics' },
];
export interface Outcome {
  tone: Tone;
  free: boolean;
  text: string;
}
export interface MediaVerdict {
  title: string;
  body: string;
  plex: Outcome;
  jellyfin: Outcome;
}

const o = (tone: Tone, free: boolean, text: string): Outcome => ({ tone, free, text });

export function mediaVerdict(s: SituationId, plexPass: boolean, box: BoxId): MediaVerdict {
  switch (s) {
    case 'tvHome':
      return {
        title: 'At home, both are free',
        body: 'Both servers read the same Movies and Shows folders, so running both costs a little memory and processor, not a second copy of your library.',
        plex: o('good', true, 'Free at home. Plex has apps on nearly every TV and streaming stick.'),
        jellyfin: o('good', true, 'Free. Apps for Android TV, Fire TV, Roku and some smart TVs, or any web browser.'),
      };
    case 'phoneAway':
      return {
        title: plexPass ? 'Away from home: both work' : 'Away from home: Jellyfin over Tailscale is free',
        body: 'Outside your home network, Plex charges for streaming your own videos unless the server owner has Plex Pass. Jellyfin has no paid tier: reach it over Tailscale.',
        plex: plexPass
          ? o('good', true, 'Works: the server’s Plex Pass covers remote streaming.')
          : o('meh', false, 'Needs a Plex Pass on the server or a Remote Watch Pass for you.'),
        jellyfin: o('good', true, 'Free over Tailscale: your phone joins your home network privately.'),
      };
    case 'family':
      return {
        title: plexPass ? 'Family far away: Plex is easiest' : 'Family far away: Plex is easier, at a price',
        body: 'Plex’s sharing is built for this: invite them by email and they use the Plex app. With Jellyfin they need an account on your server and a way in.',
        plex: plexPass
          ? o('good', true, 'Free for them: the owner’s Plex Pass covers everyone the server is shared with.')
          : o('meh', false, 'Each of them needs their own Plex Pass or Remote Watch Pass.'),
        jellyfin: o('meh', true, 'Possible, but each of them needs Tailscale too, or you put the server on the internet yourself.'),
      };
    case 'noAccount':
      return {
        title: 'No company account: Jellyfin',
        body: 'Jellyfin is free and open source and keeps everything on your network.',
        plex: o('bad', true, 'Plex needs a Plex account to sign in, even at home.'),
        jellyfin: o('good', true, 'Accounts live on your own server. Nothing signs in to a company.'),
      };
    case 'oldTv':
      return {
        title: 'An old TV: Plex is more likely to have an app',
        body: 'Plex’s apps reach more TVs. Jellyfin also plays in any browser.',
        plex: o('good', true, 'Plex has apps for most TVs and sticks, older ones included.'),
        jellyfin: o('meh', true, 'Jellyfin’s TV apps cover fewer models. A cheap streaming stick fixes it.'),
      };
    case 'cantPlay': {
      if (box === 'pi') {
        const t = 'A Raspberry Pi can’t convert video fast enough to watch smoothly.';
        return {
          title: 'The server has to convert it, and a Pi can’t keep up',
          body: 'Direct play just sends the file and any box can do it. When the player can’t play the format, the server converts it on the fly, which takes a graphics chip built for it or a fast processor. Convert the file once ahead of time, or use a player that can play it.',
          plex: o('bad', true, t),
          jellyfin: o('bad', true, t),
        };
      }
      return {
        title: 'The server has to convert it: hardware transcoding helps',
        body: 'Direct play just sends the file. When the player can’t play the format, the server converts it on the fly; a mini PC’s built-in graphics can do that with hardware transcoding.',
        plex: plexPass
          ? o('good', true, 'Plex Pass turns on hardware transcoding: the graphics chip converts it.')
          : o('meh', true, 'Without Plex Pass, Plex converts with the processor only: slow on a small box.'),
        jellyfin: o('good', true, 'Hardware transcoding is free in Jellyfin.'),
      };
    }
  }
}

export function directPlay(s: SituationId): boolean {
  return s !== 'cantPlay';
}

// ---------------------------------------------------------------------------
// Part 1b: convert a .mkv once so the server can just send it (#0766).
// "As it is" is judged for a web browser, the pickiest common player, from
// Jellyfin's codec tables. Commands are one line so they paste the same into
// Terminal, PowerShell or a Linux shell.

export type VideoIn = 'h264' | 'hevc' | 'older';
export type AudioIn = 'aac' | 'ac3' | 'dts' | 'truehd';
export type SubsIn = 'none' | 'srt' | 'pgs';
export type Target = 'h264' | 'hevc';
export type ConvertKind = 'remux' | 'audio' | 'reencode';

export const VIDEO_IN: { id: VideoIn; label: string }[] = [
  { id: 'h264', label: 'H.264' },
  { id: 'hevc', label: 'HEVC (H.265)' },
  { id: 'older', label: 'Older: DivX or Xvid' },
];
export const AUDIO_IN: { id: AudioIn; label: string }[] = [
  { id: 'aac', label: 'AAC' },
  { id: 'ac3', label: 'Dolby Digital (AC-3)' },
  { id: 'dts', label: 'DTS' },
  { id: 'truehd', label: 'Dolby TrueHD' },
];
export const SUBS_IN: { id: SubsIn; label: string }[] = [
  { id: 'none', label: 'None' },
  { id: 'srt', label: 'Text (SRT)' },
  { id: 'pgs', label: 'Blu-ray pictures (PGS)' },
];
export const TARGETS: { id: Target; label: string }[] = [
  { id: 'h264', label: 'H.264: plays everywhere' },
  { id: 'hevc', label: 'HEVC: about half the size' },
];

export interface ConvertPlan {
  kind: ConvertKind;
  tone: Tone;
  title: string;
  before: string;
  body: string;
  handbrake: string;
  ffmpeg: string;
  subtitles: string | null;
}

const IN = '"Arrival (2016).mkv"';
const OUT = '"Arrival (2016).mp4"';

export function convertPlan(v: VideoIn, a: AudioIn, s: SubsIn, t: Target): ConvertPlan {
  const burn = s === 'pgs';
  const copyVideo = !burn && (v === 'h264' || v === t);
  const copyAudio = a === 'aac';
  const kind: ConvertKind = copyVideo ? (copyAudio ? 'remux' : 'audio') : 'reencode';

  let before: string;
  if (v === 'older') before = 'As it is: no web browser plays DivX or Xvid, so the server re-encodes the video every time you watch.';
  else if (v === 'hevc') before = 'As it is: many web browsers can’t play HEVC, so the server re-encodes the video every time you watch.';
  else if (burn) before = 'As it is: turn the subtitles on in a web browser and the server burns them into the video while you watch, the hardest work there is.';
  else if (!copyAudio) before = 'As it is: Chrome and Firefox can’t play the audio, so the server converts it while you watch. That is light work.';
  else before = 'As it is: it already plays almost everywhere. An .mp4 saves the server repackaging it.';

  const keepNote =
    v === 'h264' && t === 'hevc' && !burn
      ? ' It is already H.264, which plays everywhere, so keep it: re-encoding to HEVC saves space but takes far longer and loses a little quality.'
      : '';
  let title: string;
  let tone: Tone;
  let body: string;
  if (kind === 'remux') {
    [title, tone] = ['Remux: seconds, nothing lost', 'good'];
    body =
      (v === 'hevc'
        ? 'The HEVC video and AAC audio are copied into an .mp4 as they are: it takes seconds and loses nothing. Players that can’t play HEVC still need the server to convert it.'
        : 'The video and audio already play almost everywhere. Copying them into an .mp4 takes seconds and loses nothing.') + keepNote;
  } else if (kind === 'audio') {
    [title, tone] = ['Copy the video, convert the audio', 'good'];
    const name = AUDIO_IN.find((x) => x.id === a)!.label;
    body = `The video is copied as it is. ${name} becomes AAC stereo, which every player in Jellyfin’s tables can play, and converting audio is far quicker than re-encoding video.${keepNote}`;
  } else {
    [title, tone] = [`Re-encode to ${t === 'h264' ? 'H.264' : 'HEVC'}: slow, but only once`, 'meh'];
    const why = burn
      ? 'Blu-ray subtitles are pictures, and an .mp4 can’t hold them, so they are burned into the picture, which means re-encoding the video. Burned-in subtitles can’t be turned off.'
      : v === 'older'
        ? 'DivX and Xvid don’t play in browsers or on phones, so the video is re-encoded.'
        : 'HEVC plays in only some browsers, so it is re-encoded to H.264 to play everywhere.';
    body = `${why} It takes a long time on a small computer and loses a little quality, but you only do it once.`;
  }

  const handbrake =
    kind === 'reencode'
      ? (t === 'h264'
          ? 'Pick the General preset Fast 1080p30: H.264 and AAC stereo in an .mp4.'
          : 'Pick the General preset Fast 2160p60 4K HEVC: HEVC and AAC stereo in an .mp4. The numbers are a maximum, so a 1080p film stays 1080p.') +
        (burn ? ' On the Subtitles tab, add the subtitle track and turn on Burn In.' : '') +
        ' Turn on Web Optimized so it starts playing straight away.'
      : 'HandBrake always re-encodes the video, so use ffmpeg for this one.';

  const map = burn ? '-filter_complex "[0:v:0][0:s:0]overlay[v]" -map "[v]" -map 0:a:0' : '-map 0:v:0 -map 0:a:0';
  // A copied HEVC track gets the hev1 tag by default, and Apple asks for hvc1,
  // so -tag:v hvc1 relabels it without touching the video (#0766 review).
  const video = copyVideo
    ? v === 'hevc'
      ? '-c:v copy -tag:v hvc1'
      : '-c:v copy'
    : t === 'h264'
      ? '-c:v libx264 -crf 22 -preset medium -pix_fmt yuv420p'
      : '-c:v libx265 -crf 22 -preset medium -tag:v hvc1';
  const audio = copyAudio ? '-c:a copy' : '-c:a aac -ac 2 -b:a 192k';
  const ffmpeg = `ffmpeg -i ${IN} ${map} ${video} ${audio} -movflags +faststart ${OUT}`;
  const subtitles = s === 'srt' ? `ffmpeg -i ${IN} -map 0:s:0 "Arrival (2016).en.srt"` : null;

  return { kind, tone, title, before, body, handbrake, ffmpeg, subtitles };
}

// ---------------------------------------------------------------------------
// Part 2: Immich storage estimate (illustrative sizes)

export const PHOTO_MB = 4; // a typical phone photo
export const VIDEO_MB = 100; // a typical short phone clip, about a minute of 1080p
export const OVERHEAD = 1.15; // thumbnails and converted videos add 10–20% (Immich docs)
export const USABLE = 0.9; // keep 10% of the disk free
export const DISKS_TB = [0.5, 1, 2, 4, 8] as const;

export interface StorageInput {
  photosPerMonth: number;
  videosPerMonth: number;
  startGb: number;
  diskTb: number;
}
export interface StorageEstimate {
  gbPerYear: number;
  startGb: number;
  usableGb: number;
  years: number | null;
  full: boolean;
  title: string;
  tone: Tone;
  byYear: number[];
}

export function storageEstimate(i: StorageInput): StorageEstimate {
  const gbPerYear = ((i.photosPerMonth * PHOTO_MB + i.videosPerMonth * VIDEO_MB) * 12 * OVERHEAD) / 1000;
  const startGb = i.startGb * OVERHEAD;
  const usableGb = i.diskTb * 1000 * USABLE;
  const full = startGb > usableGb;
  const years = full ? 0 : gbPerYear === 0 ? null : (usableGb - startGb) / gbPerYear;
  const byYear = Array.from({ length: 11 }, (_, n) => startGb + gbPerYear * n);
  let title: string;
  let tone: Tone;
  if (full) [title, tone] = ['Already full', 'bad'];
  else if (years === null) [title, tone] = ['Never fills: nothing new is added', 'good'];
  else if (years < 2) [title, tone] = ['Fills within two years', 'bad'];
  else if (years < 5) [title, tone] = ['Fills in a few years', 'meh'];
  else [title, tone] = ['Room for years', 'good'];
  return { gbPerYear, startGb, usableGb, years, full, title, tone, byYear };
}

export function yearsLabel(years: number | null, full: boolean): string {
  if (full) return 'already full';
  if (years === null) return 'never';
  if (years < 1) return 'under a year';
  const n = Math.floor(years);
  return `about ${n} ${n === 1 ? 'year' : 'years'}`;
}

// ---------------------------------------------------------------------------
// Part 3: Syncthing sync model

export type DeviceId = 'laptop' | 'pc' | 'box';
// shortId: made-up first 7 characters of a device ID, used in conflict names
export const DEVICES: { id: DeviceId; label: string; shortId: string }[] = [
  { id: 'laptop', label: 'Mac', shortId: 'K3RQ7ZT' },
  { id: 'pc', label: 'Windows PC', shortId: 'P2WX4LM' },
  { id: 'box', label: 'Raspberry Pi', shortId: 'H7BN5QA' },
];
const ORDER: DeviceId[] = DEVICES.map((d) => d.id);
const label = (d: DeviceId) => DEVICES.find((x) => x.id === d)!.label;
// Every label is a proper noun, so it reads the same mid-sentence ("the Raspberry Pi").
const lower = (d: DeviceId) => label(d);

// history: own id and every ancestor id
export interface Version {
  id: number;
  by: DeviceId;
  at: number;
  history: number[];
}
// conflicts: conflict file names
export interface DeviceState {
  online: boolean;
  file: Version;
  conflicts: string[];
}
export interface SyncState {
  devices: Record<DeviceId, DeviceState>;
  clock: number;
  nextId: number;
  last: string;
}

// JSON copy, not structuredClone: the demo's state is a Svelte $state proxy,
// which structuredClone refuses.
function copy<T>(x: T): T {
  return JSON.parse(JSON.stringify(x)) as T;
}
function clone(s: SyncState): SyncState {
  return copy(s);
}

export function initialSync(): SyncState {
  const v: Version = { id: 0, by: 'laptop', at: 0, history: [0] };
  const dev = (): DeviceState => ({ online: true, file: { ...v, history: [...v.history] }, conflicts: [] });
  return { devices: { laptop: dev(), pc: dev(), box: dev() }, clock: 1, nextId: 1, last: 'Every device has the original notes.txt.' };
}

export function conflictName(loser: Version): string {
  const mins = 10 * 60 + loser.at;
  const hh = String(Math.floor(mins / 60) % 24).padStart(2, '0');
  const mm = String(mins % 60).padStart(2, '0');
  const short = DEVICES.find((d) => d.id === loser.by)!.shortId;
  return `notes.sync-conflict-20261203-${hh}${mm}00-${short}.txt`;
}

// Merges every pair of online devices until nothing changes. Returns a new
// state and the devices whose file changed.
function merge(s: SyncState): { state: SyncState; got: DeviceId[] } {
  const n = clone(s);
  const got = new Set<DeviceId>();
  let changed = true;
  while (changed) {
    changed = false;
    for (let i = 0; i < ORDER.length; i++) {
      for (let j = i + 1; j < ORDER.length; j++) {
        const a = n.devices[ORDER[i]];
        const b = n.devices[ORDER[j]];
        if (!a.online || !b.online) continue;
        if (a.file.id !== b.file.id) {
          if (b.file.history.includes(a.file.id)) {
            a.file = copy(b.file);
            got.add(ORDER[i]);
          } else if (a.file.history.includes(b.file.id)) {
            b.file = copy(a.file);
            got.add(ORDER[j]);
          } else {
            // Diverged: later edit wins; tie goes to the device later in DEVICES.
            const bWins = b.file.at >= a.file.at;
            const winner = bWins ? b.file : a.file;
            const loser = bWins ? a.file : b.file;
            const name = conflictName(loser);
            for (const d of [a, b]) if (!d.conflicts.includes(name)) d.conflicts.push(name);
            if (bWins) {
              a.file = copy(winner);
              got.add(ORDER[i]);
            } else {
              b.file = copy(winner);
              got.add(ORDER[j]);
            }
          }
          changed = true;
        }
        const union = [...new Set([...a.conflicts, ...b.conflicts])].sort();
        if (union.length !== a.conflicts.length || union.length !== b.conflicts.length) changed = true;
        a.conflicts = [...union];
        b.conflicts = [...union];
      }
    }
  }
  return { state: n, got: ORDER.filter((d) => got.has(d)) };
}

export function syncAll(s: SyncState): SyncState {
  return merge(s).state;
}

export function editOn(s: SyncState, d: DeviceId): SyncState {
  const n = clone(s);
  const old = n.devices[d].file;
  const id = n.nextId;
  n.devices[d].file = { id, by: d, at: n.clock, history: [...old.history, id] };
  n.clock += 1;
  n.nextId += 1;
  const { state, got } = merge(n);
  const others = got.filter((x) => x !== d);
  state.last =
    `${label(d)} edited notes.txt` +
    (others.length ? ` and it synced to the ${others.map(lower).join(' and the ')}.` : state.devices[d].online ? '.' : ' while offline.');
  return state;
}

export function setOnline(s: SyncState, d: DeviceId, on: boolean): SyncState {
  const n = clone(s);
  n.devices[d].online = on;
  const { state, got } = merge(n);
  if (!on) state.last = `${label(d)} went offline.`;
  else if (got.includes(d)) state.last = `${label(d)} came online and got the ${lower(state.devices[d].file.by)}’s edit.`;
  else if (got.length) state.last = `${label(d)} came online and sent its copy to the ${got.map(lower).join(' and the ')}.`;
  else state.last = `${label(d)} came online.`;
  return state;
}

export interface SyncSummary {
  title: string;
  tone: Tone;
  body: string;
  behind: DeviceId[];
}

export function summarize(s: SyncState): SyncSummary {
  const all = ORDER.map((d) => s.devices[d]);
  if (all.some((d) => d.conflicts.length > 0)) {
    return {
      title: 'Conflict: both edits kept',
      tone: 'meh',
      body: 'Two devices changed notes.txt while they couldn’t reach each other. Syncthing keeps the newer edit as notes.txt and renames the older one to a .sync-conflict file on every device. Open both and merge them by hand.',
      behind: [],
    };
  }
  const newest = Math.max(...all.map((d) => d.file.id));
  const head = all.find((d) => d.file.id === newest)!.file;
  // A device whose edit the newest version does not include has diverged: a
  // conflict file appears when the two next reach each other.
  const diverged = ORDER.filter((d) => !head.history.includes(s.devices[d].file.id));
  if (diverged.length) {
    const authors = [...new Set(diverged.map((d) => s.devices[d].file.by))].map((d) => `the ${lower(d)}’s`).join(' and ');
    return {
      title: 'A conflict is coming',
      tone: 'meh',
      body: `${authors.charAt(0).toUpperCase() + authors.slice(1)} edit and the ${lower(head.by)}’s edit were made out of reach of each other. When devices holding them next connect, Syncthing keeps the newer edit and saves the older one as a .sync-conflict file.`,
      behind: diverged,
    };
  }
  const behind = ORDER.filter((d) => s.devices[d].file.id !== newest);
  if (behind.length) {
    const names = behind.map((d) => `the ${lower(d)}`);
    const who = names.length === 1 ? names[0] : `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`;
    const verb = names.length === 1 ? 'still has an older copy' : 'still have an older copy';
    const cap = who.charAt(0).toUpperCase() + who.slice(1);
    return {
      title: 'Not in sync yet',
      tone: 'meh',
      body: `${cap} ${verb}. ${names.length === 1 ? 'It catches' : 'They catch'} up the next time ${names.length === 1 ? 'it' : 'they'} can reach a device that has the new one.`,
      behind,
    };
  }
  return { title: 'All in sync', tone: 'good', body: 'Every device has the same notes.txt.', behind: [] };
}
