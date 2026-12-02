package simulation

import (
	"math"
	"math/rand/v2"
	"sync"
	"testing"

	box2d "github.com/oliverbestmann/box2d-go/v3"
)

func TestConcurrentWorlds(t *testing.T) {
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := New()
			if w == nil {
				t.Error("could not create world")
				return
			}
			defer w.Close()
			id := w.AddPlayer()
			w.SetInput(id, Input{ID: 1, X: 127, Buttons: Fire})
			for range 20 {
				w.Step()
				w.States()
			}
			w.RemovePlayer(id)
		}()
	}
	wg.Wait()
}

func isolateResource(w *World) uint32 {
	keep := uint32(1)
	for id, entity := range w.byNetworkID {
		if !w.resources.HasAll(entity) {
			continue
		}
		if keep == id {
			continue
		}
		w.bodies.Get(entity).body.Disable()
	}
	return keep
}

func disableResources(w *World) {
	for _, entity := range w.byNetworkID {
		if w.resources.HasAll(entity) {
			w.bodies.Get(entity).body.Disable()
		}
	}
}

func TestMatchStatsTrackFinalBlowsAndResetXP(t *testing.T) {
	w := New()
	defer w.Close()
	a, b := w.AddPlayer(), w.AddPlayer()
	resource := w.byNetworkID[1]
	for range 4 {
		w.damageEntity(resource, a)
	}
	for range 4 {
		w.damageEntity(w.byNetworkID[b], a)
	}
	for range 4 {
		w.damageEntity(w.byNetworkID[a], b)
	}
	for range 4 {
		w.damageEntity(w.byNetworkID[b], a)
	}
	if got := w.PlayerStats(a); got != (Stats{Kills: 2, DestroyedResources: 1, Deaths: 1, XP: 5, MaxXP: 6, KillerID: b}) {
		t.Fatalf("player A stats = %+v", got)
	}
	if got := w.PlayerStats(b); got != (Stats{Kills: 1, Deaths: 2, MaxXP: 5, KillerID: a}) {
		t.Fatalf("player B stats = %+v", got)
	}
}

func TestMovementInputOrderAndRemoval(t *testing.T) {
	w := New()
	defer w.Close()
	disableResources(w)
	id := w.AddPlayer()
	if !w.SetInput(id, Input{ID: 2, X: 127}) || w.SetInput(id, Input{ID: 1, X: -127}) {
		t.Fatal("input ordering")
	}
	before := stateByID(t, w, id).X
	for range 10 {
		w.Step()
	}
	if stateByID(t, w, id).X <= before {
		t.Fatal("player did not move")
	}
	for range TickRate {
		w.Step()
	}
	if stateByID(t, w, id).VX != 0 {
		t.Fatal("stale input did not stop")
	}
	w.RemovePlayer(id)
	if len(w.States()) != 20 || w.SetInput(id, Input{}) {
		t.Fatal("removed player remains")
	}
}

func stateByID(t *testing.T, w *World, id uint32) State {
	t.Helper()
	for _, state := range w.States() {
		if state.ID == id {
			return state
		}
	}
	t.Fatalf("missing entity %d", id)
	return State{}
}

func TestInputBatchEdgesAndProcessedAcknowledgement(t *testing.T) {
	w := New()
	defer w.Close()
	disableResources(w)
	id := w.AddPlayer()
	w.SetInput(id, Input{ID: 10, X: 127})
	w.SetInput(id, Input{ID: 11, X: 127, Buttons: Dash})
	w.SetInput(id, Input{ID: 12, X: 127})
	if got := stateByID(t, w, id).LastInput; got != 0 {
		t.Fatalf("ACK before step = %d, want 0", got)
	}
	w.Step()
	state := stateByID(t, w, id)
	if state.LastInput != 12 || state.VX < 20 {
		t.Fatalf("sampled ACK/dash = %d/%f, want 12/dash", state.LastInput, state.VX)
	}
	w.SetInput(id, Input{ID: 13, X: 127})
	if got := stateByID(t, w, id).LastInput; got != 12 {
		t.Fatalf("ACK before next step = %d, want 12", got)
	}
}

