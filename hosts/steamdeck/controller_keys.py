#!/usr/bin/env python3
"""Steam Deck controller -> kiosk keybindings.

Reads the controller's joystick evdev interface read-only and injects
key combos through a temporary uinput keyboard. No network, no secrets,
no root shell. Runs as a root systemd service only because /dev/uinput
and the VT devices are root-only; it does not log in anyone.

Mappings (physical controls):
  D-pad left/right   previous / next browser tab (Ctrl+Shift+Tab / Ctrl+Tab)
  D-pad up           Errors TUI tty2 (Ctrl+Alt+F2)
  D-pad down         Proxmox shell tty3 (Ctrl+Alt+F3)
  A                  Enter
  B                  Escape
  X                  Errors TUI tty2
  Y                  Proxmox shell tty3
  Start / Select     Browser tty1 (Ctrl+Alt+F1)
  Steam              toggle on-screen keyboard (Ctrl+Shift+K)
  L1 / R1            Backspace / Tab
"""
import ctypes.util, fcntl, glob, os, struct, time

# --- uinput virtual keyboard ---
libc = ctypes.CDLL(ctypes.util.find_library('c') or 'libc.so.6')
def _iow(nr, size=4):
    # _IOW('U', nr, int): direction=1 (write), not 3 (read/write).
    return (1 << 30) | (size << 16) | (ord('U') << 8) | nr
def _io(nr):
    return (ord('U') << 8) | nr
UI_SET_EVBIT = _iow(0x64, 4)
UI_SET_KEYBIT = _iow(0x65, 4)
UI_DEV_SETUP = _iow(3, 92)
UI_DEV_CREATE = _io(1)
UI_DEV_DESTROY = _io(2)
EV_KEY = 1

KEY_ESC=1; KEY_BACKSPACE=14; KEY_TAB=15; KEY_ENTER=28
KEY_LEFTCTRL=29; KEY_LEFTSHIFT=42; KEY_LEFTALT=56
KEY_F1=59; KEY_F2=60; KEY_F3=61; KEY_K=40

COMBOS = {
    'next_tab': ([KEY_LEFTCTRL], KEY_TAB),
    'prev_tab': ([KEY_LEFTCTRL, KEY_LEFTSHIFT], KEY_TAB),
    'errors': ([KEY_LEFTCTRL, KEY_LEFTALT], KEY_F2),
    'shell': ([KEY_LEFTCTRL, KEY_LEFTALT], KEY_F3),
    'browser': ([KEY_LEFTCTRL, KEY_LEFTALT], KEY_F1),
    'osk': ([KEY_LEFTCTRL, KEY_LEFTSHIFT], KEY_K),
    'enter': ([], KEY_ENTER),
    'esc': ([], KEY_ESC),
    'backspace': ([], KEY_BACKSPACE),
    'tab': ([], KEY_TAB),
}
ALL_KEYS = sorted({k for mods, k in COMBOS.values()} | {KEY_LEFTCTRL, KEY_LEFTSHIFT, KEY_LEFTALT})

def emit(fd, code, value):
    os.write(fd, struct.pack('llHHi', 0, 0, EV_KEY, code, value))

def combo(fd, name):
    mods, key = COMBOS[name]
    for m in mods:
        emit(fd, m, 1)
    emit(fd, key, 1); time.sleep(0.06)
    emit(fd, key, 0)
    for m in reversed(mods):
        emit(fd, m, 0)
    time.sleep(0.12)

def make_uinput():
    fd = os.open('/dev/uinput', os.O_WRONLY | os.O_NONBLOCK)
    fcntl.ioctl(fd, UI_SET_EVBIT, EV_KEY)
    for k in ALL_KEYS:
        fcntl.ioctl(fd, UI_SET_KEYBIT, k)
    # struct uinput_setup: input_id(4x u16) + name[80] + ff_effects_max(u32)
    setup = bytearray(struct.pack('HHHH80sI', 1, 1, 1, 1, b'kiosk-controller-keys', 0))
    fcntl.ioctl(fd, UI_DEV_SETUP, setup)
    fcntl.ioctl(fd, UI_DEV_CREATE, 0)
    return fd

def find_joystick():
    override = os.environ.get('JOYSTICK_DEVICE')
    if override:
        try:
            return os.open(override, os.O_RDONLY)
        except OSError:
            pass
    for p in sorted(glob.glob('/dev/input/by-id/*event-joystick')):
        try:
            return os.open(p, os.O_RDONLY)
        except OSError:
            pass
    return None

# --- mapping ---
BTN_MAP = {
    304: 'enter',       # A
    305: 'esc',         # B
    307: 'errors',      # X
    308: 'shell',       # Y
    314: 'browser',     # Select
    315: 'browser',     # Start
    316: 'osk',         # Steam
    310: 'backspace',   # L1
    311: 'tab',         # R1
}

def main():
    jfd = find_joystick()
    if jfd is None:
        raise SystemExit('controller joystick device not found')
    ufd = make_uinput()
    state = {}
    last = {}
    size = struct.calcsize('llHHi')
    print('controller keybind daemon ready', flush=True)
    try:
        while True:
            buf = os.read(jfd, size * 64)
            for off in range(0, len(buf) - size + 1, size):
                _, _, etype, code, value = struct.unpack_from('llHHi', buf, off)
                key = (etype, code)
                old = state.get(key, 0)
                state[key] = value
                action = None
                if etype == 1 and value == 1 and old != 1:
                    action = BTN_MAP.get(code)
                elif etype == 3 and code == 16 and value in (-1, 1) and old != value:
                    action = 'prev_tab' if value == -1 else 'next_tab'
                elif etype == 3 and code == 17 and value in (-1, 1) and old != value:
                    action = 'errors' if value == -1 else 'shell'
                if action and time.time() - last.get(action, 0) > 0.3:
                    last[action] = time.time()
                    combo(ufd, action)
                    print('action:', action, flush=True)
    finally:
        fcntl.ioctl(ufd, UI_DEV_DESTROY, 0)
        os.close(ufd)
        os.close(jfd)

if __name__ == '__main__':
    main()
