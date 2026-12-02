package simulation

import (
	"github.com/mlange-42/ark/ecs"
	box2d "github.com/oliverbestmann/box2d-go/v3"
)

type networkID struct{ value uint32 }

type rigidBody struct {
	body  box2d.Body
	shape box2d.Shape
}

type health struct{ current int16 }

type playerInput struct {
	input        Input
	dashInput    Input
	inputTick    uint32
	processedID  uint32
	processedAim uint16
	fireAim      uint16
	hasInput     bool
	dashPending  bool
	dashWaiting  bool
	firePending  bool
}

type movement struct {
	spawnVelocity box2d.Vec2
	respawnTick   uint32
	lastDash      uint32
	dashUntil     uint32
	dashX, dashY  float32
	dashed        bool
	speed         float32
}

type weapon struct {
	lastFire uint32
	fired    bool
	damage   float32
}

type RessourceKind uint8

const (
	RessourceSquare RessourceKind = iota
	RessourceCircle
	RessourceTriangle
)

type resource struct {
	respawn    uint32
	kind       RessourceKind
	damagePlus float32
	healthPlus float32
	speedPlus  float32
	lastHit    ecs.Entity
}

type projectileMotion struct {
	x, y, vx, vy float32
}

type projectile struct {
	expires uint32
	owner   uint32
	aim     uint16
}

type projectileSpawn struct {
	id     networkID
	motion projectileMotion
	shot   projectile
	color  Color
}

type Color uint8

const (
	ColorCyan Color = iota
	ColorGreen
	ColorPink
	ColorAmber
	ColorWhite
	ColorBackground
	ColorGrid
	ColorBlack
	ColorRed
	ColorBlue
	ColorTransparent
)
