/* ************************************************************************** */
/*                                                                            */
/*                                                        :::      ::::::::   */
/*   simulation.hpp                                     :+:      :+:    :+:   */
/*                                                    +:+ +:+         +:+     */
/*   By: mle-flem <mle-flem@student.42.fr>          +#+  +:+       +#+        */
/*                                                +#+#+#+#+#+   +#+           */
/*   Created: 2026/09/10 21:49:34 by mle-flem          #+#    #+#             */
/*   Updated: 2026/12/02 09:36:00 by uanglade         ###   ########.fr       */
/*                                                                            */
/* ************************************************************************** */

#pragma once

#include <box2d/box2d.h>

#include <entt/entt.hpp>
#include <glm/ext/vector_float2.hpp>
#include <glm/ext/vector_float4.hpp>

#include "components.hpp"

namespace game::simulation {

const AABB map_bounds_
    = AABB { .min_x = -1000, .min_y = -1000, .max_x = 1000, .max_y = 1000 };

class Simulation {
public:
    Simulation();

    void update(float delta_seconds);
    Transform *get_player_transform();
    entt::entity get_player() { return player_tank_; };
    Tank *get_player_tank()
    {
        return registry_.valid(player_tank_)
            ? registry_.try_get<Tank>(player_tank_)
            : nullptr;
    };
    void set_player(entt::entity entity) { player_tank_ = entity; }
    [[nodiscard]] entt::registry *get_registry() { return &registry_; };

private:
    void update_physics(float delta_seconds);

    entt::registry registry_;
    entt::entity player_tank_ = entt::null;
};

} // namespace game::simulation
