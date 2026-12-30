# Design : Intégration Professionnelle de l'AV1 dans Reforge

Statut : **Implémenté**. Ce document garde la trace de la conception ; le code et le [CHANGELOG](CHANGELOG.md) font foi en cas de différence.  
Base de code analysée : commit `ef0d41c` (inclut `runs` / `run_files`, `GPUSlots`, fallback CPU persistant par run, déduplication et protection `already_hevc`).

---

## 1. Objectifs

Ajouter le support du codec **AV1** dans Reforge avec un niveau de qualité « cinéma / archivage » afin de **maximiser le gain d'espace disque à qualité visuelle identique**, tout en préservant la simplicité et la robustesse actuelles de l'outil :

1. **Qualité cinéma sans compromis** : pipeline **10-bit (`yuv420p10le`)**, réglages psycho-visuels `SVT-AV1` (`tune=0`, matrices de quantification `QM`, synthèse de grain optionnelle `film-grain`).
2. **Adaptation 2D à la résolution** : faire varier **à la fois le `-crf` et le `-preset` de vitesse** selon la résolution (`SD`, `720p`, `1080p`, `4K`) pour éviter les temps d'encodage démesurés en 4K sans sacrifier l'efficacité.
3. **Intégration propre dans l'architecture post-`ef0d41c`** : respect des `GPUSlots`, du `FallbackManager` par famille de codec, de l'historique `runs` / `run_files` et des compteurs SQLite (`GetStats`, `runs_browser`, `dashboard`).
4. **Zéro dégradation accidentelle** : ne jamais ré-encoder de l'AV1 vers du HEVC, et protéger par défaut les flux **Dolby Vision** dont la couche dynamique (RPU) serait détruite par un ré-encodage standard.

---

## 2. Contexte matériel mesuré sur la machine de référence

| Composant | Détail détecté | Support AV1 |
| :--- | :--- | :--- |
| **CPU** | Intel Core **i7-12700** (12 cœurs / 20 threads, Alder Lake) | **Oui (`libsvtav1` AVX2)** — ~33–55 fps en 1080p 10-bit `preset 6`, ~26–35 fps en `preset 4` |
| **GPU** | NVIDIA **GeForce RTX 3060 Ti** (8 Go, Ampere, pilote `616.92`) | Décodage matériel AV1 **Oui** / Encodage `av1_nvenc` **Non** (requiert RTX 4000/5000) |
| **iGPU** | Intel UHD 770 (12e gén) | Décodage matériel AV1 **Oui** / Encodage `av1_qsv` **Non** (requiert Intel Arc ou Core Ultra) |
| **FFmpeg** | **FFmpeg 9.0** (`gyan.dev full_build`) | Embarque **`SVT-AV1 v4.2.0`**, `av1_nvenc`, `av1_qsv`, `av1_amf` et `libvmaf` |

> **Constat clé :** Sur ce setup (comme pour tout archivage exigeant), **`libsvtav1`** est l'encodeur roi. C'est le seul encodeur AV1 supportant la synthèse de grain (`film-grain`) et offrant 15 à 25 % de gain supplémentaire à iso-qualité face aux encodeurs matériels GPU.

---

## 3. Architecture des Encodeurs (`internal/encoder/`)

### 3.1 Évolution de l'interface `Encoder`
Dans `internal/encoder/encoder.go`, enrichir l'interface pour éviter les comparaisons en dur `encoderName == "libx265"` actuellement dispersées dans `app.go` et `converter.go` :

```go
// CodecFamily identifie la famille du flux vidéo produit.
type CodecFamily string

const (
    CodecHEVC CodecFamily = "hevc"
    CodecAV1  CodecFamily = "av1"
)

type Encoder interface {
    Name() string
    Codec() CodecFamily                        // CodecHEVC ou CodecAV1
    IsCPU() bool                               // true pour libx265 et libsvtav1
    QualityArgs(cfg QualityRequest) []string   // remplace (preset string, width int) ou l'étend
    DeviceArgs(gpuIndex int) []string
    IsAvailable(ffmpegPath string) bool
    ParseError(stderr string) (isGPUError bool, msg string)
}
```

### 3.2 Nouveaux encodeurs à enregistrer (Décision validée : support complet)
1. **`libsvtav1` (CPU — Qualité maximale)** :
   - Contrairement à `libx265` (toujours supposé présent), `IsAvailable(ffmpegPath)` **doit exécuter `trialEncode`** car certaines builds FFmpeg Linux/NAS minimalistes n'incluent pas `libsvtav1`.
   - `IsCPU() == true`, `Codec() == CodecAV1`.
