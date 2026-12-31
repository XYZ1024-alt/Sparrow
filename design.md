---
name: sparrow-design
description: Visual presentation system for Sparrow desktop windows, responsive web workbenches, compact quick-switch popovers, and standalone confirmation or access cards designed for technical readers who scan dense configuration lists, live status surfaces, and telemetry tables.
version: 3328c11
---

# 1. Scope and Priority

- `[MUST]` Applies to: desktop application windows (`body.window`), responsive web workbenches (`body.web`), compact quick-switch popovers (`body.panel`), extension views rendered inside the native shell, and standalone sign-in/access HTML cards (`internal/signinpage/signinpage.go`, `internal/gui/web.go`).
- `[MUST]` Does not apply to: terminal UI surfaces, documentation sites, or marketing landing pages.
- `[MUST]` Conflict priority order (highest first):
  1. Facts and explicit user requirements (including retaining existing light/dark/panel color tokens and keeping brand marks and navigation icons static).
  2. Accessibility and legibility (WCAG AA contrast, keyboard `:focus-visible` outlines, reduced-motion compliance, text selectability in content panes).
  3. Reader scanning density and zero layout shift across wide, narrow, and touch viewports.
  4. Native stylesheet conventions and theme/wallpaper/high-contrast compatibility.
  5. Geometric precision and restrained brand expression.

# 2. Brand and Readers

- `[MUST]` Aesthetic direction: precision-engineered desktop instrument inspired by Linear and Raycast — flat tonal surface separation (`--bg` canvas, `--card` container, `--card-2` recessed inset, `--pill` control fill), crisp `1px` hairlines (`--line`, `--line-2`), restrained radii (`4px`–`10px`), and zero playful or decorative motion.
- `[MUST]` Brand mark and chrome stillness: the brand emblem renders static in every state; navigation icons remain static on hover and selection; loading states use understated neutral shimmer bars without animated mascot overlays.
- `[SHOULD]` Reader traits (Decision — target desktop/web technical workbench): high reading density, frequent keyboard and pointer switching, multi-window and narrow-pane usage, and rapid scanning of identifiers, status indicators, and aligned numeric columns.
- `[SHOULD]` Visual tone: terse, scannable, neutral chrome that reserves color strictly for semantic status (`--green`, `--amber`, `--red`, `--drift`), chart series (`--c1`–`--c7`), and the primary interactive accent (`--accent`).

# 3. Page Structure and Composition

## Split-Shell Workbench (`body.side-nav`)
- `[SHOULD]` First viewport: fixed resizable left navigation rail (`.sidebar`, `212px` default, `184px` under `860px` wide) separated by a `1px solid var(--line)` vertical divider; paired top context bar (`.top`, `44px` height, `1px solid var(--line-2)` bottom border) holding left-aligned breadcrumbs (`.crumb`) and right-aligned utility controls (`.actions`).
- `[SHOULD]` Primary content: vertically scrolling canvas (`.view`) centered to a `1200px` maximum reading measure (`max(16px, calc(50% - 600px))`) with `14px` top breathing room below the header divider.
- `[SHOULD]` Secondary content: contextual sub-navigation tree (`.nav-sub`) anchored directly beneath the active primary nav item with a `1px` left guide rail; utility footer inside the sidebar (`.side-foot`) pinned to the bottom edge.
- `[SHOULD]` End position: `24px` bottom canvas clearance; transient status feedback floats as a compact toast above the bottom center without shifting page height.

## Stacked Configuration List
- `[SHOULD]` First viewport: optional sticky filter/action toolbar (`.pv-head`, `.set-head`, `.row-head`) sitting `10px` (`--find-gap`) above the first container.
- `[SHOULD]` Primary content: flat bordered containers (`.list`, `8px` radius, `1px solid var(--line)`) divided internally by `1px solid var(--line-2)` row hairlines; each `.row` aligns leading mark, primary title + muted subtitle, and right-aligned controls.
- `[SHOULD]` Secondary content: collapsible disclosure sections (`details.adv-fold`, `.fold`) and inline or modal editors (`.modal .dialog`).
- `[SHOULD]` End position: muted auxiliary note or secondary catalog block separated by `16px`–`24px`.

