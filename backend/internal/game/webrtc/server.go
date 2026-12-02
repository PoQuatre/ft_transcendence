// Package webrtc provides data-channel-only WebRTC connections.
package webrtc

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/pion/ice/v4"
	pion "github.com/pion/webrtc/v4"

	"github.com/PoQuatre/ft_transcendence/backend/internal/matches"
)

var (
	errInvalidOffer      = errors.New("invalid SDP offer")
	errMediaNotSupported = errors.New("audio and video are not supported")
	errServerClosed      = errors.New("WebRTC server is closed")
)

const signalingTimeout = 10 * time.Second

var (
	dataChannelDeclarationTimeout = 10 * time.Second
	connectionTimeout             = 30 * time.Second
)

var unreliableMaxRetransmits = uint16(0)

type dataChannelConfig struct {
	maxRetransmits *uint16
	ordered        bool
}

var expectedDataChannels = map[string]dataChannelConfig{
	"control": {ordered: true},
	"event":   {ordered: true},
	"state":   {ordered: false, maxRetransmits: &unreliableMaxRetransmits},
	"sync":    {ordered: false},
}

type Server struct {
	api       *pion.API
	mux       *ice.MultiUDPMuxDefault
	players   map[*pion.PeerConnection]*player
	closeErr  error
	done      chan struct{}
	saveMatch func(context.Context, time.Time, []matches.PlayerInput) (uuid.UUID, error)
	lobbies   []*lobby
	closeOnce sync.Once
	closed    bool
	saveWG    sync.WaitGroup
	mu        sync.Mutex
}

func New(port int, external []string) (*Server, error) {
	mux, err := ice.NewMultiUDPMuxFromPort(port,
		ice.UDPMuxFromPortWithNetworks(ice.NetworkTypeUDP4),
		ice.UDPMuxFromPortWithLoopback(),
	)
	if err != nil {
		return nil, fmt.Errorf("listen for WebRTC UDP traffic: %w", err)
	}
	se := pion.SettingEngine{}
	se.SetICEUDPMux(mux)

	if len(external) == 0 {
		external = append(external, "127.0.0.1")
	}

	rewriteErr := se.SetICEAddressRewriteRules(
		pion.ICEAddressRewriteRule{
			Local:           "127.0.0.1",
			External:        external,
			AsCandidateType: pion.ICECandidateTypeHost,
			Mode:            pion.ICEAddressRewriteReplace,
		},
	)
	if rewriteErr != nil {
		closeErr := mux.Close()
		if closeErr != nil {
			return nil, errors.Join(
				fmt.Errorf("configure ICE address rewrite: %w", rewriteErr),
				fmt.Errorf("close WebRTC UDP listener: %w", closeErr),
			)
		}
		return nil, fmt.Errorf("configure ICE address rewrite: %w", rewriteErr)
	}

	s := &Server{
		api:     pion.NewAPI(pion.WithSettingEngine(se)),
		mux:     mux,
		players: make(map[*pion.PeerConnection]*player),
		done:    make(chan struct{}),
	}
	go s.simulate()
	return s, nil
}

func (s *Server) Close() error {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		close(s.done)
		peers := make([]*pion.PeerConnection, 0, len(s.players))
		for peer := range s.players {
			peers = append(peers, peer)
		}
		s.mu.Unlock()

		errs := make([]error, 0, len(peers)+1)
		for _, peer := range peers {
			s.removePeer(peer)
			if err := peer.Close(); err != nil {
				errs = append(errs, fmt.Errorf("close WebRTC peer: %w", err))
			}
		}
		s.saveWG.Wait()
		if err := s.mux.Close(); err != nil {
			errs = append(errs, fmt.Errorf("close WebRTC UDP listener: %w", err))
		}
		s.closeErr = errors.Join(errs...)
	})

	return s.closeErr
}

