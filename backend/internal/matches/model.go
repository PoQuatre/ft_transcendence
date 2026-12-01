package matches

import "github.com/google/uuid"

// PlayerInput identifies a registered user by ID, or a guest with a nil UserID.
type PlayerInput struct {
	UserID             *uuid.UUID
	Kills              int64
	DestroyedResources int64
	Deaths             int64
	MaxXP              int64
}
