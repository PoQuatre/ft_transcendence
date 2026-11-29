package matches

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestSaveRejectsInvalidInputBeforeDatabase(t *testing.T) {
	id, user := uuid.New(), uuid.New()
	valid := PlayerInput{UserID: &user, Kills: 1, DestroyedResources: 2, MaxXP: 7}
	tests := []struct {
		id      uuid.UUID
		ended   time.Time
		players []PlayerInput
	}{
		{uuid.Nil, time.Now(), []PlayerInput{valid}},
		{id, time.Time{}, []PlayerInput{valid}},
		{id, time.Now(), nil},
		{id, time.Now(), []PlayerInput{valid, valid}},
		{id, time.Now(), []PlayerInput{{Kills: -1}}},
		{id, time.Now(), []PlayerInput{{DestroyedResources: -1}}},
		{id, time.Now(), []PlayerInput{{Deaths: -1}}},
		{id, time.Now(), []PlayerInput{{MaxXP: -1}}},
		{id, time.Now(), []PlayerInput{{Kills: 1, MaxXP: 6}}},
		{id, time.Now(), []PlayerInput{{Kills: math.MaxInt64}}},
	}
	repo := NewRepository(nil)
	for _, tc := range tests {
		if err := repo.Save(context.Background(), tc.id, tc.ended, tc.players); err == nil {
			t.Errorf("accepted invalid input: %+v", tc)
		}
	}
}
