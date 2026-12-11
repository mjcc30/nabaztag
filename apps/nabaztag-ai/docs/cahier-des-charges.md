# Cahier des charges — Nabaztag AI (Go, 100 % local)

Version : 0.1 — socle : branche `vibe/nabaztag-ai-go-4e4d74` (PR #1)

## 1. Vision

Redonner vie à deux lapins (un Karotz, un Nabaztag:tag équipé carte Tag:Tag:Tag + Pi Zero 2 WH) comme assistants vocaux IA modernes, expressifs (oreilles, LEDs, voix) et entièrement locaux. Le lapin reste un objet vivant : bouton push-to-talk, réactions physiques pilotées par le LLM, tags NFC Ztamp, aucune donnée ne sort du LAN.

## 2. Contraintes

| Domaine | Contrainte |
|---|---|
| Matériel lapin | Pi Zero 2 WH, ARM64, 512 Mo RAM, **DietPi 64-bit (aarch64)** installé from scratch + Pynab installé manuellement → binaire Go statique, CGO=0, aucune inférence IA embarquée |
| Confidentialité | 100 % local : pas de cloud, pas de serveur externe |
| Réseau | LAN uniquement, aucun service exposé publiquement |
| Audio | PCM 16 kHz mono S16_LE via arecord/aplay (WM8960), barge-in possible |
| Deploiement | cross-compile `GOOS=linux GOARCH=arm64`, déploiement SCP, service systemd |
| Méthode | tâches Pomodoro (25–50 min), une tâche = une issue GitHub |

## 3. Architecture cible

La carte **Tag:Tag:Tag = le Raspberry Pi Zero 2 WH** : elle s'enfiche dans le lapin
à la place de la carte mère d'origine. Pynab (pilotes noyau + démon `nabd` Python)
tourne donc **dans le lapin**, tout comme notre binaire Go. On remplace le démon
Python (userspace), pas les pilotes noyau.

```
┌─────────────────────── LAPIN (Nabaztag:tag) ───────────────────────┐
│ ┌─ Carte Tag:Tag:Tag = Raspberry Pi Zero 2 WH (ARM64, 512 Mo) ─────┐  │
│ │ DietPi 64-bit                                                  │  │
│ │ • pilotes noyau Pynab : /dev/ear0, /dev/ear1, /sys/class/leds,  │  │
│ │   GPIO bouton, lecteur NFC, ALSA/WM8960 (micro + haut-parleur)│  │
│ │ • binaire Go `nabaztag-ai` (démon Python nabd arrêté) :      │  │
│ │   hardware + audio + client WebSocket                         │  │
│ └────────────────────────────────────────────────────────────────┘  │
│   oreilles / LEDs / bouton / micro+HP  ← connectique Tag:Tag:Tag      │
└──────────────────────────────┬─────────────────────────────────────┘
                               │ Wi-Fi LAN — WebSocket PCM (NABAZTAG_AI_WS_URL)
          ┌────────────────────┼──────────────────────────┐
          ▼                    ▼                          ▼
 ┌────────────────┐  ┌──────────────────┐       ┌───────────────────┐
 │ RPi 4 +        │  │ PC Umbrel OS     │       │ Tuxedo Sirius 16  │ (option,
 │ Whisplay HAT   │  │ (always-on)      │       │ quand allumé)     │  GPU
 │ relais voix :  │  │ LLM Ollama 3B    │       │ WSL2 + Ollama     │
 │ whisper + Piper│  │ fallback STT/TTS │       │ 7-14B + whisper   │
 └────────────────┘  └──────────────────┘       └───────────────────┘
          └────────────────────┬─────────────────────┘
                               ▼
                        ┌────────────┐
                        │    NAS     │  stockage : modèles, mémoire, logs, backups
                        └────────────┘
```

### Schéma Mermaid avec ressources (CPU/RAM estimées)

```mermaid
flowchart TB
    subgraph LAPIN["🐰 LAPIN — Nabaztag:tag"]
        direction TB
        subgraph ZERO["Carte Tag:Tag:Tag = Raspberry Pi Zero 2 WH<br/>CPU 4x Cortex-A53 @ 1 GHz · RAM 512 Mo"]
            DRV["Pilotes noyau Pynab (C, fournis)<br/>/dev/ear0 · /dev/ear1 · /sys/class/leds · NFC · GPIO"]
            APP["nabaztag-ai — Go statique CGO=0<br/>RAM ~15-20 Mo · CPU &lt; 5 % idle, pics au streaming audio"]
        end
        HW["Hardware lapin : oreilles · LEDs · bouton · micro + HP (WM8960)"]
        ZERO --> HW
    end

    subgraph RPI4["RPi 4 + HAT Whisplay — relais voix (always-on)"]
        R4["CPU 4x Cortex-A72 · RAM 4 Go<br/>whisper.cpp base + Piper + relais WS<br/>RAM ~300-500 Mo · CPU modéré pendant le STT"]
    end

    subgraph UMBREL["PC Umbrel OS — LLM always-on / secours"]
        UM["CPU x86 · RAM ~16 Go<br/>Ollama (Docker) modèle 3B Q4<br/>RAM ~2-3 Go · CPU faible hors inférence"]
    end

    subgraph TUX["Tuxedo Sirius 16 — option (quand allumé)"]
        TX["CPU x86 + GPU RTX · WSL2<br/>Ollama 7-14B Q4 + faster-whisper<br/>VRAM 4-8 Go · RAM 6-8 Go · GPU sollicité"]
    end

    subgraph NAS["NAS — stockage uniquement"]
        N["CPU/RAM négligeables<br/>poids modèles · mémoire conversation · logs · backups"]
    end

    LAPIN -->|"Wi-Fi LAN · WebSocket PCM 16 kHz"| RPI4
    RPI4 -->|"texte STT + tools"| UMBREL
    RPI4 -.->|"si allumé : LLM plus gros"| TX
    RPI4 --> NAS
    UMBREL --> NAS
```

| Machine | RAM utilisée (estimée) | CPU | Rôle |
|---|---|---|---|
| Pi Zero 2 WH (lapin) | ~100 Mo / 512 Mo (DietPi ~70 + Go ~20) | < 5 % idle, pics audio | hardware + audio + WS |
| RPi 4 + Whisplay | ~300–500 Mo / 4 Go | modéré (STT) | STT + TTS + relais |
| PC Umbrel | ~2–3 Go | faible hors inférence | LLM 3B always-on |
| Tuxedo Sirius 16 | 6–8 Go + VRAM 4–8 Go | GPU quand allumé | LLM 7–14B (boost) |
| NAS | négligeable | nul | stockage |

## 4. Périmètre fonctionnel (MoSCoW)

- **Must** : push-to-talk (bouton tête) → capture micro → STT → LLM local → TTS → haut-parleur ; LEDs par état ; oreilles pilotables par le LLM (function calling `move_ears`, `set_leds`) ; déploiement systemd ; robustesse (reconnexion WS, fallback relais).
- **Should** : barge-in (appui pendant la parole) ; lecture événements RFID (Ztamp) avec action associée ; mémoire de conversation persistée sur NAS ; logs/métriques.
- **Could** : mot-clé « Hi Whisplay » via KWS hardware du HAT (remplace le push-to-talk) ; micro far-field du HAT comme source audio ; personnalité/voix Piper custom ; routines NabBlockly-like.
- **Won't (v1)** : cloud (Gemini/OpenAI), multi-lapins simultanés, UI web de config embarquée.

## 5. Roadmap

| Phase | Objectif | Quick win visible |
|---|---|---|
| 0 | Valider le matériel du lapin | `hwcheck.sh` vert + self-test oreilles/LEDs/bouton/NFC/audio |
| 1 | Socle Go embarqué fiable | PR #1 mergée, service systemd actif, tests unitaires |
| 2 | Voix locale end-to-end | push-to-talk → le lapin répète/répond en local (RPi4) |
| 3 | Cerveau LLM local | conversation avec personnalité + function calling oreilles/LEDs |
| 4 | Robustesse & persistance | reconnexion auto, fallback Umbrel, mémoire sur NAS |
| 5 | NFC & polish | Ztamp déclenche une routine ; démo complète |

## 6. Tâches Pomodoro (1 ligne = 1 issue GitHub)

Légende : ⏱ = estimation en pomodoros (25 min). Dépendances entre parenthèses.

### Phase 0 — Validation matérielle
| ID | Issue (titre) | ⏱ | Dépend de |
|---|---|---|---|
| P0-0 | `os: flasher DietPi 64-bit sur la carte Tag:Tag:Tag + installer Pynab (nabd, pilotes ear/LED/RFID) from scratch` | 3 | — |
| P0-1 | `hwcheck: exécuter scripts/hwcheck.sh sur le lapin et corriger les [FAIL]` | 2 | P0-0 |
| P0-2 | `selftest: déployer le binaire et valider oreilles/LEDs/bouton via -selftest` | 1 | P0-1 |
| P0-3 | `nfc: valider la lecture d'un Ztamp (uid remonté) sur le lapin` | 1 | P0-1 |
| P0-4 | `audio: valider boucle arecord 16kHz → aplay sur WM8960` | 1 | P0-1 |

### Phase 1 — Socle Go embarqué
| ID | Issue (titre) | ⏱ | Dépend de |
|---|---|---|---|
| P1-1 | `chore: revue et merge de la PR #1 (socle Go)` | 1 | — |
| P1-2 | `test: tests unitaires internal/hardware en mode simulé` | 2 | P1-1 |
| P1-3 | `deploy: unit systemd nabaztag-ai sur le Pi (auto-start, restart)` | 2 | P1-1 |
| P1-4 | `make: cible make install-service (scp unit + enable)` | 1 | P1-3 |

### Phase 2 — Voix locale end-to-end (RPi4 + Whisplay)
| ID | Issue (titre) | ⏱ | Dépend de |
|---|---|---|---|
| P2-1 | `rpi4: installer whisper.cpp (base) + Piper + voix FR` | 2 | — |
| P2-2 | `relais: WS minimal sur RPi4 (PCM → STT → texte)` | 3 | P2-1 |
| P2-3 | `relais: branche TTS Piper → retour audio PCM` | 2 | P2-2 |
| P2-4 | `e2e: push-to-talk lapin → réponse vocale locale (sans LLM encore)` | 2 | P0-2, P2-3 |

### Phase 3 — LLM local + function calling
| ID | Issue (titre) | ⏱ | Dépend de |
|---|---|---|---|
| P3-1 | `umbrel: Ollama en Docker + modèle 3B + endpoint LAN` | 2 | — |
| P3-2 | `llm: intégrer le relais WS → Ollama (prompt système « lapin »)` | 2 | P2-2, P3-1 |
| P3-3 | `tools: function calling move_ears / set_leds exécutés côté lapin` | 3 | P2-4, P3-2 |
| P3-4 | `tuxedo: profil LLM GPU (WSL2 Ollama) sélectionnable par env` | 2 | P3-2 |

### Phase 4 — Robustesse & persistance
| ID | Issue (titre) | ⏱ | Dépend de |
|---|---|---|---|
| P4-1 | `robust: reconnexion WS auto + retry commit` | 2 | P2-4 |
| P4-2 | `robust: fallback relais RPi4 ↔ Umbrel (healthcheck)` | 2 | P3-1, P2-4 |
| P4-3 | `bargein: interruption aplay sur appui pendant la parole` | 2 | P2-4 |
| P4-4 | `memory: persistance conversation sur NAS (NFS) + restore au boot` | 2 | P3-2 |
| P4-5 | `observability: logs structurés + métriques (durées STT/LLM/TTS)` | 2 | P2-4 |

### Phase 5 — NFC & polish
| ID | Issue (titre) | ⏱ | Dépend de |
|---|---|---|---|
| P5-1 | `rfid: rfid_event → action Ztamp (ex. lancer routine « bonjour »)` | 2 | P0-3, P3-2 |
| P5-2 | `wake: mot-clé « Hi Whisplay » via KWS du HAT (remplace push-to-talk)` | 3 | P2-1 |
| P5-3 | `demo: scénario démo complet (push-to-talk → LLM → oreilles/LEDs/voix)` | 2 | P3-3, P5-1 |

## 6bis. Protocole lapin ↔ relais : décision

- **v1 retenu : WebSocket JSON maison** (pur Go, `gorilla/websocket`, déjà codé/testé dans `internal/ai`). LAN uniquement, token partagé en env.
- **v2 : support gRPC en transport alternatif** (protobuf + streaming bidir, pur Go) — rendu possible par l'interface `ai.Client` qui isole le transport. À ajouter quand on voudra un contrat typé / multi-clients.
- **Alternative évaluée et écartée pour la v1 : Kyber (équipe VLC/VideoLAN)** — SDK de contrôle temps réel de machines : QUIC/HTTP3/WebTransport, ~8 ms E2E, chiffré E2E par défaut, AGPL v3, cœur en Rust + VLC/FFmpeg (bindings natifs/CGO). Option phase 4+ si contrôle hors LAN, mais incompatible avec binaire Go statique CGO=0 sur 512 Mo et impose la licence AGPL.
- QUIC seul : inutile sur LAN. ML-KEM (Kyber NIST) : couche PQ optionnelle au-dessus du WS, pas un transport.

## 7. Définition de « fait » (DoD)

- Code : `go vet` + build ARM64 OK, tests unitaires OK en mode simulé.
- Matériel : test réel sur le lapin (pas seulement simulé) pour toute tâche hardware.
- Déploiement : `make deploy` + service actif, vérifié via `systemctl status`.
- Doc : README de `apps/nabaztag-ai` à jour si comportement change.

## 8. Risques principaux

| Risque | Impact | Mitigation |
|---|---|---|
| Latence STT/LLM trop élevée sur RPi4 | expérience dégradée | modèles tiny/base, relais GPU Tuxedo quand dispo |
| 512 Mo RAM saturés (fuites goroutines) | OOM kill sur le lapin | benchmarks mémoire, `context.Context` partout, monitoring |
| Panne d'un nœud always-on | lapin muet | fallback Umbrel ↔ RPi4 (P4-2) |
| NFC du Tag:Tag:Tag non fonctionnel | perte des scénarios Ztamp | validation précoce P0-3 |
