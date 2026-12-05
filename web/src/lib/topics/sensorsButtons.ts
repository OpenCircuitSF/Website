// Buttons on an ESP32-C3 GPIO (#0773): what the pin reads with no resistor,
// a pull-up or a pull-down, and how contact bounce turns one press into
// several unless the code debounces it.
// Plain functions: no DOM, no timers, no Math.random. Every reading is simulated.

export type Level = 'HIGH' | 'LOW';
export type Pull = 'none' | 'up' | 'down';
export type ButtonTo = 'gnd' | 'v33';

export const PULLS: readonly { id: Pull; label: string }[] = [
  { id: 'none', label: 'No resistor' },
  { id: 'up', label: 'Pull-up (INPUT_PULLUP)' },
  { id: 'down', label: 'Pull-down (INPUT_PULLDOWN)' },
];
export const BUTTON_TO: readonly { id: ButtonTo; label: string }[] = [
  { id: 'gnd', label: 'Button to GND' },
  { id: 'v33', label: 'Button to 3.3 V' },
];
export const BUTTON_PIN = 4;
export const INTERNAL_PULL_KOHM = 45;

/** The pin's level, or 'floating' when nothing drives it. */
export function pinLevel(pull: Pull, to: ButtonTo, pressed: boolean): Level | 'floating' {
  if (pressed) return to === 'gnd' ? 'LOW' : 'HIGH';
  if (pull === 'up') return 'HIGH';
  if (pull === 'down') return 'LOW';
  return 'floating';
}