## Metric and Table Dashboard
- `[SHOULD]` First viewport: compact single-row control header combining view/range segmented controls (`.segs`), summary figure, and refresh trigger.
- `[SHOULD]` Primary content: horizontal KPI grid (`.stats`, `.led-strip`) on a single bordered card surface with hairline cell dividers, followed by chart panels (`.chart`, `.led-trend`, `.led-heat`) and horizontally scrollable bordered tables (`.led-wrap`, `.qt-wrap`) with recessed `var(--card-2)` header bands.
- `[SHOULD]` Secondary content: ranked horizontal breakdown lists (`.row.stat`, `.led-rank`) and expandable detail views.
- `[SHOULD]` End position: quiet footer scope note and optional archive/export controls.

## Live Flow Canvas
- `[SHOULD]` First viewport: bordered topology panel (`.rt`, `8px` radius) with concise status header above a three-column node-and-wire grid (`.rt-stage`).
- `[SHOULD]` Primary content: bordered node cards (`.rt-node`) connected by `1.5px` SVG wires and clean signal dots (`.rt-sky .pkt`), with zero mascot animations.
- `[SHOULD]` Secondary content: filterable activity rows and grouped status cards below the stage.
- `[SHOULD]` End position: empty or idle dashed state card when no traffic is present.

## Catalog Grid
- `[SHOULD]` First viewport: sticky filter bar (`.pm-bar`) with segmented categories, sort/source pickers, and search input.
- `[SHOULD]` Primary content: optional featured summary band (`.pm-rec`) over a responsive multi-column card grid (`.pm-grid`, `minmax(262px, 1fr)`, `10px` gap) where each `.pm-card` has uniform line clamping and crisp `1px` borders.
- `[SHOULD]` Secondary content: modal or slide-in detail inspection view.
- `[SHOULD]` End position: quiet provenance footnote and external action link.

## Compact Quick-Switch Popover (`body.panel`)
- `[SHOULD]` First viewport: `40px` compact title bar with static brand emblem and utility icons, followed immediately by a recessed segmented tab strip (`.ptabs`).
- `[SHOULD]` Primary content: tight `10px` inset scrolling list of compact expandable rows (`.row.agent`, `36px` collapsed height) or ring-meter cards (`.pq-card`, `8px` radius).
- `[SHOULD]` End position: pinned utility footer (`.foot`) separated by a `1px solid var(--line-2)` top hairline.

## Standalone Confirmation and Access Card
- `[MUST]` Full-viewport centered single card (`max-width: 380px`–`400px`, `10px` radius, `1px solid var(--line)`, `--card` on `--bg`) with crisp geometric status mark (`36px`–`40px`, `8px` radius), title, concise body copy, optional single-row input + primary button, and static brand signature at the bottom.

# 4. Visual Rules

## Typography and Numerals
- `[MUST]` UI font stack uses `--ui-font, var(--font)` (`-apple-system, BlinkMacSystemFont, "SF Pro Text", "Segoe UI", system-ui, sans-serif`; Windows uses `"Segoe UI Variable Text", "Segoe UI", "Microsoft YaHei UI"`); monospace uses `--code-font, var(--code)`.
- `[MUST]` All numeric values (counts, amounts, ratios, durations, timestamps, table cells, KPI figures) set `font-variant-numeric: tabular-nums`.
- `[SHOULD]` Type scale (Decision — matched to existing `app.css` density):
  - Page / breadcrumb active title (`.crumb > b`): `13.5px`, weight `600`, tight `-0.01em` tracking.
  - Section micro-heading (`.nav-gl`, `.label`, table `th`): `10.5px`–`11px`, weight `600`, uppercase, `0.05em`–`0.06em` letter-spacing (reduced to `0.02em` in CJK locales), color `--muted` or `--faint`.
  - Primary row title (`.row .name`, `.pm-name b`): `13px`, weight `500`–`600`, line-height `1.4`, color `--fg`.
  - Body / control text (`.field`, `.text`, inputs): `12px`–`13px`, weight `400`–`500`.
  - Secondary metadata / captions (`.row .sub`, hints): `11px`–`11.5px`, line-height `1.45`, color `--muted`.
  - KPI display figure (`.kpi b`, `.led-strip .v`): `20px`–`22px`, weight `600`, letter-spacing `-0.02em`, line-height `1.15`.
  - Inline identifiers and code (`code`): `11px`–`11.5px`, monospace stack.

