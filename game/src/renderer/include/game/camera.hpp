#pragma once

#include <raylib.h>

#include <cmath>

namespace game::renderer {

inline void keep_player_visible(
    Camera2D &camera, Vector2 player, bool &tracking)
{
    const float half_width = camera.offset.x / camera.zoom;
    const float half_height = camera.offset.y / camera.zoom;
    if (!tracking || std::abs(player.x - camera.target.x) >= half_width * 0.75F
        || std::abs(player.y - camera.target.y) >= half_height * 0.75F) {
        camera.target = player;
    }
    tracking = true;
}

} // namespace game::renderer
