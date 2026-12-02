package simulation

func (w *World) States() []State {
	return w.AppendStates(make([]State, 0, len(w.byNetworkID)))
}

// AppendStates appends a snapshot to dst; the caller owns the returned slice.
func (w *World) AppendStates(dst []State) []State {
	physicsMu.Lock()
	defer physicsMu.Unlock()
	players := w.playerFilter.Query()
	for players.Next() {
		id, body, hp, input, c := players.Get()
		if body.body.IsEnabled() == 0 {
			continue
		}
		pos, vel := body.body.GetPosition(), body.body.GetLinearVelocity()
		name := w.Names[id.value]
		//nolint:gosec
		dst = append(dst, State{ID: id.value, X: pos.X, Y: pos.Y, VX: vel.X, VY: vel.Y, Aim: input.processedAim, LastInput: input.processedID, Kind: TankKind, Health: uint16(hp.current), Color: *c, Name: name})
	}
	resources := w.resourceFilter.Query()
	for resources.Next() {
		id, body, hp, r, c := resources.Get()
		if hp.current == 0 {
			continue
		}
		pos, vel := body.body.GetPosition(), body.body.GetLinearVelocity()
		//nolint:gosec
		dst = append(dst, State{ID: id.value, X: pos.X, Y: pos.Y, VX: vel.X, VY: vel.Y, Kind: ResourceKind, Health: uint16(hp.current), Rotation: body.body.GetRotation().Angle(), RessourceKind: r.kind, Color: *c})
	}
	projectiles := w.projectileFilter.Query()
	for projectiles.Next() {
		id, motion, p, c := projectiles.Get()
		dst = append(dst, State{ID: id.value, X: motion.x, Y: motion.y, VX: motion.vx, VY: motion.vy, Aim: p.aim, Kind: ProjectileKind, Color: *c})
	}
	return dst
}
