# loombloom — Brand & Engineering Guidelines (Antigravity)

## 1. Product Overview
**loombloom** is a SaaS platform built for autoloom handlers, floor supervisors, and mill managers to log and manage daily operations.
- **Core Emotional Goal:** Relief — daily loom logs, shift tallies, and downtime causes make sense at a glance.
- **Visual World:** Real mill floors (running looms, taut warp threads, steel frames), control desks (live shift dashboards, handheld tablets, uptime charts), raw cotton cones, and supervisor cabins.

---

## 2. Official Logo Specification (Navy & Electric Blue)
Save the selected **Navy & Electric Blue** woven bloom/shuttle logo into your project's public assets folder and reference it consistently across the app.

- **Concept:** Interlocking woven threads forming a geometric bloom/shuttle mark, paired with a clean sans-serif wordmark (`Loom` in Deep Navy, `Bloom` in Electric Blue).
- **Recommended Asset Paths:**
  - `public/images/loombloom-logo-primary.png` (Full icon + wordmark on light backgrounds)
  - `public/images/loombloom-icon.png` (Icon-only mark for sidebar collapse, app icon, and favicon)
- **Clear Space & Sizing:** Maintain at least `8px`–`16px` of breathing room around the logo in navigation bars. Minimum header height: `28px`–`32px`.
- **Background Rules:** Use the primary Navy & Electric Blue logo on crisp white (`#FFFFFF`) or light cotton (`#F8FAFC`) surfaces. For dark surfaces (`#0F172A`), use an inverted white wordmark with Electric Blue accents.

---

## 3. Color Palette & Design Tokens
Blend the **Navy & Electric Blue** logo identity with high-clarity operational status colors so handlers can scan shift boards effortlessly.

### Brand & Surface Colors
- **Deep Navy (Primary Brand / Text):** `#0F172A` / `#1E293B` (Loom Steel)
- **Electric Blue (Primary Action / Active State):** `#0284C7` / `#0095D9`
- **Warp Slate (Secondary Text / Borders):** `#64748B`
- **Cotton Canvas (App Background):** `#F8FAFC`
- **Surface White (Cards / Log Rows):** `#FFFFFF`

### Operational Status Colors (Mill Floor Clarity)
- **Uptime Teal (Running / Target Met):** `#0F766E`
- **Bobbin Ochre (Warning / Yarn Low / Attention):** `#D97706`
- **Stoppage Red (Loom Down / Warp or Weft Break):** `#DC2626`

### CSS Variables Reference
```css
:root {
  --brand-navy: #0F172A;
  --brand-steel: #1E293B;
  --brand-electric: #0284C7;
  --brand-slate: #64748B;
  --bg-canvas: #F8FAFC;
  --bg-surface: #FFFFFF;
  --status-running: #0F766E;
  --status-warning: #D97706;
  --status-stopped: #DC2626;
}
```

---

## 4. Typography
- **Primary UI & Headings:** `IBM Plex Sans` (fallback: `Inter`, `system-ui`, `sans-serif`)
- **Tabular Data & Shift Logs:** `IBM Plex Mono` (or `font-variant-numeric: tabular-nums`) for loom numbers, RPM, pick counts, efficiency percentages, and timestamps so columns align cleanly.

---

## 5. Voice & Microcopy
Write like **a floor supervisor who keeps every line humming without fuss**.
- **Do:** Keep labels short, direct, and scannable mid-shift (e.g., *"Log Stoppage"*, *"Shift A Tally"*, *"Loom #14 — Warp Break"*).
- **Don't:** Use fluffy marketing jargon, long instructions, or overly technical software error messages.
- **Empty States & Alerts:** State what happened and the single next action (e.g., *"No shift logs yet for Loom #08. Tap + to start Shift B."*).

---

## 6. UI & Autoloom Domain Conventions
When scaffolding components or pages in Antigravity, follow these rules:
1. **Glanceable Hierarchy:** Every dashboard card should surface the most critical number first (e.g., *Active Looms*, *Shift Efficiency %*, *Total Picks*, *Downtime Minutes*).
2. **Mill-Floor Ergonomics:** Use generous touch targets (minimum `44px` height for buttons and log inputs) so handlers on tablets or phones can log events quickly.
3. **Standard Domain Terms:** Use consistent terminology across schemas and UI:
   - `Loom ID` / `Shed` / `Line`
   - `Shift` (e.g., Shift A / B / C or Day / Night)
   - `Warp Break`, `Weft Break`, `Beam Change`, `Mechanical Fault`
   - `Efficiency %`, `RPM`, `Picks`, `Meters Woven`
4. **High Contrast:** Ensure all table text, badges, and buttons meet WCAG AA contrast so screens remain readable under bright mill lighting.