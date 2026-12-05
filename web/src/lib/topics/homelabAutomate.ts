// Homelab: local-first devices, sensors, history to automations (#0762). Logic
// for three guides: homelab-local-first-devices (LocalFirstDemo.svelte),
// homelab-sensors-at-home (SensorPlacementDemo.svelte) and
// homelab-history-to-automations (HistoryPatternDemo.svelte). Plain functions,
// no DOM, no timers, no Math.random; the demos only draw what these return.
// Every device, reading and day is simulated; the facts follow the sources
// listed under #0762's Plan.

import { formatTemp, type TempUnit } from '../temperature';

// ------------------------------------------------------------ 1. local first

export type DeviceId = 'light' | 'door' | 'thermostat' | 'plug';
export type LinkKind = 'cloud' | 'local';
export interface SmartDevice {
  id: DeviceId;
  label: string;
  cloud: string;
  local: string;
}

export const DEVICES: readonly SmartDevice[] = [
  {
    id: 'light',
    label: 'Hallway light',
    cloud: 'A Wi-Fi bulb that only works through its maker’s app',
    local: 'A Zigbee bulb, talking to the USB radio on your homelab',
  },
  { id: 'door', label: 'Front door sensor', cloud: 'A Wi-Fi sensor that reports to its maker’s server', local: 'A Zigbee door sensor' },
  {
    id: 'thermostat',
    label: 'Thermostat',
    cloud: 'A thermostat you can only reach through its maker’s app',
    local: 'A Matter thermostat on your Wi-Fi or Thread network',
  },
  { id: 'plug', label: 'Smart plug', cloud: 'A cloud-only Wi-Fi plug', local: 'A Wi-Fi plug running ESPHome' },
];

export const DEFAULT_LINKS: Record<DeviceId, LinkKind> = { light: 'cloud', door: 'local', thermostat: 'cloud', plug: 'local' };

export type Outage = 'normal' | 'internet' | 'shutdown';
export const OUTAGES: readonly { id: Outage; label: string }[] = [
  { id: 'normal', label: 'Everything normal' },
  { id: 'internet', label: 'The internet goes down' },
  { id: 'shutdown', label: 'A maker shuts down its servers' },
];

export interface HouseRule {
  id: string;
  label: string;
  needs: DeviceId[];
}
export const HOUSE_RULES: readonly HouseRule[] = [
  { id: 'door-light', label: 'When the front door opens after dark, turn on the hallway light', needs: ['door', 'light'] },
  { id: 'night-heat', label: 'At 11 pm, turn the heating down', needs: ['thermostat'] },
  { id: 'heater-off', label: 'Two hours after the plug turns on, turn it off', needs: ['plug'] },
];

export function deviceWorks(link: LinkKind, outage: Outage): boolean {
  return link === 'local' || outage === 'normal';
}

export function devicePath(link: LinkKind): string {
  return link === 'local' ? 'device → homelab, inside the house' : 'device → router → internet → maker’s server → back again';
}

export interface HouseResult {
  tone: 'good' | 'meh' | 'bad';
  title: string;
  story: string;
  working: DeviceId[];
  broken: DeviceId[];
  rules: { id: string; label: string; ok: boolean }[];
}

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

export function houseResult(links: Record<DeviceId, LinkKind>, outage: Outage): HouseResult {
  const working = DEVICES.filter((d) => deviceWorks(links[d.id], outage)).map((d) => d.id);
  const broken = DEVICES.filter((d) => !deviceWorks(links[d.id], outage)).map((d) => d.id);
  const rules = HOUSE_RULES.map((r) => ({ id: r.id, label: r.label, ok: r.needs.every((n) => working.includes(n)) }));
  const cloud = DEVICES.filter((d) => links[d.id] === 'cloud').length;
  const base = { working, broken, rules };
  if (outage === 'normal') {
    if (cloud === 0) {
      return { ...base, tone: 'good', title: 'Working, and nothing leaves the house', story: 'Every press goes from the device to your homelab and back, in the same room.' };
    }
    return {
      ...base,
      tone: 'meh',
      title: 'Working, by way of someone else’s server',
      story: `It all works today, but ${cloud === 1 ? '1 device sends' : `${cloud} devices send`} every press out to the internet and back. That adds a delay, and it stops when the internet or the company does.`,
    };
  }
  if (broken.length === 0) {
    return { ...base, tone: 'good', title: 'Still working: everything is local', story: 'Your homelab and its devices never needed the internet.' };
  }
  const title = `${broken.length} of ${DEVICES.length} devices stopped answering`;
  const story =
    outage === 'internet'
      ? 'The cloud-only devices come back when the internet does. Until then, nothing at home can reach them.'
      : 'When a company turns its servers off for good, devices that needed them stay dead. Insteon users found this out in April 2022.';
  return { ...base, tone: 'bad', title, story };
}