2. **Encodeurs GPU AV1 (inclus d'emblée pour portabilité RTX 4000+ / Intel Arc / AMD RDNA3)** :
   - `av1_nvenc` : NVIDIA Ada/Blackwell (`-cq`, `-preset p4..p7`, `-pix_fmt p010le`, multi-GPU `-gpu N`, détection d'erreurs driver/SDK).
   - `av1_qsv` : Intel Arc / Core Ultra (`-global_quality`, `-preset`, `-pix_fmt p010le`).
   - `av1_amf` : AMD RX 7000+ (`-rc cqp -qp_i/-qp_p`, `-quality`, `-pix_fmt p010le`).
3. **Modes de sélection (`video_encoder` / `--encoder` / Wizard TUI)** :
   - `"auto"` : meilleur encodeur **HEVC** disponible (`hevc_nvenc` > `hevc_amf` > `hevc_qsv` > `libx265`).
   - `"auto_av1"` : meilleur encodeur **AV1** disponible (`av1_nvenc` > `av1_amf` > `av1_qsv` > `libsvtav1` — sur la machine actuelle RTX 3060 Ti + i7-12700, basculera automatiquement et sans friction sur `libsvtav1` !).
   - Sélection explicite : `"libsvtav1"`, `"av1_nvenc"`, `"av1_qsv"`, `"av1_amf"`, `"hevc_nvenc"`, `"hevc_amf"`, `"hevc_qsv"`, `"libx265"`.
   - **Choix interactif dans le TUI** : lorsque `--encoder` n'est pas imposé en CLI, le wizard de configuration proposera le format cible (**HEVC** vs **AV1**).

---

## 4. Calibrage Qualité Cinéma & Matrice 2D (`SVT-AV1`)

### 4.1 Matrice 2D `(Profil × Résolution) → (CRF, Preset SVT-AV1)`
En `SVT-AV1`, le coût CPU quadruple en passant de 1080p à 4K alors que les outils de partitionnement lent (`preset 4`) n'apportent que ~3 % de gain en 4K. Faire varier **à la fois le `CRF` et le `-preset`** par palier de largeur (`width`) offre le meilleur compromis :

| `quality_preset` | SD (`≤1024px`) | 720p (`≤1280px`) | 1080p (`≤1920px`) | 4K (`>1920px`) | Objectif visuel |
| :--- | :---: | :---: | :---: | :---: | :--- |
| **`high_quality`** | `CRF 20` · `p4` | `CRF 22` · `p4` | `CRF 24` · `p5` | `CRF 26` · `p6` | **Transparence cinéma** (indiscernable de la source) |
| **`balanced`** | `CRF 24` · `p5` | `CRF 26` · `p6` | `CRF 28` · `p6` | `CRF 30` · `p7` | Très haute qualité, réduction de 35–55 % |
| **`space_saver`** | `CRF 28` · `p6` | `CRF 30` · `p7` | `CRF 32` · `p8` | `CRF 35` · `p8` | Gain d'espace maximal et vitesse élevée |

### 4.2 Pipeline 10-bit & Paramètres Psycho-visuels (`-svtav1-params`)
Vérifiés fonctionnels sur `FFmpeg 9.0` + `SVT-AV1 v4.2.0` :
- **10-bit systématique** : `-pix_fmt yuv420p10le` (évite le *color banding* dans les scènes sombres même sur source 8-bit et améliore la compression de 5 à 8 %).
- **Paramètres psycho-visuels SVT-AV1** :
  ```
  -svtav1-params tune=0:enable-qm=1:qm-min=0[:film-grain=N]
  ```
  - `tune=0` (*VQ / Visual Quality*) : optimise la netteté perçue et les textures fines plutôt que le PSNR lissé.
  - `enable-qm=1:qm-min=0` : active les matrices de quantification spatiales qui protègent les hautes fréquences et les dégradés doux.
  - `film-grain=N` (optionnel via nouveau champ `av1_film_grain` dans `reforge.json`, `0` par défaut, typiquement `6` à `10` pour les films grainés) : active la synthèse de grain AV1 sans gonfler le débit vidéo.
  - **Règle importante `SVT-AV1 v4.2` (mesurée au test)** : lorsque `film-grain > 0`, `SVT-AV1` émet un avertissement de surcoût CPU si `-preset > 6`. L'encodeur plafonnera donc automatiquement le `-preset` à **`6` maximum** dès que `film_grain > 0` (ex. `preset 7` ou `8` → `6`).
  - *(Note HDR)* : ne jamais activer `film-grain-denoise=1` sur des sources HDR/10-bit critiques si l'on veut éviter tout lissage excessif ; par défaut `SVT-AV1 v4.2` pose déjà `denoising=0` quand `film-grain` est utilisé (confirmé au test).

### 4.3 Mise à niveau 10-bit & Psycho-visuelle des encodeurs HEVC existants (Décision validée)
Afin que le mode rapide **HEVC** (notamment sur la RTX 3060 Ti pour la 4K) bénéficie lui aussi d'une qualité cinéma optimale :
- **`hevc_nvenc` (et `av1_nvenc`)** :
  - Passage en **10-bit** : `-pix_fmt p010le`
  - Pile Haute Qualité NVIDIA : `-tune hq -rc vbr -spatial-aq 1 -temporal-aq 1 -rc-lookahead 32 -b_ref_mode middle` *(vérifiée fonctionnelle sur RTX 3060 Ti + FFmpeg 9.0 ; si un très vieux GPU Pascal GTX 1050 ne supporte pas `b_ref_mode middle`, repli propre sans B-ref détecté par `trialEncode`)*.
- **`libx265`** :
  - Passage en **10-bit** : `-pix_fmt yuv420p10le`
  - Protection des scènes sombres : `-x265-params aq-mode=3`
- **`hevc_qsv` / `hevc_amf`** : `-pix_fmt p010le` lorsque supporté par le matériel.

### 4.4 Branchement des `custom_quality_*` existants
Les champs `custom_quality_sd`, `custom_quality_720p`, `custom_quality_1080p` et `custom_quality_4k` existent déjà dans `types.Config` (`internal/types/types.go`) et dans `docs/QUALITY_SETTINGS.md`, mais ne sont pas encore lus lors de la construction des arguments.
- **Correction prévue** : si le champ correspondant à la résolution du `Job` est `> 0`, il remplace la valeur CRF/CQ/QP de la table tout en conservant le `-preset` associé au `quality_preset`.

---

## 5. Impacts sur le Pipeline, le Fallback et le Parallélisme (post-`ef0d41c`)

### 5.1 `internal/converter/converter.go`
Le commit `ef0d41c` a introduit la réservation `GPUSlots` et le `FallbackManager.CPUOnly()` persistant. Trois ajustements sont indispensables :
1. **Détection CPU générique** :
   - Remplacer `encoderName == "libx265"` par `c.SelectedEncoder.IsCPU()`.
   - Quand `c.SelectedEncoder.IsCPU()` est vrai (ex. `libsvtav1`), **ne pas appeler `c.GPUSlots.Acquire(...)`** et ne pas appeler `FallbackManager.HandleGPUError(...)`.
2. **Cohérence de codec lors d'un fallback GPU → CPU** :
   - Si l'utilisateur utilise un encodeur GPU HEVC (`hevc_nvenc`) et subit une erreur GPU → repli sur **`libx265`**.
   - Si l'utilisateur utilise un encodeur GPU AV1 (`av1_nvenc`) et subit une erreur GPU → repli sur **`libsvtav1`** (s'il est disponible), afin qu'un run AV1 produise exclusivement de l'AV1.

### 5.2 `internal/app/app.go`
1. **Benchmark au démarrage (`runBenchmarks`)** :
   - Remplacer `if a.config.VideoEncoder == "libx265"` (ligne 671) par `if a.selectedEncoder.IsCPU()`. On évite ainsi de lancer un sweep GPU de 2 minutes quand `libsvtav1` est sélectionné.
2. **Parallélisme par défaut pour `libsvtav1`** :
   - `SVT-AV1` exploite nativement les 20 threads d'un `i7-12700` (`Level of Parallelism: 5`). Le défaut `MaxParallelJobs = 1` est idéal (éventuellement `2` si l'utilisateur le choisit dans le TUI pour masquer les fins de GOP, mais `1` évite la saturation RAM en 4K 10-bit où un seul flux `SVT-AV1` consomme ~2,5 à 4 Go de RAM).
3. **Vérification de disponibilité (`selectEncoder`)** :
   - Tester `candidate.IsAvailable(ffmpegExe)` aussi pour `libsvtav1` afin d'afficher un message clair si le binaire FFmpeg de l'utilisateur a été compilé sans `--enable-libsvtav1`.