func TestSnapshotDoesNotExposeUnprocessedAim(t *testing.T) {
	w := New()
	defer w.Close()
	id := w.AddPlayer()
	w.SetInput(id, Input{ID: 1, Aim: 1234})
	if got := stateByID(t, w, id).Aim; got != 0 {
		t.Fatalf("aim before step = %d, want 0", got)
	}
	w.Step()
	if got := stateByID(t, w, id).Aim; got != 1234 {
		t.Fatalf("aim after step = %d, want 1234", got)
	}
}

func TestRepeatedPlayerLifecycleCleansProjectiles(t *testing.T) {
	w := NewWithSeed(42)
	defer w.Close()
	for range MaxProjectiles + 1 {
		id := w.AddPlayer()
		w.SetInput(id, Input{ID: 1, Buttons: Fire})
		w.Step()
		shots := 0
		for _, state := range w.States() {
			if state.Kind == ProjectileKind {
				shots++
			}
		}
		if shots != 1 {
			t.Fatalf("got %d projectiles before removal, want 1", shots)
		}
		w.RemovePlayer(id)
		for _, state := range w.States() {
			if state.Kind != ResourceKind {
				t.Fatalf("state remains after player removal: %+v", state)
			}
		}
	}
}

func TestRemovingPlayerPreservesOtherPlayersProjectile(t *testing.T) {
	w := NewWithSeed(42)
	defer w.Close()
	first, second := w.AddPlayer(), w.AddPlayer()
	w.SetInput(first, Input{ID: 1, Aim: 32768, Buttons: Fire})
	w.SetInput(second, Input{ID: 1, Buttons: Fire})
	w.Step()
	var shot uint32
	for _, state := range w.States() {
		if state.Kind == ProjectileKind && state.Aim == 0 {
			shot = state.ID
		}
	}
	if shot == 0 {
		t.Fatal("second player's projectile missing")
	}
	w.RemovePlayer(first)
	w.RemovePlayer(shot)
	if w.SetInput(shot, Input{ID: 1}) {
		t.Fatal("projectile accepted player input")
	}
	if stateByID(t, w, shot).Kind != ProjectileKind {
		t.Fatal("second player's projectile was removed")
	}
}

func TestRemovingNonPlayerDoesNotAffectResources(t *testing.T) {
	w := NewWithSeed(42)
	defer w.Close()
	before := stateByID(t, w, 1)
	w.RemovePlayer(before.ID)
	if w.SetInput(before.ID, Input{ID: 1, Buttons: Fire}) {
		t.Fatal("resource accepted player input")
	}
	if got := stateByID(t, w, before.ID); got != before {
		t.Fatalf("resource changed after player removal: %+v", got)
	}
}

func TestProjectileCapReleasesSlotsOnPlayerDeparture(t *testing.T) {
	w := NewWithSeed(42)
	defer w.Close()
	owner, first, second := w.AddPlayer(), w.AddPlayer(), w.AddPlayer()
	// Fill all but one slot with long-lived shots belonging to the departing player.
	for range MaxProjectiles - 1 {
		w.nextID++
		w.spawnProjectile(&projectileSpawn{
			id:     networkID{w.nextID},
			motion: projectileMotion{y: 20, vx: 0.01},
			shot:   projectile{owner: owner, expires: 100},
		})
	}
	w.SetInput(first, Input{ID: 1, Aim: 32768, Buttons: Fire})
	w.SetInput(second, Input{ID: 1, Buttons: Fire})
	w.Step()
	countShots := func() int {
		count := 0
		for _, state := range w.States() {
			if state.Kind == ProjectileKind {
				count++
			}
		}
		return count
	}
	if got := countShots(); got != MaxProjectiles {
		t.Fatalf("shots at cap = %d, want %d", got, MaxProjectiles)
	}
	w.RemovePlayer(owner)
	if got := countShots(); got != 1 {
		t.Fatalf("shots after departure = %d, want 1", got)
	}
	w.Step()
	if got := countShots(); got != 2 {
		t.Fatalf("shots after slot release = %d, want 2", got)
	}
}

