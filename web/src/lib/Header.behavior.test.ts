// @vitest-environment jsdom
import { afterEach, describe, expect, it } from 'vitest';
import { cleanup, render, screen } from '@testing-library/svelte';
import Header from './Header.svelte';
import { APP_NAME } from './branding';
import { currentUser } from './stores';
import { currentRoute, parsePath } from './router';
import type { User } from './types';

describe('Header (#0614)', () => {
  afterEach(cleanup);

  it('links Events to /events', () => {
    render(Header);
    expect(screen.getAllByRole('link', { name: 'Events' })[0].getAttribute('href')).toBe('/events');
    expect(screen.queryByRole('link', { name: 'Workshops' })).toBeNull();
  });

  it('links Guides to /guides', () => {
    render(Header);
    expect(screen.getAllByRole('link', { name: 'Guides' })[0].getAttribute('href')).toBe('/guides');
  });

  it('links Feed to /feed, between Guides and About', () => {
    currentRoute.set(parsePath('/feed', ''));
    const { container } = render(Header);
    const labels = Array.from(container.querySelectorAll('nav a')).map((a) => a.textContent?.trim());
    const at = labels.indexOf('Events');
    expect(labels.slice(at, at + 5)).toEqual(['Events', 'Guides', 'Feed', 'About', 'Subscribe']);
    const feed = screen.getByRole('link', { name: 'Feed' });
    expect(feed.getAttribute('href')).toBe('/feed');
    expect(feed.getAttribute('aria-current')).toBe('page');
    currentRoute.set(parsePath('/', ''));
  });
});

describe('Header (#0751)', () => {
  afterEach(cleanup);
  afterEach(() => {
    currentUser.set(null);
    currentRoute.set(parsePath('/', ''));
  });

  it('shows a decorative > prompt in place of the logo mark', () => {
    const { container } = render(Header);
    const prompt = container.querySelector('.brand-link .prompt');
    expect(prompt).not.toBeNull();
    expect(prompt?.textContent).toBe('>');
    expect(prompt?.getAttribute('aria-hidden')).toBe('true');
    expect(container.querySelector('.site-header .logo')).toBeNull();
  });

  it('keeps the home link and its accessible name', () => {
    render(Header);
    const home = screen.getByRole('link', { name: APP_NAME + ' — Home' });
    expect(home.getAttribute('href')).toBe('/');
    expect(home.querySelector('.wordmark')?.textContent).toBe(APP_NAME);
  });

  it('keeps the skip link as the first element', () => {
    const { container } = render(Header);
    const first = container.querySelector('a');
    expect(first?.classList.contains('skip-link')).toBe(true);
    expect(first?.getAttribute('href')).toBe('#main-content');
  });

  it('marks the current page with aria-current', () => {
    currentRoute.set(parsePath('/about', ''));
    render(Header);
    expect(screen.getByRole('link', { name: 'About' }).getAttribute('aria-current')).toBe('page');
    expect(screen.getByRole('link', { name: 'Events' }).getAttribute('aria-current')).toBeNull();
  });

  it('keeps the theme toggle', () => {
    render(Header);
    expect(screen.getByRole('button', { name: /^Theme: / })).toBeTruthy();
  });

  it('shows Admin only to admins', () => {
    render(Header);
    expect(screen.queryByRole('link', { name: 'Admin' })).toBeNull();
    cleanup();
    currentUser.set({ is_admin: true } as User);
    render(Header);
    expect(screen.getByRole('link', { name: 'Admin' }).getAttribute('href')).toBe('/admin');
  });
});
