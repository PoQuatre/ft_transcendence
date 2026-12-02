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
	if got := stateByID(t, w, target).Health; got != 80 {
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
	if got := stateByID(t, w, target).Health; got != 80 {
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
