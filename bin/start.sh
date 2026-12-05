#!/bin/sh
# KindleCord - Discord client for Kindle (Go binary)

if [ "$(dirname "${0}")" != "/var/tmp" ]; then
    cp -pf "${0}" /var/tmp/kindlecord.sh
    chmod 777 /var/tmp/kindlecord.sh
    exec /var/tmp/kindlecord.sh "$@"
fi

export LC_ALL="en_US.UTF-8"
EXT_DIR="/mnt/us/extensions/KindleCord"
LOG="$EXT_DIR/kindlecord.log"
cd "$EXT_DIR" || exit 1

echo "=== KindleCord $(date) ===" > "$LOG"
echo "Start kindlecord.sh PID=$$" >> "$LOG"

# Kill old kindlecord binary only (not this script)
killall kindlecord 2>> "$LOG" || true
pkill -x kindlecord 2>> "$LOG" || true
# Free port 8080 if stuck
fuser -k 8080/tcp 2>> "$LOG" || true
sleep 1

cleanup() {
    echo "Cleanup..." >> "$LOG"
    iptables -D INPUT -p tcp --dport 8080 -j ACCEPT 2>> "$LOG"
    iptables -D INPUT -p tcp --dport 2222 -j ACCEPT 2>> "$LOG"
    killall -CONT pillowd 2>> "$LOG" || true
    killall -CONT awesome 2>> "$LOG"
    lipc-set-prop com.lab126.pillow disableEnablePillow enable 2>> "$LOG"
    eips -f
}
trap cleanup EXIT INT TERM

echo "Opening firewall port 8080,2222..." >> "$LOG"
iptables -C INPUT -p tcp --dport 8080 -j ACCEPT 2>> "$LOG" || \
    iptables -A INPUT -p tcp --dport 8080 -j ACCEPT 2>> "$LOG"
iptables -C INPUT -p tcp --dport 2222 -j ACCEPT 2>> "$LOG" || \
    iptables -A INPUT -p tcp --dport 2222 -j ACCEPT 2>> "$LOG"

echo "Disabling pillow..." >> "$LOG"
lipc-set-prop com.lab126.pillow disableEnablePillow disable 2>> "$LOG"
usleep 250000

echo "Stopping awesome..." >> "$LOG"
killall -STOP awesome 2>> "$LOG"
# Also suspend pillowd to prevent status bar (clock/wifi/battery) updates.
killall -STOP pillowd 2>> "$LOG" || true
usleep 250000

# Disable power button suspend (max77696-onkey)
echo 0 > /sys/devices/platform/imx-i2c.0/i2c-0/0-003c/max77696-onkey.0/onkey_down_ctrl 2>> "$LOG" || true

chmod +x "$EXT_DIR/kindlecord" 2>> "$LOG"
chmod +x "$EXT_DIR/kindlecord-arm" 2>> "$LOG"
chmod +x "$EXT_DIR/bin/fbink" 2>> "$LOG"

# Launch the app, restarting it when it exits with code 42
# ("reset to setup": token was removed and the login screen must appear again).
run_loop() {
    while true; do
        "$1" >> "$LOG" 2>&1
        EXIT=$?
        echo "Exit code: $EXIT" >> "$LOG"
        if [ "$EXIT" != "42" ]; then
            return "$EXIT"
        fi
        echo "Reset requested, restarting for setup..." >> "$LOG"
        rm -f "$LOG"
        sleep 1
    done
}

if [ -f "$EXT_DIR/kindlecord" ]; then
    echo "Using: $EXT_DIR/kindlecord (Go)" >> "$LOG"
    run_loop "$EXT_DIR/kindlecord"
    EXIT=$?
    exit "$EXIT"
fi

if [ -f "$EXT_DIR/kindlecord-arm" ]; then
    echo "Using: $EXT_DIR/kindlecord-arm (Go ARM)" >> "$LOG"
    run_loop "$EXT_DIR/kindlecord-arm"
    EXIT=$?
    exit "$EXIT"
fi

echo "Go binary not found, trying Python fallback..." >> "$LOG"
for cmd in python3 python2.7 "/mnt/us/python/bin/python2.7" python; do
    if command -v "$cmd" >/dev/null 2>&1; then
        echo "Using: $cmd" >> "$LOG"
        "$cmd" -m kindlecord >> "$LOG" 2>&1
        EXIT=$?
        echo "Exit code: $EXIT" >> "$LOG"
        break
    fi
done
