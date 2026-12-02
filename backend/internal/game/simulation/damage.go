package simulation

import "github.com/mlange-42/ark/ecs"

func (w *World) damageEntity(entity ecs.Entity, owner uint32) {
	isResource := w.resources.HasAll(entity)
	if !isResource && !w.players.HasAll(entity) {
		return
	}
	hpOther := w.healths.Get(entity)
	if isResource && hpOther.current == 0 {
		return
	}

	ownerEntity := w.byNetworkID[owner]
	_, _, pHp, _, pMov, pWeapon, _ := w.players.Get(ownerEntity)

	hpOther.current -= int16(pWeapon.damage)

	if hpOther.current <= 0 {
		hpOther.current = 0

		if isResource {
			if stats := w.stats[owner]; stats != nil {
				stats.DestroyedResources++
				stats.XP++
				stats.MaxXP = max(stats.MaxXP, stats.XP)
			}
			_, _, _, r, _ := w.resources.Get(entity)
			if w.players.HasAll(r.lastHit) {
				const maxSpeed = 15.0
				const maxDamage = 40.0
				const maxHealth = 100.0
				pHp.current += int16(r.healthPlus)
				if pHp.current > maxHealth {
					pHp.current = maxHealth
				}
				pMov.speed += r.speedPlus
				if pMov.speed > maxSpeed {
					pMov.speed = maxSpeed
				}
				pWeapon.damage += r.damagePlus
				if pWeapon.damage > maxDamage {
					pWeapon.damage = maxDamage
				}
			}

			hpOther.current = 0
			w.resourceData.Get(entity).respawn = w.Tick + TickRate*10
			w.bodies.Get(entity).body.Disable()
		} else {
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

			hpOther.current = 100

			_, oBody, _, _, oMov, oWeapon, _ := w.players.Get(entity)
			oMov.spawnVelocity = oBody.body.GetLinearVelocity()
			oMov.respawnTick = w.Tick + TickRate*5
			oMov.speed = 10.0
			oWeapon.damage = 20.0

			oBody.body.Disable()

		}
	}
}
