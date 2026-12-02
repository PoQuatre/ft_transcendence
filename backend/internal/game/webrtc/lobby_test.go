package webrtc

import (
	"testing"
	"time"

	pion "github.com/pion/webrtc/v4"

	"github.com/PoQuatre/ft_transcendence/backend/internal/game/simulation"
)

func TestRoundEndsWaitsAndRestarts(t *testing.T) {
	start := time.Now()
	room := &lobby{world: simulation.New(), deadline: start.Add(5 * time.Minute)}
	if room.world == nil {
		t.Fatal("could not create world")
	}
	defer func() {
		if room.world != nil {
			room.world.Close()
		}
	}()
	p := &player{lobby: room, generation: 1}
	p.entityID = room.world.AddPlayer()
	room.players = []*player{p}
	room.world.Step()
	oldWorld := room.world

	if !room.advance(start.Add(5*time.Minute - time.Nanosecond)) {
		t.Fatal("game ended early")
	}
	if room.advance(start.Add(5*time.Minute)) || !room.postGame {
		t.Fatal("game did not end at five minutes")
	}
	if room.advance(start.Add(5*time.Minute+10*time.Second-time.Nanosecond)) || room.world != oldWorld {
		t.Fatal("game restarted before the wait ended")
	}
	joining := &player{lobby: room, generation: 1}
	room.players = append(room.players, joining)
	if !room.advance(start.Add(5*time.Minute+10*time.Second)) || room.postGame {
		t.Fatal("game did not restart after ten seconds")
	}
	if room.world == oldWorld || room.world.Tick != 0 || p.generation != 2 || joining.generation != 2 || p.entityID == 0 || joining.entityID == 0 || p.entityID == joining.entityID {
		t.Fatal("restart did not reset the world and rejoin both players")
	}
	if !room.deadline.Equal(start.Add(10*time.Minute + 10*time.Second)) {
		t.Fatal("next game does not have five minutes")
	}
}

func TestDelayedTickDoesNotExtendPostGame(t *testing.T) {
	start := time.Now()
	room := &lobby{world: simulation.New(), deadline: start.Add(5 * time.Minute)}
	if room.world == nil {
		t.Fatal("could not create world")
	}
	defer func() { room.world.Close() }()
	p := &player{lobby: room, generation: 1}
	p.entityID = room.world.AddPlayer()
	room.players = []*player{p}
	if !room.advance(start.Add(5*time.Minute+20*time.Second)) || room.postGame || p.generation != 2 {
		t.Fatal("delayed tick did not restart after both deadlines")
	}
}

func TestJoinAfterDeadlineBeforeSimulationTick(t *testing.T) {
	room := &lobby{world: simulation.New(), deadline: time.Now().Add(-time.Second)}
	if room.world == nil {
		t.Fatal("could not create world")
	}
	defer func() { room.world.Close() }()
	existing := &player{lobby: room}
	existing.entityID = room.world.AddPlayer()
	room.players = []*player{existing}
	peer := &pion.PeerConnection{}
	joining := &player{}
	s := &Server{players: map[*pion.PeerConnection]*player{peer: joining}, lobbies: []*lobby{room}}
	s.control(peer, nil, pion.DataChannelMessage{IsString: true, Data: []byte(`{"type":"QuickPlayRequest"}`)})
	if joining.lobby != room || joining.entityID != 0 || len(room.world.States()) != 21 {
		t.Fatal("late joiner entered the expired world")
	}
	s.finishMatch(room, room.deadline)
	if len(room.results) != 1 {
		t.Fatalf("results include a player who joined after the deadline: %+v", room.results)
	}
}