// ------------------------------------------------------------ 2. sensor placement

export type QuestionId = 'home' | 'window' | 'door' | 'laundry' | 'warm' | 'leak' | 'dark';
export const QUESTIONS: readonly { id: QuestionId; text: string }[] = [
  { id: 'home', text: 'Is anyone home?' },
  { id: 'window', text: 'Did I leave a window open?' },
  { id: 'door', text: 'Is the front door open?' },
  { id: 'laundry', text: 'Is the laundry done?' },
  { id: 'warm', text: 'Is the bedroom too warm to sleep?' },
  { id: 'leak', text: 'Is anything leaking?' },
  { id: 'dark', text: 'Is it dark in here?' },
];

export type SensorId = 'temp' | 'motion' | 'contact' | 'leak' | 'power' | 'light';
export interface Spot {
  id: string;
  label: string;
  x: number;
  y: number;
  answers: QuestionId[];
  warning?: string;
}
export interface Sensor {
  id: SensorId;
  label: string;
  mark: string;
  power: string;
  spots: readonly Spot[];
}

// Floor plan 400×220: hall (x 10–110), living room (x 110–270, y 10–120),
// bedroom (x 270–390, y 10–120), kitchen and laundry (x 110–390, y 120–210).
export const SENSORS: readonly Sensor[] = [
  {
    id: 'temp',
    label: 'Temperature and humidity',
    mark: 'T',
    power: 'Battery; lasts a year or more',
    spots: [
      { id: 'bedroom', label: 'Bedroom wall, out of the sun', x: 300, y: 80, answers: ['warm'] },
      { id: 'sill', label: 'Sunny bedroom windowsill', x: 340, y: 22, answers: [], warning: 'In the afternoon sun it reads hot when the room isn’t.' },
    ],
  },
  {
    id: 'motion',
    label: 'Motion',
    mark: 'M',
    power: 'Battery or USB',
    spots: [
      { id: 'hall', label: 'Hallway, facing the front door', x: 60, y: 60, answers: ['home'] },
      {
        id: 'window',
        label: 'Living room, facing the window',
        x: 190,
        y: 25,
        answers: [],
        warning: 'Sunlight and cars passing outside can set it off; it should face the room, not the glass.',
      },
    ],
  },
  {
    id: 'contact',
    label: 'Door or window contact',
    mark: 'C',
    power: 'Battery; lasts a year or more',
    spots: [
      { id: 'front', label: 'Front door', x: 22, y: 150, answers: ['door', 'home'] },
      { id: 'bedroom-window', label: 'Bedroom window', x: 375, y: 40, answers: ['window'] },
    ],
  },
  {
    id: 'leak',
    label: 'Water leak',
    mark: 'W',
    power: 'Battery',
    spots: [
      { id: 'sink', label: 'On the floor under the kitchen sink', x: 150, y: 195, answers: ['leak'] },
      {
        id: 'shelf',
        label: 'On the shelf above the washer',
        x: 330,
        y: 140,
        answers: [],
        warning: 'Water runs down to the floor; up on a shelf it stays dry and never notices.',
      },
    ],
  },
  {
    id: 'power',
    label: 'Smart plug that measures power',
    mark: 'P',
    power: 'Plugged in',
    spots: [
      { id: 'washer', label: 'The washing machine’s socket', x: 360, y: 190, answers: ['laundry'] },
      {
        id: 'heater',
        label: 'A space heater',
        x: 240,
        y: 100,
        answers: [],
        warning: 'A space heater can draw close to a plug’s limit for hours. Plug it straight into the wall.',
      },
    ],
  },
  {
    id: 'light',
    label: 'Light level',
    mark: 'L',
    power: 'Battery or USB',
    spots: [
      { id: 'living', label: 'Living room, away from the lamps', x: 150, y: 80, answers: ['dark'] },
      {
        id: 'lamp',
        label: 'Right under a lamp',
        x: 250,
        y: 30,
        answers: [],
        warning: 'It sees its own lamp: the lamp turns on, it reads bright, and the lamp turns off again.',
      },
    ],
  },
];

export const DEFAULT_PLACED: Record<SensorId, string> = { temp: 'bedroom', motion: 'window', contact: 'none', leak: 'none', power: 'none', light: 'none' };

