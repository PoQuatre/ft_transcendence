_This project has been created as part of the 42 curriculum by mle-flem, gmanique, uanglade, atazzit and nlaporte._

# ft_transcendence

A multiplayer tank arena that runs in the browser. Players sign up, add
friends, chat, and fight in 5-minute rounds of up to 8 tanks. Every finished
round feeds their profile, their match history and a global leaderboard.

## Description

ft_transcendence is the last project of the 42 common core: a full web
application built by a team, with a mandatory part and modules chosen by the
team. We built a real-time arena shooter.

- **The game.** A tank moves, aims with the mouse and shoots.
  Destroying a shape is worth 1 XP and destroying a tank 5 XP. A destroyed
  tank respawns after 5 seconds, a shape after 10. When the 5 minutes are
  over, the player with the most XP wins, kills break ties, and players who
  are still tied share the win. Guests can play without an account.
- **Netcode.** The server owns the simulation: it runs the physics at 60 ticks
  per second and sends the world state 20 times per second. The browser only
  sends inputs and draws what the server reports, over WebRTC data channels.
- **Social features.** Accounts with email verification, friends, private
  chat, public profiles, match history and a leaderboard.
- **Security and privacy.** HTTPS everywhere, a web application firewall,
  database credentials and TLS certificates issued by HashiCorp Vault,
  two-factor authentication, a personal API key, data export and account
  deletion.

## Instructions

### Prerequisites