func TestRejoiningResetsDeathTracking(t *testing.T) {
	room := &lobby{world: simulation.New(), deadline: time.Now().Add(time.Minute)}
	defer room.world.Close()
	peer := &pion.PeerConnection{}
	p := &player{ID: "player", deaths: 2, dead: true}
	s := &Server{players: map[*pion.PeerConnection]*player{peer: p}, lobbies: []*lobby{room}}
	s.control(peer, nil, pion.DataChannelMessage{IsString: true, Data: []byte(`{"type":"QuickPlayRequest"}`)})
	if p.deaths != 0 || p.dead || p.entityID == 0 {
		t.Fatalf("death tracking not reset on rejoin: %+v", p)
	}
}

func TestLeavingAtDeadlineFreezesResultsBeforeRemoval(t *testing.T) {
	room := &lobby{world: simulation.New(), deadline: time.Now().Add(-time.Second)}
	defer room.world.Close()
	first := &player{ID: "first", lobby: room, entityID: room.world.AddPlayer()}
	second := &player{ID: "second", lobby: room, entityID: room.world.AddPlayer()}
	room.players = []*player{first, second}
	s := &Server{lobbies: []*lobby{room}}
	s.leave(first)
	if len(room.results) != 2 || room.results[0].ID != "first" {
		t.Fatalf("departing player missing from results: %+v", room.results)
	}
}

