<p align="center">
  <img src="build/appicon.png" width="128" alt="Elden Ring SaveForge icon"/>
</p>

<h1 align="center">Elden Ring SaveForge</h1>

<p align="center">
  Edit your Elden Ring character, try new builds and share them with friends.<br/>
  Works with PC and PS4 saves on Windows, macOS and Linux. Free and open source.
</p>

<p align="center">
  <a href="https://github.com/oisis/EldenRing-SaveForge/releases/latest"><img src="https://img.shields.io/badge/Download-latest_version-2ea44f?style=for-the-badge" alt="Download the latest version"/></a>
  <a href="https://discord.gg/Ur2XhwqM9e"><img src="https://img.shields.io/badge/Discord-join-5865F2?style=for-the-badge&logo=discord&logoColor=white" alt="Join the Discord"/></a>
</p>

<p align="center">
  <a href="https://github.com/oisis/EldenRing-SaveForge/releases/latest"><img src="https://img.shields.io/github/v/release/oisis/EldenRing-SaveForge?label=version" alt="Latest version"/></a>
  <a href="https://github.com/oisis/EldenRing-SaveForge/releases"><img src="https://img.shields.io/github/downloads/oisis/EldenRing-SaveForge/total" alt="Total downloads"/></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/oisis/EldenRing-SaveForge" alt="License"/></a>
</p>

<p align="center">
  <img src="docs/screenshots/demo.gif" width="90%" alt="Tour of Elden Ring SaveForge: item database, equipment, build templates, appearance presets, attributes and tools in the light theme, then the dark and Elden Ring themes"/>
</p>

<p align="center">
  <a href="https://youtu.be/dMdi_b9zhlU"><img src="docs/screenshots/video-guide.jpg" width="70%" alt="Watch on YouTube: how to use SaveForge, from a level 1 character to a finished build"/></a><br/>
  <a href="https://youtu.be/dMdi_b9zhlU">Watch the 13-minute video guide on YouTube</a>
</p>

## What you can do

- Share a whole character, only its inventory or storage, or just the equipped build. A friend applies your file in one step and can undo it.
- Add weapons, armor, talismans, spells and other items from a searchable database of about 3,000 entries with icons, then set upgrades, affinities and Ashes of War.
- Change attributes, level, runes, NG+ cycle and starting class, or pick one of 20 ready-made looks.
- Reveal the map and unlock Sites of Grace, Summoning Pools, gestures and cookbooks, including Shadow of the Erdtree.
- Kill a boss or bring one back in any of 211 fights, with the same story progress and unlocks the game would set.
- On PS4 / PS5 saves, pick the colours of cooperators, invaders and Hunters, give your own character a glow, set the camera distance and height, cut the wait after death and on the world map, and hide what other players leave in your world.
- Convert a PS4 save to PC or a PC save to PS4.
- Scan a save for inventory problems and repair the ones SaveForge knows how to fix.

## Quick start

