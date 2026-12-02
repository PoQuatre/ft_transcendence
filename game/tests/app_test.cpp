#include <catch2/catch_test_macros.hpp>

#include <iostream>

#include "game/app.hpp"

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
