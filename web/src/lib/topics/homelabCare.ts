// Homelab guides (#0760): logic for the backups demo (which disasters your
// copies survive) and the Home Assistant automation builder (a simulated
// evening). No DOM, no timers; the demos are thin views over these.

// ---------------------------------------------------------------- backups

export type Place = 'laptop' | 'homelab' | 'weekly' | 'safe' | 'offsite' | 'cloud';

/** How often a copy is brought up to date: the most you lose if it is the newest copy left (#0767). */
export type Every = 'day' | 'week' | 'month';

export const PLACES: readonly { id: Place; label: string; kind: string; away: boolean; every: Every | null; unplugged: boolean }[] = [
  { id: 'laptop', label: 'Your laptop', kind: 'the computer itself', away: false, every: null, unplugged: false },
  { id: 'homelab', label: 'Every night: the homelab machine', kind: 'another computer at home', away: false, every: 'day', unplugged: false },
  { id: 'weekly', label: 'Every week: a second drive, unplugged after', kind: 'an external drive', away: false, every: 'week', unplugged: true },
  { id: 'safe', label: 'Every month: a drive kept in a fireproof safe at home', kind: 'an external drive', away: false, every: 'month', unplugged: true },
  { id: 'offsite', label: 'Every month: a drive kept at a friend’s or a storage unit', kind: 'an external drive', away: true, every: 'month', unplugged: true },
  {
    id: 'cloud',
    label: 'Every night: an encrypted copy to the cloud or a friend’s homelab',
    kind: 'a copy over the internet',
    away: true,
    every: 'day',
    unplugged: false,
  },
];

export type Disaster = 'dead-drive' | 'stolen' | 'deleted' | 'ransomware' | 'fire';

export const DISASTERS: readonly { id: Disaster; label: string }[] = [
  { id: 'dead-drive', label: 'The laptop’s drive dies' },
  { id: 'stolen', label: 'The laptop is stolen' },
  { id: 'deleted', label: 'You delete a folder and notice a week later' },
  { id: 'ransomware', label: 'Ransomware scrambles the laptop' },
  { id: 'fire', label: 'A house fire' },
];

export type Outcome = 'safe' | 'risky' | 'lost';

/** How much work a disaster costs: the schedule of the freshest copy that survives. */
export type Loss = Every | 'all';

export const LOSS: Record<Loss, { short: string; sentence: string }> = {
  day: { short: 'a day', sentence: 'You lose at most a day of changes.' },
  week: { short: 'a week', sentence: 'You lose up to a week of changes.' },
  month: { short: 'a month', sentence: 'You lose up to a month of changes.' },
  all: { short: 'everything', sentence: 'You lose everything.' },
};

export interface Survival {
  disaster: Disaster;
  outcome: Outcome;
  savedBy: Place[];
  lose: Loss;
  why: string;
}

/** The freshest copy that survives sets how much you lose. */
export function lossOf(savedBy: readonly Place[]): Loss {
  const every = savedBy.map((p) => PLACES.find((x) => x.id === p)!.every);
  for (const e of ['day', 'week', 'month'] as const) if (every.includes(e)) return e;
  return 'all';
}

export function survive(d: Disaster, places: readonly Place[], versions: boolean): Survival {
  const has = (p: Place) => places.includes(p);
  const backups = PLACES.map((p) => p.id).filter((p) => p !== 'laptop' && has(p));
  const unplugged = PLACES.filter((p) => p.unplugged && has(p.id)).map((p) => p.id);
  const r = (outcome: Outcome, savedBy: Place[], why: string): Survival => ({ disaster: d, outcome, savedBy, lose: lossOf(savedBy), why });
  switch (d) {
    case 'dead-drive':
    case 'stolen':
      return backups.length > 0
        ? r('safe', backups, 'Any copy off the laptop brings your files back.')
        : r('lost', [], 'The laptop was the only copy.');
    case 'deleted':
      if (backups.length === 0) return r('lost', [], 'The laptop was the only copy.');
      if (versions) return r('safe', backups, 'Backup tools keep older versions, so last week’s copy is still there.');
      if (unplugged.length > 0) return r('risky', unplugged, 'Only if a drive was last updated before you deleted it.');
      return r('lost', [], 'A copy without older versions deletes the folder too.');
    case 'ransomware':
      if (backups.length === 0) return r('lost', [], 'The laptop was the only copy.');
      if (unplugged.length > 0) return r('safe', versions && has('cloud') ? [...unplugged, 'cloud'] : unplugged, 'An unplugged drive can’t be reached.');
      if (has('cloud') && versions) return r('safe', ['cloud'], 'The encrypted copy away from home keeps older versions from before the attack.');
      if (has('homelab') && versions)
        return r('risky', ['homelab'], 'Older versions usually survive, but anything the laptop can write to is a target.');
      return r('lost', [], 'Every copy the laptop could reach was scrambled too.');
    case 'fire': {
      const away = backups.filter((p) => PLACES.find((x) => x.id === p)!.away);
      if (away.length > 0) return r('safe', backups.filter((p) => p === 'safe' || away.includes(p)), 'A copy away from home survives the fire.');
      if (has('safe')) return r('safe', ['safe'], 'A drive in a fireproof safe rated for data survives the fire.');
      return r('lost', [], 'Every copy was in the house.');
    }
  }
}