## Color Semantics, Themes, and Contrast
- `[MUST]` Preserve every existing base color token in `internal/gui/assets/app.css` verbatim for light mode, dark mode (`@media (prefers-color-scheme: dark)` and `:root[data-theme="dark"]`), panel mode (`body.panel`), and colorblind mode (`:root[data-colorblind="1"]`).
- `[MUST]` Root declares `color-scheme: light dark`; explicit theme overrides lock `body` to `light only` or `dark`.
- `[MUST]` Primary text (`--fg`) and secondary/control text (`--fg-2`, `--ctl-fg`, `--muted`, `--faint`) maintain ≥ 4.5:1 contrast on their assigned grounds; do not invent lower-contrast gray literals.
- `[MUST]` Custom accents (`appearance.go` `accentVars`), background wallpapers (`wallCSS`), and high-contrast overrides remain unblocked: never hardcode opaque background literals over `--ground`/`--frost`, and never combine `position: absolute|fixed|sticky` with `var(--bg)` or `var(--card)` in new override rules.

## Radii, Borders, Shadows, and Surface Hierarchy
- `[SHOULD]` Radius ladder (Decision — Linear/Raycast geometric discipline):
  - Micro tags, inline code, checkboxes, thin bars: `4px` (`2px` for `2px`–`6px` progress tracks).
  - Controls, inputs, icon buttons, sidebar rows, chips, segmented thumbs: `6px` (`4px`–`5px` inner thumb inside `6px`–`7px` track).
  - Cards, `.list` containers, KPI strips, table wrappers, popovers (`.pop`), panel cards (`.pq-card`), topology nodes (`.rt-node`): `8px`.
  - Modals (`.modal .dialog`, `.msheet > .mnames`, `.action-confirm`), hero panels (`.sv-hero`), standalone cards: `10px`.
- `[SHOULD]` Resting surfaces use `1px solid var(--line)` outer borders and `1px solid var(--line-2)` internal dividers with zero drop shadow; hover elevates border clarity via `color-mix(in srgb, var(--fg) 18%, var(--line))` or tonal shift (`--card-2` / `--pill`).
- `[SHOULD]` Elevation shadows apply strictly to floating layers (`.pop`, `.modal .dialog`, `.set-hint`, `.action-confirm`, `.dragging` rows).

## Controls and Interactive States
- `[SHOULD]` Default action buttons (`.text.action`), inputs (`.sess-filter`, `.find`, `input.words`), and pickers (`.sess-pick`, `.field`) share crisp `26px`–`28px` desktop height (`min-height: 44px` on touch/mobile `body.web`), `6px` radius, and `1px solid var(--line)` framing.
- `[SHOULD]` Primary CTA buttons (`.text.primary`) fill with `--accent` and `--accent-fg` ink, `6px` radius, subtle `inset 0 1px 0 rgba(255,255,255,.14)` top highlight, and `filter: brightness(1.06)` hover.
- `[SHOULD]` Sidebar active state highlights the selected row with flat tonal fill (`--card` with `1px solid var(--line)` border, or translucent glass when wallpaper is active) plus a crisp `2px` left accent bar (`--accent`); hover uses flat tonal wash (`--pill`) with zero spotlight gradient.
- `[MUST]` Keyboard focus renders a crisp `2px solid var(--accent)` outline (`:focus-visible`) with `1px` offset (`--ring-w`, `--ring-off`); focused text inputs show `border-color: var(--accent)` and a tight `2px` accent ring.
- `[SHOULD]` Disabled controls drop opacity to `0.5`–`0.6` and suppress hover fill; empty states render centered muted copy inside the target container without decorative illustrations.
- `[SHOULD]` Table headers (`th`) sit on recessed `var(--card-2)` with a `1px solid var(--line)` bottom divider; horizontal overflow scrolls inside the table wrapper (`.led-wrap`, `.qt-wrap`), never widening the page.

