package webrtc

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/google/uuid"
	pion "github.com/pion/webrtc/v4"

	"github.com/PoQuatre/ft_transcendence/backend/internal/game/simulation"
	"github.com/PoQuatre/ft_transcendence/backend/internal/matches"
)

const gameDuration = 5 * time.Minute

// Identity is obtained from the authenticated signaling request, never from a client message.
type Identity struct {
	AccountID string
	Username  string
	SessionID string
}

type player struct {
	lobby        *lobby
	channel      *pion.DataChannel
	stateChannel *pion.DataChannel
	ID           string `json:"id"`
	Username     string `json:"username"`
	accountID    string
	sessionID    string
	deaths       int64
	entityID     uint32
	generation   byte
	dead         bool
}

type scorePlayer struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	XP       int64  `json:"xp"`
	Kills    int64  `json:"kills"`
	Shapes   int64  `json:"shapes"`
}

type lobby struct {
	deadline time.Time
	world    *simulation.World
	stats    map[string]*matches.PlayerInput
	id       string
	players  []*player
	states   []simulation.State
	results  []scorePlayer
	postGame bool
	saved    bool
}

func (s *Server) SetMatchSaver(save func(context.Context, time.Time, []matches.PlayerInput) (uuid.UUID, error)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saveMatch = save
}

func (p *player) participantKey() string {
	if p.accountID != "" {
		return p.accountID
	}
	return p.ID
}

func (room *lobby) joinGame(p *player) {
	if room.stats == nil {
		room.stats = make(map[string]*matches.PlayerInput)
	}
	key := p.participantKey()
	if room.stats[key] == nil {
		entry := &matches.PlayerInput{}
		if p.accountID != "" {
			id, err := uuid.Parse(p.accountID)
			if err != nil {
				slog.Error("invalid player account ID", "error", err)
				return
			}
			entry.UserID = &id
		}
		room.stats[key] = entry
	}
}

func (room *lobby) collect(p *player) {
	if entry := room.stats[p.participantKey()]; entry != nil && p.entityID != 0 {
		stats := room.world.PlayerStats(p.entityID)
		entry.Kills += stats.Kills
		entry.DestroyedResources += stats.DestroyedResources
		entry.Deaths += stats.Deaths
		entry.MaxXP = max(entry.MaxXP, stats.MaxXP)
	}
}

// Called with s.mu held. Saving is asynchronous so a slow database cannot stop games.
func (s *Server) finishMatch(room *lobby, endedAt time.Time) {
	if room.saved {
		return
	}
	scores := room.scores()
	room.results = nil
	for i, p := range room.players {
		if p.entityID != 0 {
			room.results = append(room.results, scores[i])
		}
	}
	room.saved = true
	for _, p := range room.players {
		room.collect(p)
	}
	if len(room.stats) == 0 || s.saveMatch == nil {
		return
	}
	players := make([]matches.PlayerInput, 0, len(room.stats))
	for _, stats := range room.stats {
		players = append(players, *stats)
	}
	for k := range room.world.Names {
		delete(room.world.Names, k)
	}

	save := s.saveMatch
	s.saveWG.Add(1)
	go func() {
		defer s.saveWG.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := save(ctx, endedAt, players); err != nil {
			slog.Error("save match statistics", "error", err)
		}
	}()
}

type controlMessage struct {
	Type string `json:"type"`
}

func newPlayer(identity Identity) (*player, error) {
	id, err := uuid.NewRandom()
	if err != nil {
		return nil, err
	}
	name := identity.Username
	if identity.AccountID == "" {
		name = "Guest-" + id.String()[:8]
	}
	return &player{ID: id.String(), Username: name, accountID: identity.AccountID, sessionID: identity.SessionID}, nil
}

