#!/usr/bin/env bash
# Run with the real Linux binary in a clean X11 session with xfwm4's default decorations.
# Requires xdotool and wmctrl; pass the expected clamped size for a small work area.
set -euo pipefail
export LIBGL_ALWAYS_SOFTWARE=1 WEBKIT_DISABLE_COMPOSITING_MODE=1
binary=$(realpath "${1:?pass the built Linux application}")
root=$(mktemp -d)
pid=
trap 'if [[ -n "$pid" ]]; then kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; fi; rm -rf "$root"' EXIT

start() {
    local profile=$1
    shift
    FFW_DATA_DIR="$root/$profile" "$binary" "$@" >"$root/app.log" 2>&1 &
    pid=$!
    window=
    for _ in {1..100}; do
        window=$(xdotool search --onlyvisible --pid "$pid" --name '^Feuerwehr Berichte$' 2>/dev/null | sort -n | tr '\n' ' ') || true
        if [[ $window =~ ^[0-9]+\ $ ]]; then
            window=${window% }
            return
        fi
        sleep 0.1
    done
    cat "$root/app.log" >&2
    return 1
}

geometry() {
    eval "$(xdotool getwindowgeometry --shell "$window")"
    printf '%sx%s\n' "$WIDTH" "$HEIGHT"
}

assert_size() {
    local expected=$1 actual
    for _ in {1..50}; do
        actual=$(geometry)
        if [[ $actual == "$expected" ]]; then return; fi
        sleep 0.1
    done
    printf 'Expected %s, got %s\n' "$expected" "$actual" >&2
    return 1
}

close_window() {
    wmctrl -ic "$(printf '0x%x' "$window")"
    wait "$pid"
    pid=
}

start a
if [[ $# == 2 ]]; then
    assert_size "$2"
    close_window
    state="$root/a/window-size.json"
    test ! -e "$state"
    printf '{"width":1200,"height":900}\n' >"$root/manual"
    cp "$root/manual" "$state"
    start a
    assert_size "$2"
    sleep 0.5
    close_window
    cmp "$state" "$root/manual"
    start a --reset-window-size
    assert_size "$2"
    close_window
    test ! -e "$state"
    exit
fi
assert_size 1000x850
sleep 0.5
state="$root/a/window-size.json"
test ! -e "$state"

# First maximize/restore without ever manually resizing: no state is written.
wmctrl -ir "$(printf '0x%x' "$window")" -b add,maximized_vert,maximized_horz
sleep 0.5
if [[ $(geometry) == 1000x850 ]]; then printf '%s\n' 'Window did not maximize' >&2; exit 1; fi
wmctrl -ir "$(printf '0x%x' "$window")" -b remove,maximized_vert,maximized_horz
assert_size 1000x850
sleep 0.5
test ! -e "$state"

# Drag the south-east frame corner (with xfwm4's default decorations).
xdotool mousemove --window "$window" 1001 851 sleep 0.2 mousedown 1 sleep 0.3 mousemove_relative -- -148 -138
xdotool sleep 0.035 mouseup 1
assert_size 852x712
# Maximize before the resize debounce expires. Persist the last normal
# dimensions, not the maximized frame, even when closing while maximized.
wmctrl -ir "$(printf '0x%x' "$window")" -b add,maximized_vert,maximized_horz
for _ in {1..40}; do
    if [[ -f $state ]]; then break; fi
    sleep 0.1
done
if [[ ! -f $state ]]; then printf '%s\n' 'Manual resize was not persisted' >&2; exit 1; fi
cp "$state" "$root/manual"
sleep 0.5
cmp "$state" "$root/manual"
close_window
start a
assert_size 852x712
xdotool windowminimize --sync "$window"
sleep 0.5
cmp "$state" "$root/manual"
xdotool windowactivate --sync "$window"
assert_size 852x712
close_window

start b
assert_size 1000x850
close_window
test ! -e "$root/b/window-size.json"

printf 'keep\n' >"$root/a/keep"
start a --reset-window-size
assert_size 1000x850
close_window
test ! -e "$state"
test "$(cat "$root/a/keep")" = keep