func (s *Server) answer(ctx context.Context, offer pion.SessionDescription, identity Identity) (*pion.SessionDescription, error) {
	ctx, cancel := context.WithTimeout(ctx, signalingTimeout)
	defer cancel()

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := validateOffer(offer); err != nil {
		return nil, err
	}

	peer, err := s.api.NewPeerConnection(pion.Configuration{})
	if err != nil {
		return nil, fmt.Errorf("create peer connection: %w", err)
	}
	closePeer := true
	// Match saves outlive the signaling request that triggered a disconnect.
	//nolint:contextcheck
	defer func() {
		if closePeer {
			s.removePeer(peer)
			if closeErr := peer.Close(); closeErr != nil {
				slog.Debug("close incomplete WebRTC peer", "error", closeErr)
			}
		}
	}()

	channels := newDataChannelValidator(peer)
	p, err := newPlayer(identity)
	if err != nil {
		return nil, err
	}
	//nolint:contextcheck // Disconnect saves use an independent timeout.
	if err := s.managePlayer(peer, channels, p); err != nil {
		return nil, err
	}
	channels.startConnectionTimeout()
	//nolint:contextcheck // Disconnect saves use an independent timeout.
	peer.OnDataChannel(func(channel *pion.DataChannel) {
		if !channels.add(channel) {
			return
		}
		if channel.Label() == "control" {
			s.mu.Lock()
			if p := s.players[peer]; p != nil {
				p.channel = channel
			}
			s.mu.Unlock()
			channel.OnClose(func() {
				if err := peer.Close(); err != nil {
					slog.Debug("close WebRTC peer after control channel closed", "error", err)
				}
			})
		}
		if channel.Label() == "state" {
			s.mu.Lock()
			if p := s.players[peer]; p != nil {
				p.stateChannel = channel
			}
			s.mu.Unlock()
		}
		channel.OnMessage(func(message pion.DataChannelMessage) {
			if channel.Label() == "control" {
				s.control(peer, channel, message)
				return
			}
			if channel.Label() == "state" {
				s.input(peer, message)
			}
		})
	})

	remoteDescriptionErr := peer.SetRemoteDescription(offer)
	if remoteDescriptionErr != nil {
		return nil, fmt.Errorf("set remote description: %w", remoteDescriptionErr)
	}

	gatherComplete := pion.GatheringCompletePromise(peer)
	answer, createAnswerErr := peer.CreateAnswer(nil)
	if createAnswerErr != nil {
		return nil, fmt.Errorf("create answer: %w", createAnswerErr)
	}
	localDescriptionErr := peer.SetLocalDescription(answer)
	if localDescriptionErr != nil {
		return nil, fmt.Errorf("set local description: %w", localDescriptionErr)
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-gatherComplete:
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}

	closePeer = false
	return peer.LocalDescription(), nil
}

func (s *Server) SendPrivateMessage(recipient, sender uuid.UUID, message string) {
	s.mu.Lock()
	var recvChannels, sendChannels []*pion.DataChannel
	for _, p := range s.players {
		if p.channel == nil {
			continue
		}
		if p.accountID == recipient.String() {
			recvChannels = append(recvChannels, p.channel)
		}
		if p.accountID == sender.String() {
			sendChannels = append(sendChannels, p.channel)
		}
	}
	s.mu.Unlock()
	for _, channel := range recvChannels {
		if channel.ReadyState() == pion.DataChannelStateOpen {
			sendControl(channel, map[string]string{"type": "PrivateMessage", "senderId": sender.String(), "message": message})
		}
	}
	for _, channel := range sendChannels {
		if channel.ReadyState() == pion.DataChannelStateOpen {
			sendControl(channel, map[string]string{"type": "PrivateMessage", "senderId": recipient.String(), "message": message})
		}
	}
}

func (s *Server) managePlayer(peer *pion.PeerConnection, validator *dataChannelValidator, p *player) error {
	peer.OnConnectionStateChange(func(state pion.PeerConnectionState) {
		if validator != nil {
			validator.connectionStateChanged(state)
		}
		switch state {
		case pion.PeerConnectionStateFailed:
			if err := peer.Close(); err != nil {
				slog.Debug("close failed WebRTC peer", "error", err)
			}
		case pion.PeerConnectionStateClosed:
			s.removePeer(peer)
		default:
		}
	})

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errServerClosed
	}
	s.players[peer] = p
	return nil
}

type dataChannelValidator struct {
	peer            *pion.PeerConnection
	timer           *time.Timer
	connectionTimer *time.Timer
	seen            map[string]struct{}
	mu              sync.Mutex
	rejected        bool
	connected       bool
}

func newDataChannelValidator(peer *pion.PeerConnection) *dataChannelValidator {
	return &dataChannelValidator{peer: peer, seen: make(map[string]struct{})}
}