func (s *Server) control(peer *pion.PeerConnection, channel *pion.DataChannel, message pion.DataChannelMessage) {
	var request controlMessage
	if !message.IsString || len(message.Data) > 4096 || json.Unmarshal(message.Data, &request) != nil {
		sendControl(channel, map[string]any{"type": "Error", "error": "invalid control message"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.players[peer]
	if p == nil {
		return
	}
	switch request.Type {
	case "QuickPlayRequest":
		if p.lobby == nil {
			if p.accountID != "" {
				for _, other := range s.players {
					if other.accountID == p.accountID && other.lobby != nil {
						sendControl(channel, map[string]any{"type": "Error", "error": "Your account is already in a lobby. Leave it before retrying."})
						return
					}
				}
			}
			var room *lobby
			for _, candidate := range s.lobbies {
				if len(candidate.players) < 8 {
					room = candidate
					break
				}
			}
			if room == nil {
				id, err := uuid.NewRandom()
				if err != nil {
					sendControl(channel, map[string]any{"type": "Error", "error": "could not create lobby"})
					return
				}
				room = &lobby{id: id.String(), world: simulation.New(), deadline: time.Now().Add(gameDuration)}
				if room.world == nil {
					sendControl(channel, map[string]any{"type": "Error", "error": "game capacity reached"})
					return
				}
				s.lobbies = append(s.lobbies, room)
			}
			room.players = append(room.players, p)
			p.lobby = room
			p.generation++
			p.deaths, p.dead = 0, false
			if !room.postGame && time.Now().Before(room.deadline) {
				p.entityID = room.world.AddPlayer()
				room.world.Names[p.entityID] = p.Username
				room.joinGame(p)
			} else {
				p.entityID = 0
			}
			s.broadcast(room)
			if room.postGame {
				sendResults(p.channel, room)
			}
		} else {
			sendState(channel, p.lobby, p)
			if p.lobby.postGame {
				sendResults(channel, p.lobby)
			}
		}
	case "LeaveGameRequest":
		s.leave(p)
		sendControl(channel, map[string]any{"type": "GameLeft"})
	default:
		sendControl(channel, map[string]any{"type": "Error", "error": "unknown control message"})
	}
}

// Called with s.mu held, including during disconnect cleanup.
func (s *Server) leave(p *player) {
	room := p.lobby
	if room == nil {
		return
	}
	now := time.Now()
	if !room.postGame && !now.Before(room.deadline) {
		s.finishMatch(room, room.deadline)
	}
	if !room.saved {
		room.collect(p)
	}
	p.lobby = nil
	if room.world != nil {
		room.world.RemovePlayer(p.entityID)
	}
	for i, member := range room.players {
		if member == p {
			room.players = append(room.players[:i], room.players[i+1:]...)
			break
		}
	}
	if len(room.players) > 0 {
		s.broadcast(room)
		return
	}
	s.finishMatch(room, now)
	for i, candidate := range s.lobbies {
		if candidate == room {
			if room.world != nil {
				room.world.Close()
			}
			s.lobbies = append(s.lobbies[:i], s.lobbies[i+1:]...)
			break
		}
	}
}

func (s *Server) broadcast(room *lobby) {
	for _, p := range room.players {
		sendState(p.channel, room, p)
	}
}

func (room *lobby) scores() []scorePlayer {
	players := make([]scorePlayer, 0, len(room.players))
	for _, p := range room.players {
		var kills, shapes int64
		if entry := room.stats[p.participantKey()]; entry != nil {
			kills, shapes = entry.Kills, entry.DestroyedResources
		}
		if !room.saved && p.entityID != 0 {
			stats := room.world.PlayerStats(p.entityID)
			kills += stats.Kills
			shapes += stats.DestroyedResources
		}
		players = append(players, scorePlayer{ID: p.ID, Username: p.Username, XP: kills*5 + shapes, Kills: kills, Shapes: shapes})
	}
	return players
}

func sendState(channel *pion.DataChannel, room *lobby, p *player) {
	remaining := max(int64(0), time.Until(room.deadline).Milliseconds())
	sendControl(channel, map[string]any{"type": "LobbyState", "lobbyId": room.id, "selfId": p.ID, "players": room.scores(), "remainingMs": remaining})
}

func sendResults(channel *pion.DataChannel, room *lobby) {
	sendControl(channel, map[string]any{"type": "MatchEnded", "players": room.results, "nextRoundMs": max(int64(0), time.Until(room.deadline).Milliseconds())})
}

func sendControl(channel *pion.DataChannel, value any) {
	if channel == nil {
		return
	}
	data, err := json.Marshal(value)
	if err == nil {
		err = channel.SendText(string(data))
	}
	if err != nil {
		slog.Debug("send control message", "error", err)
	}
}