### 5.3 Parcours du Wizard TUI (`internal/tui/setup*.go`)
Ordre exact des étapes dans le wizard interactif (chaque étape est sautée automatiquement si son flag CLI correspondant est fourni ou en mode `--non-interactive`) :

1. **`stepFolder` + `stepConfirm`** : Sélection des dossiers / aperçu du volume (si aucun chemin n'est passé en CLI).
2. **`stepCodec` *(Nouveau — sauté si `--encoder` est fourni en CLI)*** :
   - Choix rapide au clavier (`↑/↓` ou `1`/`2` + `Entrée`) pré-positionné sur la famille de l'encodeur configuré dans `reforge.json` :
     - **`HEVC / H.265`** *(rapide GPU — utilise l'encodeur HEVC configuré ou `"auto"`)*
     - **`AV1`** *(compression maximale — utilise `"auto_av1"` → GPU AV1 si dispo, sinon `libsvtav1` CPU)*
   - *Interaction importante avec le parallélisme :* si l'utilisateur bascule de HEVC (`hevc_nvenc`, 3 jobs recommandés) vers AV1 (`libsvtav1` CPU), `DefaultParallel` est immédiatement recalculé à **`1`** avant d'arriver à `stepParallelJobs`.
3. **`stepQualityPreset` *(Nouveau — sauté si `--preset` / `--auto-crf` est fourni en CLI)*** :
   - Choix du mode de pilotage qualité (pré-positionné sur `quality_preset` de `reforge.json`) :
     - **`[1] Auto-VMAF 95`** — *Qualité identique garantie* (calibrage automatique du CRF optimal film par film via VMAF, style `ab-av1`)
     - **`[2] High Quality`** — Presets fixes orientés transparence / archivage
     - **`[3] Balanced`** — Équilibre taille / qualité *(défaut historique)*
     - **`[4] Space Saver`** — Compression maximale à CRF fixe
4. **`stepFilmGrain` *(Nouveau — affiché uniquement si l'encodeur résolu est `libsvtav1` et que `--film-grain` n'est pas fourni en CLI)*** :
   - Choix en 1 touche (`↑/↓` ou `0`/`1`/`2` + `Entrée`), pré-positionné sur `av1_film_grain` de `reforge.json` (`0` par défaut) :
     - **`[0] Aucun (0)`** — Vidéos personnelles, dessins animés / CGI, captures d'écran *(défaut sûr)*
     - **`[1] Léger (6)`** — Films modernes / streaming *(recommandé cinéma : évite le banding et l'effet plastique)*
     - **`[2] Prononcé (10)`** — Films argentiques 35mm / grain cinéma marqué
5. **`stepBypass`** : *« Force re-conversion of already-processed files? »* `[y/N]`
6. **`stepForceHevc`** :
   - En cible HEVC : *« Re-compress files that are already HEVC/H.265? »* `[y/N]`
   - En cible AV1 : *« Convert files that are already HEVC/H.265 to AV1? »* `[y/N]` *(libellé adapté dynamiquement !)*
7. **`stepParallelJobs`** : Nombre de conversions parallèles (`1–8`, avec recommandation adaptée à l'encodeur retenu).
8. **`stepOutputDrive` + `stepDriveSpaceWarn`** : Choix du disque de sortie et alerte d'espace libre.

---

## 6. Détection des Flux, Protection Dolby Vision & Base SQLite

### 6.1 Enrichissement de `ffmpeg.GetMediaInfo` (`internal/ffmpeg/ffmpeg.go`)
Sans aucun appel `ffprobe` supplémentaire (le JSON `-show_streams` contient déjà l'information) :
- Ajouter `IsAV1(format, codecID string) bool` : reconnaît `codec_name == "av1"` et `codec_tag_string == "av01"`.
- Détecter **Dolby Vision** dans `VideoInfo` (`HasDolbyVision bool`) :
  - Soit via `codec_tag_string` (`dvhe`, `dvh1`, `dav1`),
  - Soit via la présence d'une entrée `side_data_list` dans le flux vidéo avec `side_data_type` contenant `"DOVI"` (`DOVI configuration record`).

### 6.2 Matrice de décision dans `discovery.Produce` (`internal/discovery/discovery.go`)

| Codec du fichier source | Cible = **HEVC** | Cible = **AV1** | Note SQLite enregistrée si sauté |
| :--- | :--- | :--- | :--- |
| **H.264 / MPEG-2 / VC-1 / VP9…** | ✅ Convertir | ✅ Convertir | — |
| **HEVC (H.265)** | ⏭️ Sauter (sauf réponse `Oui` TUI / `--force-hevc`) | ⏭️ Sauter par défaut, **poser la question dans le TUI** (*« Re-compresser les fichiers déjà en HEVC vers AV1 ? »* / `--force-hevc`) | `already_hevc` |
| **AV1** | ⏭️ **Toujours sauter** *(anti-régression)* | ⏭️ Sauter (sauf `--force-av1` / question dédiée) | `already_av1` |
| **Dolby Vision** (HEVC/AV1 DV) | ⏭️ Sauter par défaut *(protège le RPU)* | ⏭️ Sauter par défaut *(protège le RPU)* | `dolby_vision` |

> **Subtilité importante sur le cache SQLite (`conversions.db`) :**  
> Dans `discovery.go` (ligne 220), un fichier précédemment scanné en mode HEVC porte `note = 'already_hevc'`. Si l'utilisateur lance plus tard Reforge en mode **AV1** dans le but de compresser ses fichiers HEVC en AV1, la condition `alreadyHEVCSkip` doit tenir compte du codec cible (ou du flag choisi) pour ne pas bloquer la conversion HEVC → AV1 !

### 6.3 Mise à jour obligatoire des requêtes SQLite, du Runs Browser et du Dashboard
Dans le code actuel (`internal/database/queries.go` ligne 41) :
```go
st.SuccessCount = st.TotalFiles - st.ErrorCount - st.NotBeneficial - st.AlreadyHEVC
```
Si l'on ajoute `note = 'already_av1'` ou `note = 'dolby_vision'` sans adapter les requêtes, ces fichiers sautés seraient comptés à tort comme des conversions réussies (`SuccessCount`) !

Fichiers à synchroniser proprement :
- `internal/database/queries.go` (`GetStats`, `GetSpaceSaved`, `GetFormatBreakdown`) : exclure toutes les notes de type « skip pré-scan » (`already_hevc`, `already_av1`, `dolby_vision`) du `SuccessCount`.
- `internal/database/runs.go` & `store.go` : agréger les fichiers sautés pré-scan (`already_hevc`, `already_av1`, `dolby_vision`).
- `internal/app/runs_browser.go` (ligne 943) : afficher le marqueur `=` pour `already_av1` et `dolby_vision` exactement comme pour `already_hevc`.
- `internal/dashboard/template.go` (lignes 237 & 368) : badges `"Already AV1"` et `"Dolby Vision (Skipped)"` dans le tableau et le graphique de répartition.

---

## 7. Moteur de Qualité Objective : VMAF / SSIM (Niveau 1 & Niveau 2)

Nouveau package dédié : `internal/quality/` (compatible avec tous les encodeurs HEVC et AV1, testable avec de faux binaires `ffmpeg`).

### 7.1 Détection de métrique & Échantillonnage (« Smart Sampling »)
1. **Détection automatique au démarrage (`ProbeCapabilities`)** :
   - Teste la présence du filtre `libvmaf` dans FFmpeg (`FFmpeg 9.0` de référence l'inclut nativement).
   - **Métrique primaire :** `libvmaf` (échelle `0–100`, sélection automatique du modèle `vmaf_v0.6.1` jusqu'en 1080p et `vmaf_4k_v0.6.1` au-delà de `width > 1920`).
   - **Métrique de secours :** `ssim` (`0–1`, 16× temps réel) si l'exécutable FFmpeg d'une machine cible (ex. build minimale Linux) ne contient pas `libvmaf`.
2. **Découpage intelligent des extraits (hors génériques)** :
   - Vidéo courte (`≤ 90 s`) : mesure en un seul bloc avec `n_subsample=3`.
   - Film / vidéo longue (`> 90 s`) : exclusion des **8 % initiaux** (logos / intro) et des **10 % finaux** (générique noir qui gonflerait artificiellement le score à ~99,9).
   - Synchronisation image-exacte inter-GOP vérifiée sur `FFmpeg 9.0` :
     ```
     ffmpeg -hide_banner [-export_side_data film_grain] \
       -ss <T> -t <D> -i <encoded> \
       -ss <T> -t <D> -i <source> \
       -lavfi "[0:v]setpts=PTS-STARTPTS[d];[1:v]setpts=PTS-STARTPTS[r];[d][r]libvmaf=n_threads=<N>:n_subsample=3:ts_sync_mode=nearest" \
       -f null -
     ```
   - `ts_sync_mode=nearest` (FFmpeg ≥ 5.0) compare chaque image à l'image source la plus proche dans le temps. Sans cette option, l'arrondi à la milliseconde du MKV décale une image sur trois et fausse le score.
   - L'option `-export_side_data film_grain` évite que le grain synthétique AV1 ne soit compté à tort comme du bruit d'erreur pixel-par-pixel.
   - Intégration complète avec `registerSuspend` (Pause TUI) et `ctx` (Stop immédiat).

### 7.2 Niveau 2 — « Auto-CRF » par Recherche Pré-Encodage (style `ab-av1`)
Permet de trouver automatiquement, **pour chaque film**, la compression maximale qui respecte la cible de transparence visuelle (ex. `target_vmaf = 95.0`) :

1. **Échantillons de calibrage** : **3 extraits de 8 secondes** répartis à `20 %`, `50 %` et `75 %` du film (24 s au total par itération).
2. **Recherche bornée (max 4 itérations)** : le premier essai utilise la valeur du preset `balanced`, les suivants visent la cible par interpolation linéaire. La recherche s'arrête si une valeur plus basse n'améliore plus la qualité.
   - Plages de recherche par famille d'encodeur :
     - `libsvtav1` : CRF `[16 .. 38]`
     - `libx265` : CRF `[16 .. 34]`
     - `hevc_nvenc` / `av1_nvenc` : CQ `[18 .. 36]`
     - `hevc_qsv` / `av1_qsv` : ICQ `[16 .. 35]`
     - `hevc_amf` : QP `[15 .. 33]` ; `av1_amf` : QP `[5 .. 36]` (échelle 0–63, envoyée ×4)
   - À chaque essai `q`, encode les 3 mini-extraits en mémoire/temp et mesure leur VMAF moyen ainsi que leur taille cumulée :
     - Si `VMAF ∈ [target - 0.5, target + 1.0]` → arrêt anticipé, `q` est optimal.
     - Si `VMAF > target + 1.0` → on peut compresser davantage (`low = q + 1`).
     - Si `VMAF < target - 0.5` → qualité insuffisante (`high = q - 1`).
   - Retient le CRF/CQ valide le plus élevé respectant à la fois `VMAF_moyen ≥ target - 0.5` et `VMAF_min_extrait ≥ target - 3.0` (protège les scènes sombres difficiles).
3. **Abandon ultra-rapide sur source déjà optimale (*Early Not-Beneficial Abort*)** :
   - Si, au CRF retenu pour atteindre la cible VMAF, la somme des tailles des 3 extraits dépasse déjà de > 5 % la taille des 3 extraits sources, Reforge peut **rejeter immédiatement le fichier (`not_beneficial`) en moins de 45 secondes** au lieu de perdre 1 heure à encoder tout le film pour rien !

### 7.3 Niveau 1 — Vérification Post-Encodage, Garde-fou & Traçabilité
S'exécute une fois le fichier complet encodé (et **uniquement si `newSize < OriginalSize`**) :

1. **Mesure sur 6 extraits de 15 secondes** (`12 %`, `26 %`, `40 %`, `54 %`, `68 %`, `82 %` — coût ~15–25 s en 1080p) :
   - Produit `QualityScore` (VMAF moyen) et `QualityMin` (pire extrait).
2. **Garde-fou qualité (`min_vmaf`, défaut `92.0`)** :
   - Si `QualityScore < min_vmaf` :
     - En mode preset classique (`balanced` / `space_saver`), possibilité d'un **unique ré-essai automatique** à `CRF - 4` ; si toujours sous le seuil (ou sans retry), le fichier temporaire est supprimé et enregistré avec `note = 'low_quality'` afin de **ne jamais conserver un film dégradé**.
3. **Persistance SQLite (`migrateSchema` rétrocompatible) & Affichage** :
   - Nouvelles colonnes `NULL`-safe dans `conversions` et `run_files` :
     - `vmaf_score REAL` (moyenne sur les extraits)
     - `vmaf_min REAL` (pire extrait)
     - `quality_metric TEXT` (`"vmaf"` ou `"ssim"`)
     - `effective_crf INTEGER` (CRF/CQ réellement utilisé, précieux en mode Auto-CRF)
   - **Affichage TUI temps réel** :
     `✓ KEPT    [3/25] Matrix.mkv  14.20 GB → 5.10 GB  (-64.1%)  CRF 26 · VMAF 95.6`
   - **Stats, Runs Browser & Dashboard HTML** : ajout du VMAF moyen dans `reforge stats`, colonne `VMAF / CRF` dans le navigateur de runs et dans le tableau interactif du Dashboard.
4. **Configuration (`reforge.json` / CLI / Wizard TUI)** :
   - `"quality_preset"` accepte désormais `"auto_vmaf"` en plus de `"high_quality"`, `"balanced"`, `"space_saver"`.
   - Nouveaux champs dans `reforge.json` :
     ```json
     "verify_quality": true,
     "target_vmaf":    95.0,
     "min_vmaf":       92.0,
     "av1_film_grain": 0
     ```
   - Flags CLI correspondants : `--auto-crf`, `--target-vmaf 95`, `--verify-quality` / `--no-verify`.

---

## 8. Spécification Exhaustive : Schéma SQLite, Migrations, `stats`, Sous-commandes & Dashboard

Une passe complète sur `internal/database/*`, `internal/app/subcommands.go`, `internal/app/runs_browser.go` et `internal/dashboard/*` montre que plusieurs requêtes et calculs actuels supposent implicitement qu'il n'existe qu'un seul codec cible (`HEVC`) et une seule note de saut (`already_hevc`). Voici le plan exact pour mettre à jour toute la chaîne SQL et reporting sans régression sur une base `conversions.db` existante.

### 8.1 Évolution du schéma (`schema.go`) & Migrations idempotentes (`migrate.go`)

Comme `CREATE TABLE IF NOT EXISTS` n'ajoute pas les nouvelles colonnes sur une base `conversions.db` déjà existante, `migrateSchema` vérifiera `PRAGMA table_info(...)` et exécutera des `ALTER TABLE ... ADD COLUMN` idempotents sur les **3 tables** :

1. **Table `conversions` (`schema.go` + `migrate.go`)** :
   - `target_codec TEXT` — `"hevc"` ou `"av1"` (`NULL` pour un simple skip/erreur sans conversion).
     - *Backfill automatique à la migration :* `UPDATE conversions SET target_codec = 'hevc' WHERE target_codec IS NULL AND output_path IS NOT NULL AND output_path <> ''` afin que tout l'historique existant soit proprement identifié comme `hevc`.
   - `effective_crf INTEGER` — CRF / CQ / QP / ICQ réellement appliqué (indispensable en mode `auto_vmaf`).
   - `vmaf_score REAL` — Score qualité moyen mesuré (`0–100` pour VMAF, `0–1` pour SSIM).
   - `vmaf_min REAL` — Score du pire extrait analysé.
   - `quality_metric TEXT` — `"vmaf"` ou `"ssim"`.

2. **Table `run_files` (`schema.go` + `migrate.go` + `sqlite.go`)** :
   - Ajout des **5 mêmes colonnes** (`target_codec`, `effective_crf`, `vmaf_score`, `vmaf_min`, `quality_metric`) pour que l'historique immuable par run conserve le CRF et le score VMAF de chaque tentative, même si le fichier est reconverti plus tard dans un autre run.
   - Mise à jour de `UpdateRecord` dans `sqlite.go` pour écrire ces 5 champs à la fois dans `conversions` et dans `run_files`, et de `GetRecord` pour les relire dans `types.Record`.

3. **Table `runs` (`schema.go` + `migrate.go` + `runs.go`)** :
   - `film_grain INTEGER` — niveau de synthèse de grain utilisé lors du run (`0` ou `NULL` si non applicable).

### 8.2 Valeurs normalisées de `note` et sécurisation des agrégations (`queries.go` & `store.go`)

Toutes les valeurs possibles de `conversions.note` / `run_files.note` seront désormais :
- `""` / `NULL` (avec `error` vide) → **Conversion réussie et conservée (`KEPT`)**.
- `"not_beneficial"` → Fichier converti (ou testé en Auto-CRF) plus lourd que la source, rejeté.
- `"low_quality"` → Fichier plus petit mais rejeté car `vmaf_score < min_vmaf`.
- `"already_hevc"` → Fichier source déjà en HEVC, sauté au pré-scan.
- `"already_av1"` → Fichier source déjà en AV1, sauté au pré-scan.
- `"dolby_vision"` → Fichier source Dolby Vision, sauté par sécurité pour préserver la couche RPU.

#### Corrections critiques dans `internal/database/queries.go` & `store.go` :
1. **`GetStats` (`queries.go` lignes 12–43) & `database.Stats` (`store.go`)** :
   - **Remplacement de la soustraction fragile** (`TotalFiles - ErrorCount - NotBeneficial - AlreadyHEVC`) par un comptage SQL explicite et infaillible :
     ```sql
     COUNT(CASE WHEN (error IS NULL OR error = '') AND (note IS NULL OR note = '') THEN 1 END) AS success_count
     ```
   - **Calcul exact des tailles économisées** : actuellement `SUM(original_size)` et `SUM(converted_size)` additionnent aussi les lignes `not_beneficial` (où `converted_size > original_size`) et `already_hevc`. On séparera clairement (ou filtrera sur les fichiers réellement conservés `(error IS NULL OR error = '') AND (note IS NULL OR note = '')`) `TotalOriginal` / `TotalConverted` pour que l'économie d'espace affichée dans `reforge stats` corresponde exactement à `reforge space-saved` !
   - Nouveaux compteurs sur `database.Stats` :
     - `AlreadyHEVC int`, `AlreadyAV1 int`, `SkippedDolbyVision int`
     - `LowQuality int`
     - `KeptHEVC int`, `KeptAV1 int` (répartition par `target_codec`)
     - `AvgVMAF float64`, `MinVMAF float64`, `VMAFCount int` (`AVG(vmaf_score)` et `MIN(vmaf_min)` sur les conversions réussies où `quality_metric = 'vmaf'`).
2. **`GetSpaceSaved` & `GetConversionTimeline` (`queries.go` lignes 234–285)** :
   - Filtrent déjà sur `(error IS NULL OR error = '') AND (note IS NULL OR note = '')` : toutes les nouvelles notes (`already_av1`, `dolby_vision`, `low_quality`) sont donc automatiquement exclues sans fausser l'historique d'octets gagnés.
3. **`GetRecent` (`queries.go` lignes 139–185) & `RecentRecord` (`store.go`)** :
   - Ajout de `TargetCodec`, `EffectiveCRF`, `VMAFScore`, `QualityMetric`.
4. **`GetRuns` & `GetRunFiles` (`runs.go` & `store.go`)** :
   - Dans `RunSummary` : ajout de `FilmGrain int`, `SkippedAlreadyAV1 int`, `SkippedDolbyVision int`, `LowQualityFiles int`, `AvgVMAF float64`, `VMAFCount int`.
   - Mise à jour de `RunSummary.IsSkipOnly()` (`store.go` ligne 131) :
     ```go
     return (r.SkippedAlreadyHEVC + r.SkippedAlreadyAV1 + r.SkippedDolbyVision) == r.AttachedTotal
     ```
     (Ainsi, un run qui ne rencontre que des fichiers déjà en AV1 ou Dolby Vision s'affiche bien comme *« Skip-only session »* au lieu de *« Saved: 0 B »*).
   - Dans `RunFileRecord` : ajout de `TargetCodec`, `EffectiveCRF`, `VMAFScore`, `VMAFMin`, `QualityMetric`.

### 8.3 Mise à jour des Sous-commandes CLI (`internal/app/subcommands.go` & `main.go`)

1. **`reforge stats` (`RenderStats`)** :
   - Affiche la répartition complète : `Successful` (avec détail `→ HEVC: X, AV1: Y`), `Errors`, `Not beneficial`, `Low quality` *(si > 0)*, `Already HEVC`, `Already AV1` *(si > 0)*, `Dolby Vision` *(si > 0)*.
   - Affiche une ligne dédiée **`Quality (VMAF): avg 95.6  (min 92.4 across N files)`** dès qu'au moins un fichier vérifié est présent.
2. **`reforge recent` (`RenderRecent`)** :
   - Correction du compteur `convertedCount` (ligne 148 : tester `r.OutputPath != ""` au lieu de `r.ConvertedSize > 0` qui comptait par erreur les `already_hevc` et `not_beneficial`).
   - Ajout des colonnes `Target`, `CRF` et `VMAF` dans le tableau.
3. **`main.go` (`flag.Usage`)** :
   - Mise à jour de la bannière (`batch HEVC & AV1 video converter`), ajout de `dashboard` qui manquait dans la liste `Subcommands:`, et documentation des nouveaux flags (`--preset`, `--auto-crf`, `--target-vmaf`, `--min-vmaf`, `--verify-quality`, `--film-grain`).

### 8.4 Mise à jour du Navigateur `Recent runs` (`internal/app/runs_browser.go`)

- **Panneau de métadonnées d'un Run (`renderDetailMeta`)** :
  - Affiche `grain N` à côté du preset si `r.FilmGrain > 0`.
  - Affiche `Already AV1`, `Dolby Vision`, `Low quality` lorsqu'ils sont `> 0` (y compris dans le bloc `IsSkipOnly()`).
  - Affiche `Avg VMAF: 95.6` dans le bloc `Stats` si `r.VMAFCount > 0`.
- **Liste des fichiers du Run (`renderDetailFilesFull`, ligne 937)** :
  - Marqueur `=` pour `already_hevc`, `already_av1` et `dolby_vision`.
  - Marqueur `·` pour `not_beneficial` et `low_quality`.
  - Sur les fichiers convertis (`✓`), affichage compact du CRF et du VMAF lorsqu'ils sont présents : `14.2 GB → 5.1 GB  CRF 25 · VMAF 95.8`.

### 8.5 Mise à jour du Dashboard HTML (`internal/dashboard/dashboard.go` & `template.go`)

- **Cartes KPI (`computeKPI` & `renderKPI`, lignes 222–262)** :
  - Regroupement propre des sauts pré-scan (`Skipped (HEVC/AV1/DV)` avec infobulle détaillée) afin de garder une grille équilibrée.
  - Ajout d'une carte KPI **`Avg VMAF`** (ex. `95.6` ou `—` si aucune mesure).
  - Correction du filtrage par lecteur dans `computeKPI` et `renderDonut` (ligne 291 de `template.go`, qui additionnait les lignes `not_beneficial` / `already_hevc` lorsqu'un lecteur était sélectionné dans le menu déroulant !).
- **Badges de statut (`getStatus`, ligne 365) & Tableau `Recent Conversions`** :
  - Nouveaux badges `"Already AV1"` (`status-info`), `"Dolby Vision"` (`status-info`) et `"Low VMAF"` (`status-warning`).
  - Nouvelles colonnes triables **`Target`** (`HEVC` / `AV1`), **`CRF`** et **`VMAF`** dans le tableau interactif.

---

## 9. Audit Complet des Autres Sous-Systèmes (Pièges identifiés & Solutions)

Une revue intégrale de tous les autres packages du dépôt (`app`, `tui`, `gpu/detect`, `gpu/benchmark`, `gpu/nvidia`, `pipeline`, `fallback`, `ffmpeg`, `fileutil`, `logging`, `compat_test.go`, `integration_test.go`) a mis en évidence **7 points d'intégration critiques** à verrouiller :

### 9.1 Cycle de vie `app.runSetupPhase()` vs Bubble Tea `os.Stdin` (`internal/app/app.go` & `internal/tui/setup.go`)
- **Piège identifié :** Actuellement, `selectEncoder()` tourne *avant* l'ouverture du TUI et utilise `bufio.NewScanner(os.Stdin)` (`confirmCPUFallback` / `proposeFixEncoder`), puis le goroutine de `stepStartup` lance `runBenchmarks()` pendant l'écran *« Initialising… »*. Dès que l'utilisateur termine le wizard TUI (`m.setup.done()`), Bubble Tea bascule immédiatement en `phaseConverting` tout en gardant `os.Stdin` en mode *raw*. Si l'utilisateur choisit **AV1** dans `stepCodec` et qu'on appelait `confirmCPUFallback()` après le wizard, la lecture sur `os.Stdin` entrerait en conflit avec Bubble Tea (et afficherait à tort une alerte d'erreur GPU alors que `libsvtav1` CPU est le choix normal sur RTX 3060 Ti !).
- **Solution propre :**
  1. Pendant `stepStartup` (avant l'affichage des questions), sonder rapidement **les deux familles** (HEVC et AV1) et mettre en cache dans `benchmark_cache.json` à la fois `best_encoder` (HEVC) et `best_av1_encoder` (AV1, ex. `libsvtav1` sur cette machine).
  2. Passer ces deux encodeurs résolus à `tui.SetupOptions` : l'étape `stepCodec` affiche ainsi directement l'encodeur réel qui sera utilisé :
     - `HEVC / H.265  (hevc_nvenc — GPU rapide)`
     - `AV1           (libsvtav1 — CPU compression max)`
  3. Aucun prompt `stdin` bloquant après le démarrage du TUI ; si `auto_av1` résout sur `libsvtav1`, c'est un comportement nominal silencieux (pas une erreur GPU).

### 9.2 Rétrocompatibilité des tests publics (`integration_test.go`, `compat_test.go`, `detect_test.go`)
- **Piège identifié :**
  - `integration_test.go` appelle directement `detect.PriorityOrder()` (attend exactement `["hevc_nvenc", "hevc_amf", "hevc_qsv", "libx265"]`), `detect.DetectEncoders(...)`, `enc.QualityArgs("balanced", 1920)` et vérifie l'ordre d'enregistrement dans `Registry`.
- **Solution propre :**
  - Conserver la signature existante `QualityArgs(preset string, width int) []string` intacte sur `Encoder` (les options comme `filmGrain` ou les overrides `custom_quality_*` sont portées par la struct de l'encodeur ou une méthode dédiée `QualityArgsWithCRF` utilisée par l'Auto-CRF).
  - Conserver `detect.PriorityOrder()` et `detect.DetectEncoders()` dédiés à HEVC (100 % rétrocompatibles), et ajouter `detect.AV1PriorityOrder()` (`["av1_nvenc", "av1_amf", "av1_qsv", "libsvtav1"]`) + `detect.DetectAV1Encoders()`.

### 9.3 Sous-systèmes GPU : Multi-GPU NVIDIA, `benchmark.go` & Compatibilité vieux GPU NVENC
- **`internal/gpu/benchmark/benchmark.go`** :
  - Ajouter `"libsvtav1": true` dans `cpuEncoders` (ligne 32) pour que `RunFullBenchmark` ne tente jamais un benchmark GPU sur `libsvtav1`.
- **`internal/app/app.go` (Multi-GPU)** :
  - Étendre `if a.config.VideoEncoder == "hevc_nvenc"` (ligne 688) à `"hevc_nvenc" || "av1_nvenc"` afin que la répartition proportionnelle multi-GPU (`GPUAssigner` + `GPUSlots`) profite automatiquement à `av1_nvenc` sur les configurations multi-RTX 4000/5000.
- **Sécurité `-b_ref_mode middle` sur anciens GPU NVIDIA (`internal/encoder/nvenc.go`)** :
  - Certaines anciennes cartes (ex. GTX 1050 Pascal GP107) supportent `hevc_nvenc` mais refusent `-b_ref_mode middle`. Lors de `IsAvailable(ffmpegPath)`, tester d'abord la pile complète Haute Qualité (`-pix_fmt p010le -tune hq -rc vbr -spatial-aq 1 -temporal-aq 1 -rc-lookahead 32 -b_ref_mode middle`), et si le *trial encode* échoue alors que `-c:v hevc_nvenc` seul réussit, désactiver automatiquement `-b_ref_mode middle` sur cette instance afin que ni l'encodage ni `RunBenchmark` n'échouent.

### 9.4 Précision de l'ETA et Affichage des Phases dans le TUI (`internal/tui/tui.go`)
- **Piège identifié :** Dans `tui.go`, `jobETA` (ligne 223) et `globalETA` (ligne 625) calculent le temps restant à partir de `jobElapsed / pct`. Si la phase préliminaire **Auto-CRF (Niveau 2)** dure 45 secondes à `0 %` avant que l'encodage complet ne démarre, `jobElapsed` inclurait ces 45 s dès `1 %`, faussant l'ETA initial d'un facteur 2 à 3× ! De même, pendant les ~20 s de vérification VMAF finale à `100 %`, l'utilisateur verrait la barre figée à `100 %` sans explication.
- **Solution propre :**
  - Ajouter `UI.SetJobStage(jobID uint64, stage string, resetTimer bool)` dans `internal/tui/tui.go` :
    1. Phase Auto-CRF : affiche `Calibrating VMAF (try 2/4, CRF 26)…` à côté de la résolution.
    2. Début de l'encodage principal : appelle `SetJobStage(jobID, "AV1 CRF 25", true)` → **réinitialise `js.startedAt = time.Now()`** pour que l'ETA du film soit calculé au cordeau sur la vraie vitesse d'encodage !
    3. Phase Vérification post-encodage : affiche `Verifying VMAF…` pendant les ~20 s finales.

### 9.5 Calcul « Pommes avec Pommes » pour l'abandon anticipé (*Early Not-Beneficial Abort*) en Auto-CRF
- **Piège mathématique identifié :** Sur un film Blu-ray `.mkv` de 20 Go contenant **14 Go de vidéo + 6 Go d'audio TrueHD/DTS**, comparer la taille des 3 extraits vidéo encodés (sans audio) à une fraction de `OriginalSize` (qui inclut les 6 Go d'audio !) fausserait complètement l'estimation.
- **Solution exacte :**
  - Mesurer la taille source de référence en extrayant par simple copie de paquets (`-ss <T> -t 8 -i source -map 0:v:0 -c:v copy`, coût **< 0,2 seconde** sans ré-encodage) les octets **vidéo purs** sur exactement les 3 mêmes fenêtres de 8 secondes !
  - Comparer `octets_vidéo_encodés` vs `octets_vidéo_sources` sur ces 3 fenêtres identiques : aucune piste audio lourde ni sous-titre PGS ne peut biaiser la décision d'abandon anticipé, et tous les fichiers temporaires de sonde (`__vmaf_probe_*`) sont nettoyés par `defer` même en cas d'annulation (`StopNow`).

### 9.6 Résumé de fin de Run, Launcher & Messages UI (`app.go`, `launcher.go`, `setup_steps.go`)
- **`internal/app/app.go` (`types.Stats`, `buildStatsSummary`, `buildStatsSummaryBox`)** : ajout du score VMAF moyen/min de la session dans le récapitulatif final affiché à l'écran et dans les logs.
- **`internal/app/launcher.go` (ligne 127)** : mise à jour du sous-titre `"Pick folders and convert videos to HEVC or AV1"`.
- **`internal/tui/setup_steps.go` (ligne 234)** : mise à jour de l'avertissement d'espace disque (`"Compressed output (HEVC/AV1) is usually smaller..."`).

### 9.7 Détection de flux corrompus & Pause/Stop dans `internal/ffmpeg` et `internal/quality`
- **`internal/ffmpeg/ffmpeg.go` (lignes 95–98)** : ajout du motif AV1/OBU `"failed to parse obu"` aux détecteurs d'arrêt immédiat sur fichier source corrompu.
- **`internal/quality/`** : toutes les commandes FFmpeg de sonde Auto-CRF et de vérification VMAF utilisent le même mécanisme `registerSuspend` (`Controller.RegisterSuspendFn`) et le même `ctx` que `ffmpeg.Run`, garantissant que la touche **`[p]` Pause** suspend immédiatement un calcul VMAF en cours et que **`[q]` Quit** l'arrête proprement sans processus `ffmpeg.exe` orphelin sous Windows.

---

## 10. Découpage de l'implémentation (Milestones)

| Étape | Périmètre | Validation / Tests |
| :--- | :--- | :--- |
| **M1 — Socle Encodeurs AV1 & HEVC 10-bit** | Interface `Encoder` (`Codec()`, `IsCPU()`), `SvtAV1Encoder` (matrice 2D `CRF × preset`, 10-bit `yuv420p10le`, `-svtav1-params`, plafond `preset ≤ 6` si `film_grain > 0`), `av1_nvenc` / `av1_qsv` / `av1_amf`, mode `"auto_av1"`, mise à niveau 10-bit/AQ de `hevc_nvenc` & `libx265`, branchement des `custom_quality_*`. | Tests unitaires `internal/encoder/*_test.go` + `config_test.go`. |
| **M2 — Schéma SQLite, Migrations, Stats & UI** | Migrations idempotentes `conversions` / `run_files` / `runs` (+ backfill `target_codec='hevc'`), requêtes `queries.go` & `runs.go` blindées, mise à jour de `subcommands.go`, `runs_browser.go` et `dashboard/template.go`. | Tests `internal/database/sqlite_test.go`, `queries_test.go`, `runs_history_test.go`, `runs_browser_test.go`. |
| **M3 — Discovery, Dolby Vision & Pipeline** | `IsAV1`, détection `HasDolbyVision` dans `GetMediaInfo`, règles de saut dans `discovery.Produce`, adaptation de `converter.go` (`IsCPU()`, pas de `GPUSlots` sur CPU, fallback GPU→CPU par famille de codec) et `app.go` + Wizard TUI (`stepCodec`, `stepQualityPreset`, `stepFilmGrain`, `stepForceHevc`). | Tests `internal/ffmpeg/ffmpeg_test.go`, `internal/discovery/produce_test.go`, `internal/converter/process_test.go`, `internal/tui/setup_test.go`. |
| **M4 — Moteur VMAF / SSIM (Niveaux 1 & 2)** | Package `internal/quality/` : `ProbeCapabilities`, Smart Sampling synchronisé (`setpts` + `-export_side_data film_grain`), Niveau 1 (vérification post-encode + garde-fou `min_vmaf` + écriture SQLite) et Niveau 2 (`auto_vmaf` dichotomique + *Early Not-Beneficial Abort*). | Tests unitaires `internal/quality/quality_test.go` (faux `ffmpeg` simulant courbes CRF→VMAF) + tests bout-en-bout `converter`. |
| **M5 — Intégration réelle & Documentation** | Tests d'intégration réels (`integration_test.go`) avec `FFmpeg 9.0` (`libsvtav1` + `libvmaf`), passe complète `go test -race ./...` et `go vet ./...`, mise à jour `README.md`, `docs/QUALITY_SETTINGS.md`, `docs/CHANGELOG.md`. | Suite complète verte avec `-race` + vérification `ffprobe` & score VMAF réel. |

---

## 11. Synthèse des décisions validées

1. **Périmètre encodeurs AV1 :** Intégration complète dès le départ : `libsvtav1` (CPU) + encodeurs matériels GPU (`av1_nvenc`, `av1_qsv`, `av1_amf`) + mode `"auto_av1"`.
2. **Fichiers déjà en HEVC lors d'un encodage AV1 :** Question posée à l'utilisateur dans le TUI avec libellé adapté (*« Convert files that are already HEVC/H.265 to AV1? »*, pilotable aussi en CLI via `--force-hevc`).
3. **Sélection du codec dans le TUI :** Étape interactive dédiée (`stepCodec`) permettant de choisir entre **HEVC** et **AV1** au lancement (sautée si `--encoder` est fourni en CLI), avec recalcul dynamique de la recommandation de jobs parallèles.
4. **Synthèse de grain (`av1_film_grain` / `--film-grain`) :** Option B retenue — champ `"av1_film_grain": 0` dans `reforge.json` + étape interactive rapide dans le TUI (`stepFilmGrain`, affichée uniquement lorsque `libsvtav1` est actif) proposant `0` (Aucun / animés / vidéos lisses), `6` (Léger — cinéma moderne) ou `10` (Prononcé — pellicule grainée), avec plafonnement automatique à `preset ≤ 6` si `film_grain > 0`.
5. **Conteneur de sortie & Pistes Audio/Sous-titres :** Conservation intégrale du système actuel (`.mkv` → `.mkv` avec copie 100 % intacte de toutes les pistes audio/sous-titres et chapitres ; autres extensions → `.mp4` avec `+faststart` et conversion audio/sous-titres compatibles). Aucun filtrage de langue ni re-compression des pistes audio MKV.
6. **Contrôle Qualité VMAF / SSIM & Sélection dans le TUI :** Intégration des **deux niveaux** par échantillonnage intelligent (*Smart Sampling* synchronisé, fallback SSIM si `libvmaf` absent) + choix du mode qualité directement dans le wizard TUI (`stepQualityPreset` : `Auto-VMAF 95` / `High Quality` / `Balanced` / `Space Saver`, sauté si `--preset` ou `--auto-crf` est fourni en CLI) :
   - **Niveau 1** : Vérification post-encodage (~20 s/film), rejet si sous `min_vmaf`, et sauvegarde/affichage du score VMAF + CRF effectif dans SQLite, TUI, Runs Browser et Dashboard HTML.
   - **Niveau 2** : Mode **Auto-CRF (`auto_vmaf`)** par recherche dichotomique sur 3 courts extraits avant encodage pour cibler automatiquement `target_vmaf` (ex. `95.0`) avec abandon anticipé si le fichier source est déjà optimal.
7. **Mise à niveau cinéma des encodeurs HEVC existants :** Passage en **10-bit** (`p010le` / `yuv420p10le`), activation de `-tune hq -rc vbr -spatial-aq 1 -temporal-aq 1 -rc-lookahead 32 -b_ref_mode middle` sur `hevc_nvenc` (avec repli automatique sans `b_ref_mode` sur vieux GPU non compatibles) et `aq-mode=3` sur `libx265`.
8. **Sortie non-destructive (`REFORGED\`) :** Conservation stricte du fonctionnement actuel (écriture isolée dans `<Disque>:\REFORGED\`, aucune modification ni suppression des fichiers originaux ; un éventuel système de remplacement/quarantaine reste un chantier séparé).