/** For the picture: whether the disaster wrecks or reaches a copy you keep. */
export function destroyed(d: Disaster, p: Place, places: readonly Place[], s: Survival): boolean {
  if (!places.includes(p) || s.savedBy.includes(p)) return false;
  if (d === 'dead-drive' || d === 'stolen') return p === 'laptop';
  if (d === 'fire') return !PLACES.find((x) => x.id === p)!.away;
  return true;
}

export function rule321(places: readonly Place[]): { copies: number; kinds: number; away: number; met: boolean } {
  const chosen = PLACES.filter((p) => places.includes(p.id));
  const copies = chosen.length;
  const kinds = new Set(chosen.map((p) => p.kind)).size;
  const away = chosen.filter((p) => p.away).length;
  return { copies, kinds, away, met: copies >= 3 && kinds >= 2 && away >= 1 };
}

// ------------------------------------------------ Home Assistant automation

export type Trigger = 'sunset' | 'arrive' | 'door';
export type Condition = 'none' | 'after-10pm' | 'nobody-home';
export type Action = 'light' | 'notify';

export const TRIGGERS: readonly { id: Trigger; label: string; phrase: string }[] = [
  { id: 'sunset', label: 'Sunset', phrase: 'the sun sets' },
  { id: 'arrive', label: 'Someone arrives home', phrase: 'someone arrives home' },
  { id: 'door', label: 'The front door opens', phrase: 'the front door opens' },
];

export const CONDITIONS: readonly { id: Condition; label: string; phrase: string }[] = [
  { id: 'none', label: 'No condition', phrase: '' },
  { id: 'after-10pm', label: 'Only after 10 pm', phrase: 'it’s after 10 pm' },
  { id: 'nobody-home', label: 'Only when nobody is home', phrase: 'nobody is home' },
];

export const ACTIONS: readonly { id: Action; label: string; phrase: string }[] = [
  { id: 'light', label: 'Turn on the porch light', phrase: 'turn on the porch light' },
  { id: 'notify', label: 'Send a phone notification', phrase: 'send a notification to your phone' },
];

export interface EveningEvent {
  time: string;
  minutes: number;
  kind: 'leave' | 'sunset' | 'arrive' | 'door';
  label: string;
  homeAfter: boolean;
}

function ev(time: string, kind: EveningEvent['kind'], label: string, homeAfter: boolean): EveningEvent {
  const [h, m] = time.split(':').map(Number);
  return { time, minutes: h * 60 + m, kind, label, homeAfter };
}

/** A simulated evening; someone is home at the start. */
export const EVENING: readonly EveningEvent[] = [
  ev('17:30', 'leave', 'You leave for dinner', false),
  ev('18:05', 'sunset', 'Sunset', false),
  ev('18:40', 'door', 'Front door opens: the dog walker', false),
  ev('21:15', 'arrive', 'You arrive home', true),
  ev('21:16', 'door', 'Front door opens: you come in', true),
  ev('22:30', 'door', 'Front door opens: taking out the bins', true),
];

export interface Step {
  event: EveningEvent;
  matches: boolean;
  passes: boolean | null;
  fired: boolean;
  note: string;
}

function conditionHolds(c: Condition, e: EveningEvent): boolean {
  if (c === 'after-10pm') return e.minutes >= 22 * 60;
  if (c === 'nobody-home') return !e.homeAfter;
  return true;
}

export function runEvening(t: Trigger, c: Condition, a: Action): { steps: Step[]; fired: number; summary: string } {
  const actionLabel = ACTIONS.find((x) => x.id === a)!.label;
  const conditionLabel = CONDITIONS.find((x) => x.id === c)!.label;
  const steps = EVENING.map((event): Step => {
    const matches = event.kind === t;
    const passes = matches ? conditionHolds(c, event) : null;
    const fired = matches && passes === true;
    const note = fired ? `Runs: ${actionLabel}.` : matches ? `Stopped by the condition: ${conditionLabel}.` : '';
    return { event, matches, passes, fired, note };
  });
  const fired = steps.filter((s) => s.fired).length;
  const matched = steps.some((s) => s.matches);
  const summary =
    fired > 0 ? `Ran ${fired} time(s) this evening.` : matched ? 'Never ran: the condition stopped it every time.' : 'Never ran.';
  return { steps, fired, summary };
}
