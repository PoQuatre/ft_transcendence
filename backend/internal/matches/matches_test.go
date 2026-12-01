package matches

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestSaveRejectsInvalidInputBeforeDatabase(t *testing.T) {
	user := uuid.New()
	valid := PlayerInput{UserID: &user, Kills: 1, DestroyedResources: 2, MaxXP: 7}
	tests := []struct {
		ended   time.Time
		players []PlayerInput
	}{
		{time.Time{}, []PlayerInput{valid}},
		{time.Now(), nil},
		{time.Now(), []PlayerInput{valid, valid}},
		{time.Now(), []PlayerInput{{Kills: -1}}},
		{time.Now(), []PlayerInput{{DestroyedResources: -1}}},
		{time.Now(), []PlayerInput{{Deaths: -1}}},
		{time.Now(), []PlayerInput{{MaxXP: -1}}},
		{time.Now(), []PlayerInput{{Kills: 1, MaxXP: 6}}},
		{time.Now(), []PlayerInput{{Kills: math.MaxInt64}}},
	}
	repo := NewService(NewRepository(nil))
	for _, tc := range tests {
		if _, err := repo.Save(context.Background(), tc.ended, tc.players); err == nil {
			t.Errorf("accepted invalid input: %+v", tc)
		}
	}
}
