#!/usr/bin/env python3
"""Steam Deck controller bench test (run on the Deck from tty2 as root).

Captures raw evdev events from the three Deck controller interfaces
(keyboard / mouse / joystick) plus the touchscreen for 60 seconds and
prints readable key/button/axis names. Press each control slowly:
D-pad up/down/left/right, A B X Y, Start, Select, Steam button,
left stick (4 directions), right stick, both trackpads, triggers,
touchscreen tap.

Purpose: confirm the keyboard interface emits arrows/enter/esc for
D-pad/face buttons in the Deck's current HID mode on stock PVE
(no Steam daemon). Run it, note the mapping, then paste/keep the
output for the dashboard keymap decision. Read-only: opens devices
O_RDONLY, writes nothing.
"""
import array
import fcntl
import glob
import os
import select
import struct
import sys
import time

KEY_NAMES = {
    1: "ESC", 14: "BACKSPACE", 15: "TAB", 28: "ENTER", 29: "LEFTCTRL",
    42: "LEFTSHIFT", 54: "RIGHTSHIFT", 56: "LEFTALT", 57: "SPACE",
    97: "RIGHTCTRL", 100: "RIGHTALT", 103: "UP", 104: "PAGEUP",
    105: "LEFT", 106: "RIGHT", 107: "HOME", 108: "DOWN", 109: "PGDOWN",
    110: "END", 111: "DELETE", 125: "LEFTMETA", 272: "BTN_LEFT",
    273: "BTN_RIGHT", 274: "BTN_MIDDLE", 275: "BTN_SIDE", 276: "BTN_EXTRA",
    304: "BTN_SOUTH(A)", 305: "BTN_EAST(B)", 307: "BTN_WEST(X)",
    308: "BTN_NORTH(Y)", 310: "BTN_TL", 311: "BTN_TR", 312: "BTN_TL2",
    313: "BTN_TR2", 314: "BTN_SELECT", 315: "BTN_START", 316: "BTN_MODE",
    317: "BTN_THUMBL", 318: "BTN_THUMBR", 319: "BTN_TRIGGER_HAPPY1",
}
for i in range(30, 58):
    KEY_NAMES[i] = KEY_NAMES.get(i, chr(ord('a') + i - 30) if 30 <= i <= 38 else f"KEY{i}")
AXIS_NAMES = {
    0: "ABS_X(leftX)", 1: "ABS_Y(leftY)", 2: "ABS_Z", 3: "ABS_RX(rightX)",
    4: "ABS_RY(rightY)", 5: "ABS_RZ", 16: "ABS_HAT0X(dpadX)", 17: "ABS_HAT0Y(dpadY)",
    18: "ABS_HAT1X", 19: "ABS_HAT1Y", 40: "ABS_PRESSURE", 24: "ABS_TILT_X",
}
REL_NAMES = {0: "REL_X", 1: "REL_Y", 6: "REL_HWHEEL", 8: "REL_WHEEL"}

def dev_label(path):
    return os.path.basename(path).replace("usb-Valve_Software_Steam_Deck_Controller_MEDA22812017-", "").replace("usb-ROYAL_KLUDGE_", "")

def main():
    paths = sorted(
        glob.glob("/dev/input/by-id/*Steam_Deck_Controller*event*")
        + glob.glob("/dev/input/by-id/*FTS3528*event*")
    )
    fds = {}
    for p in paths:
        try:
            fd = os.open(p, os.O_RDONLY | os.O_NONBLOCK)
            fds[fd] = dev_label(p)
        except Exception as e:
            print(f"skip {p}: {e}", file=sys.stderr)
    if not fds:
        print("no input devices found", file=sys.stderr)
        return 1
    print("listening on:")
    for fd, lab in fds.items():
        print(f"  {lab}  ({os.readlink(f'/proc/self/fd/{fd}')})")
    print("press controls now (60s)... Ctrl-C to stop early\n")
    deadline = time.time() + 60
    fmt = "llHHi"
    size = struct.calcsize(fmt)
    while time.time() < deadline:
        r, _, _ = select.select(list(fds), [], [], 0.5)
        for fd in r:
            try:
                data = os.read(fd, size * 64)
            except BlockingIOError:
                continue
            for off in range(0, len(data) - size + 1, size):
                _, _, typ, code, val = struct.unpack_from(fmt, data, off)
                lab = fds[fd]
                if typ == 1:
                    act = {0: "release", 1: "press", 2: "repeat"}.get(val, str(val))
                    print(f"{lab}: KEY {KEY_NAMES.get(code, code)} ({code}) {act}")
                elif typ == 3:
                    if code in (16, 17) or abs(val) > 2000:
                        print(f"{lab}: {AXIS_NAMES.get(code, code)} ({code}) = {val}")
                elif typ == 2:
                    print(f"{lab}: {REL_NAMES.get(code, code)} ({code}) = {val}")
                sys.stdout.flush()
    print("\ndone.")
    return 0

if __name__ == "__main__":
    sys.exit(main())
