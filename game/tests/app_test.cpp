#include <catch2/catch_test_macros.hpp>

#include "game/app.hpp"

// Snapshot handling does not need a graphics context.
namespace game::renderer {
Renderer::~Renderer() { (void)this; }
void Renderer::init() { }
void Renderer::draw(simulation::Simulation & /*unused*/) { }
}

namespace game::core {
struct AppTestAccess {
    static void receive(App &app, const protocol::Frame &frame)
    {
        app.receive_frame(frame);
    }
    static simulation::Simulation &simulation(App &app)
    {
        return app.simulation_;
    }
};
}

TEST_CASE("App applies ordered full snapshots when the local tank disappears")
{
    using namespace game;
    core::App app;
    auto &simulation = core::AppTestAccess::simulation(app);
    auto *registry = simulation.get_registry();

    auto snapshot = [&](std::uint32_t id, std::uint8_t generation,
                        bool local_present, int x, bool full = true) {
        flatbuffers::FlatBufferBuilder builder;
        const protocol::Vec2 pos(x, 50);
        const protocol::Vec2 velocity(0, 0);
        std::vector<flatbuffers::Offset<protocol::EntityState>> entities;
        if (local_present)
            entities.push_back(protocol::CreateEntityState(builder, 42,
                protocol::EntityKind::Tank, &pos, &velocity, 0, 75));
        entities.push_back(protocol::CreateEntityState(
            builder, 7, protocol::EntityKind::Tank, &pos, &velocity, 0, 100));
        const auto delta = protocol::CreateWorldDeltaDirect(
            builder, id, 0, 0, &entities, nullptr, 42, full);
        builder.Finish(delta);
        core::AppTestAccess::receive(app,
            {
                .channel = protocol::Channel::State,
                .packet_id = static_cast<std::uint8_t>(
                    protocol::StatePacketId::WorldDelta),
                .session_generation = generation,
                .payload = { builder.GetBufferPointer(), builder.GetSize() },
            });
    };

    snapshot(1, 1, true, 100);
    const auto first_player = simulation.get_player();
    REQUIRE(first_player != entt::null);
    REQUIRE(simulation.get_player_transform() != nullptr);
    REQUIRE(simulation.get_player_transform()->pos.x == 20.F);
    REQUIRE(registry->view<simulation::Tank>().size() == 2);

    snapshot(2, 1, false, 150);
    REQUIRE(simulation.get_player() == entt::null);
    REQUIRE(simulation.get_player_transform() == nullptr);
    REQUIRE_FALSE(registry->valid(first_player));
    REQUIRE(registry->view<simulation::Tank>().size() == 1);

    snapshot(1, 1, true, 200);
    snapshot(2, 1, true, 200);
    snapshot(3, 1, true, 200, false);
    REQUIRE(simulation.get_player() == entt::null);
    REQUIRE(registry->view<simulation::Tank>().size() == 1);

    snapshot(3, 1, true, 250);
    REQUIRE(simulation.get_player() != entt::null);
    REQUIRE(simulation.get_player_transform() != nullptr);
    REQUIRE(simulation.get_player_transform()->pos.x == 50.F);
    REQUIRE(registry->view<simulation::Tank>().size() == 2);

    snapshot(1, 2, false, 300);
    REQUIRE(simulation.get_player() == entt::null);
    REQUIRE(registry->view<simulation::Tank>().size() == 1);
    snapshot(4, 1, true, 350);
    REQUIRE(simulation.get_player() == entt::null);
    snapshot(2, 2, true, 400);
    REQUIRE(simulation.get_player_transform() != nullptr);
    REQUIRE(simulation.get_player_transform()->pos.x == 80.F);
}