function mulberry32(seed: number): () => number {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

/** n reads; a floating pin gives pseudo-random levels from a seeded generator. Same seed, same reads. */
export function readPin(pull: Pull, to: ButtonTo, pressed: boolean, seed: number, n = 20): Level[] {
  const lvl = pinLevel(pull, to, pressed);
  if (lvl !== 'floating') return Array.from({ length: n }, () => lvl);
  const rnd = mulberry32(seed * 2654435761 + 1);
  return Array.from({ length: n }, () => (rnd() < 0.5 ? 'LOW' : 'HIGH'));
}

export function pinModeLine(pull: Pull): string {
  const mode = pull === 'up' ? 'INPUT_PULLUP' : pull === 'down' ? 'INPUT_PULLDOWN' : 'INPUT';
  return `pinMode(${BUTTON_PIN}, ${mode});`;
}

export function pullVerdict(pull: Pull, to: ButtonTo): { ok: boolean; text: string } {
  if (pull === 'none') return { ok: false, text: 'No resistor: whenever the button is up, the pin floats and reads at random.' };
  if (pull === 'up' && to === 'gnd') return { ok: true, text: 'Released reads HIGH, pressed reads LOW. Read LOW as “pressed”.' };
  if (pull === 'down' && to === 'v33') return { ok: true, text: 'Released reads LOW, pressed reads HIGH.' };
  if (pull === 'up') return { ok: false, text: 'Both ends are at 3.3 V, so pressing changes nothing: it always reads HIGH.' };
  return { ok: false, text: 'Both ends are at ground, so pressing changes nothing: it always reads LOW.' };
}

/** Current through the pull resistor while the button is pressed, in mA. */
export function pressedCurrentMa(kohm: number): number {
  return 3.3 / kohm;
}

export const PULLUP_SKETCH = `const int BUTTON = 4;          // button from GPIO 4 to GND
uint32_t lastPrint = 0;

void setup() {
  Serial.begin(115200);
  pinMode(BUTTON, INPUT_PULLUP);
}

void loop() {
  if (millis() - lastPrint >= 200) {
    lastPrint = millis();
    Serial.println(digitalRead(BUTTON) == LOW ? "pressed" : "released");
  }
}`;

// Debouncing

/** t in ms; the line starts HIGH (pull-up, released). */
export interface Edge {
  t: number;
  level: Level;
}
export const BUTTONS: readonly { id: string; label: string; bounceMs: number }[] = [
  { id: 'new', label: 'New button', bounceMs: 1 },
  { id: 'worn', label: 'Worn button', bounceMs: 6 },
];
export type Scenario = 'single' | 'double';
export const SCENARIOS: readonly { id: Scenario; label: string; presses: number }[] = [
  { id: 'single', label: 'One press', presses: 1 },
  { id: 'double', label: 'Quick double press', presses: 2 },
];
export const END_MS = 300;
export const DEFAULT_DEBOUNCE_MS = 30;

/** One press at `at` held `holdMs`: 4 bounce steps each way, so 3 LOW edges in and 2 on the way out. */
export function pressEdges(at: number, holdMs: number, bounceMs: number): Edge[] {
  if (bounceMs === 0)
    return [
      { t: at, level: 'LOW' },
      { t: at + holdMs, level: 'HIGH' },
    ];
  const out: Edge[] = [];
  for (let k = 0; k <= 4; k++) out.push({ t: at + (bounceMs * k) / 4, level: k % 2 === 0 ? 'LOW' : 'HIGH' });
  for (let k = 0; k <= 4; k++) out.push({ t: at + holdMs + (bounceMs * k) / 4, level: k % 2 === 0 ? 'HIGH' : 'LOW' });
  return out;
}

export function scenarioEdges(s: Scenario, bounceMs: number): Edge[] {
  if (s === 'single') return pressEdges(10, 120, bounceMs);
  return [...pressEdges(10, 60, bounceMs), ...pressEdges(130, 60, bounceMs)];
}

export function countNaive(edges: Edge[]): number {
  return edges.filter((e) => e.level === 'LOW').length;
}

export function countDebounced(edges: Edge[], debounceMs: number, endMs = END_MS): number {
  let stable: Level = 'HIGH';
  let count = 0;
  for (let i = 0; i < edges.length; i++) {
    const end = edges[i + 1]?.t ?? endMs;
    if (edges[i].level !== stable && end - edges[i].t >= debounceMs) {
      stable = edges[i].level;
      if (stable === 'LOW') count++;
    }
  }
  return count;
}

export function debounceVerdict(counted: number, presses: number): { ok: boolean; text: string } {
  if (counted === presses) return { ok: true, text: `Counted ${presses === 1 ? '1 press' : `${presses} presses`}: right.` };
  if (counted > presses) return { ok: false, text: `Counted ${counted} for ${presses}: the bounce got through. Make the debounce time longer.` };
  return { ok: false, text: `Counted ${counted} of ${presses}: the debounce time is longer than a press, so presses get lost.` };
}

/** SVG polyline points for the window [fromMs, toMs], HIGH at the top. */
export function waveformPoints(edges: Edge[], fromMs: number, toMs: number, w: number, h: number): string {
  const yHigh = 2;
  const yLow = h - 2;
  const x = (t: number) => ((t - fromMs) / (toMs - fromMs)) * w;
  const y = (l: Level) => (l === 'HIGH' ? yHigh : yLow);
  let level: Level = 'HIGH';
  for (const e of edges) if (e.t <= fromMs) level = e.level;
  const pts: string[] = [`0,${y(level)}`];
  for (const e of edges) {
    if (e.t <= fromMs || e.t >= toMs) continue;
    const xe = x(e.t).toFixed(2);
    pts.push(`${xe},${y(level)}`, `${xe},${y(e.level)}`);
    level = e.level;
  }
  pts.push(`${w},${y(level)}`);
  return pts.join(' ');
}

export function debounceSketch(ms: number): string {
  return `const int BUTTON = 4;
const uint32_t DEBOUNCE_MS = ${ms};

int lastRead = HIGH, stable = HIGH;
uint32_t lastChange = 0;
int presses = 0;

void setup() {
  Serial.begin(115200);
  pinMode(BUTTON, INPUT_PULLUP);
}

void loop() {
  int r = digitalRead(BUTTON);
  if (r != lastRead) { lastRead = r; lastChange = millis(); }
  if (millis() - lastChange >= DEBOUNCE_MS && r != stable) {
    stable = r;
    if (stable == LOW) Serial.println(++presses);
  }
}`;
}
