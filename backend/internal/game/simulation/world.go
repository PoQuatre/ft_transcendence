// Package simulation owns the authoritative physics state for one lobby.
// Callers must serialize access to a World.
package simulation

import (
	"math"
	"math/rand/v2"
	"sync"

	"github.com/mlange-42/ark/ecs"
	box2d "github.com/oliverbestmann/box2d-go/v3"
)

// Box2D shares internal state across worlds and is not safe for concurrent calls.
var physicsMu sync.Mutex

func rotation(angle float32) box2d.Rot {
	c := box2d.ComputeCosSin(angle)
	return box2d.Rot{C: c.Cosine, S: c.Sine}
}

const TickRate = 60

// shortcut: cap projectiles to bound full snapshots; upgrade to chunked state updates for larger matches.
const MaxProjectiles = 48

const (
	TankKind uint8 = iota + 1
	ProjectileKind
	ResourceKind
)

const (
	Fire uint8 = 1 << iota
	Dash
)

type Input struct {
	ID      uint32
	X, Y    int8
	Aim     uint16
	Buttons uint8
}

type State struct {
	Name          string
	Rotation      float32
	Y             float32
	VX            float32
	VY            float32
	LastInput     uint32
	ID            uint32
	X             float32
	Health        uint16
	Aim           uint16
	Speed         uint16
	Damage        uint16
	Kind          uint8
	RessourceKind RessourceKind
	Color         Color
}

type Stats struct {
	Kills, DestroyedResources, Deaths, XP, MaxXP int64
	KillerID                                     uint32
}

type World struct {
	movementFilter   *ecs.Filter3[rigidBody, playerInput, movement]
	shapes           map[box2d.ShapeId]ecs.Entity
	byNetworkID      map[uint32]ecs.Entity
	stats            map[uint32]*Stats
	networkIDs       *ecs.Map1[networkID]
	resources        *ecs.Map5[networkID, rigidBody, health, resource, Color]
	projectiles      *ecs.Map4[networkID, projectileMotion, projectile, Color]
	bodies           *ecs.Map1[rigidBody]
	healths          *ecs.Map1[health]
	inputs           *ecs.Map1[playerInput]
	movements        *ecs.Map1[movement]
	resourceData     *ecs.Map1[resource]
	weapons          *ecs.Map1[weapon]
	players          *ecs.Map7[networkID, rigidBody, health, playerInput, movement, weapon, Color]
	playerFilter     *ecs.Filter5[networkID, rigidBody, health, playerInput, Color]
	ecs              *ecs.World
	resourceFilter   *ecs.Filter5[networkID, rigidBody, health, resource, Color]
	projectileFilter *ecs.Filter4[networkID, projectileMotion, projectile, Color]
	weaponFilter     *ecs.Filter5[networkID, rigidBody, playerInput, weapon, Color]
	rng              *rand.Rand
	Names            map[uint32]string
	removals         []uint32
	spawns           []projectileSpawn
	projectileCount  int
	nextID           uint32
	Tick             uint32
	physics          box2d.World
	closed           bool
}

func New() *World {
	// #nosec G404 -- gameplay randomness is not security-sensitive.
	return newWorld(rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())))
}

// NewWithSeed makes random choices repeatable when gameplay ordering is the same.
func NewWithSeed(seed uint64) *World {
	// #nosec G404 -- deterministic gameplay is needed for reproducible simulations.
	return newWorld(rand.New(rand.NewPCG(seed, seed)))
}

