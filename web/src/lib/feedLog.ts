// feedLog — the /feed Log view's logic (#0755): view state in the URL,
// one-line text, card links. Imported only by the lazy FeedIndex, so it stays
// out of the entry chunk; keep it out of feedPage.ts, which Home loads eagerly.

export type FeedView = 'cards' | 'log';

export const FEED_VIEWS: readonly { value: FeedView; label: string }[] = [
  { value: 'cards', label: 'Cards' },
  { value: 'log', label: 'Log' },
];

export const LOG_TEXT_MAX = 100;

export function feedViewFromQuery(query: URLSearchParams): FeedView {
  return query.get('view') === 'log' ? 'log' : 'cards';
}

/** /feed with view=log set (Log) or removed (Cards); other params kept. */
export function feedViewHref(view: FeedView, search: string): string {
  const q = new URLSearchParams(search);
  if (view === 'log') q.set('view', 'log');
  else q.delete('view');
  const s = q.toString();
  return s ? `/feed?${s}` : '/feed';
}

/** The post on one line: whitespace collapsed, cut at a word with an ellipsis. */
export function logText(text: string, max = LOG_TEXT_MAX): string {
  const one = text.replace(/\s+/g, ' ').trim();
  const chars = Array.from(one); // code points, so an emoji is never split
  if (chars.length <= max) return one;
  const cut = chars.slice(0, max).join('');
  const sp = cut.lastIndexOf(' ');
  return (sp >= max * 0.6 ? cut.slice(0, sp) : cut).trimEnd() + '…';
}

export function cardHref(id: string): string {
  return `/feed#${encodeURIComponent(id)}`;
}

/** A plain left click: one the page handles itself rather than the browser. */
export function isPlainClick(e: { button: number; metaKey: boolean; ctrlKey: boolean; shiftKey: boolean; altKey: boolean }): boolean {
  return e.button === 0 && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey;
}