func TestSeededInitializationAndClose(t *testing.T) {
	a, b := NewWithSeed(42), NewWithSeed(42)
	defer b.Close()
	for id := uint32(1); id <= 20; id++ {
		if got, want := stateByID(t, a, id), stateByID(t, b, id); got != want {
			t.Fatalf("resource %d differs: %+v != %+v", id, got, want)
		}
	}
	a.Close()
	a.Close()
}

func TestInputSequenceWraparound(t *testing.T) {
	w := New()
	defer w.Close()
	id := w.AddPlayer()
	if !w.SetInput(id, Input{ID: ^uint32(0)}) || !w.SetInput(id, Input{ID: 0}) ||
		w.SetInput(id, Input{ID: ^uint32(0)}) || w.SetInput(id, Input{ID: 0}) {
		t.Fatal("input wraparound, duplicate or stale handling is incorrect")
	}
}

func TestBriefFirePressBetweenTicks(t *testing.T) {
	w := New()
	defer w.Close()
	disableResources(w)
	id := w.AddPlayer()
	w.SetInput(id, Input{ID: 1, Buttons: Fire})
	w.SetInput(id, Input{ID: 2, Aim: 32768})
	w.Step()
	if w.projectileCount != 1 {
		t.Fatal("fire press between ticks was lost")
	}
	for _, state := range w.States() {
		if state.Kind == ProjectileKind && state.Aim != 0 {
			t.Fatal("buffered shot did not retain press aim")
		}
	}
}

func TestDashPreservesPressDirection(t *testing.T) {
	w := New()
	defer w.Close()
	disableResources(w)
	id := w.AddPlayer()
	w.SetInput(id, Input{ID: 1, X: 127, Buttons: Dash})
	w.SetInput(id, Input{ID: 2})
	w.Step()
	if got := stateByID(t, w, id).VX; got < 20 {
		t.Fatalf("dash velocity = %f, want press direction", got)
	}
}

func TestFireDashAndResources(t *testing.T) {
	w := New()
	defer w.Close()
	disableResources(w)
	id := w.AddPlayer()
	w.bodies.Get(w.byNetworkID[id]).body.SetTransform(box2d.Vec2{}, box2d.Rot{C: 1})
	if len(w.States()) != 21 {
		t.Fatal("resources did not spawn")
	}
	w.SetInput(id, Input{ID: 1, X: 127, Buttons: Fire | Dash})
	w.Step()
	if stateByID(t, w, id).VX < 20 {
		t.Fatal("dash did not accelerate player")
	}
	if w.projectileCount != 1 {
		t.Fatal("first shot missing")
	}
	for i := 2; i <= 15; i++ {
		w.SetInput(id, Input{ID: uint32(i), X: 127, Buttons: Fire | Dash})
		w.Step()
	}
	if w.projectileCount != 1 {
		t.Fatal("fire cooldown not enforced")
	}
	if stateByID(t, w, id).VX > 15 {
		t.Fatal("held dash repeated")
	}
	for i := 16; i <= 22; i++ {
		w.SetInput(id, Input{ID: uint32(i), Buttons: Fire | Dash})
		w.Step()
	}
	if w.projectileCount != 2 {
		t.Fatal("held fire did not repeat")
	}
}

