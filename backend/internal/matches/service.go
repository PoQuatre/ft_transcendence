package matches

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
)

type Service struct{ *Repository }

func NewService(repo *Repository) *Service { return &Service{Repository: repo} }

// Save writes a completed match and all its players atomically. A nil UserID
// denotes a guest; deleted registered users are retained without an ID.
func (s *Service) Save(ctx context.Context, endedAt time.Time, players []PlayerInput) (uuid.UUID, error) {
	if endedAt.IsZero() || len(players) == 0 {
		return uuid.Nil, errors.New("end time and players are required")
	}
	seen := make(map[uuid.UUID]bool)
	for _, p := range players {
		if p.UserID != nil {
			if *p.UserID == uuid.Nil || seen[*p.UserID] {
				return uuid.Nil, errors.New("invalid or duplicate user id")
			}
			seen[*p.UserID] = true
		}
		if p.Kills < 0 || p.DestroyedResources < 0 || p.Deaths < 0 || p.MaxXP < 0 ||
			p.Kills > (math.MaxInt64-p.DestroyedResources)/5 || p.MaxXP > p.Kills*5+p.DestroyedResources {
			return uuid.Nil, errors.New("invalid player statistics")
		}
	}

	return s.save(ctx, endedAt, players)
}
