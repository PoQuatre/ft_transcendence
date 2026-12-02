package simulation

import (
	"math"

	box2d "github.com/oliverbestmann/box2d-go/v3"
)

func (w *World) updateMovement() {
	players := w.movementFilter.Query()
	for players.Next() {
		body, input, mov := players.Get()
		if body.body.IsEnabled() == 0 {
			continue
		}
		x, y := float64(input.input.X)/127, float64(input.input.Y)/127
		if n := math.Hypot(x, y); n > 1 {
			x, y = x/n, y/n
		}
		// shortcut: stop after half a second without input, upgrade to a queued input timeline for reconciliation.
		active := input.hasInput && w.Tick-input.inputTick <= TickRate/2
		if active {
			// This ACK identifies the latest sampled input, not a per-frame timeline.
			input.processedID = input.input.ID
			input.processedAim = input.input.Aim
		} else {
			x, y = 0, 0
		}
		input.dashPending = false
		velocity := box2d.Vec2{X: float32(x * float64(mov.speed)), Y: float32(y * float64(mov.speed))}
		body.body.SetLinearVelocity(velocity)
	}
}

func (w *World) updateWeapons() {
	spawns := w.spawns[:0]
	// Contested projectile slots follow Ark's query order, not a stable priority.
	players := w.weaponFilter.Query()
	for players.Next() {
		id, body, input, gun, color := players.Get()
		if body.body.IsEnabled() == 0 {
			continue
		}
		active := input.hasInput && w.Tick-input.inputTick <= TickRate/2
		if active && (input.input.Buttons&Fire != 0 || input.firePending) && w.projectileCount+len(spawns) < MaxProjectiles && (!gun.fired || w.Tick-gun.lastFire >= TickRate/3) {
			aim := input.input.Aim
			if input.firePending {
				aim = input.fireAim
			}
			angle := float64(aim) * 2 * math.Pi / 65536
			dx, dy := float32(math.Cos(angle)), float32(math.Sin(angle))
			pos := body.body.GetPosition()
			w.nextID++
			spawns = append(spawns, projectileSpawn{
				id:     networkID{w.nextID},
				motion: projectileMotion{x: pos.X + dx*1.2, y: pos.Y + dy*1.2, vx: dx * 25, vy: dy * 25},
				shot:   projectile{aim: aim, expires: w.Tick + TickRate*2, owner: id.value},
				color:  *color,
			})
			gun.lastFire, gun.fired = w.Tick, true
		}
		input.firePending = false
	}
	for i := range spawns {
		w.spawnProjectile(&spawns[i])
	}
	w.spawns = spawns
}