func TestProjectileDamagesAndResourceRespawns(t *testing.T) {
	w := New()
	defer w.Close()
	resourceID := isolateResource(w)
	id := w.AddPlayer()
	r := w.bodies.Get(w.byNetworkID[resourceID]).body
	r.SetTransform(box2d.Vec2{X: 0, Y: -11}, box2d.Rot{C: 1})
	r.SetLinearVelocity(box2d.Vec2{})
	p := w.bodies.Get(w.byNetworkID[id])
	p.body.SetTransform(box2d.Vec2{X: -5, Y: -11}, box2d.Rot{C: 1})
	w.SetInput(id, Input{ID: 1, Buttons: Fire})
	for range 15 {
		w.Step()
	}
	if stateByID(t, w, resourceID).Health != 75 || r.GetLinearVelocity().X < 0.5 {
		t.Fatal("bullet did not damage and push resource")
	}
	for range 3 {
		w.damageEntity(w.byNetworkID[resourceID], 0)
	}
	deathPosition := r.GetPosition()
	if r.IsEnabled() != 0 {
		t.Fatal("resource was not disabled")
	}
	for range TickRate * 10 {
		w.Step()
	}
	if stateByID(t, w, resourceID).Health != 100 {
		t.Fatal("resource did not respawn")
	}
	if r.GetPosition() == deathPosition || math.Abs(float64(r.GetAngularVelocity())) < 0.07 {
		t.Fatal("resource did not respawn at a new location with spin")
	}
	// The same network identity and shape must accept hits after reuse.
	r.SetTransform(box2d.Vec2{X: 0, Y: -11}, box2d.Rot{C: 1})
	r.SetLinearVelocity(box2d.Vec2{})
	w.bodies.Get(w.byNetworkID[id]).body.SetTransform(box2d.Vec2{X: -5, Y: -11}, box2d.Rot{C: 1})
	w.SetInput(id, Input{ID: 2, Buttons: Fire})
	for range 15 {
		w.Step()
	}
	if got := stateByID(t, w, resourceID).Health; got != 75 {
		t.Fatalf("respawned resource health after hit = %d, want 75", got)
	}
}

func TestDestroyedResourceDoesNotBlockLaterProjectile(t *testing.T) {
	w := NewWithSeed(42)
	defer w.Close()
	resourceID := isolateResource(w)
	owner := w.AddPlayer()
	body := w.bodies.Get(w.byNetworkID[resourceID]).body
	body.SetTransform(box2d.Vec2{X: 0, Y: -11}, box2d.Rot{C: 1})
	body.SetLinearVelocity(box2d.Vec2{})
	for range 3 {
		w.damageEntity(w.byNetworkID[resourceID], 0)
	}
	var lastShot uint32
	for range 2 {
		w.nextID++
		lastShot = w.nextID
		w.spawnProjectile(&projectileSpawn{
			id:     networkID{w.nextID},
			motion: projectileMotion{x: -3, y: -11, vx: 240},
			shot:   projectile{owner: owner, expires: 10},
		})
	}
	w.Step()
	for _, state := range w.States() {
		if state.ID == resourceID {
			t.Fatal("destroyed resource remains visible")
		}
	}
	if got := stateByID(t, w, lastShot); got.X < 0 {
		t.Fatalf("later shot was blocked by destroyed resource: %+v", got)
	}
}

func TestResourceRespawnRetriesAfterBlockedAttempts(t *testing.T) {
	w := NewWithSeed(42)
	defer w.Close()
	resourceID := uint32(1)
	for range 4 {
		w.damageEntity(w.byNetworkID[resourceID], 0)
	}
	// Block each candidate from a known RNG sequence with a stationary player.
	const seed = 123
	positions := rand.New(rand.NewPCG(seed, seed))
	blockers := make([]uint32, 0, 64)
	for range 64 {
		pos := box2d.Vec2{X: positions.Float32()*90 - 45, Y: positions.Float32()*90 - 45}
		id := w.AddPlayer()
		body := w.bodies.Get(w.byNetworkID[id]).body
		body.SetTransform(pos, box2d.Rot{C: 1})
		body.SetType(box2d.StaticBody)
		blockers = append(blockers, id)
	}
	w.rng = rand.New(rand.NewPCG(seed, seed))
	w.Tick = TickRate*10 - 1
	w.Step()
	for _, state := range w.States() {
		if state.ID == resourceID {
			t.Fatal("resource respawned despite all candidates being blocked")
		}
	}
	// Only the final candidate is freed; the next tick must reach attempt 64.
	w.RemovePlayer(blockers[len(blockers)-1])
	w.rng = rand.New(rand.NewPCG(seed, seed))
	w.Step()
	if got := stateByID(t, w, resourceID).Health; got != 100 {
		t.Fatalf("resource health after retry = %d, want 100", got)
	}
}