1. Download the zip for your system from the [latest release](https://github.com/oisis/EldenRing-SaveForge/releases/latest) and unpack it.
2. Close Elden Ring and start SaveForge.
3. Click Open Save and pick your save file.
4. Choose a character and make your changes. On the Character tab, click Apply Changes when you are done.
5. Click Save As and select where to write the file. Your save on disk stays the same until then.

You can also look through the item database and the appearance presets without opening a save.

### Where is my save?

Windows:

```text
%APPDATA%\EldenRing\<Steam ID>\ER0000.sl2
```

Steam Deck:

```text
/home/deck/.local/share/Steam/steamapps/compatdata/1245620/pfx/drive_c/users/steamuser/AppData/Roaming/EldenRing/<Steam ID>/ER0000.sl2
```

PS4: you need a decrypted `memory.dat`. SaveForge does not copy saves from or to the console.

### First start

The app is not signed with a paid developer certificate, so your system may stop it the first time.

- Windows: in the SmartScreen window click More info, then Run anyway.
- macOS (Apple Silicon only): try to open the app once, then go to System Settings > Privacy & Security and click Open Anyway.
- Linux: make the AppImage executable with `chmod +x`. It needs GTK 3 and WebKitGTK 4.1 from your distribution.

## Is it safe?

Before SaveForge overwrites a file, it puts a dated copy next to it and keeps the 10 newest. You can undo the last 5 changes to a character. Keep your own copy of an important save as well.

Playing online with an edited save can get your account banned. SaveForge starts in the Safe profile, which hides cut and ban-risk items and asks before risky actions, but no setting can rule a ban out. Play edited saves offline if you want to avoid the risk. The Chaos profile shows every item, and using it online is practically a guaranteed ban.

| Save | File | Status |
|---|---|---|
| PC (Steam) | `ER0000.sl2` | Supported, encrypted (AES-128-CBC) or not |
| PS4 | `memory.dat` | Supported |
| PS4 to PC conversion | Tools > Convert Format | Supported, asks for your Steam ID |
| PC to PS4 conversion | Tools > Convert Format | Available, not yet tested on a console |

## More screenshots

<details>
<summary>Show the gallery</summary>

<p align="center">
  <a href="docs/screenshots/item-database.png"><img src="docs/screenshots/item-database.png" width="49%" alt="Item Database"/></a>
  <a href="docs/screenshots/equipment.png"><img src="docs/screenshots/equipment.png" width="49%" alt="Equipment, quick slots and spells"/></a>
</p>
<p align="center">
  <a href="docs/screenshots/sort-order.png"><img src="docs/screenshots/sort-order.png" width="49%" alt="Sort Order for inventory and storage"/></a>
  <a href="docs/screenshots/create-template.png"><img src="docs/screenshots/create-template.png" width="49%" alt="Create a build template"/></a>
</p>
<p align="center">
  <a href="docs/screenshots/character.png"><img src="docs/screenshots/character.png" width="49%" alt="Character profile and attributes"/></a>
  <a href="docs/screenshots/appearance-presets.png"><img src="docs/screenshots/appearance-presets.png" width="49%" alt="Appearance presets"/></a>
</p>
<p align="center">
  <a href="docs/screenshots/sites-of-grace.png"><img src="docs/screenshots/sites-of-grace.png" width="49%" alt="Sites of Grace"/></a>
  <a href="docs/screenshots/convert-format.png"><img src="docs/screenshots/convert-format.png" width="49%" alt="Tools: themes, safety profiles and PS4 to PC conversion"/></a>
</p>

</details>

## All features

<details>
<summary>Show the full list</summary>

**Save file support**
- PC (Steam `.sl2`) and PS4 (`memory.dat`) - read, edit, write
- PC <-> PS4 format conversion
- Warning when a PC save has wrong checksums, which the game would reject; saving writes correct ones
- AES-128-CBC encrypted PC saves can be read and written back
- Automatic backups for save writes and an explicit backup gate before Chaos Mode
- Preview mode for browsing appearance presets and the item database before loading a save

**Safety profiles**
- **Safe** - conservative vanilla-style caps, risky/cut-content items hidden, online-safety gates enabled
- **Expanded Limits** - technical game caps for normal items while risky/cut-content items stay hidden
- **Chaos** - technical game caps and risky/cut-content items visible, protected by a warning and optional backup step
- Risk badges, warnings, confirmation gates, and ban-risk labels on dangerous actions

**Character**
- Edit level, all 8 attributes, runes, NG+ cycle, class, body type, talisman slots, and memory stones
- Shadow of the Erdtree fields: Scadutree Blessing and Shadow Realm Blessing
- Quick-add controls for weapon upgrades, infusions, spirit ashes, talismans, and related loadout helpers
- Appearance preset gallery with preview images and Mirror Favorites integration
- Character slot management: clone, delete, activate/deactivate, clean residual inactive slots, undo recent edits

**Inventory & Item Database**
- Large item database with icons, search, categories, favorites, grid/list views, and item detail panels
- Add items to inventory and storage with capacity preflight and platform-aware save writing
- Chest sync per item, as in the game's Sort Chest, with one icon to change all listed items
- Equipment inventory, storage box, weapon edit workflow, transfer/remove/reorder actions, and sort-order tools
- Per-item conservative caps in Safe profile and regulation-backed technical caps in Expanded Limits / Chaos
- Owned/max counts, inventory/storage capacity bars, and safeguards for stackable key items, talismans, arrows, containers, and game-managed unlock items

**Diagnostics & repair**
- Automatic post-load inventory scan with issue grouping and repair actions
- Manual Diagnostics scan from Tools
- Binary save diagnostics plus workspace validation for inventory/storage issues
- Repair flows for supported issues, including quantity clamps, duplicate/index problems, weapon workspace issues, and selected loaded-save repairs

**World**
- Map reveal, map fragments, fog-of-war controls, DLC cover-layer handling
- Sites of Grace, Summoning Pools, Colosseums, invasion regions, and quest progress
- Kill and Respawn for 211 boss fights, with a search field and bulk actions
- Unlocks for gestures, cookbooks, bell bearings, and whetblades
- Bulk actions with safety prompts where edits can affect online state

**Advanced / Network**
- NetworkParam tuning for invader, summon host, summon guest, and hunter/ring-search groups
- Vanilla, Faster/Better, and Aggressive group presets from backend-defined values
- Manual sliders with validation and in-app activation instructions
- Dangerous networking operations are labelled and gated by the active safety profile

**Advanced / Player Colours, Online World and Quality of Life (work on PS4 / PS5 only)**
- Separate colours for cooperators, invaders and Hunters: the game's default, green, grey, turquoise, pink or yellow
- A glow for your own character: gold, violet, blue, turquoise, red outline, orange outline or golden ghost
- Shorter breaks between invasions, and hidden messages, bloodstains or ghosts of other players, each with its own switch
- Faster respawn, longer compass range, faster world map, walking through spirit ashes sooner, natural spirit ash colours and phantom fingers kept out of your quick slots, each with its own switch
- Camera distance, height and field of view, separately on foot and on Torrent
- Ban-risk notice and activation steps in these tabs; PC saves can be changed too, but the settings will not work on PC

**Templates**
- Global Templates library for reusable build templates
- Create templates from the loaded character: the whole character, only the inventory, only the storage, or the equipped build
- Templates keep item order, upgrades, affinities, Ashes of War, equipment, spells, quick slots, chest sync and any section of the World tab
- Preview, apply, rename, delete, rebuild library index, and export templates
- Public YAML import from file or HTTPS URL with preview before saving or applying
- Apply to any character in one undoable step, either adding missing items or replacing the inventory and storage, with warnings for skipped entries

**Tools**
- Format conversion between PC and PS4 saves, with a Steam ID prompt for PS4 to PC
- Deploy targets over SSH or local filesystem: upload, download, launch, close game, deploy-and-launch, close-and-download
- SSH host key checking: the key is stored after the first login, and a changed key stops the connection until you accept it
- Save Manager for configured deploy targets
- Favorite item manager and in-app operation console
- Theme, column visibility, Steam ID editing for PC saves, and debug-mode controls

</details>

## Help and feedback

Ask questions and share builds on [Discord](https://discord.gg/Ur2XhwqM9e), or report a bug in [Issues](https://github.com/oisis/EldenRing-SaveForge/issues). Tools > Diagnostic Logs exports a log for support without the contents of your save.

## For developers

SaveForge is a [Wails v2](https://wails.io/) app with a Go backend and a React/TypeScript frontend.

Requirements: Go 1.25+, Node.js 20+, [Wails CLI v2.15+](https://wails.io/docs/gettingstarted/installation)

```bash
# Install dependencies
make deps

# Build for current platform
make build

# Run in development mode (requires GUI)
make dev

# Run tests
make test
```

<details>
<summary>Project structure</summary>

```
.
├── internal/
│   └── application/  # Wails application services, lifecycle, DTOs, and tests
├── backend/
│   ├── core/        # Save file I/O, crypto, structures, diagnostics, repair primitives
│   ├── db/          # Game database: items, graces, regions, flags, limits
│   ├── deploy/      # SSH/local deploy target support
│   ├── editor/      # Inventory workspace, validation, repair, weapon editing
│   ├── templates/   # Build template schema, library, import/export/apply logic
│   └── vm/          # ViewModel mapping between binary data and UI structs
├── frontend/src/    # React + TypeScript + Tailwind CSS
├── tests/           # Round-trip and integration-style tests
└── Makefile
```

</details>

### Documentation

- [SL2 Binary Format Specification](docs/sl2-binary-format-spec.md) - full technical spec of the `.sl2` save file format (offsets, structures, crypto, checksums)
- [Roadmap](docs/ROADMAP.md) - planned features and progress
- [Changelog](docs/CHANGELOG.md) - release history

## Acknowledgments

This project builds on the reverse-engineering work of others:

- [er-save-manager](https://github.com/Hapfel1/er-save-manager) by Hapfel: save-file parser structures and game-data tables.
- [ER-Save-Editor](https://github.com/ClayAmore/ER-Save-Editor) by ClayAmore: save-slot structure and offset references.

Thank you to both authors.

## License

SaveForge is released under the [GPL-3.0 license](LICENSE). It is not affiliated with FromSoftware or Bandai Namco.

Portions of this project are derived from third-party MIT-licensed code. See
[THIRD-PARTY-NOTICES.md](docs/THIRD-PARTY-NOTICES.md) for the required license
notices and attributions.
