/* ************************************************************************** */
/*                                                                            */
/*                                                        :::      ::::::::   */
/*   simulation_test.cpp                                :+:      :+:    :+:   */
/*                                                    +:+ +:+         +:+     */
/*   By: mle-flem <mle-flem@student.42.fr>          +#+  +:+       +#+        */
/*                                                +#+#+#+#+#+   +#+           */
/*   Created: 2026/09/10 21:56:16 by mle-flem          #+#    #+#             */
/*   Updated: 2026/10/09 06:52:33 by uanglade         ###   ########.fr       */
/*                                                                            */
/* ************************************************************************** */

#include <catch2/catch_test_macros.hpp>

#include "game/simulation.hpp"

TEST_CASE("player transform is absent while waiting to spawn")
{
    game::simulation::Simulation simulation;
    CHECK(simulation.get_player_transform() == nullptr);

    auto *registry = simulation.get_registry();
    auto player = registry->create();
    registry->emplace<game::simulation::Transform>(player);
    simulation.set_player(player);
    CHECK(simulation.get_player_transform() != nullptr);

    registry->destroy(player);
    CHECK(simulation.get_player_transform() == nullptr);
    player = registry->create();
    registry->emplace<game::simulation::Transform>(player);
    simulation.set_player(player);
    CHECK(simulation.get_player_transform() != nullptr);
}