func TestProjectileDamagesOtherPlayer(t *testing.T) {
	w := New()
	defer w.Close()
	disableResources(w)
	shooter, target := w.AddPlayer(), w.AddPlayer()
	w.bodies.Get(w.byNetworkID[shooter]).body.SetTransform(box2d.Vec2{X: -10, Y: 0}, box2d.Rot{C: 1})
	w.bodies.Get(w.byNetworkID[target]).body.SetTransform(box2d.Vec2{X: -5, Y: 0}, box2d.Rot{C: 1})
	w.SetInput(shooter, Input{ID: 1, Buttons: Fire})
	for range 15 {
		w.Step()
	}
	if got := stateByID(t, w, target).Health; got != 75 {
		t.Fatalf("target health = %d, want 75", got)
	}
	if got := stateByID(t, w, shooter).Health; got != 100 {
		t.Fatalf("shooter health = %d, want 100", got)
	}
}

func TestPlayerSpawnsAreSeededAndClear(t *testing.T) {
	a, b := NewWithSeed(42), NewWithSeed(42)
	defer a.Close()
	defer b.Close()
	var previous box2d.Vec2
	for i := range 8 {
		id := a.AddPlayer()
		other := b.AddPlayer()
		pos := a.bodies.Get(a.byNetworkID[id]).body.GetPosition()
		if pos != b.bodies.Get(b.byNetworkID[other]).body.GetPosition() {
			t.Fatal("same seed produced different spawn positions")
		}
		if (i > 0 && pos == previous) || pos.X < -45 || pos.X > 45 || pos.Y < -45 || pos.Y > 45 {
			t.Fatalf("invalid player spawn position: %v", pos)
		}
		for _, state := range a.States() {
			if state.ID != id && math.Hypot(float64(state.X-pos.X), float64(state.Y-pos.Y)) < 3.5 {
				t.Fatalf("spawn overlaps entity %d", state.ID)
			}
		}
		previous = pos
	}
}

func TestPlayerDamageRespawnsAtRandomClearPosition(t *testing.T) {
	w := NewWithSeed(42)
	defer w.Close()
	id := w.AddPlayer()
	entity := w.byNetworkID[id]
	body := w.bodies.Get(entity).body
	spawn := body.GetPosition()
	body.SetTransform(box2d.Vec2{X: 12, Y: 12}, box2d.Rot{C: 1})
	velocity := box2d.Vec2{X: 3, Y: 4}
	body.SetLinearVelocity(velocity)
	for range 4 {
		w.damageEntity(entity, 0)
	}
	for range TickRate*5 - 1 {
		w.Step()
	}
	if w.PlayerAlive(id) {
		t.Fatal("player respawned before five seconds")
	}
	w.Step()
	if !w.PlayerAlive(id) {
		t.Fatal("player did not respawn after five seconds")
	}
	if got := w.healths.Get(entity).current; got != 100 {
		t.Fatalf("respawn health = %d, want 100", got)
	}
	pos := body.GetPosition()
	if pos == spawn || pos.X < -45 || pos.X > 45 || pos.Y < -45 || pos.Y > 45 {
		t.Fatalf("invalid respawn position: %v", pos)
	}
	if body.GetLinearVelocity() != velocity {
		t.Fatalf("respawn did not preserve velocity: %v", body.GetLinearVelocity())
	}
	for _, state := range w.States() {
		if state.ID != id && math.Hypot(float64(state.X-pos.X), float64(state.Y-pos.Y)) < 3.5 {
			t.Fatalf("respawn overlaps entity %d", state.ID)
		}
	}
}

