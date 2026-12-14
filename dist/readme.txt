EU5 to Victoria 3 Converter - V1.23
===================================

Turns a Europa Universalis V save into a Victoria 3 mod: map, countries,
cultures, religions, population, homelands, claims, subjects, alliances,
technology, laws, literacy, wealth, buildings, infrastructure (EU5 roads
and railroads), armies and fleets, rulers, heirs and commanders, rivalries
and truces, city names and flags. If you train an economic AI with the Vic3 AI
project, the converted world is played with it.

HOW TO USE
1. Double-click "EU5 to Vic3 Converter" on your Desktop (or EU5ToVic3Launcher.exe).
2. Close the Paradox launcher if it is open.
3. Pick your save in the list (your EU5 saves, newest first; the newest one is
   picked for you), check the mod name, press Convert.
4. The mod is installed and switched on: the Victoria 3 launcher opens with the
   playset "EU5 Converted: <name>" active. Start a NEW game.

SAVE FORMATS
* Normal and ironman saves are unpacked with rakaly.dll (included).
* If Windows blocks rakaly.dll (Smart App Control) or it cannot read your EU5
  version: in Steam set EU5's Launch Options to -debug_mode, load the game and
  save again. Debug-mode saves are plain text and need no DLL.

IF SOMETHING DOES NOT WORK
* EU5toVic3\log.txt is the converter's log, EU5toVic3\launcher_log.txt the
  launcher window's log (what was pressed, what went wrong).

VERSIONS
V1.0 is the rebuilt first version (December 2026). Every update adds 0.01:
V1.01, V1.02, ... Each version gets its own folder next to this one.

CREDITS
The province mapping, culture rules, religion rules, country table, subject
types, law votes, technology table, country tiers, literacy/wealth steps and the
EU5-building-to-Victoria-3-building table (buildings_map.txt), the unit type
table (unit_map.txt) and the character trait rules (character_traits.txt) in EU5toVic3\data\official come from the
ParadoxGameConverters EU5ToVic3 project (MIT licence, see
data\official\LICENSE-EU5ToVic3.txt). rakaly.dll is from the rakaly project
(MIT licence), as shipped with EU5ToVic3.
