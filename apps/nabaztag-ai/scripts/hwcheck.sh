#!/usr/bin/env bash
# Diagnostic materiel de la carte Tag:Tag:Tag + NFC, a executer sur le Raspberry Pi Zero 2 WH.
# Usage: sudo ./hwcheck.sh
set -u
FAIL=0

ok()   { printf '[OK]   %s\n' "$1"; }
bad()  { printf '[FAIL] %s\n' "$1"; FAIL=1; }
info() { printf '[INFO] %s\n' "$1"; }

echo "=== 1. Systeme ==="
uname -a
cat /etc/os-release 2>/dev/null | head -2

echo "=== 2. Oreilles (/dev/ear*) ==="
for d in /dev/ear0 /dev/ear1; do
  if [ -e "$d" ]; then
    pos=$(cat "$d" 2>/dev/null | tr -d '[:space:]')
    ok "$d present, position courante: ${pos:-?}"
  else
    bad "$d absent"
  fi
done
if [ -e /dev/ear0 ]; then
  echo 8 > /dev/ear0 2>/dev/null && ok "ecriture position 8 sur ear0" || bad "ecriture ear0 impossible"
  sleep 1
  info "position ear0 apres consigne: $(cat /dev/ear0 2>/dev/null)"
  echo 0 > /dev/ear0 2>/dev/null
fi

echo "=== 3. LEDs (/sys/class/leds) ==="
if [ -d /sys/class/leds ]; then
  leds=$(ls /sys/class/leds)
  info "LEDs presentes: $leds"
  for l in $leds; do
    p="/sys/class/leds/$l"
    max=$(cat "$p/max_brightness" 2>/dev/null)
    echo "$max" > "$p/brightness" 2>/dev/null && ok "$l allumee (max=$max)" || bad "$l non pilotable"
    echo 0 > "$p/brightness" 2>/dev/null
  done
else
  bad "/sys/class/leds absent"
fi

echo "=== 4. Bouton (GPIO) ==="
ls /dev/gpiochip* >/dev/null 2>&1 && ok "gpiochip present: $(ls /dev/gpiochip*)" || bad "pas de /dev/gpiochip*"
if command -v gpiodetect >/dev/null 2>&1; then
  gpiodetect
else
  info "gpiodetect absent (paquet gpiod)"
fi

echo "=== 5. Audio (WM8960 / ALSA) ==="
cat /proc/asound/cards 2>/dev/null || bad "pas de carte son ALSA"
aplay -l 2>/dev/null | grep -i -E 'wm8960|card' || bad "WM8960 non detectee par aplay"
if command -v arecord >/dev/null 2>&1; then
  arecord -D hw:0,0 -f S16_LE -r 16000 -c 1 -d 2 /tmp/hwcheck.wav >/dev/null 2>&1 \
    && ok "capture 2s 16kHz mono OK ($(stat -c%s /tmp/hwcheck.wav 2>/dev/null) octets)" \
    || bad "capture arecord echouee"
  aplay -D hw:0,0 /tmp/hwcheck.wav >/dev/null 2>&1 && ok "lecture aplay OK" || bad "lecture aplay echouee"
  rm -f /tmp/hwcheck.wav
else
  bad "arecord/aplay absents (paquet alsa-utils)"
fi

echo "=== 6. NFC / RFID 13.56 MHz ==="
ls /dev/spidev* >/dev/null 2>&1 && info "SPI: $(ls /dev/spidev*)" || info "pas de /dev/spidev*"
ls /dev/i2c-* >/dev/null 2>&1 && info "I2C: $(ls /dev/i2c-*)" || true
lsmod | grep -i -E 'pn532|pn7150|rc522|nfcmrvl|microread' && ok "module NFC charge" || info "aucun module NFC dans lsmod (peut etre en device tree)"
dmesg 2>/dev/null | grep -i -E 'nfc|pn532|rc522|rfid' | tail -5 || true
if command -v nfc-list >/dev/null 2>&1; then
  nfc-list 2>&1 | head -5
else
  info "nfc-list absent (paquet libnfc-bin) -> test manuel: approcher un tag apres 'nfc-list' ou utiliser pn53x via python"
fi

echo "=== 7. Modules noyau oreilles ==="
lsmod | grep -i -E 'ear|nabaztag|tagtag' || info "pas de module 'ear' dans lsmod (pilote peut etre compile en dur)"
dmesg 2>/dev/null | grep -i -E 'ear|nabaztag' | tail -5 || true

echo
if [ "$FAIL" -eq 0 ]; then
  echo "RESULTAT: tous les blocs critiques sont presents."
else
  echo "RESULTAT: au moins un element est manquant ou non fonctionnel (voir [FAIL] ci-dessus)."
fi
exit "$FAIL"