func TestPlayerSpawnRetriesWhenBlocked(t *testing.T) {
	for _, respawn := range []bool{false, true} {
		t.Run(map[bool]string{false: "join", true: "respawn"}[respawn], func(t *testing.T) {
			w := NewWithSeed(42)
			defer w.Close()
			disableResources(w)
			var id uint32
			velocity := box2d.Vec2{X: 3, Y: 4}
			if respawn {
				id = w.AddPlayer()
				entity := w.byNetworkID[id]
				w.bodies.Get(entity).body.SetLinearVelocity(velocity)
				w.movements.Get(entity).lastDash = 17
				_, _, _, _, _, gun, _ := w.players.Get(entity)
				gun.lastFire = 23
			}
			const seed = 123
			positions := rand.New(rand.NewPCG(seed, seed))
			blockers := make([]uint32, 0, 64)
			for range 64 {
				pos := box2d.Vec2{X: positions.Float32()*90 - 45, Y: positions.Float32()*90 - 45}
				blocker := w.AddPlayer()
				body := w.bodies.Get(w.byNetworkID[blocker]).body
				body.SetTransform(pos, box2d.Rot{C: 1})
				body.SetType(box2d.StaticBody)
				blockers = append(blockers, blocker)
			}
			w.rng = rand.New(rand.NewPCG(seed, seed))
			if respawn {
				for range 4 {
					w.damageEntity(w.byNetworkID[id], 0)
				}
			} else {
				id = w.AddPlayer()
			}
			body := w.bodies.Get(w.byNetworkID[id]).body
			if body.IsEnabled() != 0 {
				t.Fatal("player spawned despite all candidates being blocked")
			}
			w.SetInput(id, Input{ID: 1, X: 127, Buttons: Fire | Dash})
			w.SetInput(id, Input{ID: 2, X: 127})
			w.rng = rand.New(rand.NewPCG(seed, seed))
			w.Step()
			for _, state := range w.States() {
				if state.ID == id || state.Kind == ProjectileKind {
					t.Fatalf("waiting player appeared or fired: %+v", state)
				}
			}
			w.RemovePlayer(blockers[len(blockers)-1])
			if respawn {
				w.Tick = TickRate*5 - 1
			}
			w.rng = rand.New(rand.NewPCG(seed, seed))
			w.Step()
			if body.IsEnabled() == 0 || stateByID(t, w, id).Health != 100 {
				t.Fatal("player did not spawn after a position became available")
			}
			if respawn {
				entity := w.byNetworkID[id]
				_, _, _, _, _, gun, _ := w.players.Get(entity)
				if body.GetLinearVelocity() != velocity || w.movements.Get(entity).lastDash != 17 || gun.lastFire != 23 || w.inputs.Get(entity).input.ID != 2 {
					t.Fatal("delayed respawn did not preserve player state")
				}
			}
			w.Step()
			if w.projectileCount != 0 || w.movements.Get(w.byNetworkID[id]).dashed {
				t.Fatal("button presses made while waiting fired after spawn")
			}
		})
	}
}

func TestDashHeldWhileWaitingTriggersAfterSpawn(t *testing.T) {
	w := NewWithSeed(42)
	defer w.Close()
	id := w.AddPlayer()
	body := w.bodies.Get(w.byNetworkID[id]).body
	body.Disable()
	w.SetInput(id, Input{ID: 1, X: 127, Buttons: Dash})
	w.SetInput(id, Input{ID: 2, Buttons: Dash})
	w.Step()
	if body.IsEnabled() == 0 {
		t.Fatal("player did not spawn")
	}
	w.Step()
	if !w.movements.Get(w.byNetworkID[id]).dashed || body.GetLinearVelocity().X < 20 {
		t.Fatal("held dash did not trigger after spawn")
	}
}

func TestDashHeldBeforeWaitingDoesNotRepeat(t *testing.T) {
	w := NewWithSeed(42)
	defer w.Close()
	id := w.AddPlayer()
	w.SetInput(id, Input{ID: 1, X: 127, Buttons: Dash})
	w.Step()
	entity := w.byNetworkID[id]
	w.bodies.Get(entity).body.Disable()
	w.SetInput(id, Input{ID: 2, X: 127, Buttons: Dash})
	w.Step()
	if w.inputs.Get(entity).dashPending {
		t.Fatal("dash held before waiting was queued again")
	}
}