func (v *dataChannelValidator) startConnectionTimeout() {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.connected || v.rejected {
		return
	}
	v.connectionTimer = time.AfterFunc(connectionTimeout, func() {
		v.mu.Lock()
		if v.connected || v.rejected {
			v.mu.Unlock()
			return
		}
		v.rejected = true
		v.mu.Unlock()
		if err := v.peer.Close(); err != nil {
			slog.Debug("close WebRTC peer after connection timeout", "error", err)
		}
	})
}

func (v *dataChannelValidator) add(channel *pion.DataChannel) bool {
	if !expectedDataChannel(channel.Label(), channel.Ordered(), channel.MaxRetransmits(), channel.MaxPacketLifeTime()) {
		v.reject()
		return false
	}

	v.mu.Lock()
	_, duplicate := v.seen[channel.Label()]
	if !v.rejected && !duplicate {
		v.seen[channel.Label()] = struct{}{}
		if len(v.seen) == len(expectedDataChannels) && v.timer != nil {
			v.timer.Stop()
		}
	}
	rejected := v.rejected || duplicate
	v.mu.Unlock()
	if rejected {
		v.reject()
	}
	return !rejected
}

func (v *dataChannelValidator) connectionStateChanged(state pion.PeerConnectionState) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if state == pion.PeerConnectionStateConnected || state == pion.PeerConnectionStateClosed {
		v.connected = true
		if v.connectionTimer != nil {
			v.connectionTimer.Stop()
		}
	}
	if state == pion.PeerConnectionStateConnected && len(v.seen) != len(expectedDataChannels) && v.timer == nil && !v.rejected {
		v.timer = time.AfterFunc(dataChannelDeclarationTimeout, v.expire)
	}
	if state == pion.PeerConnectionStateClosed && v.timer != nil {
		v.timer.Stop()
	}
}

func (v *dataChannelValidator) expire() {
	v.mu.Lock()
	complete := len(v.seen) == len(expectedDataChannels) || v.rejected
	v.mu.Unlock()
	if !complete {
		v.reject()
	}
}

func (v *dataChannelValidator) reject() {
	v.mu.Lock()
	if v.rejected {
		v.mu.Unlock()
		return
	}
	v.rejected = true
	if v.timer != nil {
		v.timer.Stop()
	}
	if v.connectionTimer != nil {
		v.connectionTimer.Stop()
	}
	v.mu.Unlock()

	if err := v.peer.Close(); err != nil {
		slog.Debug("close WebRTC peer with invalid data channels", "error", err)
	}
}

func expectedDataChannel(label string, ordered bool, maxRetransmits, maxPacketLifeTime *uint16) bool {
	expected, ok := expectedDataChannels[label]
	return ok &&
		ordered == expected.ordered &&
		equalUint16Pointers(maxRetransmits, expected.maxRetransmits) &&
		maxPacketLifeTime == nil
}

func equalUint16Pointers(left, right *uint16) bool {
	return left == nil && right == nil || left != nil && right != nil && *left == *right
}

func (s *Server) removePeer(peer *pion.PeerConnection) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.players[peer]; p != nil {
		s.leave(p)
		delete(s.players, peer)
	}
}

// DisconnectSession revokes all connections belonging to a login session.
func (s *Server) DisconnectSession(sessionID string) {
	if sessionID == "" {
		return
	}
	s.mu.Lock()
	var peers []*pion.PeerConnection
	for peer, p := range s.players {
		if p.sessionID == sessionID {
			peers = append(peers, peer)
		}
	}
	s.mu.Unlock()
	for _, peer := range peers {
		s.removePeer(peer)
		if err := peer.Close(); err != nil {
			slog.Debug("close WebRTC peer after logout", "error", err)
		}
	}
}

func validateOffer(offer pion.SessionDescription) error {
	if offer.Type != pion.SDPTypeOffer {
		return fmt.Errorf("%w: expected an SDP offer", errInvalidOffer)
	}

	description, err := offer.Unmarshal()
	if err != nil {
		return fmt.Errorf("%w: parse SDP offer: %w", errInvalidOffer, err)
	}
	for _, media := range description.MediaDescriptions {
		if media.MediaName.Media != "application" {
			return fmt.Errorf("%w: %w", errInvalidOffer, errMediaNotSupported)
		}
	}

	return nil
}
