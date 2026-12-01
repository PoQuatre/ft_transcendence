/* ************************************************************************** */
/*                                                                            */
/*                                                        :::      ::::::::   */
/*   raylib_platform.cpp                                :+:      :+:    :+:   */
/*                                                    +:+ +:+         +:+     */
/*   By: mle-flem <mle-flem@student.42.fr>          +#+  +:+       +#+        */
/*                                                +#+#+#+#+#+   +#+           */
/*   Created: 2026/09/20 00:00:00 by mle-flem          #+#    #+#             */
/*   Updated: 2026/12/01 04:02:20 by uanglade         ###   ########.fr       */
/*                                                                            */
/* ************************************************************************** */

#ifdef __EMSCRIPTEN__
#include <emscripten/emscripten.h>
#include <emscripten/html5.h>
#endif
#include <raylib.h>
#include <spdlog/spdlog.h>

#include <algorithm>
#include <glm/geometric.hpp>

#include "game/platform.hpp"

#ifdef __EMSCRIPTEN__
// clang-format off
EM_JS(bool, observe_canvas_size, (), {
    const canvas = Module.canvas;
    if (!canvas)
        return false;
    const observer = new ResizeObserver(([entry]) => {
        const width = Math.round(entry.contentRect.width);
        const height = Math.round(entry.contentRect.height);
        if (width > 0 && height > 0)
            _game_resize_window(width, height);
    });
    observer.observe(canvas);
    canvas.gameResizeObserver = observer;
    return true;
});

EM_JS(void, stop_observing_canvas_size, (), {
    const canvas = Module.canvas;
    canvas?.gameResizeObserver?.disconnect();
    if (canvas)
        delete canvas.gameResizeObserver;
});

EM_JS(void, remove_emscripten_event_handlers, (), {
    JSEvents.removeAllHandlersOnTarget(Module.canvas);
    JSEvents.removeAllHandlersOnTarget(window);
    JSEvents.removeAllHandlersOnTarget(document);
});
// clang-format on

extern "C" EMSCRIPTEN_KEEPALIVE void game_resize_window(int width, int height)
{
    const auto dpi = GetWindowScaleDPI();
    if (GetScreenWidth() != width || GetScreenHeight() != height
        || GetRenderWidth() != static_cast<int>(width * dpi.x)
        || GetRenderHeight() != static_cast<int>(height * dpi.y))
        SetWindowSize(width, height);
    SetMouseScale(dpi.x, dpi.y);
}
#endif

