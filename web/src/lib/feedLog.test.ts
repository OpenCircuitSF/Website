import { describe, expect, it } from 'vitest';
import { cardHref, feedViewFromQuery, feedViewHref, isPlainClick, logText } from './feedLog';

const ELLIPSIS = String.fromCharCode(0x2026);

describe('feedLog (#0755)', () => {
  it('reads the view from the query, defaulting to cards', () => {
    for (const q of ['', '?view=cards', '?view=LOG', '?view=', '?x=1']) {
      expect(feedViewFromQuery(new URLSearchParams(q))).toBe('cards');
    }
    expect(feedViewFromQuery(new URLSearchParams('?view=log'))).toBe('log');
  });

  it('writes view=log and removes it for cards, keeping other params', () => {
    expect(feedViewHref('log', '')).toBe('/feed?view=log');
    expect(feedViewHref('cards', '?view=log')).toBe('/feed');
    expect(feedViewHref('cards', '?view=log&x=1')).toBe('/feed?x=1');
  });

  it('keeps short text whole on one line', () => {
    expect(logText('a\n\nb  c')).toBe('a b c');
  });

  it('cuts long text at a word with an ellipsis', () => {
    expect(logText('aaa bbb ccc ddd', 9)).toBe('aaa bbb' + ELLIPSIS);
  });

  it('never splits an emoji', () => {
    expect(logText('abcd\u{1F600}efgh', 5)).toBe('abcd\u{1F600}' + ELLIPSIS);
  });

  it('encodes the id into the card href', () => {
    expect(cardHref('a b')).toBe('/feed#a%20b');
  });

  it('treats only an unmodified left click as plain', () => {
    const base = { button: 0, metaKey: false, ctrlKey: false, shiftKey: false, altKey: false };
    expect(isPlainClick(base)).toBe(true);
    expect(isPlainClick({ ...base, button: 1 })).toBe(false);
    for (const k of ['metaKey', 'ctrlKey', 'shiftKey', 'altKey'] as const) {
      expect(isPlainClick({ ...base, [k]: true })).toBe(false);
    }
  });
});
