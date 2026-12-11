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
| P0-5 | `karotz: installer OpenKarotz + exécuter scripts/karotz-check.sh <IP>` | 2 | — |
| P0-6 | `karotz: test TTS lapin-à-lapin via curl vers API Karotz` | 1 | P0-5 |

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

## 7bis. Backlog 100 idées IA — classées du plus simple au plus complexe

Légende facilité : ★ = TTS/LED/oreilles seules · ★★ = LLM local simple · ★★★ = mémoire/contexte/NFC · ★★★★ = domotique ou multi-nœuds · ★★★★★ = vision/sécurité/réseau.
Légende âge : P = 3-6 ans · E = 7-12 ans · A = 13-17 ans · AD = 18-64 ans · S = 65+ · T = tous.

| Rang | Idée | Facilité | Âge | Phase |
|---|---|---|---|---|
| 1 | Blagues du jour | ★ | T | P2 |
| 2 | Compte à rebours respiration | ★ | T | P2 |
| 3 | Bonne nuit, LEDs en fondu | ★ | P/E | P2 |
| 4 | Minuteur de cuisson vocal | ★ | AD/T | P2 |
| 5 | Quizz du soir (banque fixe) | ★ | E | P2 |
| 6 | Comptines avec oreilles animées | ★ | P | P2 |
| 7 | Poésie sur demande | ★★ | T | P3 |
| 8 | « Je pense à un animal » | ★★ | E | P3 |
| 9 | Devinettes à indices progressifs | ★★ | E | P3 |
| 10 | Félicitations + chorégraphie LED | ★ | T | P2 |
| 11 | Réveil météo en voix douce | ★★ | T | P3 |
| 12 | Horoscope / rituel du matin | ★★ | AD | P3 |
| 13 | Résumé des actus en 2 min | ★★ | AD | P3 |
| 14 | Rappel des tâches du jour | ★★ | AD | P3 |
| 15 | Rappel médicaments | ★★ | S | P3 |
| 16 | Météo + conseil habillement | ★★ | T | P3 |
| 17 | Info trafic pour le trajet | ★★ | AD | P3 |
| 18 | Dictée de SMS avant envoi | ★★ | AD | P3 |
| 19 | Message vocal famille | ★★ | T | P3 |
| 20 | Traduction temps réel | ★★ | AD | P3 |
| 21 | Lecture d'emails sélectionnés | ★★ | AD | P3 |
| 22 | Rappel d'anniversaire | ★★ | T | P3 |
| 23 | Célébration vocale (victoire…) | ★★ | T | P3 |
| 24 | Fables morales du soir | ★★ | P/E | P3 |
| 25 | Tables de multiplication en jeu | ★★ | E | P3 |
| 26 | Karaoké guidé (paroles orales) | ★★ | T | P3 |
| 27 | Coach respiration guidée (LED pulsées) | ★★ | T | P3 |
| 28 | Méditation 3 min | ★★ | AD | P3 |
| 29 | Rappel hydratation | ★ | T | P2 |
| 30 | Étirements guidés du matin | ★★ | AD | P3 |
| 31 | Rappel pause écran | ★ | AD | P2 |
| 32 | Bruit blanc pour dormir | ★ | T | P2 |
| 33 | « 3 bonnes choses du jour » | ★★ | AD | P3 |
| 34 | Rappel RDV médicaux | ★★ | S | P3 |
| 35 | Pomodoro vocal | ★ | AD | P2 |
| 36 | Minuteur de réunion | ★ | AD | P2 |
| 37 | Traduction de mails pro | ★★ | AD | P3 |
| 38 | Rappel de verrouiller la porte | ★★ | AD | P3 |
| 39 | Checklist vacances dictée | ★★ | AD | P3 |
| 40 | Vérité ou défi en famille | ★★ | E/A | P3 |
| 41 | Quiz culture générale | ★★ | AD/T | P3 |
| 42 | Messages laissés par les colocataires | ★★ | A/AD | P3 |
| 43 | Easter eggs (phrases secrètes) | ★★ | T | P3 |
| 44 | Commentaire météo « dramatique » | ★★ | T | P3 |
| 45 | Mode nuit : le lapin se tait | ★ | T | P2 |
| 46 | Démo publique « demande-moi tout » | ★ | T | P2 |
| 47 | Tag posé = temps de jeu débloqué | ★★★ | E | P5 |
| 48 | Lecture de livre avec Ztamp | ★★★ | P/E | P5 |
| 49 | Devoirs expliqués pas à pas | ★★★ | E | P3 |
| 50 | Histoire dont on choisit la suite | ★★★ | E | P3 |
| 51 | Mini-leçons de langue (5 min) | ★★★ | T | P3 |
| 52 | Histoire générée avec le lapin en perso | ★★★ | T | P3 |
| 53 | Comptine personnalisée (prénom) | ★★★ | P | P3 |
| 54 | Doublage de texte « avec émotion » | ★★ | T | P3 |
| 55 | Devine la chanson | ★★★ | T | P3 |
| 56 | Jeu de rôle : le lapin est un personnage | ★★★ | T | P3 |
| 57 | Vote familial vocal | ★★★ | T | P3 |
| 58 | Veille techno : résumé d'article | ★★★ | AD | P3 |
| 59 | Brainstorming : le lapin challenge tes idées | ★★★ | AD | P3 |
| 60 | Préparation d'entretien (Q/R) | ★★★ | AD | P3 |
| 61 | Briefing réunion (résumé notes vocales) | ★★★ | AD | P3 |
| 62 | Résumé de visioconférence | ★★★ | AD | P3 |
| 63 | Résumé de journée dicté le soir | ★★★ | AD | P4 |
| 64 | Journal intime vocal | ★★★ | A/AD | P4 |
| 65 | Suivi d'humeur + log NAS | ★★★ | AD | P4 |
| 66 | Scénarios NFC « mode cinéma » | ★★★ | AD | P5 |
| 67 | Vérification « tag absent le soir » | ★★★ | AD | P5 |
| 68 | Historique des présences (tags) | ★★★ | AD | P5 |
| 69 | Accueil des invités via Ztamp | ★★★ | T | P5 |
| 70 | Le lapin apprend prénom/habitudes | ★★★ | T | P4 |
| 71 | Mode « ado » (ton sarcastique) | ★★★ | A | P4 |
| 72 | Bonne année + rétrospective | ★★★ | T | P4 |
| 73 | Présence simulée quand absent | ★★★ | AD | P4 |
| 74 | Interprète bilingue pendant un repas | ★★★ | AD | P3 |
| 75 | Cadeau surprise annoncé par le lapin | ★★★ | T | P4 |
| 76 | « Radio interne » des messages laissés | ★★★ | T | P4 |
| 77 | Conte du soir selon la journée de l'enfant | ★★★ | P/E | P4 |
| 78 | Escape game maison (tags = indices) | ★★★★ | E/A | P5 |
| 79 | Contrôle vocal lumières/prises (Zigbee) | ★★★★ | AD | P4 |
| 80 | Thermostat vocal | ★★★★ | AD | P4 |
| 81 | Détection fuite d'eau → alerte | ★★★★ | AD | P4 |
| 82 | Aspirateur robot vocal | ★★★★ | AD | P4 |
| 83 | Rideaux selon ensoleillement | ★★★★ | AD | P4 |
| 84 | Arrosage/plante connecté | ★★★★ | AD | P4 |
| 85 | Résumé conso énergie hebdo | ★★★★ | AD | P4 |
| 86 | Appel lapin-à-lapin (tag ↔ Karotz) | ★★★★ | T | P4 |
| 87 | Mot de passe vocal (phrases enregistrées) | ★★★★ | AD | P5 |
| 88 | Personnalité qui évolue (humour réglable) | ★★★★ | T | P4 |
| 89 | Le lapin raconte sa « vie » (logs en anecdotes) | ★★★★ | T | P4 |
| 90 | Rivalité ludique lapin ↔ lapin | ★★★★ | T | P5 |
| 91 | Portail/garage vocal sécurisé | ★★★★★ | AD | P5 |
| 92 | Gardien : détection bruits anormaux la nuit | ★★★★★ | S/AD | P4 |
| 93 | Appel d'urgence par appui long | ★★★★★ | S | P5 |
| 94 | Alerte intrusion via capteur | ★★★★★ | AD | P4 |
| 95 | Alerte si le lapin ne répond plus (personne âgée) | ★★★★★ | S | P4 |
| 96 | Médiateur de dispute familiale | ★★★★★ | T | P4 |
| 97 | Karotz voit et décrit la scène (vision LLM) | ★★★★★ | T | P5 |
| 98 | Skills/plugin communautaires | ★★★★★ | AD | P5 |
| 99 | Multi-utilisateurs (reconnaissance de voix) | ★★★★★ | T | P5 |
| 100 | Cluster multi-lapins piloté par un seul relais | ★★★★★ | AD | P5 |

## 8. Risques principaux

| Risque | Impact | Mitigation |
|---|---|---|
| Latence STT/LLM trop élevée sur RPi4 | expérience dégradée | modèles tiny/base, relais GPU Tuxedo quand dispo |
| 512 Mo RAM saturés (fuites goroutines) | OOM kill sur le lapin | benchmarks mémoire, `context.Context` partout, monitoring |
| Panne d'un nœud always-on | lapin muet | fallback Umbrel ↔ RPi4 (P4-2) |
| NFC du Tag:Tag:Tag non fonctionnel | perte des scénarios Ztamp | validation précoce P0-3 |