export function placementResult(placed: Record<SensorId, string>): {
  tone: 'good' | 'meh' | 'bad';
  title: string;
  answered: QuestionId[];
  unanswered: QuestionId[];
  warnings: string[];
} {
  const got = new Set<QuestionId>();
  const warnings: string[] = [];
  for (const s of SENSORS) {
    const spot = s.spots.find((p) => p.id === placed[s.id]);
    if (!spot) continue;
    spot.answers.forEach((a) => got.add(a));
    if (spot.warning) warnings.push(spot.warning);
  }
  const answered = QUESTIONS.filter((q) => got.has(q.id)).map((q) => q.id);
  const unanswered = QUESTIONS.filter((q) => !got.has(q.id)).map((q) => q.id);
  const tone = warnings.length > 0 ? 'bad' : answered.length < 4 ? 'meh' : 'good';
  return { tone, title: `${answered.length} of ${QUESTIONS.length} everyday questions answered`, answered, unanswered, warnings };
}

// ------------------------------------------------------------ 3a. a week of history

export type SeriesId = 'washer' | 'hallway' | 'bedroom';
export const HOURS = 168;
export const DAY_NAMES = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];
export interface Series {
  id: SeriesId;
  label: string;
  unit: 'W' | 'motions' | 'temp';
  max: number;
}
export const SERIES: readonly Series[] = [
  { id: 'washer', label: 'Washing machine power (watts)', unit: 'W', max: 500 },
  { id: 'hallway', label: 'Hallway motion (per hour)', unit: 'motions', max: 10 },
  { id: 'bedroom', label: 'Bedroom temperature', unit: 'temp', max: 30 },
];

// Washer loads: [day, first hour]; each runs two hours (420 W, then 380 W).
const LOADS: readonly [number, number][] = [
  [2, 19],
  [5, 10],
  [5, 14],
];
const BEDROOM_OFFSET = [0, 0.5, -0.5, 1, 0, 0.5, -1];
const HALLWAY_WEEKDAY: Record<number, number> = { 7: 9, 8: 4, 18: 5, 19: 3, 22: 2 };

function seriesValue(id: SeriesId, i: number): number {
  const day = Math.floor(i / 24);
  const h = i % 24;
  if (id === 'washer') {
    for (const [d, start] of LOADS) {
      if (i === d * 24 + start) return 420;
      if (i === d * 24 + start + 1) return 380;
    }
    return 1;
  }
  if (id === 'hallway') {
    if (day < 5) return HALLWAY_WEEKDAY[h] ?? 0;
    return h >= 9 && h <= 20 ? 2 : 0;
  }
  return 20 + Math.max(0, 7 * (1 - Math.abs(h - 16) / 4)) + BEDROOM_OFFSET[day];
}

export function weekSeries(id: SeriesId): number[] {
  return Array.from({ length: HOURS }, (_, i) => seriesValue(id, i));
}

export function isPatternHour(id: SeriesId, i: number): boolean {
  if (id === 'washer') return LOADS.some(([d, start]) => i === d * 24 + start + 2);
  if (id === 'hallway') return Math.floor(i / 24) < 5 && i % 24 === 7;
  return seriesValue('bedroom', i) >= 26;
}

export function seriesStory(id: SeriesId, unit: TempUnit): { pattern: string; when: string; andIf: string; then: string } {
  if (id === 'washer') {
    return {
      pattern: 'Every load ends the same way: hundreds of watts, then almost nothing, and it stays there.',
      when: 'the washer’s power stays under 5 watts for a few minutes',
      andIf: 'it was running before that',
      then: 'send your phone a note: the laundry is done',
    };
  }
  if (id === 'hallway') {
    return {
      pattern: 'On weekdays the hallway gets busy at 7 am, every day.',
      when: 'there’s motion in the hallway',
      andIf: 'it’s a weekday morning and still dark outside',
      then: 'turn the hallway light on, dimmed',
    };
  }
  const t = formatTemp(26, unit);
  return {
    pattern: `The bedroom passes ${t} most afternoons around 4 pm.`,
    when: `the bedroom passes ${t}`,
    andIf: 'someone is home',
    then: 'turn on the bedroom fan',
  };
}

// ------------------------------------------------------------ 3b. putting data points together

export type DayKind = 'leave' | 'arrive' | 'sunset';
export interface DayEvent {
  minutes: number;
  kind: DayKind;
  label: string;
  wanted: boolean;
  wrong: string;
}
export const SUNSET_MIN = 16 * 60 + 55;

