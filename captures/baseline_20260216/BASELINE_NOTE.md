# Baseline 2026-02-16 (11:59:42)

Source capture set:
- `capture_20260216_115942.gwpk`
- `raw_20260216_115942.gwraw`
- `proxy_20260216_115942.log`

Observed gameplay scope in this baseline:
- Full auth handshake and redirect (`0x0001/0x0003/0x0004/0x0006/0x0007/0x2711`).
- Game login and token steps (`0x2710`, `0x2716`) plus character selection/create signals (`0x2713`, `0x2714`, `0x27B4`).
- World bootstrap packets including `0x2712`, `0x2723`, `0x2731`, `0x2715`.
- Early world loop traffic including movement (`0x27D2`), heartbeats (`0x271F`, `0x2848`), combat (`0x272A`, `0x273D/0x273E/0x273F`), skill (`0x2741`), quest/NPC (`0x2742`), item/equipment-related traffic (`0x2753`, `0x2754`, `0x277D`, `0x277E`, `0x2782`, `0x2785`), and character sync (`0x2744`).