func TestDashReleasedDuringSecondWaitIsCanceled(t *testing.T) {
	w := NewWithSeed(42)
	defer w.Close()
	id := w.AddPlayer()
	entity := w.byNetworkID[id]
	body := w.bodies.Get(entity).body
	body.Disable()
	w.SetInput(id, Input{ID: 1, X: 127, Buttons: Dash})
	w.Step()
	if !w.inputs.Get(entity).dashPending {
		t.Fatal("held dash was not queued on spawn")
	}
	body.Disable()
	w.SetInput(id, Input{ID: 2, X: 127})
	w.Step()
	w.Step()
	if w.movements.Get(entity).dashed {
		t.Fatal("released dash triggered after the second wait")
	}
}

func TestBlockedDeathRespawnWaitsUntilNextTick(t *testing.T) {
	w := NewWithSeed(42)
	defer w.Close()
	disableResources(w)
	shooter, target := w.AddPlayer(), w.AddPlayer()
	w.bodies.Get(w.byNetworkID[shooter]).body.SetTransform(box2d.Vec2{X: -48, Y: -48}, box2d.Rot{C: 1})
	body := w.bodies.Get(w.byNetworkID[target]).body
	targetPos := box2d.Vec2{X: -35, Y: -35}
	body.SetTransform(targetPos, box2d.Rot{C: 1})
	w.healths.Get(w.byNetworkID[target]).current = 25

	const seed = 123
	positions := rand.New(rand.NewPCG(seed, seed))
	for range 64 {
		pos := box2d.Vec2{X: positions.Float32()*90 - 45, Y: positions.Float32()*90 - 45}
		id := w.AddPlayer()
		blocker := w.bodies.Get(w.byNetworkID[id]).body
		blocker.SetTransform(pos, box2d.Rot{C: 1})
		blocker.SetType(box2d.StaticBody)
	}
	next := rand.New(rand.NewPCG(seed, seed)).Float32()
	w.rng = rand.New(rand.NewPCG(seed, seed))
	w.nextID++
	w.spawnProjectile(&projectileSpawn{id: networkID{w.nextID}, motion: projectileMotion{x: targetPos.X - 3, y: targetPos.Y, vx: 300}, shot: projectile{owner: shooter, expires: 10}})
	w.Step()
	if body.IsEnabled() != 0 {
		t.Fatalf("player still enabled after hit, health %d", w.healths.Get(w.byNetworkID[target]).current)
	}
	if got := w.rng.Float32(); got != next {
		t.Fatal("player spawn retried in the same tick")
	}
}

func TestProjectileSkipsOwnerAndHitsTargetBehind(t *testing.T) {
	w := New()
	defer w.Close()
	disableResources(w)
	owner, target := w.AddPlayer(), w.AddPlayer()
	w.bodies.Get(w.byNetworkID[owner]).body.SetTransform(box2d.Vec2{}, box2d.Rot{C: 1})
	w.bodies.Get(w.byNetworkID[target]).body.SetTransform(box2d.Vec2{X: 4}, box2d.Rot{C: 1})
	w.nextID++
	w.spawnProjectile(&projectileSpawn{id: networkID{w.nextID}, motion: projectileMotion{x: -2, vx: 420}, shot: projectile{owner: owner, expires: 10}})
	w.Step()
	if got := stateByID(t, w, target).Health; got != 75 {
		t.Fatalf("target health = %d, want 75", got)
	}
	if got := stateByID(t, w, owner).Health; got != 100 {
		t.Fatalf("owner health = %d, want 100", got)
	}
}

func TestProjectileWallAndExpiry(t *testing.T) {
	w := New()
	defer w.Close()
	disableResources(w)
	owner := w.AddPlayer()
	w.nextID++
	w.spawnProjectile(&projectileSpawn{id: networkID{w.nextID}, motion: projectileMotion{x: 49, vx: 120}, shot: projectile{owner: owner, expires: 10}})
	w.Step()
	if w.projectileCount != 0 {
		t.Fatal("wall did not block projectile")
	}
	w.nextID++
	w.spawnProjectile(&projectileSpawn{id: networkID{w.nextID}, motion: projectileMotion{x: 0, y: 20, vx: 1}, shot: projectile{owner: owner, expires: w.Tick + 1}})
	w.Step()
	if w.projectileCount != 0 {
		t.Fatal("projectile did not expire")
	}
}