export const DAY: readonly DayEvent[] = [
  { minutes: 7 * 60 + 50, kind: 'leave', label: 'You leave for work', wanted: false, wrong: 'you just left' },
  { minutes: 12 * 60 + 30, kind: 'arrive', label: 'You come home for lunch', wanted: false, wrong: 'it’s the middle of the day' },
  { minutes: 13 * 60 + 15, kind: 'leave', label: 'You head back to work', wanted: false, wrong: 'you just left' },
  { minutes: SUNSET_MIN, kind: 'sunset', label: 'The sun sets while you’re out', wanted: false, wrong: 'nobody is home' },
  { minutes: 17 * 60 + 45, kind: 'arrive', label: 'You come home after dark', wanted: true, wrong: '' },
  { minutes: 18 * 60 + 30, kind: 'leave', label: 'You walk out to the mailbox', wanted: false, wrong: 'you just stepped out' },
  { minutes: 18 * 60 + 36, kind: 'arrive', label: 'You’re back from the mailbox', wanted: false, wrong: 'it was only a trip to the mailbox' },
];

export interface DayFacts {
  home: boolean;
  arriving: boolean;
  leftAt: number | null;
  awayMin: number | null;
  dark: boolean;
}

export function factsAt(i: number): DayFacts {
  let home = true;
  let leftAt: number | null = null;
  let facts: DayFacts = { home, arriving: false, leftAt, awayMin: null, dark: false };
  for (let k = 0; k <= i && k < DAY.length; k++) {
    const e = DAY[k];
    let arriving = false;
    let awayMin: number | null = null;
    if (e.kind === 'leave') {
      home = false;
      leftAt = e.minutes;
      awayMin = 0;
    } else if (e.kind === 'arrive') {
      arriving = true;
      awayMin = leftAt === null ? null : e.minutes - leftAt;
      home = true;
    } else if (!home && leftAt !== null) {
      awayMin = e.minutes - leftAt;
    }
    facts = { home, arriving, leftAt, awayMin, dark: e.minutes >= SUNSET_MIN };
  }
  return facts;
}

export type CondId = 'arrive' | 'away30' | 'dark';
export const DAY_CONDITIONS: readonly { id: CondId; label: string; phrase: string }[] = [
  { id: 'arrive', label: 'You arrive home (your phone enters the home zone)', phrase: 'you arrive home' },
  { id: 'away30', label: 'You were away more than 30 minutes', phrase: 'you were away more than 30 minutes' },
  { id: 'dark', label: 'The sun has set', phrase: 'the sun has set' },
];
const FAILING: Record<CondId, string> = {
  arrive: 'you’re not arriving',
  away30: 'you weren’t away long enough',
  dark: 'the sun is still up',
};

export function holds(c: CondId, f: DayFacts): boolean {
  if (c === 'arrive') return f.arriving;
  if (c === 'away30') return f.awayMin !== null && f.awayMin > 30;
  return f.dark;
}

export interface DayStep {
  event: DayEvent;
  facts: DayFacts;
  fired: boolean;
  falseTrigger: boolean;
  note: string;
}

export function runDay(on: Record<CondId, boolean>): {
  steps: DayStep[];
  fired: number;
  falseTriggers: number;
  tone: 'good' | 'bad';
  title: string;
  sentence: string;
} {
  const active = DAY_CONDITIONS.filter((c) => on[c.id]);
  const steps = DAY.map((event, i) => {
    const facts = factsAt(i);
    const failing = active.filter((c) => !holds(c.id, facts));
    const fired = failing.length === 0;
    const falseTrigger = fired && !event.wanted;
    const note = !fired
      ? `Nothing happens: ${failing.map((c) => FAILING[c.id]).join(', and ')}.`
      : event.wanted
        ? 'Lights on: you’re home after dark, back from a long day.'
        : `Lights on, but ${event.wrong}.`;
    return { event, facts, fired, falseTrigger, note };
  });
  const fired = steps.filter((s) => s.fired).length;
  const falseTriggers = steps.filter((s) => s.falseTrigger).length;
  const good = falseTriggers === 0;
  const title = good ? 'On once, exactly when you came home in the dark' : `On ${plural(falseTriggers, 'time', 'times')} when you didn’t want it`;
  const sentence =
    active.length === 0 ? 'Whenever anything changes: turn on the lights.' : `When ${active.map((c) => c.phrase).join(', and ')}: turn on the lights.`;
  return { steps, fired, falseTriggers, tone: good ? 'good' : 'bad', title, sentence };
}

export function falseTriggersWithout(c: CondId): number {
  return runDay({ arrive: true, away30: true, dark: true, [c]: false }).falseTriggers;
}

export function clock(minutes: number): string {
  const h = Math.floor(minutes / 60) % 24;
  const m = minutes % 60;
  const h12 = h % 12 === 0 ? 12 : h % 12;
  return `${h12}:${String(m).padStart(2, '0')} ${h < 12 ? 'am' : 'pm'}`;
}

export function duration(min: number): string {
  const h = Math.floor(min / 60);
  const m = min % 60;
  if (h === 0) return `${m} min`;
  return m === 0 ? `${h} h` : `${h} h ${m} min`;
}
