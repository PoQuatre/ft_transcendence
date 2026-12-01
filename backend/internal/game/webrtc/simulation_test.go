package webrtc

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	flatbuffers "github.com/google/flatbuffers/go"
	pion "github.com/pion/webrtc/v4"

	"github.com/PoQuatre/ft_transcendence/backend/internal/game/protocol"
	wire "github.com/PoQuatre/ft_transcendence/backend/internal/game/protocol/generated"
	"github.com/PoQuatre/ft_transcendence/backend/internal/game/simulation"
)

func TestControlReportsRoundAndRestart(t *testing.T) {
	server, err := New(0, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := server.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	connect := func() chan []byte {
		t.Helper()
		client, connectErr := pion.NewPeerConnection(pion.Configuration{})
		if connectErr != nil {
			t.Fatal(connectErr)
		}
		t.Cleanup(func() {
			if closeErr := client.Close(); closeErr != nil {
				t.Error(closeErr)
			}
		})
		control, channelErr := client.CreateDataChannel("control", nil)
		if channelErr != nil {
			t.Fatal(channelErr)
		}
		messages := make(chan []byte, 32)
		control.OnMessage(func(message pion.DataChannelMessage) {
			select {
			case messages <- message.Data:
			default:
			}
		})
		control.OnOpen(func() {
			if sendErr := control.SendText(`{"type":"QuickPlayRequest"}`); sendErr != nil {
				t.Error(sendErr)
			}
		})
		offer, offerErr := client.CreateOffer(nil)
		if offerErr != nil {
			t.Fatal(offerErr)
		}
		gathered := pion.GatheringCompletePromise(client)
		if setErr := client.SetLocalDescription(offer); setErr != nil {
			t.Fatal(setErr)
		}
		<-gathered
		answer, answerErr := server.answer(t.Context(), *client.LocalDescription(), Identity{})
		if answerErr != nil {
			t.Fatal(answerErr)
		}
		if setErr := client.SetRemoteDescription(*answer); setErr != nil {
			t.Fatal(setErr)
		}
		return messages
	}
	type message struct {
		Type        string        `json:"type"`
		SelfID      string        `json:"selfId"`
		Players     []scorePlayer `json:"players"`
		RemainingMs int64         `json:"remainingMs"`
		NextRoundMs int64         `json:"nextRoundMs"`
		KillerID    string        `json:"killerId"`
	}
	receive := func(messages <-chan []byte, want string) message {
		t.Helper()
		timeout := time.After(5 * time.Second)
		for {
			select {
			case data := <-messages:
				var body message
				if parseErr := json.Unmarshal(data, &body); parseErr != nil {
					t.Fatal(parseErr)
				}
				if body.Type == want {
					return body
				}
			case <-timeout:
				t.Fatalf("timed out waiting for %s", want)
			}
		}
	}
	messages := connect()
	state := receive(messages, "LobbyState")
	if len(state.Players) != 1 {
		t.Fatalf("invalid players: %v", state)
	}
	first := state.Players[0]
	if state.SelfID != first.ID || first.XP != 0 || state.RemainingMs <= 0 {
		t.Fatalf("invalid lobby state: %v", state)
	}
	victimMessages := connect()
	victimState := receive(victimMessages, "LobbyState")
	server.mu.Lock()
	room := server.lobbies[0]
	var shooter, victim *player
	for _, p := range room.players {
		if p.ID == state.SelfID {
			shooter = p
		}
		if p.ID == victimState.SelfID {
			victim = p
		}
	}
	if shooter == nil || victim == nil {
		server.mu.Unlock()
		t.Fatal("missing players")
	}
	for tick := uint32(1); tick <= 5000 && room.world.PlayerStats(victim.entityID).Deaths == 0; tick++ {
		var from, to simulation.State
		for _, entity := range room.world.States() {
			if entity.ID == shooter.entityID {
				from = entity
			}
			if entity.ID == victim.entityID {
				to = entity
			}
		}
		dx, dy := float64(to.X-from.X), float64(to.Y-from.Y)
		angle := math.Atan2(dy, dx)
		if angle < 0 {
			angle += 2 * math.Pi
		}
		var x, y int8
		if distance := math.Hypot(dx, dy); distance > 15 {
			x, y = int8(dx/distance*127), int8(dy/distance*127)
		}
		room.world.SetInput(shooter.entityID, simulation.Input{ID: tick, X: x, Y: y, Aim: uint16(angle * 65536 / (2 * math.Pi)), Buttons: simulation.Fire})
		room.world.Step()
	}
	deathTick := room.world.Tick
	killed := room.world.PlayerStats(victim.entityID).Deaths > 0
	room.world.SetInput(shooter.entityID, simulation.Input{ID: 5001})
	server.mu.Unlock()
	if !killed {
		t.Fatal("shooter did not destroy the other player")
	}
	death := receive(victimMessages, "PlayerDied")
	if death.KillerID != shooter.ID {
		t.Fatalf("incorrect killer: %+v", death)
	}
	wait := time.After(100 * time.Millisecond)
waiting:
	for {
		select {
		case data := <-victimMessages:
			var body message
			if parseErr := json.Unmarshal(data, &body); parseErr != nil {
				t.Fatal(parseErr)
			}
			if body.Type == "PlayerRespawned" {
				t.Fatal("respawn was announced before the delay")
			}
		case <-wait:
			break waiting
		}
	}
	server.mu.Lock()
	for room.world.Tick < deathTick+simulation.TickRate*5-1 {
		room.world.Step()
	}
	aliveEarly := room.world.PlayerAlive(victim.entityID)
	server.mu.Unlock()
	if aliveEarly {
		t.Fatal("victim respawned before the five-second delay")
	}
	receive(victimMessages, "PlayerRespawned")
	server.mu.Lock()
	server.lobbies[0].deadline = time.Now()
	server.mu.Unlock()
	result := receive(messages, "MatchEnded")
	if len(result.Players) != 2 || result.NextRoundMs <= 0 {
		t.Fatalf("invalid result: %v", result)
	}
	late := connect()
	lateState := receive(late, "LobbyState")
	lateResult := receive(late, "MatchEnded")
	if len(lateState.Players) != 3 || len(lateResult.Players) != 2 || lateResult.Players[0].ID != first.ID || lateResult.NextRoundMs <= 0 {
		t.Fatalf("late joiner did not receive frozen results: state=%v result=%v", lateState, lateResult)
	}
	server.mu.Lock()
	server.lobbies[0].deadline = time.Now()
	server.mu.Unlock()
	receive(messages, "RoundStarted")
	state = receive(messages, "LobbyState")
	if state.SelfID != first.ID {
		t.Fatalf("missing identity after restart: %v", state)
	}
}

func TestQuickPlayReceivesWorldState(t *testing.T) {
	server, err := New(0, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := server.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	client, err := pion.NewPeerConnection(pion.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := client.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	control, err := client.CreateDataChannel("control", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, channelErr := client.CreateDataChannel("event", nil); channelErr != nil {
		t.Fatal(channelErr)
	}
	ordered, retries := false, uint16(0)
	state, err := client.CreateDataChannel("state", &pion.DataChannelInit{Ordered: &ordered, MaxRetransmits: &retries})
	if err != nil {
		t.Fatal(err)
	}
	if _, channelErr := client.CreateDataChannel("sync", &pion.DataChannelInit{Ordered: &ordered}); channelErr != nil {
		t.Fatal(channelErr)
	}
	packets := make(chan []byte, 1)
	controlMessages := make(chan pion.DataChannelMessage, 3)
	control.OnMessage(func(message pion.DataChannelMessage) {
		controlMessages <- message
	})
	state.OnMessage(func(message pion.DataChannelMessage) {
		select {
		case packets <- message.Data:
		default:
		}
	})
	control.OnOpen(func() {
		if sendErr := control.Send([]byte(`{"type":"QuickPlayRequest"}`)); sendErr != nil {
			t.Error(sendErr)
		}
		if sendErr := control.SendText(`{`); sendErr != nil {
			t.Error(sendErr)
		}
		if sendErr := control.SendText(`{"type":"QuickPlayRequest"}`); sendErr != nil {
			t.Error(sendErr)
		}
	})
	offer, err := client.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	gathered := pion.GatheringCompletePromise(client)
	if setErr := client.SetLocalDescription(offer); setErr != nil {
		t.Fatal(setErr)
	}
	<-gathered
	answer, err := server.answer(t.Context(), *client.LocalDescription(), Identity{})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.SetRemoteDescription(*answer); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Error", "Error", "LobbyState"} {
		select {
		case message := <-controlMessages:
			var body struct {
				Type string `json:"type"`
			}
			if !message.IsString || json.Unmarshal(message.Data, &body) != nil || body.Type != want {
				t.Fatalf("control message = %q (text=%t), want JSON %s", message.Data, message.IsString, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("no control response for %s", want)
		}
	}
	select {
	case packet := <-packets:
		frame, ok := protocol.ParseMessage(protocol.ChannelState, packet)
		if !ok || frame.PacketID != byte(wire.StatePacketIdWorldDelta) {
			t.Fatal("invalid world state")
		}
		delta := wire.GetRootAsWorldDelta(frame.Payload, 0)
		if !delta.FullState() || delta.LocalEntityId() == 0 || delta.UpsertsLength() != 21 {
			t.Fatal("missing local player")
		}
		b := flatbuffers.NewBuilder(64)
		wire.PlayerInputStartFramesVector(b, 1)
		wire.CreateInputFrame(b, 0, 0, 0, wire.InputButtonsFire)
		frames := b.EndVector(1)
		wire.PlayerInputStart(b)
		wire.PlayerInputAddFirstInputId(b, 1)
		wire.PlayerInputAddFrames(b, frames)
		wire.FinishPlayerInputBuffer(b, wire.PlayerInputEnd(b))
		if err := state.Send(append([]byte{byte(wire.StatePacketIdPlayerInput), frame.SessionGeneration}, b.FinishedBytes()...)); err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("quick play received no world state")
	}
	timeout := time.After(5 * time.Second)
	var oldGeneration byte
shot:
	for {
		select {
		case packet := <-packets:
			frame, ok := protocol.ParseMessage(protocol.ChannelState, packet)
			if !ok {
				t.Fatal("invalid world state after firing")
			}
			delta := wire.GetRootAsWorldDelta(frame.Payload, 0)
			for i := range delta.UpsertsLength() {
				var entity wire.EntityState
				if delta.Upserts(&entity, i) && entity.Kind() == wire.EntityKindProjectile {
					oldGeneration = frame.SessionGeneration
					break shot
				}
			}
		case <-timeout:
			t.Fatal("shot was not replicated")
		}
	}
	server.mu.Lock()
	server.lobbies[0].deadline = time.Now().Add(-11 * time.Second)
	server.mu.Unlock()
	timeout = time.After(5 * time.Second)
	for {
		select {
		case packet := <-packets:
			frame, ok := protocol.ParseMessage(protocol.ChannelState, packet)
			if ok && frame.SessionGeneration == oldGeneration+1 {
				delta := wire.GetRootAsWorldDelta(frame.Payload, 0)
				if !delta.FullState() || delta.LocalEntityId() == 0 || delta.UpsertsLength() != 21 {
					t.Fatal("restart snapshot is not a fresh world")
				}
				return
			}
		case <-timeout:
			t.Fatal("no new-generation snapshot after restart")
		}
	}
}

func TestSnapshotIsSelfContainedAndIdentifiesRecipient(t *testing.T) {
	w := simulation.New()
	defer w.Close()
	a, b := w.AddPlayer(), w.AddPlayer()
	w.SetInput(a, simulation.Input{ID: 7, X: 127})
	w.Step()
	packet := snapshot(w.Tick, &player{entityID: a, generation: 4}, w.States())
	frame, ok := protocol.ParseMessage(protocol.ChannelState, packet)
	if !ok || frame.SessionGeneration != 4 {
		t.Fatal("invalid snapshot frame")
	}
	delta := wire.GetRootAsWorldDelta(frame.Payload, 0)
	if !delta.FullState() || delta.LocalEntityId() != a || delta.LastProcessedInputId() != 7 || delta.UpsertsLength() != 22 {
		t.Fatal("invalid snapshot contents")
	}
	w.RemovePlayer(b)
	frame, ok = protocol.ParseMessage(protocol.ChannelState, snapshot(w.Tick+1, &player{entityID: a}, w.States()))
	if !ok || wire.GetRootAsWorldDelta(frame.Payload, 0).UpsertsLength() != 21 {
		t.Fatal("removed player remains")
	}
}

func TestFullLobbySnapshotFitsTransport(t *testing.T) {
	w := simulation.New()
	defer w.Close()
	var id uint32
	for range 8 {
		id = w.AddPlayer()
	}
	for tick := range 120 {
		for _, state := range w.States() {
			if state.Kind == simulation.TankKind {
				w.SetInput(state.ID, simulation.Input{ID: uint32(tick + 1), Buttons: simulation.Fire, Aim: 16384})
			}
		}
		w.Step()
	}
	packet := snapshot(1, &player{entityID: id, generation: 1}, w.States())
	if len(packet) > 8192 {
		t.Fatalf("snapshot exceeds bridge limit: %d", len(packet))
	}
	if _, ok := protocol.ParseMessage(protocol.ChannelState, packet); !ok {
		t.Fatal("invalid full lobby snapshot")
	}
}

func TestMaximumSnapshotFitsTransport(t *testing.T) {
	states := make([]simulation.State, 8+20+simulation.MaxProjectiles)
	for i := range states {
		states[i] = simulation.State{ID: uint32(i + 1), Kind: simulation.ResourceKind, X: 25, Y: -25, VX: 20, VY: -10, Aim: 30000, Health: 100, Rotation: 1.5, RessourceKind: simulation.RessourceSquare}
	}
	packet := snapshot(1, &player{entityID: 1}, states)
	if len(packet) > 8192 {
		t.Fatalf("maximum snapshot is %d bytes", len(packet))
	}
	if _, ok := protocol.ParseMessage(protocol.ChannelState, packet); !ok {
		t.Fatal("maximum snapshot rejected")
	}
}

func TestSnapshotCarriesResourceShapeAndMotion(t *testing.T) {
	states := []simulation.State{{ID: 1, Kind: simulation.ResourceKind, X: 2, VX: 0.25, Rotation: float32(math.Pi / 2), RessourceKind: simulation.RessourceSquare}}
	frame, ok := protocol.ParseMessage(protocol.ChannelState, snapshot(1, &player{}, states))
	if !ok {
		t.Fatal("invalid snapshot")
	}
	var entity wire.EntityState
	if !wire.GetRootAsWorldDelta(frame.Payload, 0).Upserts(&entity, 0) || entity.ResourceShape() != wire.ResourceShapeSquare || entity.Rotation() != 16384 || entity.Velocity(nil).X() != 25 {
		t.Fatal("resource shape or motion not serialized")
	}
	if !entity.MutateResourceShape(wire.ResourceShape(99)) {
		t.Fatal("cannot modify resource shape")
	}
	if _, ok := protocol.ParseMessage(protocol.ChannelState, append([]byte{byte(wire.StatePacketIdWorldDelta), 0}, frame.Payload...)); ok {
		t.Fatal("invalid resource shape accepted")
	}
}

func TestQuantizeClampsOutOfRange(t *testing.T) {
	if quantize(500) != math.MaxInt16 || quantize(-500) != math.MinInt16 || quantize(1.25) != 125 {
		t.Fatal("quantization did not preserve scale and clamp")
	}
}

func TestInputRequiresCurrentLobbyGeneration(t *testing.T) {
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
	b := flatbuffers.NewBuilder(64)
	wire.PlayerInputStartFramesVector(b, 1)
	wire.CreateInputFrame(b, 127, 0, 0, 0)
	frames := b.EndVector(1)
	wire.PlayerInputStart(b)
	wire.PlayerInputAddFirstInputId(b, 5)
	wire.PlayerInputAddFrames(b, frames)
	wire.FinishPlayerInputBuffer(b, wire.PlayerInputEnd(b))
	message := append([]byte{byte(wire.StatePacketIdPlayerInput), p.generation - 1}, b.FinishedBytes()...)
	s.input(peer, pion.DataChannelMessage{Data: message})
	s.mu.Lock()
	if playerInputID(p) != 0 {
		t.Fatal("accepted old generation")
	}
	s.mu.Unlock()
	message[1] = p.generation
	s.input(peer, pion.DataChannelMessage{Data: message})
	s.mu.Lock()
	p.lobby.world.Step()
	if playerInputID(p) != 5 {
		t.Fatal("ignored current generation")
	}
	p.lobby.deadline = time.Now().Add(-time.Second)
	s.mu.Unlock()
	wire.GetRootAsPlayerInput(message[2:], 0).MutateFirstInputId(6)
	s.input(peer, pion.DataChannelMessage{Data: message})
	s.mu.Lock()
	p.lobby.world.Step()
	got := playerInputID(p)
	s.mu.Unlock()
	if got != 5 {
		t.Fatal("accepted input after game deadline")
	}
	s.mu.Lock()
	p.lobby.postGame = true
	p.lobby.deadline = time.Now().Add(10 * time.Second)
	s.mu.Unlock()
	s.input(peer, pion.DataChannelMessage{Data: message})
	s.mu.Lock()
	p.lobby.world.Step()
	got = playerInputID(p)
	s.mu.Unlock()
	if got != 5 {
		t.Fatal("accepted input during post-game wait")
	}
}

func TestInputProcessesBatchDashEdge(t *testing.T) {
	w := simulation.NewWithSeed(42)
	defer w.Close()
	peer := &pion.PeerConnection{}
	p := &player{lobby: &lobby{world: w, deadline: time.Now().Add(time.Minute)}, entityID: w.AddPlayer(), generation: 1}
	s := &Server{players: map[*pion.PeerConnection]*player{peer: p}}
	b := flatbuffers.NewBuilder(64)
	wire.PlayerInputStartFramesVector(b, 3)
	wire.CreateInputFrame(b, 127, 0, 0, 0)
	wire.CreateInputFrame(b, 127, 0, 0, wire.InputButtonsDash)
	wire.CreateInputFrame(b, 127, 0, 0, 0)
	frames := b.EndVector(3)
	wire.PlayerInputStart(b)
	wire.PlayerInputAddFirstInputId(b, 10)
	wire.PlayerInputAddFrames(b, frames)
	wire.FinishPlayerInputBuffer(b, wire.PlayerInputEnd(b))
	message := pion.DataChannelMessage{Data: append([]byte{byte(wire.StatePacketIdPlayerInput), 1}, b.FinishedBytes()...)}
	s.input(peer, message)
	if got := playerInputID(p); got != 0 {
		t.Fatalf("ACK before tick = %d, want 0", got)
	}
	w.Step()
	for _, state := range w.States() {
		if state.ID == p.entityID && (state.LastInput != 12 || state.VX < 20) {
			t.Fatalf("ACK/dash = %d/%f, want 12/dash", state.LastInput, state.VX)
		}
	}
}

func playerInputID(p *player) uint32 {
	for _, state := range p.lobby.world.States() {
		if state.ID == p.entityID {
			return state.LastInput
		}
	}
	return 0
}
