import { fireEvent, render, waitFor } from '@solidjs/testing-library';
import { expect, test, vi } from 'vitest';

vi.mock('@solidjs/router', () => ({
  useLocation: () => ({ pathname: '/game' }),
  useNavigate: () => vi.fn<(to: string) => void>(),
}));
vi.mock('~/router', () => ({
  paths: Object.assign(() => '/', { settings: () => '/settings' }),
}));
vi.mock('~/components/friends/FriendsPanel', () => ({
  FriendsPanel: () => null,
}));
vi.mock('~/lib/auth', () => ({
  currentUser: () => undefined,
  getMe: vi.fn<() => Promise<void>>(),
  logout: vi.fn<() => Promise<void>>(),
}));

import { Header } from './Header';

test('opens the mobile menu with the main links and closes it on navigation', async () => {
  const view = render(() => <Header />);
  const menu = view.getByRole('button', { name: 'Menu' });
  const mobileNav = () => view.container.querySelector('#mobile-nav');
  expect(menu).toHaveAttribute('aria-expanded', 'false');
  expect(mobileNav()).toBeNull();

  fireEvent.click(menu);
  await waitFor(() => expect(mobileNav()).not.toBeNull());
  expect(menu).toHaveAttribute('aria-expanded', 'true');
  const links = [...mobileNav()!.querySelectorAll('a')];
  expect(links.map((link) => link.textContent)).toEqual([
    'PLAY',
    'GAME',
    'LEADERBOARD',
  ]);
  expect(links[1]).toHaveAttribute('aria-current', 'page');

  fireEvent.click(links[2]!);
  await waitFor(() => expect(mobileNav()).toBeNull());
});
