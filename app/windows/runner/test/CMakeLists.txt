# The runner's rules for a browser tab (ADR 0176), tested in a console
# program of their own, without WebView2 or Flutter: CI's App build
# (Windows) job builds it and runs it with ctest.
cmake_minimum_required(VERSION 3.14)
project(browser_rules_test LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 17)
add_executable(browser_rules_test
  "browser_rules_test.cpp"
  "../browser_requests.cpp"
  "../browser_rules.cpp"
)
target_include_directories(browser_rules_test PRIVATE "..")
target_compile_definitions(browser_rules_test PRIVATE
  "UNICODE" "_UNICODE" "NOMINMAX")
target_compile_options(browser_rules_test PRIVATE /W4 /WX /EHsc)

enable_testing()
add_test(NAME browser_rules
  COMMAND browser_rules_test
    "${CMAKE_CURRENT_SOURCE_DIR}/../../../test/browser_local_hosts.txt")
