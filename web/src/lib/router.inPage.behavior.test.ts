// @vitest-environment jsdom
//
// #0755: navigate's inPage option. jsdom is not a browser.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { get } from 'svelte/store';

async function freshRouter() {
  vi.resetModules();
  return import('./router');
}

describe('navigate inPage (#0755)', () => {
  beforeEach(() => {
    window.scrollTo = vi.fn() as unknown as typeof window.scrollTo;
    window.history.replaceState(null, '', '/feed');
  });
  afterEach(() => window.history.replaceState(null, '', '/'));

  it('navigate with inPage keeps scroll and marks the route', async () => {
    const { navigate, currentRoute } = await freshRouter();
    navigate('/feed?view=log', { inPage: true });
    expect(window.location.search).toBe('?view=log');
    expect(get(currentRoute).inPage).toBe(true);
    expect(get(currentRoute).query.get('view')).toBe('log');
    expect(window.scrollTo).not.toHaveBeenCalled();
  });

  it('a plain navigate still scrolls to top and is not inPage', async () => {
    const { navigate, currentRoute } = await freshRouter();
    navigate('/about');
    expect(window.scrollTo).toHaveBeenCalledWith(0, 0);
    expect(get(currentRoute).inPage).toBeUndefined();
  });
});
