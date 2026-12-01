#include <catch2/catch_test_macros.hpp>

#include "game/camera.hpp"

TEST_CASE("camera follows appearances and keeps teleports visible")
{
    Camera2D camera {
        .offset = { .x = 400, .y = 300 },
        .target = { .x = 0, .y = 0 },
        .rotation = 0,
        .zoom = 1.5F,
    };
    bool tracking = false;

    game::renderer::keep_player_visible(
        camera, { .x = 1000, .y = -1000 }, tracking);
    REQUIRE(tracking);
    REQUIRE(camera.target.x == 1000);
    REQUIRE(camera.target.y == -1000);

    game::renderer::keep_player_visible(
        camera, { .x = 1010, .y = -1010 }, tracking);
    REQUIRE(camera.target.x == 1000);
    REQUIRE(camera.target.y == -1000);

    game::renderer::keep_player_visible(
        camera, { .x = -1000, .y = 1000 }, tracking);
    REQUIRE(camera.target.x == -1000);
    REQUIRE(camera.target.y == 1000);

    tracking = false;
    game::renderer::keep_player_visible(
        camera, { .x = -990, .y = 1000 }, tracking);
    REQUIRE(camera.target.x == -990);
}
