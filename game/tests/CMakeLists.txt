add_executable(simulation_test simulation_test.cpp)

target_link_libraries(
    simulation_test
    PRIVATE game::base Catch2::Catch2WithMain game::simulation
)

catch_discover_tests(simulation_test)

add_executable(network_test network_test.cpp)
target_link_libraries(
    network_test
    PRIVATE game::base Catch2::Catch2WithMain game::network
)
catch_discover_tests(network_test)

add_executable(app_test app_test.cpp)
target_link_libraries(
    app_test
    PRIVATE game::base Catch2::Catch2WithMain game::core
)
catch_discover_tests(app_test)

add_executable(camera_test camera_test.cpp)
target_link_libraries(
    camera_test
    PRIVATE game::base Catch2::Catch2WithMain game::renderer
)
catch_discover_tests(camera_test)
