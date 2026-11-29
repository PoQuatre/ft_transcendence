package webrtc

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
	pion "github.com/pion/webrtc/v4"

	"github.com/PoQuatre/ft_transcendence/backend/internal/game/simulation"
	"github.com/PoQuatre/ft_transcendence/backend/internal/matches"
)

func TestMatchSaveIncludesPlayersWhoLeftAndCombinesAccounts(t *testing.T) {
	s := &Server{}
	saved := make(chan []matches.PlayerInput, 2)
	s.SetMatchSaver(func(_ context.Context, _ time.Time, players []matches.PlayerInput) (uuid.UUID, error) {
		saved <- players
		return uuid.New(), nil
	})
	room := &lobby{world: simulation.New(), deadline: time.Now().Add(time.Minute)}
	s.lobbies = []*lobby{room}
	account := uuid.New()
	join := func(id, accountID string) *player {
		p := &player{ID: id, accountID: accountID, lobby: room, entityID: room.world.AddPlayer()}
		room.players = append(room.players, p)
		room.joinGame(p)
		return p
	}
	guest := join("guest", "")
	first := join("first", account.String())
	play := func(p *player) simulation.Stats {
		t.Helper()
		for tick := range 3000 {
			var playerState, resource simulation.State
			distance := math.Inf(1)
			states := room.world.States()
			for _, state := range states {
				if state.ID == p.entityID {
					playerState = state
				}
			}
			for _, state := range states {
				if state.Kind == simulation.ResourceKind && state.Health > 0 {
					d := math.Hypot(float64(state.X-playerState.X), float64(state.Y-playerState.Y))
					if d < distance {
						distance, resource = d, state
					}
				}
			}
			angle := math.Atan2(float64(resource.Y-playerState.Y), float64(resource.X-playerState.X))
			if angle < 0 {
				angle += 2 * math.Pi
			}
			room.world.SetInput(p.entityID, simulation.Input{ID: uint32(tick + 1), Aim: uint16(angle * 65536 / (2 * math.Pi)), Buttons: simulation.Fire})
			room.world.Step()
			if stats := room.world.PlayerStats(p.entityID); stats.DestroyedResources > 0 {
				return stats
			}
		}
		t.Fatal("player did not destroy a resource")
		return simulation.Stats{}
	}
	firstStats := play(first)
	firstScore := room.scores()[1]
	if firstScore.XP != firstStats.Kills*5+firstStats.DestroyedResources {
		t.Fatalf("live total XP = %d, stats = %+v", firstScore.XP, firstStats)
	}
	s.leave(first)
	second := join("second", account.String())
	secondStats := play(second)
	secondScore := room.scores()[1]
	if secondScore.XP != firstScore.XP+secondStats.Kills*5+secondStats.DestroyedResources {
		t.Fatalf("rejoined total XP = %d, previous = %+v, current = %+v", secondScore.XP, firstScore, secondStats)
	}
	s.leave(guest)
	s.leave(second)
	s.saveWG.Wait()
	select {
	case players := <-saved:
		if len(players) != 2 {
			t.Fatalf("got %d participants, want guest and one registered player", len(players))
		}
		var registered int
		for _, p := range players {
			if p.UserID != nil && *p.UserID == account {
				registered++
				if p.DestroyedResources != firstStats.DestroyedResources+secondStats.DestroyedResources || p.MaxXP != max(firstStats.MaxXP, secondStats.MaxXP) {
					t.Errorf("combined stats = %+v, first %+v, second %+v", p, firstStats, secondStats)
				}
			}
		}
		if registered != 1 {
			t.Fatalf("registered participants: %d", registered)
		}
	default:
		t.Fatal("last departure did not save the match")
	}
	select {
	case <-saved:
		t.Fatal("match saved more than once")
	default:
	}
}

func TestTimerSavesMatchAndRestarts(t *testing.T) {
	s, err := New(0, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := s.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()
	saved := make(chan []matches.PlayerInput, 2)
	s.SetMatchSaver(func(_ context.Context, _ time.Time, players []matches.PlayerInput) (uuid.UUID, error) {
		saved <- players
		return uuid.New(), nil
	})
	peer, err := s.api.NewPeerConnection(pion.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	p := &player{ID: "guest"}
	if err := s.managePlayer(peer, nil, p); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	room := &lobby{world: simulation.New(), deadline: time.Now().Add(-11 * time.Second)}
	p.lobby, p.entityID = room, room.world.AddPlayer()
	room.players = []*player{p}
	room.joinGame(p)
	s.lobbies = []*lobby{room}
	s.mu.Unlock()
	select {
	case players := <-saved:
		if len(players) != 1 {
			t.Fatalf("got %d players, want 1", len(players))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timer did not save the match")
	}
	s.mu.Lock()
	if room.postGame || room.saved || len(room.stats) != 1 || p.generation != 1 {
		t.Errorf("next game did not start with fresh participant stats")
	}
	s.mu.Unlock()
	select {
	case <-saved:
		t.Fatal("timer saved the same match twice")
	default:
	}
}

func TestCloseWaitsForActiveMatchSave(t *testing.T) {
	s, err := New(0, nil)
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	release := make(chan struct{})
	s.SetMatchSaver(func(_ context.Context, _ time.Time, players []matches.PlayerInput) (uuid.UUID, error) {
		close(started)
		<-release
		if len(players) != 1 {
			t.Errorf("got %d participants, want 1", len(players))
		}
		return uuid.New(), nil
	})
	peer, err := s.api.NewPeerConnection(pion.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	p := &player{ID: "guest"}
	if err := s.managePlayer(peer, nil, p); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	room := &lobby{world: simulation.New(), deadline: time.Now().Add(time.Minute)}
	p.lobby, p.entityID = room, room.world.AddPlayer()
	room.players = []*player{p}
	room.joinGame(p)
	s.lobbies = []*lobby{room}
	s.mu.Unlock()
	closed := make(chan error, 1)
	go func() { closed <- s.Close() }()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown did not start saving")
	}
	select {
	case closeErr := <-closed:
		close(release)
		t.Fatalf("shutdown returned before the save finished: %v", closeErr)
	default:
	}
	close(release)
	if err := <-closed; err != nil {
		t.Fatal(err)
	}
}

func TestFinishedMatchIsSavedOnlyOnce(t *testing.T) {
	s := &Server{}
	saved := make(chan time.Time, 2)
	s.SetMatchSaver(func(_ context.Context, ended time.Time, _ []matches.PlayerInput) (uuid.UUID, error) {
		saved <- ended
		return uuid.New(), nil
	})
	deadline := time.Now().Add(-time.Second)
	room := &lobby{world: simulation.New(), deadline: deadline}
	s.lobbies = []*lobby{room}
	p := &player{ID: "guest", lobby: room, entityID: room.world.AddPlayer()}
	room.players = []*player{p}
	room.joinGame(p)
	s.finishMatch(room, deadline)
	s.leave(p)
	s.saveWG.Wait()
	if ended := <-saved; !ended.Equal(deadline) {
		t.Fatalf("end time = %v, want %v", ended, deadline)
	}
	select {
	case <-saved:
		t.Fatal("match saved more than once")
	default:
	}
}