func TestProjectileHitsNearestEligibleTarget(t *testing.T) {
	w := New()
	defer w.Close()
	disableResources(w)
	owner, near, far := w.AddPlayer(), w.AddPlayer(), w.AddPlayer()
	w.bodies.Get(w.byNetworkID[owner]).body.SetTransform(box2d.Vec2{X: -10}, box2d.Rot{C: 1})
	w.bodies.Get(w.byNetworkID[near]).body.SetTransform(box2d.Vec2{X: 0}, box2d.Rot{C: 1})
	w.bodies.Get(w.byNetworkID[far]).body.SetTransform(box2d.Vec2{X: 4}, box2d.Rot{C: 1})
	w.nextID++
	w.spawnProjectile(&projectileSpawn{id: networkID{w.nextID}, motion: projectileMotion{x: -3, vx: 600}, shot: projectile{owner: owner, expires: 10}})
	w.Step()
	if stateByID(t, w, near).Health != 75 || stateByID(t, w, far).Health != 100 {
		t.Fatal("projectile did not hit nearest target")
	}
}

func TestResourcesSpawnAndDrift(t *testing.T) {
	w := New()
	defer w.Close()
	playerID := w.AddPlayer()
	playerMass := w.bodies.Get(w.byNetworkID[playerID]).body.GetMass()
	squares := 0
	for _, entity := range w.byNetworkID {
		if !w.resources.HasAll(entity) {
			continue
		}
		r := w.bodies.Get(entity).body
		if r.GetMass() < playerMass*2.99 {
			t.Fatal("resource is not heavier than a player")
		}
		if w.resourceData.Get(entity).kind == RessourceSquare {
			squares++
		}
		v := r.GetLinearVelocity()
		if math.Hypot(float64(v.X), float64(v.Y)) < 0.19 || math.Abs(float64(r.GetAngularVelocity())) < 0.07 {
			t.Fatal("resource lacks initial motion")
		}
	}
	if squares != 10 {
		t.Fatalf("got %d squares", squares)
	}
	first := uint32(1)
	w.bodies.Get(w.byNetworkID[first]).body.SetLinearVelocity(box2d.Vec2{})
	w.Step()
	initial := stateByID(t, w, first)
	if math.Hypot(float64(initial.VX), float64(initial.VY)) < 0.19 {
		t.Fatal("minimum drift was not restored")
	}
	before := stateByID(t, w, first)
	for range 30 {
		w.Step()
	}
	after := stateByID(t, w, first)
	if before.X == after.X && before.Y == after.Y {
		t.Fatal("resource did not drift")
	}
	if before.Rotation == after.Rotation {
		t.Fatal("resource did not rotate")
	}
}

func TestPlayerPushesResource(t *testing.T) {
	w := New()
	defer w.Close()
	rid := isolateResource(w)
	r := w.bodies.Get(w.byNetworkID[rid]).body
	r.SetTransform(box2d.Vec2{X: 0, Y: 0}, box2d.Rot{C: 1})
	r.SetLinearVelocity(box2d.Vec2{})
	id := w.AddPlayer()
	w.bodies.Get(w.byNetworkID[id]).body.SetTransform(box2d.Vec2{X: -4, Y: 0}, box2d.Rot{C: 1})
	w.SetInput(id, Input{ID: 1, X: 127})
	for range 25 {
		w.Step()
	}
	if r.GetPosition().X < 0.5 {
		t.Fatal("player did not push resource")
	}
}

func Test_newWorld(t *testing.T) {
	tests := []struct {
		name string // description of this test case
		// Named input parameters for target function.
		rng  *rand.Rand
		want *World
	}{
		// TODO: Add test cases.
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := newWorld(tt.rng)
			// TODO: update the condition below to compare got with tt.want.
			if true {
				t.Errorf("newWorld() = %v, want %v", got, tt.want)
			}
		})
	}
}
