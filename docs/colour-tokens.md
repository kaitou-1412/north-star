# Colour tokens

One set of CSS variables, switched by the Appearance setting (`[data-theme="dark"]`,
or `prefers-color-scheme` when Appearance is Automatic). The light and dark artboards on
the design canvas are two renders of this table, not two designs: every dark artboard
was generated from its light one with exactly these pairs and nothing else.

Colours map by role, not by inverting. Every text pair is at least 4.5:1.

## Surfaces

| Token | Light | Dark | Used for |
|---|---|---|---|
| `--ns-page` | `#F5F5F7` | `#000000` | Page background, inset panels inside cards |
| `--ns-card` | `#FFFFFF` | `#1C1C1E` | Cards, menus, dialogs, the Claude and Appearance buttons |
| `--ns-sidebar` | `#ECECF0` | `#161617` | Sidebar |
| `--ns-fill` | `#E8E8ED` | `#2C2C2E` | Secondary buttons, segmented-control track, skeleton blocks |
| `--ns-fill-strong` | `#E8E8ED` | `#3A3A3C` | Ring tracks, Done buttons in lists |
| `--ns-inset` | `#F2F2F7` | `#2C2C2E` | Selected menu row, search field, chips |
| `--ns-hover` | `#F7F7F9` | `#2C2C2E` | Row hover |
| `--ns-table-head` | `#FAFAFC` | `#232325` | Table header row |
| `--ns-segment-on` | `#FFFFFF` | `#636366` | Selected segment |
| `--ns-toast` | `#1D1D1F` | `#3A3A3C` | Toast background (text stays white) |
| `--ns-backdrop` | `rgba(0,0,0,0.22)` | `rgba(0,0,0,0.5)` | Behind dialogs |

## Lines

| Token | Light | Dark | Used for |
|---|---|---|---|
| `--ns-hairline` | `#E5E5EA` | `#38383A` | Separators |
| `--ns-card-edge` | `rgba(0,0,0,0.04)` | `rgba(255,255,255,0.07)` | 1 px card outline (first shadow) |
| `--ns-control-edge` | `rgba(0,0,0,0.06)` | `rgba(255,255,255,0.09)` | 1 px outline of toolbar buttons and dialogs |
| `--ns-field-border` | `#D2D2D7` | `#48484A` | Text fields |
| `--ns-unchecked` | `#C7C7CC` | `#545458` | Empty checkboxes, chevrons |

The soft drop shadows after the 1 px outline (`0 2px 12px rgba(0,0,0,0.04)` and similar)
stay the same in both themes.

## Text

| Token | Light | Dark | Used for |
|---|---|---|---|
| `--ns-text` | `#1D1D1F` | `#F5F5F7` | Body text, titles |
| `--ns-text-2` | `#424245` | `#D1D1D6` | Secondary text, answers |
| `--ns-text-3` | `#6E6E73` | `#98989D` | Labels, captions, hints |
| `--ns-placeholder` | `#8A8A8E` | `#98989D` | Placeholders |
| `--ns-chip-text` | `#515154` | `#C7C7CC` | Neutral chips, interval labels |
| `--ns-chip` | `#EDEDF0` | `#2C2C2E` | Neutral chip background |

## Accent

| Token | Light | Dark | Used for |
|---|---|---|---|
| `--ns-accent-fill` | `#0071E3` | `#0071E3` | Filled primary buttons (white on #0A84FF would be only 3.6:1) |
| `--ns-accent` | `#0071E3` | `#0A84FF` | Icons, rings, progress, focus ring, checkboxes |
| `--ns-link` | `#0066CC` | `#4DA3FF` | Links and text buttons |
| `--ns-link-hover` | `#004E9E` | `#7DBBFF` | Link hover |
| `--ns-accent-text` | `#0058B0` | `#7DBBFF` | Text on accent tint (Now, Due, Up next) |
| `--ns-accent-tint` | `#E8F1FC` | `#0B2A4D` | Selected row, Now chip |
| `--ns-accent-track` | `#E3EEFB` | `#0B2A4D` | Track of blue rings |

## Status

| Token | Light | Dark | Used for |
|---|---|---|---|
| `--ns-good` | `#1D7A36` | `#32D74B` | Done, On pace, Got it |
| `--ns-good-tint` | `#E2F2E6` | `#12351D` | Done chips |
| `--ns-warn` | `#C45100` | `#FF9F0A` | Warning icons, rings at 80%, Shaky |
| `--ns-warn-text` | `#A04100` | `#FFB340` | Warning text (behind pace, won't fit) |
| `--ns-warn-tint` | `#FFF0E0` | `#3A2614` | Warning banners, Claude button at 80% |
| `--ns-warn-track` | `#FCEBDD` | `#3D2613` | Track of orange rings |
| `--ns-bad` | `#B3261E` | `#FF6961` | Destructive text, Again, Claude button at 95% |
| `--ns-bad-fill` | `#B3261E` | `#B3261E` | Filled destructive button (Close application) |
| `--ns-bad-tint` | `#FDECEA` | `#3B1715` | Red chips and the Claude button at 95% |
| `--ns-switch-on` | `#34C759` | `#30D158` | Switch on |
| `--ns-switch-off` | `#D1D1D6` | `#3A3A3C` | Switch off |

## Area colours

| Token | Light | Dark | Used for |
|---|---|---|---|
| `--ns-purple` | `#8E44AD` | `#BF5AF2` | Project hours ring |
| `--ns-purple-track` | `#F1E6F6` | `#33203D` | Its track |
| `--ns-health` | `#C2185B` | `#FF6482` | Health icon |
| `--ns-health-tint` | `#FDE8EC` | `#3A1A24` | Its tile |

## Interview prep notes

| Token | Light | Dark | Used for |
|---|---|---|---|
| `--ns-fill-in` | `#FFF1C2` | `#4A3B12` | **[bracketed]** details only you know |
| `--ns-note-bg` | `#FFF8E1` | `#2B2410` | "Tie it to your experience" panel |
| `--ns-note-label` | `#7A5200` | `#FFD60A` | Its label |
| `--ns-note-text` | `#3D2F00` | `#F2E6C2` | Its text |