func TestSimulationFreezesDuringPostGame(t *testing.T) {
	s, err := New(0, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := s.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	peer, err := s.api.NewPeerConnection(pion.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	p, err := newPlayer(Identity{})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.managePlayer(peer, nil, p); err != nil {
		t.Fatal(err)
	}
	s.control(peer, nil, pion.DataChannelMessage{IsString: true, Data: []byte(`{"type":"QuickPlayRequest"}`)})
	s.mu.Lock()
	room := p.lobby
	room.deadline = time.Now().Add(-time.Second)
	tick := room.world.Tick
	s.mu.Unlock()
	<-time.After(100 * time.Millisecond)
	s.mu.Lock()
	frozen := room.postGame && room.world.Tick == tick
	s.mu.Unlock()
	if !frozen {
		t.Fatal("simulation advanced during post-game wait")
	}
}

func TestJoinAndLeaveDuringPostGame(t *testing.T) {
	s, err := New(0, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := s.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	peers := make([]*pion.PeerConnection, 2)
	for i := range peers {
		peers[i], err = s.api.NewPeerConnection(pion.Configuration{})
		if err != nil {
			t.Fatal(err)
		}
		p, err := newPlayer(Identity{})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.managePlayer(peers[i], nil, p); err != nil {
			t.Fatal(err)
		}
	}
	join := pion.DataChannelMessage{IsString: true, Data: []byte(`{"type":"QuickPlayRequest"}`)}
	s.control(peers[0], nil, join)
	s.mu.Lock()
	room := s.lobbies[0]
	room.deadline = time.Now()
	room.advance(room.deadline)
	s.mu.Unlock()
	s.control(peers[1], nil, join)
	s.mu.Lock()
	joined := len(room.players) == 2 && room.players[1].entityID == 0
	s.mu.Unlock()
	if !joined {
		t.Fatal("player did not join the waiting lobby")
	}
	s.removePeer(peers[0])
	s.removePeer(peers[1])
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.lobbies) != 0 {
		t.Fatal("empty waiting lobby was not removed")
	}
}

func TestLobbyCapacityAndCleanup(t *testing.T) {
	s, err := New(0, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := s.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	peers := make([]*pion.PeerConnection, 9)
	for i := range peers {
		peers[i], err = s.api.NewPeerConnection(pion.Configuration{})
		if err != nil {
			t.Fatal(err)
		}
		p, err := newPlayer(Identity{})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.managePlayer(peers[i], nil, p); err != nil {
			t.Fatal(err)
		}
		s.control(peers[i], nil, pion.DataChannelMessage{IsString: true, Data: []byte(`{"type":"QuickPlayRequest"}`)})
	}
	if len(s.lobbies) != 2 || len(s.lobbies[0].players) != 8 || len(s.lobbies[1].players) != 1 {
		t.Fatal("expected lobbies of 8 and 1")
	}
	s.control(peers[0], nil, pion.DataChannelMessage{IsString: true, Data: []byte(`{"type":"QuickPlayRequest"}`)})
	if len(s.lobbies[0].players) != 8 {
		t.Fatal("repeat quick play added a player")
	}
	s.control(peers[8], nil, pion.DataChannelMessage{IsString: true, Data: []byte(`{"type":"LeaveGameRequest"}`)})
	if len(s.lobbies) != 1 {
		t.Fatal("empty lobby not removed")
	}
	for _, peer := range peers[:8] {
		s.removePeer(peer)
	}
	if len(s.lobbies) != 0 {
		t.Fatal("disconnect did not clean up lobby")
	}
}

func TestAccountConnectionsShareLobbyLimit(t *testing.T) {
	s, err := New(0, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := s.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	first, err := s.api.NewPeerConnection(pion.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := first.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	second, err := s.api.NewPeerConnection(pion.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := second.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	p, err := newPlayer(Identity{AccountID: "account", Username: "user"})
	if err != nil {
		t.Fatal(err)
	}
	if manageErr := s.managePlayer(first, nil, p); manageErr != nil {
		t.Fatal(manageErr)
	}
	other, err := newPlayer(Identity{AccountID: "account", Username: "user"})
	if err != nil {
		t.Fatal(err)
	}
	if manageErr := s.managePlayer(second, nil, other); manageErr != nil {
		t.Fatal(manageErr)
	}
	request := pion.DataChannelMessage{IsString: true, Data: []byte(`{"type":"QuickPlayRequest"}`)}
	s.control(first, nil, request)
	s.control(second, nil, request)
	if p.lobby == nil || other.lobby != nil {
		t.Fatal("second connection joined while account was already in a lobby")
	}
	p.lobby.postGame = true
	s.control(second, nil, request)
	if other.lobby != nil {
		t.Fatal("second connection joined while account was in a post-game lobby")
	}
	s.control(first, nil, pion.DataChannelMessage{IsString: true, Data: []byte(`{"type":"LeaveGameRequest"}`)})
	s.control(second, nil, request)
	if other.lobby == nil {
		t.Fatal("second connection could not join after leaving")
	}
	s.control(second, nil, pion.DataChannelMessage{IsString: true, Data: []byte(`{"type":"LeaveGameRequest"}`)})
	s.control(first, nil, request)
	s.removePeer(first)
	s.control(second, nil, request)
	if other.lobby == nil {
		t.Fatal("second connection could not join after disconnect")
	}
}

func TestDisconnectSessionRemovesLobbyPlayer(t *testing.T) {
	s, err := New(0, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := s.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	peer, err := s.api.NewPeerConnection(pion.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	p, err := newPlayer(Identity{AccountID: "account", Username: "user", SessionID: "session"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.managePlayer(peer, nil, p); err != nil {
		t.Fatal(err)
	}
	s.control(peer, nil, pion.DataChannelMessage{IsString: true, Data: []byte(`{"type":"QuickPlayRequest"}`)})
	other, err := s.api.NewPeerConnection(pion.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.managePlayer(other, nil, &player{accountID: "account", sessionID: "other"}); err != nil {
		t.Fatal(err)
	}
	sameSession, err := s.api.NewPeerConnection(pion.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.managePlayer(sameSession, nil, &player{accountID: "account", sessionID: "session"}); err != nil {
		t.Fatal(err)
	}
	s.DisconnectSession("session")
	if peer.ConnectionState() != pion.PeerConnectionStateClosed || sameSession.ConnectionState() != pion.PeerConnectionStateClosed || len(s.lobbies) != 0 || len(s.players) != 1 || other.ConnectionState() == pion.PeerConnectionStateClosed {
		t.Fatal("logout did not close and remove the account's lobby connection")
	}
}