## Motion and Reduced Motion
- `[MUST]` Brand logo (`.brand .logo`) never plays hover, startup, or visibility-change animations.
- `[MUST]` Sidebar navigation icons never play hover SVG part animations (`navmotion.js` disabled) or pointer-following torch effects (`navlamp.js` disabled); active row switching snaps cleanly without spring overshoot (`navglide.js` disabled).
- `[MUST]` Loading skeletons use subtle opacity/shimmer only; no animated mascot overlays (`skelbird.js` disabled) and no flapping mascot sprites on flow diagrams (`.rt-flier` hidden).
- `[SHOULD]` Standard UI state transitions (color, border-color, background-color, opacity) stay within `100ms`–`150ms` `ease-out`; suppress press-scale bounce (`scale(.96)`) on flat desktop buttons and navigation rows.
- `[MUST]` Honor `@media (prefers-reduced-motion: reduce)` and `:root[data-motion="reduce"]` by eliminating movement and continuous animations.

# 5. Available Primitives

| Role | Implementation name or value | Source or path | Usage condition | Status |
|---|---|---|---|---|
| Canvas & surfaces | `--bg`, `--card`, `--card-2`, `--pill`, `--pill-hover`, `--ground`, `--frost` | `internal/gui/assets/app.css` | Page background, cards, recessed insets, hover fills | Implemented |
| Borders & ink | `--line`, `--line-2`, `--fg`, `--fg-2`, `--ctl-fg`, `--muted`, `--faint` | `internal/gui/assets/app.css` | Hairlines, hierarchy text, labels | Implemented |
| Semantic & series | `--accent`, `--accent-soft`, `--accent-fg`, `--sel`, `--green`, `--amber`, `--red`, `--drift`, `--c1`–`--c7` | `internal/gui/assets/app.css` | Focus, active state, status dots/badges, charts | Implemented |
| Geometry tokens | `--r-xs` (`4px`), `--r-sm` (`6px`), `--r-md` (`8px`), `--r-lg` (`10px`) | `internal/gui/assets/app.css` | Unified border radii across shell, controls, cards, dialogs | Implemented |
| Split shell | `.sidebar`, `.side-top`, `.side-scroll`, `.side-foot`, `.top`, `.crumb`, `.view` | `internal/gui/assets/app.css` | Wide desktop/tablet workbench (`body.side-nav`) | Implemented |
| List & row | `.list`, `.row`, `.row-head`, `.label`, `.empty-state` | `internal/gui/assets/app.css` | Bordered configuration and status lists | Implemented |
| Actions & pickers | `.text`, `.text.action`, `.text.primary`, `.text.danger`, `.icon`, `.field`, `.sess-pick`, `.proto.pick` | `internal/gui/assets/app.css` | Inline triggers, primary actions, dropdowns | Implemented |
| Inputs & switches | `.sess-filter`, `.find`, `input.words`, `textarea.words`, `.segs`, `.opt`, `.lib-switch`, `input[type="checkbox"]` | `internal/gui/assets/app.css` | Search fields, forms, segmented toggles, checkboxes | Implemented |
| Overlays | `.modal .dialog`, `.msheet > .mnames`, `.pop`, `.action-confirm`, `.set-hint` | `internal/gui/assets/app.css` | Editors, command/picker popovers, confirmations, tooltips | Implemented |
| Metrics & tables | `.stats`, `.kpi`, `.led-strip`, `.led-wrap`, `.led`, `.qt-wrap`, `.qt`, `.subscription-card` | `internal/gui/assets/app.css` | KPI summaries, tabular ledgers, usage meter cards | Implemented |
| Plugin cards & flow | `.pm-card`, `.pm-hero`, `.ctx-card`, `.rt`, `.rt-node`, `.rt-accts`, `.rt-cond`, `.sv-hero` | `internal/gui/assets/plugins.css`, `context.css`, `plugins/routing/routing.css`, `shared.css` | Catalog grids, breakdown cards, live flow canvas | Implemented |
| Quick panel | `body.panel`, `.ptabs`, `.pq-card`, `.foot` | `internal/gui/assets/app.css` | Compact tray utility window | Implemented |
| Standalone card | `.card`, `.mark`, `.by` | `internal/signinpage/signinpage.go`, `internal/gui/web.go` | OAuth callback and browser sign-in gate | Implemented |

