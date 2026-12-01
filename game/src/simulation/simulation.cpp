/* ************************************************************************** */
/*                                                                            */
/*                                                        :::      ::::::::   */
/*   simulation.cpp                                     :+:      :+:    :+:   */
/*                                                    +:+ +:+         +:+     */
/*   By: mle-flem <mle-flem@student.42.fr>          +#+  +:+       +#+        */
/*                                                +#+#+#+#+#+   +#+           */
/*   Created: 2026/09/10 21:49:41 by mle-flem          #+#    #+#             */
/*   Updated: 2026/12/01 07:59:35 by uanglade         ###   ########.fr       */
/*                                                                            */
/* ************************************************************************** */

#include "game/simulation.hpp"

#include <spdlog/spdlog.h>

#include <algorithm>
#include <glm/geometric.hpp>
#include <random>

#include "game/colors.hpp"
#include "game/platform.hpp"
#include "game/renderer.hpp"

namespace game::simulation {

Simulation::Simulation() = default;

void Simulation::update_physics(float delta_seconds)
{
    // const int simulation_steps = 10;
    const auto &view = registry_.view<Transform>();
    for (auto [entity, transform] : view.each()) {

        transform.vel += transform.acc * delta_seconds;

        // transform.vel *= std::max(0.0F, 1.0F - (physics.drag *
        // delta_seconds));

        // if (!physics.is_static) {
        transform.pos += transform.vel * delta_seconds;
        // }
    }
}

void Simulation::update(float delta_seconds)
{
    update_physics(delta_seconds);

    // for (const auto entity : registry_.view<Transform, Projectile>()) {
    //     auto &projectile = registry_.get<Projectile>(entity);
    //
    //     if (platform::Platform::get_time() - projectile.creation_time
    //         > projectile.lifetime) {
    //         auto &state_proj = registry_.get<State>(entity);
    //         state_proj = State::STATE_DESTROYED;
    //     }
    // }
    //
    // for (const auto entity : registry_.view<Ressource>()) {
    //
    //     auto &state = registry_.get<State>(entity);
    //     auto &res = registry_.get<Ressource>(entity);
    //     if (res.health <= 0) {
    //         state = State::STATE_DESTROYED;
    //     }
    // }
    //
    // for (const auto entity : registry_.view<State>()) {
    //     auto &state = registry_.get<State>(entity);
    //
    //     if (state == State::STATE_DESTROYED) {
    //         registry_.destroy(entity);
    //     }
    // }
}

Transform *Simulation::get_player_transform()
{
    return registry_.valid(player_tank_)
        ? registry_.try_get<Transform>(player_tank_)
        : nullptr;
}

} // namespace game::simulation