namespace game::platform {

namespace {

constexpr int window_width = 800;
constexpr int window_height = 600;

} // namespace

Platform::~Platform()
{
#ifdef __EMSCRIPTEN__
    if (initialized_) {
        stop_observing_canvas_size();
        CloseWindow();
        remove_emscripten_event_handlers();
    }
#else
    if (initialized_)
        CloseWindow();
#endif
}

bool Platform::initialize()
{
    SetConfigFlags(
        FLAG_WINDOW_RESIZABLE | FLAG_WINDOW_HIGHDPI | FLAG_MSAA_4X_HINT);
    InitWindow(window_width, window_height, "ft_transcendence");
    if (!IsWindowReady()) {
        spdlog::error("Window creation failed");
        return false;
    }
    initialized_ = true;

#ifdef __EMSCRIPTEN__
    SetExitKey(KEY_NULL);
    if (!observe_canvas_size()) {
        spdlog::error("Emscripten module requires a canvas");
        return false;
    }
#endif

    last_time_ = GetTime();
    state_.is_touchpad = false;
    return true;
}

bool Platform::should_quit() { return WindowShouldClose(); }

double Platform::delta_seconds() { return GetFrameTime(); }
double Platform::get_time() { return GetTime(); }

int Platform::width() { return GetRenderWidth(); }

int Platform::height() { return GetRenderHeight(); }

// NOLINTNEXTLINE
void Platform::update_inputs()
{
    std::array<KeyboardKey, Keys::KEY_COUNT> checked_keys({
        KeyboardKey::KEY_A,
        KeyboardKey::KEY_S,
        KeyboardKey::KEY_D,
        KeyboardKey::KEY_W,
        KeyboardKey::KEY_LEFT_SHIFT,
    });

    for (bool &key : state_.keys) {
        key = false;
    }

    for (size_t i = 0; i < checked_keys.size(); ++i) {
        if (IsKeyDown(checked_keys[i]) && !state_.keys[i]) {
            state_.keys[i] = true;
            state_.keys_first[i] = true;
        }
        if (IsKeyReleased(checked_keys[i])) {
            state_.keys[i] = false;
            state_.keys_first[i] = false;
        }
    }

    if (IsMouseButtonDown(MouseButton::MOUSE_BUTTON_LEFT)
        && !state_.keys[Keys::MOUSE_BUTTON_LEFT]) {
        state_.keys[Keys::MOUSE_BUTTON_LEFT] = true;
        state_.keys_first[Keys::MOUSE_BUTTON_LEFT] = true;
    }
    if (IsMouseButtonReleased(MouseButton::MOUSE_BUTTON_LEFT)) {
        state_.keys[Keys::MOUSE_BUTTON_LEFT] = false;
        state_.keys_first[Keys::MOUSE_BUTTON_LEFT] = false;
    }
    if (IsMouseButtonDown(MouseButton::MOUSE_BUTTON_RIGHT)
        && !state_.keys[Keys::MOUSE_BUTTON_RIGHT]) {
        state_.keys[Keys::MOUSE_BUTTON_RIGHT] = true;
        state_.keys_first[Keys::MOUSE_BUTTON_RIGHT] = true;
    }
    if (IsMouseButtonReleased(MouseButton::MOUSE_BUTTON_RIGHT)) {
        state_.keys[Keys::MOUSE_BUTTON_RIGHT] = false;
        state_.keys_first[Keys::MOUSE_BUTTON_RIGHT] = false;
    }

    state_.mouse_pos.x = GetMouseX();
    state_.mouse_pos.y = GetMouseY();

    int touch_count = GetTouchPointCount();
    touch_count = std::min(touch_count, 2);
    if (touch_count != 0 && !touch_enabled) {
        touch_enabled = true;
        state_.is_touchpad = true;
    }
    if (touch_count == 0) {
        touch_enabled = false;
        state_.is_touchpad = false;
        touch_.last_touch_count = 0;
        touch_.aim_idx = -1;
        touch_.pos_idx = -1;
        touch_.pos_origin = glm::vec2(0);
        touch_.pos_current = glm::vec2(0);
        touch_.aim_origin = glm::vec2(0);
        touch_.aim_current = glm::vec2(0);
        state_.touch_fire = false;
        return;
    }
    std::array<glm::vec2, 2> touch_points;
    for (int i = 0; i < touch_count; ++i) {
        touch_points[i]
            = glm::vec2(GetTouchPosition(i).x, GetTouchPosition(i).y);
    }
    if (touch_count != touch_.last_touch_count) {
        if (touch_count == 1 && touch_.last_touch_count == 2) {
            float dist_pos = glm::distance(touch_.pos_current, touch_points[0]);
            float dist_aim = glm::distance(touch_.aim_current, touch_points[0]);
            if (dist_pos < dist_aim) {
                touch_.pos_idx = 0;
                touch_.aim_idx = -1;
                state_.touch_fire = false;
                touch_.aim_origin = glm::vec2(0);
                touch_.aim_current = glm::vec2(0);
            } else {
                touch_.pos_idx = -1;
                touch_.aim_idx = 0;
                touch_.pos_origin = glm::vec2(0);
                touch_.pos_current = glm::vec2(0);
            }
        } else if (touch_count == 2 && touch_.last_touch_count == 1) {
            glm::vec2 dir = touch_points[1]
                - glm::vec2(GetScreenWidth() / 2, GetScreenHeight() / 2);
            if (touch_.pos_idx == 0 && dir.x > 0) {
                touch_.aim_idx = 1;
                state_.touch_fire = true;
                touch_.aim_origin = touch_points[1];
            } else if (touch_.aim_idx == 0 && dir.x <= 0) {
                touch_.pos_idx = 1;
                touch_.pos_origin = touch_points[1];
            }
        } else if (touch_count == 1 && touch_.last_touch_count == 0) {
            glm::vec2 dir = touch_points[0]
                - glm::vec2(GetScreenWidth() / 2, GetRenderHeight() / 2);
            if (dir.x > 0) {
                touch_.aim_idx = 0;
                state_.touch_fire = true;
                touch_.aim_origin = touch_points[0];
            } else {
                touch_.pos_idx = 0;
                touch_.pos_origin = touch_points[0];
            }
        } else if (touch_count == 2 && touch_.last_touch_count == 0) {
            glm::vec2 dir_0 = touch_points[0]
                - glm::vec2(GetScreenWidth() / 2, GetRenderHeight() / 2);
            glm::vec2 dir_1 = touch_points[1]
                - glm::vec2(GetScreenWidth() / 2, GetRenderHeight() / 2);

            if (dir_0.x > 0) {
                touch_.aim_idx = 0;
                state_.touch_fire = true;
                touch_.aim_origin = touch_points[0];
            } else {
                touch_.pos_idx = 0;
                touch_.pos_origin = touch_points[0];
            }
            if (dir_1.x > 0) {
                touch_.aim_idx = 1;
                state_.touch_fire = true;
                touch_.aim_origin = touch_points[1];
            } else {
                touch_.pos_idx = 1;
                touch_.pos_origin = touch_points[1];
            }
        }
        touch_.last_touch_count = touch_count;
    }
    if (touch_.pos_idx != -1) {
        touch_.pos_current = touch_points[touch_.pos_idx];
    }
    if (touch_.aim_idx != -1) {
        touch_.aim_current = touch_points[touch_.aim_idx];
    }
    glm::vec2 pos_dir = glm::normalize(touch_.pos_current - touch_.pos_origin);
    glm::vec2 aim_dir = glm::normalize(touch_.aim_current - touch_.aim_origin);
    state_.touch_angle_pos = pos_dir;
    state_.touch_angle_aim = aim_dir;
}

} // namespace game::platform