| Tool | Needed for |
| --- | --- |
| Podman with the `podman compose` provider | every service runs in a container |
| GNU Make | project commands |
| OpenSSL | generated secrets, and local certificates when `mkcert` is missing |
| [Mise](https://mise.jdx.dev/) with `uv` or `pipx` | development only: installs the pinned toolchain from `mise.toml` (Node 26.13.1, pnpm 12.23.0, Go 1.27.4, CMake 4.5.1, Emscripten 7.0.1, flatc, swag, golangci-lint, sqlfluff, mkcert) |
| Clang and Ninja | development only: native build of the game for tests and linting |

### Configuration

Nothing is required by hand. `make start` and `make dev` first run:

- `make env`, which creates an owner-only `.env` file with random database
  passwords and Vault AppRole IDs, keeping any value that already exists;
- `make certs`, which creates a local certificate authority in `certs/`, from
  `mkcert` when it is installed and from OpenSSL otherwise.

Email is optional with `make start`. To send real emails, set `SMTP_HOST`,
`SMTP_PORT`, `SMTP_SENDER` and `SMTP_SECURITY` (`none`, `starttls` or `tls`)
in `.env`, and put the credentials in `secrets/smtp_username` and
`secrets/smtp_password` before the first start. The bootstrap stores them in
Vault, where the backend reads them. Without these values, email is disabled.

`.env`, `certs/` and `secrets/` are ignored by git and must never be
committed.

### Run the project

```sh
make start
```

Then open <https://localhost:8443>. The first start builds every image, which
takes a few minutes. Database migrations run before the API starts. Without
`mkcert`, the browser shows a certificate warning.

In this stack the WAF blocks suspicious requests. Emails are sent through the
SMTP server set in [Configuration](#configuration); without one, the flows
that need an email answer "Email service is not configured" (see
[Known Limitations](#known-limitations)).

### Development

```sh
mise install    # pinned toolchain
mkcert -install # once per machine: trust the local certificate authority
make setup      # dependencies and generated code
make dev        # development stack with hot reload
make db-up      # apply database migrations
```

| URL | Service |
| --- | --- |
| <https://localhost:8443> | the website |
| <https://localhost:8443/api/docs> | API documentation (Swagger) |
| <http://localhost:8025> | Mailpit: every email sent by the backend |
| <http://localhost:8081> | pgweb: database browser |

In development the WAF rule engine is turned off.

### Useful commands

| Command | Effect |
| --- | --- |
| `make help` | list every target |
| `make test` | frontend (Vitest), backend (Go) and game (C++, Catch2) tests |
| `make lint` / `make format` | check linters / formatting for every part |
| `make lint-fix` / `make format-fix` | apply the available fixes |
| `make logs` / `make ps` | follow the logs / show the status of the services |
| `make down` / `make downv` | stop the stack / stop it and delete its volumes |
| `make db-status` / `make db-down` | migration status / roll back the latest migration |
| `make fclean` | remove caches, build output and dependencies |

## Resources

### References

- Design: [Figma mockups](https://www.figma.com/design/7o7HKN3e08paBRKrxh6lTb/Pages)
- Frontend: [SolidJS](https://docs.solidjs.com/), [Solid Router](https://docs.solidjs.com/solid-router), [Vite](https://vite.dev/guide/), [Tailwind CSS](https://tailwindcss.com/docs), [solidcn](https://github.com/solidcn-ui/solidcn), [Vitest](https://vitest.dev/)
- Backend: [Echo](https://echo.labstack.com/docs), [Bun ORM](https://bun.uptrace.dev/), [SCS sessions](https://github.com/alexedwards/scs), [swag](https://github.com/swaggo/swag), [PostgreSQL](https://www.postgresql.org/docs/)
- Real-time and game: [Pion WebRTC](https://github.com/pion/webrtc), [WebRTC data channels (MDN)](https://developer.mozilla.org/en-US/docs/Web/API/WebRTC_API/Using_data_channels), [Box2D](https://box2d.org/documentation/), [raylib](https://www.raylib.com/cheatsheet/cheatsheet.html), [EnTT](https://github.com/skypjack/entt), [Emscripten](https://emscripten.org/docs/), [FlatBuffers](https://flatbuffers.dev/)
- Security: [OWASP Core Rule Set](https://coreruleset.org/docs/), [HashiCorp Vault](https://developer.hashicorp.com/vault/docs), [HAProxy](https://docs.haproxy.org/), [RFC 6238 (TOTP)](https://datatracker.ietf.org/doc/html/rfc6238), [OWASP Cheat Sheet Series](https://cheatsheetseries.owasp.org/)
- Privacy: [GDPR full text](https://gdpr-info.eu/), [CNIL guides](https://www.cnil.fr/en)

### Use of AI

AI assistants were used as helpers, never as authors of unreviewed code: every
change went through tests, linters and a pull request review by another member.

- **Tasks:** drafting changes and their tests, checking the frontend against
  the backend API contracts, reviewing patches before pull requests, and
  debugging the local container stack.

## Team Information

| 42 login | GitHub | Role | Responsibilities |
| --- | --- | --- | --- |
| mle-flem | PoQuatre | Tech Lead | Repository owner and reviewer. Infrastructure, CI, game server, netcode, sessions, API keys, live chat, match statistics |
| gmanique | gmanique | Product Owner, Backend Developer | Backend accounts: authentication, email flows, friends and chat API, two-factor authentication, GDPR routes |
| uanglade | Kayardurdass | Game Developer | Game client in C++: rendering, input, camera, shaders |
| atazzit | Atazzit55 | Project Manager, Frontend Developer | Frontend: design system and every screen of the website; leaderboard and statistics API |
| nlaporte | LAPORTENicolas | Frontend Developer | Frontend: leaderboard page, privacy policy and terms of service, profile page with the ranking system |

## Project Management

- **Timeline:** first commit on 26 September 2026, last merge on 2 December
  2026.
- **Task tracking:** GitHub Issues, each one assigned to the member who owns
  it.
- **Workflow:** one branch per feature, merged into `main` through a pull
  request reviewed by another member. GitHub Actions runs the tests, linters,
  formatters, migration checks and image builds on every pull request.
- **Communication:** Discord, for daily coordination, the API contracts
  between frontend and backend, and reviews.

## Technical Stack

A request enters through HAProxy, which forwards the TLS connection untouched
to nginx. nginx ends TLS, filters the request with ModSecurity, and routes
`/api/` to the Go backend and everything else to the frontend server. The
game traffic does not take this path: once a lobby is negotiated over HTTPS,
the browser talks to the backend directly over WebRTC (UDP port 9000).

| Layer | Technologies | Why |
| --- | --- | --- |
| Frontend | SolidJS 2, Solid Router, server-side rendering, Tailwind CSS 4, TypeScript, Vite, Vitest, oxlint and oxfmt | Fine-grained reactivity without a virtual DOM keeps the interface light next to the game canvas; server-side rendering gives a fast first paint |
| Backend | Go 1.27, Echo v5, Bun ORM, SCS sessions stored in PostgreSQL, Pion WebRTC, Box2D, Ark (entity component system), FlatBuffers, swag | One compiled service whose concurrency fits both the API and a 60 Hz game loop |
| Game client | C++ with raylib, EnTT and spdlog, compiled to WebAssembly with Emscripten | The same code builds natively for tests and for the browser |
| Database | PostgreSQL 18 | The data is relational (users, friendships, messages, matches). Constraints and transactions protect it, window functions compute the rankings, and `uuidv7()` generates the keys |
| Security | ModSecurity with the OWASP Core Rule Set 4.30, HashiCorp Vault 2.2, HAProxy 3.4, bcrypt, TOTP | Several independent layers: the application never holds a static database password, internal certificates are short-lived, and the SMTP credentials are kept in Vault's KV store |
| Tooling | Podman Compose, GNU Make, Mise, GitHub Actions, Mailpit and pgweb in development | Reproducible environments on the school computers, without root access |

Binary game packets are described once in `schemas/*.fbs` and generated for
both Go and C++, so the server and the game client cannot drift apart.

## Database Schema

PostgreSQL holds 13 tables, created by the migrations in
`backend/migrations/`.

| Table | Key | Content |
| --- | --- | --- |
| `users` | `id` (uuid) | `username`, `email`, `password_hash` (bcrypt), `verified`, `created_at`, `updated_at`. Usernames are unique without regard to case, emails are unique |
| `user_verifications` | `user_id` | 6-digit `code` that verifies the email address, valid 10 minutes (`ends_at`) |
| `new_mail_verifications` | `user_id` | same code for a change of address, with the new `email` |
| `password_reset_tokens` | `id` (uuid) | `user_id`, `token_hash`, `expires_at` (15 minutes) |
| `email_2fa_tokens` | `id` (uuid) | `user_id`, `token_hash`, `expires_at`: login links sent by email |
| `user_2fa` | `user_id` | `email_enabled`, `totp_enabled`, `totp_secret`, `web_authn_enabled` |
| `sessions` | `token` | `data`, `expiry`: server-side sessions |
| `api_keys` | `user_id` | `key_hash` (unique), visible `prefix`, `created_at`, `last_used_at`: one key per user |
| `friend_relations` | `id` | `user_id`, `friend_id` |
| `friend_requests` | `id` | `sender_id`, `receiver_id`, `created_at` |
| `friend_message` | `id` | `sender_id`, `receiver_id`, `body`, `created_at` |
| `matches` | `id` (uuid) | `ended_at` |
| `match_players` | `id` | `match_id`, `user_id`, `was_registered`, `kills`, `destroyed_resources`, `deaths`, `total_xp`, `max_xp` |

Relationships:

- A match has one `match_players` row per participant. `match_id` is a foreign
  key to `matches`, and a user appears at most once per match.
- `match_players.user_id` is a foreign key to `users` with `ON DELETE SET
  NULL`. It is null for a guest and becomes null when an account is deleted;
  `was_registered` tells the two cases apart, so old matches stay complete.
- The other `user_id`, `sender_id`, `receiver_id` and `friend_id` columns
  refer to `users.id` without a database constraint. The backend deletes these
  rows itself when an account is deleted.

## Features List

| Feature | Description | Members |
| --- | --- | --- |
| Accounts | Sign-up, login with "stay signed in" (90 days instead of 24 hour of inactivity), logout, email verification by code, password reset by email, change of username, email and password | gmanique, mle-flem, atazzit |
| Two-factor authentication | A login link sent by email, or a code from an authenticator app set up with a QR code. Turning it on asks for the password | gmanique, atazzit |
| Friends | Send a request by username, accept or decline, remove a friend, from an overlay in the header | gmanique, atazzit |
| Private chat | Messages between friends, with new messages pushed live over the WebRTC connection | gmanique, mle-flem, atazzit |
| Profiles | Own and public profiles: identity, level, statistics and match history | atazzit, nlaporte |
| Match history | Each match with its date, rank, kills, shapes and XP, and the full ranking. Guests apear as `[GUEST]` | mle-flem, atazzit |
| Leaderboard | Global ranking by XP then kills, sortable by XP, kills, shapes, wins, win rate and K/D, with pagination | nlaporte, atazzit, mle-flem |
| The game | Quick play into a lobby, 5-minute rounds of up to 8 players, score bar, death screen with respawn countdown, round results, touch joystick | uanglade, mle-flem, atazzit |
| Settings | Profile, password, email verification, two-factor authentication, API key, data export, account deletion | atazzit, gmanique |
| Public API | A personal API key, shown once, that can be regenerated or revoked, limited to 60 requests per minute and documented with Swagger | mle-flem, atazzit, gmanique |
| Privacy | Export of all personal data, account deletion confirmed by the password, confirmation emails, privacy policy and terms of service | gmanique, nlaporte, atazzit |

## Modules

| Module | Type | Points | Status | Implementation | Members |
| --- | --- | ---: | --- | --- | --- |
| Framework for both the frontend and the backend | Major | 2 | Done | SolidJS 2 in `frontend/`, Echo v5 in `backend/` | atazzit, nlaporte, gmanique, mle-flem |
| Framework for the frontend | Minor | 1 | Done | SolidJS 2 in `frontend/` | atazzit, nlaporte |
| Framework for the backend | Minor | 1 | Done | Echo v5 in `backend/` | gmanique, mle-flem |
| Real-time features | Major | 2 | Done | WebRTC data channels between each browser and the server: game state 20 times per second, lobby and score updates, chat messages pushed live. Disconnections are detected and the client reconnects with exponential backoff (`backend/internal/game/webrtc/`, `frontend/src/context/WebRTCContext.tsx`) | mle-flem, gmanique, atazzit |
| Allow users to interact with other users | Major | 2 | Done | Chat, profiles and friends: `backend/internal/friends/`, `frontend/src/components/friends/`, `frontend/src/routes/profile/` | gmanique, mle-flem, atazzit, nlaporte |
| Public API with a secured API key | Major | 2 | Done | Hashed keys sent in `X-API-Key`, 60 requests per minute per IP and per key, Swagger at `/api/docs`. 7 endpoints accept the key | mle-flem, atazzit |
| WAF/ModSecurity (hardened) and HashiCorp Vault | Major | 2 | Done | OWASP Core Rule Set in blocking mode at paranoia level 2, with project rules in `nginx/modsecurity/`. Vault AppRole logins, dynamic PostgreSQL credentials valid 1 hour and an internal certificate authority, in `vault/` | mle-flem, gmanique |
| Complete web-based game | Major | 2 | Done | Rules, rounds and win conditions in `backend/internal/game/`, C++ client in `game/` | uanglade, mle-flem |
| Remote players | Major | 2 | Done | WebRTC data channels and a server-authoritative simulation. The client reconnects with exponential backoff (`frontend/src/context/WebRTCContext.tsx`) | mle-flem, uanglade |
| Multiplayer game (more than two players) | Major | 2 | Done | Lobbies of up to 8 tanks synchronized by the server (`backend/internal/game/webrtc/lobby.go`) | mle-flem, uanglade |
| Use an ORM for the database | Minor | 1 | Done | Bun in `backend/internal/database/` and in every repository | gmanique, mle-flem |
| Server-side rendering | Minor | 1 | Done | Enabled in `frontend/vite.config.ts`, served by `frontend/server.ts` | mle-flem |
| Complete 2FA system | Minor | 1 | Done | Email login links and authenticator apps (TOTP) in `backend/internal/auth/`, with the login and settings screens | gmanique, atazzit |
| GDPR compliance features | Minor | 1 | Done | `GET /api/auth/me/export`, `DELETE /api/auth/me`, confirmation emails, privacy page | gmanique, nlaporte, atazzit |
| Support for additional browsers | Minor | 1 | Done | Tested on Chrome, Firefox, Brave and Edge. The site and the game only use standard web APIs (WebRTC, WebAssembly, WebGL), without browser-specific code | all |
| Custom-made design system | Minor | 1 | Done | Color, spacing and radius tokens in `frontend/src/App.css`, and 19 reusable components in `frontend/src/components/ui/` | atazzit, mle-flem |
| Complete accessibilty compliance (WCAG 2.1 AA) | Major | 2 | Done | Tested in Google's Lighthouse checker | atazzit, nlaporte |
| Game stats & match history | Minor | 1 | Done | Track player in-game stats and display the in leaderboard and profile pages | nlaporte, atazzit, mle-flem |

### Modules of choice

#### Native Game & Netcode (& some very fun build system) (Major)

Native game fully built in C++23 and compiled for web with emscripten. We chose to do this to get native performance out of the web page and for fun. We faced challenges integrating the cmake build system inside the frontend's Containerfile and synchronizing the packets received from the server on the browser to the C++ game, as well as implementing other browser API and C++ libs. Adding virtual joystick controls for the game in C++ was also very challenging. It has value because it is blazingly fast and it is cool. We think that all speaks for itself as to why this should be major module.

#### Graphics Pipeline & Shaders (Minor)

The graphics pipeline used in the c++ rendererer using fragment and vertex shadersto create bloom and lighting. Again doing this with shaders and raylib is way faster than drawing function on a canvas in javascript for example. This allows us to have complex real-time shadows and a high quality bloom. Just look at that result and tell me it doesn't deserve a minor...

**Total: 30 points** (10 Major x 2 + 10 Minor x 1).

The game, its two multiplayer modules and the real-time layer are the heart
of the project. The WAF, Vault
and GDPR modules extend the security and privacy work of the mandatory part.
Server-side rendering, the ORM and the design system came naturally with our
stack.

## Individual Contributions

### mle-flem

- Infrastructure: Podman Compose stack with one network per pair of services,
  HAProxy, nginx with ModSecurity, Vault (AppRole, dynamic database
  credentials, certificates for nginx and PostgreSQL), Makefile, CI.
- Game server: WebRTC signaling and lobbies, the initial authoritative simulation,
  quick play, timed rounds, respawn delay, statistics saved when a round ends.
- The FlatBuffers protocol shared by the backend and the game, and the
  network layer of the game client.
- Persistent sessions with "stay signed in", API keys with rate limiting, chat
  messages delivered over WebRTC, the match statistics API.

### gmanique

- Authentication: sign-up, login, email verification, password reset, change
  of username and email with confirmation of the new address,
  case-insensitive usernames.
- Friends and chat API with pagination, GDPR export and account deletion, HTML
  emails.
- Two-factor authentication by email link and by authenticator app.

### uanglade

- Game client in C++: player input, projectiles, shapes, rendering.
- Graphics: SVG textures for tanks and projectiles, camera, crosshair and
  background grid, bloom post-processing, lighting and shadows, health and
  energy bars, tank colors.
- Touch joystick for mobile.
- Gameplay on the backend upgrades colors ressource shapes.

### atazzit

- Design system and theme from the team's Figma: tokens and the component
  library.
- Lobby, authentication pages, settings (profile, password, email, 2FA, API
  key, data export, account deletion), friends overlay and chat, score bar,
  round results and death screens.
- Profile pages with statistics and match history, including `[GUEST]` privacy rules; leaderboard connected to the API.
- Leaderboard and statistics endpoints, with mle-flem.
- GDPR export and account deletion, HTML emails.

### nlaporte

- Leaderboard page: layout, metrics and pagination.
- Privacy policy and terms of service pages, later merged into one shared
  component.
- Profile page with the ranking system.

## Known Limitations

- With `make start`, emails need an SMTP server (see
  [Configuration](#configuration)). Without one, sign-up, login and the game
  work, but nothing that needs an email does: email verification, password
  reset, email 2FA, and the features reserved to verified accounts (friends,
  chat, API key).
- Avatars and the online status of friends are not implemented, so the
  "Standard user management" module is not claimed.
- The game uses fixed keys (W, A, S, D, Shift, mouse). The key settings are
  shown as "coming soon" until the game reads the saved bindings.
- Only one tank class is playable; the others are previews.
