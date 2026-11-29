import { Title } from '@solidjs/meta';
import { createEffect, createSignal, Show } from 'solid-js';

import { useWebRTC } from '~/context/WebRTCContext';

import Game from '../components/Game';
import { type LobbyPlayer, ScoreBar } from '../components/ScoreBar';

type Lobby = {
  lobbyId: string;
  players: LobbyPlayer[];
  selfId?: string;
  remainingMs?: number;
  receivedAt: number;
};

const count = (value: unknown) =>
  typeof value === 'number' && Number.isFinite(value) && value >= 0
    ? value
    : undefined;

export default function GamePage() {
  const network = useWebRTC();
  const [lobby, setLobby] = createSignal<Lobby>();
  const [error, setError] = createSignal('');
  const [joining, setJoining] = createSignal(false);

  function join(channel: RTCDataChannel) {
    if (channel.readyState !== 'open') return;
    try {
      channel.send(JSON.stringify({ type: 'QuickPlayRequest' }));
      setError('');
      setJoining(true);
    } catch {
      setJoining(false);
      setError('Could not join the lobby. Please try again.');
    }
  }

  createEffect(
    () => network.channels().control,
    (channel) => {
      setLobby(undefined);
      setJoining(false);
      setError('');
      if (!channel) return undefined;

      const onOpen = () => join(channel);
      const onClose = () => {
        setLobby(undefined);
        setJoining(false);
      };
      const onMessage = (event: MessageEvent) => {
        if (typeof event.data !== 'string') return;
        try {
          const message: unknown = JSON.parse(event.data);
          if (!message || typeof message !== 'object' || !('type' in message))
            return;
          if (
            message.type === 'LobbyState' &&
            'lobbyId' in message &&
            typeof message.lobbyId === 'string' &&
            'players' in message &&
            Array.isArray(message.players) &&
            message.players.every(
              (player: unknown) =>
                player !== null &&
                typeof player === 'object' &&
                'id' in player &&
                typeof player.id === 'string' &&
                'username' in player &&
                typeof player.username === 'string',
            )
          ) {
            setLobby({
              lobbyId: message.lobbyId,
              players: message.players.map((player: LobbyPlayer) => ({
                id: player.id,
                username: player.username,
                xp: count(player.xp),
                kills: count(player.kills),
                shapes: count(player.shapes),
              })),
              selfId:
                'selfId' in message && typeof message.selfId === 'string'
                  ? message.selfId
                  : undefined,
              remainingMs:
                'remainingMs' in message
                  ? count(message.remainingMs)
                  : undefined,
              receivedAt: performance.now(),
            });
            setJoining(false);
            setError('');
          } else if (message.type === 'GameLeft') {
            setLobby(undefined);
            setJoining(false);
          } else if (
            message.type === 'Error' &&
            'error' in message &&
            typeof message.error === 'string'
          ) {
            setJoining(false);
            setError(message.error);
          }
        } catch {
          setJoining(false);
          setError('Received an invalid lobby message.');
        }
      };
      channel.addEventListener('open', onOpen);
      channel.addEventListener('close', onClose);
      channel.addEventListener('message', onMessage);
      if (channel.readyState === 'open') join(channel);

      return () => {
        channel.removeEventListener('open', onOpen);
        channel.removeEventListener('close', onClose);
        channel.removeEventListener('message', onMessage);
        if (channel.readyState === 'open') {
          try {
            channel.send(JSON.stringify({ type: 'LeaveGameRequest' }));
          } catch {
            // The peer may have closed while the page was being removed.
          }
        }
      };
    },
  );

  return (
    <main class="flex flex-1 flex-col">
      <Title>Game - FT_TRANSCENDENCE</Title>
      <h1 class="sr-only">Quick play</h1>
      <Show when={error()}>
        <div class="flex items-center justify-center gap-space-md p-space-sm font-mono">
          <p role="alert">{error()}</p>
          <button
            type="button"
            onClick={() => {
              const channel = network.channels().control;
              if (channel) join(channel);
            }}
          >
            Retry
          </button>
        </div>
      </Show>
      <Show
        when={lobby()}
        fallback={
          <output class="flex flex-1 items-center justify-center p-4 font-mono">
            {error()
              ? 'Lobby unavailable.'
              : joining()
                ? 'Joining lobby…'
                : 'Connecting to server…'}
          </output>
        }
      >
        {(current) => (
          <div class="flex h-[calc(100vh-4rem)] flex-col">
            <ScoreBar
              players={current().players}
              selfId={current().selfId}
              remainingMs={current().remainingMs}
              receivedAt={current().receivedAt}
            />
            <div class="min-h-0 flex-1">
              <Game />
            </div>
          </div>
        )}
      </Show>
    </main>
  );
}
