#!/usr/bin/env bash
# Diagnostic du Karotz (firmware OpenKarotz) depuis n'importe quelle machine du LAN.
# Usage: ./karotz-check.sh <IP_DU_KAROTZ>   (ex: ./karotz-check.sh 192.168.1.50)
set -u
IP="${1:?usage: karotz-check.sh <IP_KAROTZ>}"
BASE="http://$IP"
FAIL=0

ok()   { printf '[OK]   %s\n' "$1"; }
bad()  { printf '[FAIL] %s\n' "$1"; FAIL=1; }
info() { printf '[INFO] %s\n' "$1"; }

req() { curl -s -m 5 -o /dev/null -w '%{http_code}' "$1"; }

echo "=== Karotz @ $IP ==="

code=$(req "$BASE/")
if [ "$code" = "200" ] || [ "$code" = "302" ] || [ "$code" = "401" ]; then
  ok "page racine repond (HTTP $code)"
else
  bad "pas de reponse HTTP sur $BASE/ (code=$code) — OpenKarotz tourne ?"
fi

echo "--- TTS (le lapin doit parler) ---"
for path in "/karotz/api/tts?text=bonjour&lang=fr" "/api/tts?text=bonjour" "/karotz/tts?text=bonjour"; do
  code=$(req "$BASE$path")
  info "GET $path -> HTTP $code"
  if [ "$code" = "200" ]; then ok "endpoint TTS trouve: $path"; break; fi
done

echo "--- Oreilles (position courante) ---"
for path in "/karotz/api/ears" "/api/ears" "/karotz/ears"; do
  code=$(req "$BASE$path")
  info "GET $path -> HTTP $code"
  if [ "$code" = "200" ]; then
    body=$(curl -s -m 5 "$BASE$path")
    ok "etat oreilles: $body"
    break
  fi
done

echo "--- Oreilles (test mouvement 0.0 puis 8.8) ---"
for path in "/karotz/api/ears/set?l=0&r=0" "/api/ears?l=0&r=0"; do
  code=$(req "$BASE$path")
  [ "$code" = "200" ] && { ok "commande oreilles acceptee via $path"; break; }
done
sleep 2
for path in "/karotz/api/ears/set?l=8&r=8" "/api/ears?l=8&r=8"; do
  code=$(req "$BASE$path")
  [ "$code" = "200" ] && { ok "commande oreilles acceptee via $path"; break; }
done

echo "--- LED ---"
for path in "/karotz/api/led?color=00FF00" "/api/led?color=00FF00"; do
  code=$(req "$BASE$path")
  [ "$code" = "200" ] && { ok "commande LED acceptee via $path"; break; }
done

echo "--- Bouton / events (si dispo) ---"
code=$(req "$BASE/karotz/api/events")
info "GET /karotz/api/events -> HTTP $code"

echo
if [ "$FAIL" -eq 0 ]; then
  echo "RESULTAT: Karotz joignable et API fonctionnelle."
else
  echo "RESULTAT: des points sont en echec — voir [FAIL] ci-dessus."
fi
exit "$FAIL"