## Extension Boundary
- `[MUST]` Public primitives are strictly the tokens and classes listed in the table above; do not invent unlisted color variables or ad-hoc radius/shadow systems.
- `[SHOULD]` Module-specific classes use short two-to-three-letter prefixes matching their stylesheet (`pm-*`, `ctx-*`, `rt-*`, `sv-*`, `pq-*`, `led-*`, `ag-*`, `pv-*`).
- `[MUST]` Module stylesheets may compose spacing and responsive grids around published primitives, but must not override base palette tokens (`--bg`, `--card`, `--fg`, `--line`, `--accent`) or reintroduce suppressed animations.

# 6. Copy and Number Formats

- `[SHOULD]` Headings and buttons use concise sentence case without trailing punctuation; section micro-headers use short 1–3 word labels.
- `[SHOULD]` Error copy states what failed and remains selectable (`user-select: text`) with `overflow-wrap: anywhere` so identifiers and addresses never clip out of containers.
- `[SHOULD]` Counts, currency amounts, percentages, speeds, and durations align right in table columns with `tabular-nums`; missing or unavailable readings display an em-dash (`—`) in `--faint` rather than `0`.
- `[SHOULD]` Long identifiers truncate with `text-overflow: ellipsis` on single-line controls and expose the full value on hover or inside detail drawers.

# 7. Anti-Patterns

- `[MUST]` Do not animate the header brand logo on load, hover, or window focus.
- `[MUST]` Do not animate sidebar icons on hover, apply pointer-following torch gradients, or bounce the active navigation pill with spring overshoot.
- `[MUST]` Do not render animated mascot overlays on loading skeletons or flow diagrams.
- `[SHOULD]` Do not use a centered hero with a card grid as the default layout for configuration or telemetry pages.
- `[SHOULD]` Do not nest bordered cards inside cards unless distinguishing sub-accounts with recessed `--card-2` containers (`6px` radius).
- `[SHOULD]` Do not wrap plain metadata icons in colored decorative icon tiles.
- `[SHOULD]` Do not hardcode color literals, arbitrary font sizes, or off-scale border radii outside the published tokens.
- `[SHOULD]` Do not use small low-contrast text (`< 4.5:1`) for primary or secondary status information.
- `[SHOULD]` Do not use full-capsule (`999px`) pill shapes for ordinary metadata tags, filter chips, or action buttons (reserve `999px` strictly for binary toggle switches and circular status dots).

# 8. Implementation and Integration

- `[MUST]` Core stylesheets load in fixed order via `internal/gui/assets/index.html`: `app.css`, `plugins/routing/routing.css`, `plugins/routing/shared.css`, `plugins.css`, `context.css` (and panel late-loading in `internal/gui/panel_page.go`).
- `[MUST]` Precision visual refinements live in a dedicated layer at the end of `app.css` and in companion plugin stylesheets so original `:root`, dark, and `body.panel` token declarations remain intact for `appearance.go`, `wallink.go`, and automated contrast checks.
- `[MUST]` Theme switching runs through `theme.js`, `boot.js`, and `data-theme="light"|"dark"` on `:root`; custom accents, contrast, and wallpapers inject dynamically via `api/appearance/css` (`#lookCSS`).
- `[MUST]` Font family, weight shift (`--ui-shift`, `--code-shift`), and zoom (`--zoom`) load through `fonts.js` and `webzoom.js` without altering base token contracts.

# Glossary

| Term | Meaning |
|---|---|
| `Split-Shell Workbench` | Wide-viewport layout pairing a resizable left `.sidebar` with a bordered `.top` breadcrumb bar and centered `.view` canvas |
| `Quick-Switch Popover` | Compact `body.panel` surface for rapid inspection and switching via `.ptabs` and compact `.pq-card` / `.row` items |
| `Hairline` | Crisp `1px` structural divider using `--line` (outer container) or `--line-2` (internal row separator) |
| `Tonal Surface` | Flat elevation layer stepped through `--bg` → `--card-2` → `--card` → `--pill` without relying on heavy drop shadows |
| `Static Mark` | Non-animated brand emblem (`.brand .logo`) and non-animated navigation icons (`.nav-ic`, `.nav-s-ic`) |
