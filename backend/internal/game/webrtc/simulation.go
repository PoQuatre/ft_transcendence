package webrtc

import (
	"log/slog"
	"math"
	"time"

	flatbuffers "github.com/google/flatbuffers/go"
	pion "github.com/pion/webrtc/v4"

	"github.com/PoQuatre/ft_transcendence/backend/internal/game/protocol"
	wire "github.com/PoQuatre/ft_transcendence/backend/internal/game/protocol/generated"
	"github.com/PoQuatre/ft_transcendence/backend/internal/game/simulation"
)

func (s *Server) simulate() {
	ticker := time.NewTicker(time.Second / simulation.TickRate)
	defer ticker.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-ticker.C:
			s.mu.Lock()
			for _, room := range s.lobbies {
				now := time.Now()
				if !room.postGame && !now.Before(room.deadline) {
					s.finishMatch(room, room.deadline)
				}
				wasPostGame := room.postGame
				if !room.advance(now) {
					if !wasPostGame && room.postGame {
						for _, p := range room.players {
							sendResults(p.channel, room)
						}
					}
					continue
				}
				if wasPostGame || room.saved {
					room.saved = false
					room.stats = nil
					for _, p := range room.players {
						p.deaths = 0
						p.dead = false
						room.joinGame(p)
						sendControl(p.channel, map[string]any{"type": "RoundStarted"})
					}
					s.broadcast(room)
				}
				room.world.Step()
				for _, p := range room.players {
					stats := room.world.PlayerStats(p.entityID)
					if stats.Deaths > p.deaths {
						p.deaths, p.dead = stats.Deaths, true
						killer := ""
						for _, other := range room.players {
							if other.entityID == stats.KillerID {
								killer = other.ID
								break
							}
						}
						sendControl(p.channel, map[string]any{"type": "PlayerDied", "killerId": killer, "respawnMs": 5000})
					}
					if p.dead && room.world.PlayerAlive(p.entityID) {
						p.dead = false
						sendControl(p.channel, map[string]any{"type": "PlayerRespawned"})
					}
				}
				if room.world.Tick%simulation.TickRate == 0 {
					s.broadcast(room)
				}
				if room.world.Tick%3 == 0 {
					room.states = room.world.AppendStates(room.states[:0])
					for _, p := range room.players {
						if p.stateChannel == nil || p.stateChannel.ReadyState() != pion.DataChannelStateOpen || p.stateChannel.BufferedAmount() > 256*1024 {
							continue
						}
						if err := p.stateChannel.Send(snapshot(room.world.Tick, p, room.states, room)); err != nil {
							slog.Debug("send world state", "error", err)
						}
					}
				}
			}
			s.mu.Unlock()
		}
	}
}

