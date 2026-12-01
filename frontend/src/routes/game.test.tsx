import { render, waitFor } from '@solidjs/testing-library';
import { createRoot, createSignal } from 'solid-js';
import { describe, expect, test, vi } from 'vitest';

import GamePage from './game';

const [channels, setChannels] = createRoot(() =>
  createSignal<Partial<{ control: RTCDataChannel }>>({}),
);
vi.mock('~/context/WebRTCContext', () => ({ useWebRTC: () => ({ channels }) }));
vi.mock('../components/Game', () => ({
  default: () => <div>Game prototype</div>,
}));

class Channel extends EventTarget {
  readyState: RTCDataChannelState = 'connecting';
  send = vi.fn<(data: string) => void>();

  open() {
    this.readyState = 'open';
    this.dispatchEvent(new Event('open'));
  }

  message(value: unknown) {
    this.dispatchEvent(
      new MessageEvent('message', { data: JSON.stringify(value) }),
    );
  }
}

describe('quick play lobby', () => {
  test('joins on open, shows the game in a lobby, and leaves on unmount', async () => {
    const channel = new Channel();
    setChannels({ control: channel as unknown as RTCDataChannel });
    const view = render(() => <GamePage />);
    channel.open();
    expect(channel.send).toHaveBeenCalledWith('{"type":"QuickPlayRequest"}');
    channel.message({
      type: 'LobbyState',
      lobbyId: 'room',
      players: [{ id: '1', username: 'Alice' }],
    });
    await waitFor(() =>
      expect(view.getByText('Game prototype')).toBeInTheDocument(),
    );
    view.unmount();
    expect(channel.send).toHaveBeenLastCalledWith(
      '{"type":"LeaveGameRequest"}',
    );
  });

  test('rejoins a replacement channel and allows retry after an error', async () => {
    const first = new Channel();
    first.readyState = 'open';
    setChannels({ control: first as unknown as RTCDataChannel });
    const view = render(() => <GamePage />);
    const second = new Channel();
    second.readyState = 'open';
    setChannels({ control: second as unknown as RTCDataChannel });
    await waitFor(() =>
      expect(second.send).toHaveBeenCalledWith('{"type":"QuickPlayRequest"}'),
    );
    second.message({ type: 'Error', error: 'Try again' });
    await waitFor(() =>
      expect(view.getByRole('alert')).toHaveTextContent('Try again'),
    );
    view.getByRole('button', { name: 'Retry' }).click();
    expect(second.send).toHaveBeenCalledTimes(2);
    view.unmount();
  });

  test('shows the local player’s updated round stats', async () => {
    const channel = new Channel();
    setChannels({ control: channel as unknown as RTCDataChannel });
    const view = render(() => <GamePage />);
    channel.open();
    channel.message({
      type: 'LobbyState',
      lobbyId: 'room',
      selfId: '1',
      remainingMs: 120_000,
      players: [{ id: '1', username: 'Alice', xp: 11, kills: 2, shapes: 1 }],
    });
    await waitFor(() => expect(view.getByText('11')).toBeInTheDocument());
    expect(view.getByText('02:00')).toBeInTheDocument();
    view.unmount();
  });

  test('shows round results until the server starts the next round', async () => {
    const now = vi.spyOn(performance, 'now').mockReturnValue(0);
    const channel = new Channel();
    setChannels({ control: channel as unknown as RTCDataChannel });
    const view = render(() => <GamePage />);
    channel.open();
    const players = [
      { id: '1', username: 'Alice', kills: 2, shapes: 10, xp: 20 },
      { id: '2', username: 'Bob', kills: 5, shapes: 12, xp: 37 },
    ];
    channel.message({
      type: 'LobbyState',
      lobbyId: 'room',
      selfId: '1',
      players,
    });
    channel.message({
      type: 'MatchEnded',
      winnerId: '2',
      nextRoundMs: 10_000,
      players,
    });

    const results = await view.findByRole('region', { name: 'Bob wins' });
    expect(results).toHaveTextContent('You finished #2 of 2');
    expect(view.getAllByRole('row')[1]).toHaveTextContent('Bob');

    now.mockReturnValue(10_000);
    expect(view.getByRole('region', { name: 'Bob wins' })).toBeInTheDocument();
    channel.message({ type: 'RoundStarted' });
    await waitFor(() =>
      expect(view.queryByRole('region', { name: 'Bob wins' })).toBeNull(),
    );
    now.mockRestore();
    view.unmount();
  });

  test('shows no winner when nobody scored', async () => {
    const channel = new Channel();
    setChannels({ control: channel as unknown as RTCDataChannel });
    const view = render(() => <GamePage />);
    channel.open();
    const players = [{ id: '1', username: 'Alice' }];
    channel.message({ type: 'LobbyState', lobbyId: 'room', players });
    channel.message({ type: 'MatchEnded', winnerId: '', players });

    expect(
      await view.findByRole('region', { name: 'No winner' }),
    ).not.toHaveTextContent('WINNER');
    view.unmount();
  });

  test('shows who destroyed the player until the server confirms respawn', async () => {
    const now = vi.spyOn(performance, 'now').mockReturnValue(0);
    const channel = new Channel();
    setChannels({ control: channel as unknown as RTCDataChannel });
    const view = render(() => <GamePage />);
    channel.open();
    channel.message({
      type: 'LobbyState',
      lobbyId: 'room',
      selfId: '1',
      players: [
        { id: '1', username: 'Alice' },
        { id: '2', username: 'Bob' },
      ],
    });
    channel.message({ type: 'PlayerDied', killerId: '2', respawnMs: 5000 });

    const screen = await view.findByRole('region', { name: 'You died' });
    expect(screen).toHaveTextContent('Destroyed by Bob');
    expect(screen).toHaveTextContent('5');

    now.mockReturnValue(5100);
    expect(view.getByRole('region', { name: 'You died' })).toBeInTheDocument();
    channel.message({ type: 'PlayerRespawned' });
    await waitFor(() =>
      expect(view.queryByRole('region', { name: 'You died' })).toBeNull(),
    );
    now.mockRestore();
    view.unmount();
  });

  test('shows all tied winners', async () => {
    const channel = new Channel();
    setChannels({ control: channel as unknown as RTCDataChannel });
    const view = render(() => <GamePage />);
    channel.open();
    const players = [
      { id: '1', username: 'Alice', xp: 10, kills: 1 },
      { id: '2', username: 'Bob', xp: 10, kills: 1 },
      { id: '3', username: 'Carol', xp: 10, kills: 0 },
    ];
    channel.message({
      type: 'LobbyState',
      lobbyId: 'room',
      selfId: '1',
      players,
    });
    channel.message({ type: 'MatchEnded', players });
    const results = await view.findByRole('region', { name: 'Tie' });
    expect(results).toHaveTextContent('You finished #1 of 3');
    expect(results.querySelectorAll('tbody tr')[0]).toHaveTextContent('WINNER');
    expect(results.querySelectorAll('tbody tr')[1]).toHaveTextContent('WINNER');
    expect(
      results.querySelectorAll('tbody tr')[1]?.firstElementChild,
    ).toHaveTextContent('1');
    expect(results.querySelectorAll('tbody tr')[2]).not.toHaveTextContent(
      'WINNER',
    );
    view.unmount();
  });
});
