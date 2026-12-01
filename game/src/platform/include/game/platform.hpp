/* ************************************************************************** */
/*                                                                            */
/*                                                        :::      ::::::::   */
/*   platform.hpp                                       :+:      :+:    :+:   */
/*                                                    +:+ +:+         +:+     */
/*   By: mle-flem <mle-flem@student.42.fr>          +#+  +:+       +#+        */
/*                                                +#+#+#+#+#+   +#+           */
/*   Created: 2026/09/10 21:50:38 by mle-flem          #+#    #+#             */
/*   Updated: 2026/12/01 03:55:11 by uanglade         ###   ########.fr       */
/*                                                                            */
/* ************************************************************************** */

#pragma once

#include <array>
#include <glm/common.hpp>
#include <glm/vec2.hpp>
#include <string>

namespace game::platform {

enum Keys : uint8_t {
    KEY_A,
    KEY_S,
    KEY_D,
    KEY_W,
    KEY_LEFT_SHIFT,
    KEYBOARD_KEY_COUNT,
    MOUSE_BUTTON_LEFT,
    MOUSE_BUTTON_RIGHT,
    KEY_COUNT,
};

struct input_state {
    std::array<bool, Keys::KEY_COUNT> keys;
    std::array<bool, Keys::KEY_COUNT> keys_first;
    glm::vec2 mouse_pos;
    glm::vec2 touch_angle_pos;
    glm::vec2 touch_angle_aim;
    bool touch_fire;
    bool is_touchpad;
};

class Platform {
public:
    Platform() = default;
    Platform(const Platform &) = delete;
    Platform &operator=(const Platform &) = delete;
    ~Platform();

    bool initialize();
    [[nodiscard]] static bool should_quit();
    static double delta_seconds();
    static double get_time();
    [[nodiscard]] static int width();
    [[nodiscard]] static int height();
    void update_inputs();
    [[nodiscard]] input_state &get_input() { return state_; };
    [[nodiscard]] bool is_mobile();

private:
    struct touch_points {
        std::array<glm::vec2, 2> touch_points_pos;
        glm::vec2 pos_origin;
        glm::vec2 aim_origin;

        glm::vec2 pos_current;
        glm::vec2 aim_current;

        int8_t pos_idx;
        int8_t aim_idx;
        int8_t last_touch_count;
    };
    touch_points touch_ = { };
    bool touch_enabled = false;
    input_state state_ = { };
    double last_time_ { };
    bool initialized_ { };
};

} // namespace game::platform