func (s *Server) input(peer *pion.PeerConnection, message pion.DataChannelMessage) {
	if message.IsString || len(message.Data) > protocol.MaxPayloadBytes {
		return
	}
	// FlatBuffers Go accessors panic on malformed input; isolate the peer.
	defer func() {
		if recover() != nil {
			if err := peer.Close(); err != nil {
				slog.Debug("close WebRTC peer after malformed input", "error", err)
			}
		}
	}()
	frame, ok := protocol.ParseMessage(protocol.ChannelState, message.Data)
	if !ok || frame.PacketID != byte(wire.StatePacketIdPlayerInput) {
		return
	}
	packet := wire.GetRootAsPlayerInput(frame.Payload, 0)
	var inputs [protocol.MaxInputFrames]simulation.Input
	count := packet.FramesLength()
	for index := range count {
		var frame wire.InputFrame
		if !packet.Frames(&frame, index) {
			return
		}
		inputs[index] = simulation.Input{ID: packet.FirstInputId() + uint32(index), X: frame.MovementX(), Y: frame.MovementY(), Aim: frame.AimAngle(), Buttons: uint8(frame.Buttons())}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.players[peer]
	if p != nil && p.lobby != nil && !p.lobby.postGame && time.Now().Before(p.lobby.deadline) && p.generation == frame.SessionGeneration {
		for _, in := range inputs[:count] {
			p.lobby.world.SetInput(p.entityID, in)
		}
	}
}

// Called with s.mu held.
func (room *lobby) advance(now time.Time) bool {
	if now.Before(room.deadline) {
		return !room.postGame
	}
	if !room.postGame {
		room.postGame = true
		room.deadline = room.deadline.Add(10 * time.Second)
		if now.Before(room.deadline) {
			return false
		}
	}
	if room.world != nil {
		room.world.Close()
		room.world = nil
	}
	room.world = simulation.New()
	if room.world == nil {
		slog.Error("could not create world for next game")
		room.deadline = now.Add(time.Second)
		return false
	}
	for _, p := range room.players {
		p.entityID = room.world.AddPlayer()
		p.generation++
	}
	room.postGame = false
	room.deadline = now.Add(gameDuration)
	return true
}

func snapshot(tick uint32, p *player, states []simulation.State, lobby *lobby) []byte {
	b := flatbuffers.NewBuilder(512)
	offsets := make([]flatbuffers.UOffsetT, 0, len(states))
	var ack uint32
	for _, state := range states {
		if state.ID == p.entityID {
			ack = state.LastInput
		}
		var nameOffset flatbuffers.UOffsetT
		if state.Kind == simulation.TankKind {
			found := false
			for _, p := range lobby.players {
				if p.entityID == state.ID {
					nameOffset = b.CreateString(p.Username)
					found = true
				}
			}
			if !found {
				nameOffset = b.CreateString("anonymous")
			}
		}
		wire.EntityStateStart(b)
		wire.EntityStateAddId(b, state.ID)
		wire.EntityStateAddKind(b, wire.EntityKind(state.Kind))
		wire.EntityStateAddPosition(b, wire.CreateVec2(b, quantize(state.X), quantize(state.Y)))
		wire.EntityStateAddVelocity(b, wire.CreateVec2(b, quantize(state.VX), quantize(state.VY)))
		wire.EntityStateAddAimAngle(b, state.Aim)
		wire.EntityStateAddHealth(b, state.Health)
		rotation := math.Mod(float64(state.Rotation), 2*math.Pi)
		if rotation < 0 {
			rotation += 2 * math.Pi
		}
		wire.EntityStateAddRotation(b, uint16(uint32(math.Round(rotation*65536/(2*math.Pi)))&0xffff))
		if state.Kind == simulation.ResourceKind {
			switch state.RessourceKind {
			case simulation.RessourceSquare:
				wire.EntityStateAddResourceShape(b, wire.ResourceShapeSquare)
				break
			case simulation.RessourceCircle:
				wire.EntityStateAddResourceShape(b, wire.ResourceShapeCircle)
				break
			case simulation.RessourceTriangle:
				wire.EntityStateAddResourceShape(b, wire.ResourceShapeTriangle)
				break
			}
		}
		wire.EntityStateAddColor(b, wire.Color(state.Color))

		if state.Kind == simulation.TankKind {
			wire.EntityStateAddSpeed(b, uint16(state.Speed))
			wire.EntityStateAddDamage(b, uint16(state.Damage))
		}

		if state.Kind == simulation.TankKind {
			wire.EntityStateAddName(b, nameOffset)
		}

		offsets = append(offsets, wire.EntityStateEnd(b))
	}
	wire.WorldDeltaStartUpsertsVector(b, len(offsets))
	for i := len(offsets) - 1; i >= 0; i-- {
		b.PrependUOffsetT(offsets[i])
	}
	upserts := b.EndVector(len(offsets))
	wire.WorldDeltaStart(b)
	wire.WorldDeltaAddSnapshotId(b, tick)
	wire.WorldDeltaAddServerTick(b, tick)
	wire.WorldDeltaAddLastProcessedInputId(b, ack)
	wire.WorldDeltaAddUpserts(b, upserts)
	wire.WorldDeltaAddLocalEntityId(b, p.entityID)
	wire.WorldDeltaAddFullState(b, true)
	wire.FinishWorldDeltaBuffer(b, wire.WorldDeltaEnd(b))
	return append([]byte{byte(wire.StatePacketIdWorldDelta), p.generation}, b.FinishedBytes()...)
}

func quantize(v float32) int16 {
	return int16(math.Max(math.Min(math.Round(float64(v)*100), math.MaxInt16), math.MinInt16))
}