func newWorld(rng *rand.Rand) *World {
	physicsMu.Lock()
	defer physicsMu.Unlock()
	e := ecs.NewWorld()
	def := box2d.DefaultWorldDef()
	def.Gravity = box2d.Vec2{}
	w := &World{
		ecs:              e,
		players:          ecs.NewMap7[networkID, rigidBody, health, playerInput, movement, weapon, Color](e),
		byNetworkID:      make(map[uint32]ecs.Entity),
		stats:            make(map[uint32]*Stats),
		networkIDs:       ecs.NewMap1[networkID](e),
		resources:        ecs.NewMap5[networkID, rigidBody, health, resource, Color](e),
		projectiles:      ecs.NewMap4[networkID, projectileMotion, projectile, Color](e),
		bodies:           ecs.NewMap1[rigidBody](e),
		healths:          ecs.NewMap1[health](e),
		inputs:           ecs.NewMap1[playerInput](e),
		movements:        ecs.NewMap1[movement](e),
		weapons:          ecs.NewMap1[weapon](e),
		resourceData:     ecs.NewMap1[resource](e),
		movementFilter:   ecs.NewFilter3[rigidBody, playerInput, movement](e),
		weaponFilter:     ecs.NewFilter5[networkID, rigidBody, playerInput, weapon, Color](e),
		playerFilter:     ecs.NewFilter5[networkID, rigidBody, health, playerInput, Color](e),
		resourceFilter:   ecs.NewFilter5[networkID, rigidBody, health, resource, Color](e),
		projectileFilter: ecs.NewFilter4[networkID, projectileMotion, projectile, Color](e),
		shapes:           make(map[box2d.ShapeId]ecs.Entity),
		Names:            make(map[uint32]string),
		physics:          box2d.CreateWorld(def),
		rng:              rng,
	}
	if w.physics.IsValid() == 0 {
		return nil
	}
	// Box2D uses metres; the visible arena spans -50 to 50 metres.
	for _, wall := range []struct{ x, y, hx, hy float32 }{{0, -51, 51, 1}, {0, 51, 51, 1}, {-51, 0, 1, 51}, {51, 0, 1, 51}} {
		bodyDef := box2d.DefaultBodyDef()
		bodyDef.Position = box2d.Vec2{X: wall.x, Y: wall.y}
		body := w.physics.CreateBody(bodyDef)
		shape := box2d.MakeBox(wall.hx, wall.hy)
		shapeDef := box2d.DefaultShapeDef()
		body.CreatePolygonShape(shapeDef, shape)
	}

	for range 30 {
		x := (w.rng.Float32() - 0.5) * 80
		y := (w.rng.Float32() - 0.5) * 80
		if x > -14 && x < 14 && y > -5 && y < 5 {
			continue
		}
		w.nextID++
		def := box2d.DefaultBodyDef()
		def.Type1 = box2d.DynamicBody
		def.Position = box2d.Vec2{X: x, Y: y}
		def.Rotation = rotation(w.rng.Float32() * 2 * math.Pi)
		body := w.physics.CreateBody(def)
		body.SetLinearDamping(0.4)
		w.setResourceMotion(body)
		shapeDef := box2d.DefaultShapeDef()
		shapeDef.Density *= 3
		shapeDef.Material.Restitution = 0.4

		resKind := RessourceKind(w.rng.UintN(2)) //nolint:gosec
		size := float32(1.0)
		var shapeID box2d.Shape
		switch resKind {
		case RessourceSquare:
			shape := box2d.MakeBox(size, size)
			shapeID = body.CreatePolygonShape(shapeDef, shape)
		case RessourceCircle:
			shape := box2d.Circle{Radius: size}
			shapeID = body.CreateCircleShape(shapeDef, shape)
		case RessourceTriangle:
			var vertices [8]box2d.Vec2
			side := size
			height := (side * float32(math.Sqrt(3.0))) / 2.0

			vertices[0] = box2d.Vec2{
				X: -side / 2.0,
				Y: -height / 3.0,
			}

			vertices[1] = box2d.Vec2{
				X: side / 2.0,
				Y: -height / 3.0,
			}
			vertices[2] = box2d.Vec2{
				X: 0.0,
				Y: (2.0 * height) / 3.0,
			}

			shape := box2d.MakePolygon(box2d.Hull{Points: [8]box2d.Vec2(vertices[:]), Count: 3}, size)
			shapeID = body.CreatePolygonShape(shapeDef, shape)
		}
		var res resource
		color := ColorAmber

		res.kind = resKind

		upgradeKind := w.rng.UintN(10)
		switch upgradeKind {
		case 0:
			color = ColorRed
			res.damagePlus = 2.0
			res.healthPlus = 0
			res.speedPlus = 0
		case 1, 3:
			color = ColorGreen
			res.damagePlus = 0
			res.healthPlus = 20.0
			res.speedPlus = 0
		case 2:
			color = ColorBlue
			res.damagePlus = 0
			res.healthPlus = 0
			res.speedPlus = 1.0

		default:
			color = ColorAmber
			res.damagePlus = 0
			res.healthPlus = 0
			res.speedPlus = 0
		}

		entity := w.resources.NewEntity(&networkID{w.nextID}, &rigidBody{body, shapeID}, &health{100}, &res, &color)
		w.byNetworkID[w.nextID], w.shapes[shapeID.Id] = entity, entity
	}
	return w
}

