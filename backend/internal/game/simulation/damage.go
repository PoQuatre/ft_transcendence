package simulation

import "github.com/mlange-42/ark/ecs"

func (w *World) damageEntity(entity ecs.Entity, owner uint32) {
	isResource := w.resources.HasAll(entity)
	if !isResource && !w.players.HasAll(entity) {
		return
	}
	hp := w.healths.Get(entity)
	if isResource && hp.current == 0 {
		return
	}
	switch {
	case hp.current > 25:
		hp.current -= 25
	case isResource:
		if stats := w.stats[owner]; stats != nil {
			stats.DestroyedResources++
			stats.XP++
			stats.MaxXP = max(stats.MaxXP, stats.XP)
		}
		hp.current = 0
		w.resourceData.Get(entity).respawn = w.Tick + TickRate*10
		w.bodies.Get(entity).body.Disable()
	default:
		if stats := w.stats[owner]; stats != nil {
			stats.Kills++
			stats.XP += 5
			stats.MaxXP = max(stats.MaxXP, stats.XP)
		}
		if stats := w.stats[w.networkIDs.Get(entity).value]; stats != nil {
			stats.Deaths++
			stats.XP = 0
			stats.KillerID = owner
		}
		hp.current = 100
		body := w.bodies.Get(entity).body
		movement := w.movements.Get(entity)
		movement.spawnVelocity = body.GetLinearVelocity()
		movement.respawnTick = w.Tick + TickRate*5
		body.Disable()
	}
}