func (w *World) Close() {
	physicsMu.Lock()
	defer physicsMu.Unlock()
	if w.closed {
		return
	}
	w.physics.DestroyWorld()
	w.closed = true
}

func (w *World) AddPlayer() uint32 {
	physicsMu.Lock()
	defer physicsMu.Unlock()
	w.nextID++
	def := box2d.DefaultBodyDef()
	def.Type1 = box2d.DynamicBody
	body := w.physics.CreateBody(def)
	shape := box2d.Circle{Radius: 1}
	shapeDef := box2d.DefaultShapeDef()
	shapeID := body.CreateCircleShape(shapeDef, shape)
	body.Disable()
	w.spawnPlayer(body, box2d.Vec2{})
	color := Color(w.rng.IntN(4)) //nolint:gosec
	entity := w.players.NewEntity(&networkID{w.nextID}, &rigidBody{body, shapeID}, &health{100}, &playerInput{}, &movement{speed: 10.0}, &weapon{damage: 20.0}, &color)
	w.byNetworkID[w.nextID], w.shapes[shapeID.Id] = entity, entity
	w.stats[w.nextID] = &Stats{}
	return w.nextID
}

func (w *World) PlayerStats(id uint32) Stats {
	if stats := w.stats[id]; stats != nil {
		return *stats
	}
	return Stats{}
}

func (w *World) PlayerAlive(id uint32) bool {
	physicsMu.Lock()
	defer physicsMu.Unlock()
	entity, ok := w.byNetworkID[id]
	return ok && w.players.HasAll(entity) && w.bodies.Get(entity).body.IsEnabled() != 0
}

func (w *World) RemovePlayer(id uint32) {
	physicsMu.Lock()
	defer physicsMu.Unlock()
	entity, ok := w.byNetworkID[id]
	if !ok || !w.players.HasAll(entity) {
		return
	}
	p := w.bodies.Get(entity)
	delete(w.shapes, p.shape.Id)
	p.body.DestroyBody()
	w.ecs.RemoveEntity(entity)
	delete(w.byNetworkID, id)
	delete(w.stats, id)
	removals := w.removals[:0]
	projectiles := w.projectileFilter.Query()
	for projectiles.Next() {
		netID, _, p, _ := projectiles.Get()
		if p.owner == id {
			removals = append(removals, netID.value)
		}
	}
	w.removeProjectiles(removals)
	w.removals = removals
}

// SetInput accepts newer input within the forward half of the uint32 sequence space.
// Presses between ticks coalesce into the first pending action per button.
func (w *World) SetInput(id uint32, input Input) bool {
	physicsMu.Lock()
	defer physicsMu.Unlock()
	entity, ok := w.byNetworkID[id]
	if !ok || !w.players.HasAll(entity) {
		return false
	}
	p := w.inputs.Get(entity)
	// #nosec G115 -- signed wraparound implements sequence-number ordering.
	if p.hasInput && int32(input.ID-p.input.ID) <= 0 {
		return false
	}
	switch {
	case w.bodies.Get(entity).body.IsEnabled() != 0:
		if input.Buttons&Dash != 0 && p.input.Buttons&Dash == 0 && !p.dashPending {
			p.dashPending = true
			p.dashInput = input
		}
		if input.Buttons&Fire != 0 && p.input.Buttons&Fire == 0 && !p.firePending {
			p.firePending = true
			p.fireAim = input.Aim
		}
	case input.Buttons&Dash == 0:
		p.dashWaiting = false
		p.dashPending = false
	case p.input.Buttons&Dash == 0:
		p.dashWaiting = true
		p.dashInput = input
	}
	p.input, p.inputTick, p.hasInput = input, w.Tick, true
	return true
}

func (w *World) Step() {
	physicsMu.Lock()
	defer physicsMu.Unlock()
	w.Tick++
	w.updateMovement()
	w.updateWeapons()
	w.physics.Step(1.0/TickRate, 4)
	w.updatePlayerSpawns()
	w.updateProjectiles()
	w.updateResources()
}
