---
name: BeaverKV operations
description: A read-only incident ledger for advisory Raft member observations.
colors:
  ground: "#f5f7f8"
  surface: "#fff"
  ink: "#182b35"
  muted: "#526570"
  line: "#d8e1e5"
  accent: "#12625a"
  danger: "#a13226"
  warning: "#81540b"
  focus: "#1b756b"
  accent-hover: "#0c4b44"
  control-hover: "#e8eeef"
  field-border: "#8799a2"
  placeholder: "#667981"
  table-header: "#f4f7f8"
  role-dot: "#72838b"
  stale-surface: "#f0f3f4"
typography:
  brand:
    fontFamily: 'ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif'
    fontSize: "20px"
    fontWeight: 750
    lineHeight: 1.55
    letterSpacing: "-0.02em"
  headline:
    fontFamily: 'ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif'
    fontSize: "32px"
    fontWeight: 650
    lineHeight: 1.2
    letterSpacing: "-0.025em"
  title:
    fontFamily: 'ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif'
    fontSize: "18px"
    fontWeight: 650
    lineHeight: 1.35
  body:
    fontFamily: 'ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif'
    fontSize: "15px"
    fontWeight: 400
    lineHeight: 1.55
  button:
    fontFamily: 'ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif'
    fontSize: "15px"
    fontWeight: 600
    lineHeight: 1.55
  label:
    fontFamily: 'ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif'
    fontSize: "13px"
    fontWeight: 600
    lineHeight: 1.55
  metadata:
    fontFamily: 'ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif'
    fontSize: "12px"
    fontWeight: 400
    lineHeight: 1.55
  table-body:
    fontFamily: 'ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif'
    fontSize: "13px"
    fontWeight: 400
    lineHeight: 1.55
  table-heading:
    fontFamily: 'ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif'
    fontSize: "11px"
    fontWeight: 650
    lineHeight: 1.55
  measurement:
    fontFamily: "ui-monospace, SFMono-Regular, Consolas, monospace"
    fontSize: "13px"
    fontWeight: 400
    lineHeight: 1.55
  summary:
    fontFamily: 'ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif'
    fontSize: "18px"
    fontWeight: 600
    lineHeight: 1.55
rounded:
  control: "7px"
  container: "12px"
  badge: "5px"
  dot: "50%"
spacing:
  compact: "8px"
  field: "12px"
  table-row: "14px"
  measurement: "18px"
  mobile-inset: "20px"
  panel-inset: "24px"
  page-gutter: "28px"
  section: "32px"
components:
  button-primary:
    backgroundColor: "{colors.accent}"
    textColor: "{colors.surface}"
    typography: "{typography.button}"
    rounded: "{rounded.control}"
    padding: "9px 17px"
  button-primary-hover:
    backgroundColor: "{colors.accent-hover}"
  button-secondary:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    typography: "{typography.button}"
    rounded: "{rounded.control}"
    padding: "9px 17px"
  button-secondary-hover:
    backgroundColor: "{colors.control-hover}"
  button-text:
    backgroundColor: "transparent"
    textColor: "{colors.muted}"
    typography: "{typography.button}"
    rounded: "{rounded.control}"
    padding: "9px 8px"
  button-text-hover:
    backgroundColor: "{colors.control-hover}"
    textColor: "{colors.ink}"
  client-token:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    typography: "{typography.body}"
    rounded: "{rounded.control}"
    padding: "10px 12px"
  readonly-badge:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.muted}"
    rounded: "{rounded.badge}"
    padding: "4px 10px"
  cluster-panel:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    rounded: "{rounded.container}"
  member-table:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    typography: "{typography.table-body}"
    width: "100%"
  observation-row:
    textColor: "{colors.ink}"
    typography: "{typography.table-body}"
    padding: "13px 0"
  brand-link:
    textColor: "{colors.ink}"
    typography: "{typography.brand}"
---

# Design System: BeaverKV operations

## Overview

**Creative North Star: "The Incident Ledger"**

A quiet, precise operations page for infrastructure engineers. The visual system treats member observations as a ledger: aligned measurements, explicit timestamps, finite rosters, and changes recorded as text. It is supplementary to the Go database and CLI, and its restrained presentation supports diagnosis rather than a teaching simulation.

The implemented world is code-led and self-contained. Pale ground, white panels, fine rules, and a small teal accent establish hierarchy without illustration, remote assets, or decorative effects. Operating-system fonts are intentional. Read-only controls inspect, refresh, disconnect, or download an observation; they do not manage the cluster.

**Key Characteristics:**
- Flat panels and ruled rows keep observations easy to compare.
- System text and monospace measurements make dense data legible.
- Words and timestamps explain state; color reinforces them.
- Retained samples stay readable while freshness and authentication change independently.

This is a record of `visualizer/styles.css`, `visualizer/index.html`, and `visualizer/app.js`. The frontmatter records implemented primitives. The sidecar’s synthesized tonal ramps are preview metadata, not an additional runtime palette.

## Colors

Cool neutrals carry the page; deep teal identifies actions and reported leadership. Signal red and caution amber communicate errors and partial reachability rather than additional brand accents.

### Primary

- **Deep teal** (`accent`) supplies the primary action, brand mark, links, checkbox accent, caret, and reported leader label/dot; **Deep teal hover** (`accent-hover`) darkens the primary button.
- **Focus teal** (`focus`) is the visible keyboard outline.
- **Signal red** (`danger`) marks request/authentication errors and unreachable roles. **Caution amber** (`warning`) marks a successful sample with unreachable members. These are semantic feedback colors.

### Neutral

- **Pale ground** (`ground`) frames **White surface** (`surface`) panels and the header.
- **Deep ink** (`ink`) carries primary text. **Slate text** (`muted`) carries descriptions, labels, timestamps, and captions; **Placeholder slate** (`placeholder`) is reserved for input hints.
- **Fine rule** (`line`) separates rows, summaries, panels, and buttons. **Field stroke** (`field-border`) gives token entry a stronger boundary.
- **Control wash** (`control-hover`) marks secondary/text button hover. **Header wash** (`table-header`) separates column headings. **Stale wash** (`stale-surface`) changes the table region’s ground while preserving all text colors.
- **Neutral role dot** (`role-dot`) accompanies ordinary reported roles. The dot is decorative; the adjacent word is the accessible state.

**The The Signal Rule.** Color accompanies words. A teal leader label reports a role; a red unreachable label reports this observer’s reachability. Neither establishes writable quorum.

**The The Freshness Rule.** Retaining a sample does not establish an active connection. A failed request marks the last sample stale with a timestamp and notice; the text keeps its normal contrast. An authentication failure also restores the connection form and clears the active token, even when a cached sample remains visible.

## Typography

**Body and heading font:** the operating-system sans stack in the frontmatter. **Measurement font:** the native monospace stack. Font synthesis is disabled. The hierarchy uses weight and alignment rather than a display typeface.

- **Brand:** compact, strongly weighted type with slightly tightened tracking.
- **Headline:** one balanced page heading; its size reduces to (27px) at the narrow breakpoint.
- **Title:** panel and change-list headings.
- **Body:** explanatory text, with paragraphs capped at (72ch).
- **Button / label:** semibold action names and token-field label; polling labels and general compact table text remain regular weight.
- **Metadata:** sample times, summary labels, captions, and footnotes. Member addresses, column headings, and the footer use the smaller (11px) tier.
- **Measurement:** table term and index columns use monospace and tabular numerals. Summary values and event timestamps also use tabular numerals. Summary values reduce to (16px) at the narrow breakpoint.

**The The Native Type Rule.** Use the implemented operating-system text stack and monospace measurement stack. This page needs no downloaded fonts.

## Layout

The main page is a centered column with a maximum outer width of (1180px), desktop padding of (46px 28px 20px), and a heading-to-content gap of (32px). The full-width header is (78px) tall; its side padding follows `max(28px, calc((100vw - 1180px)/2))`. Header identity, page heading, connection notice, member panel, change ledger, and footer establish a clear reading order.

The connection panel uses a two-column grid: explanatory text and a form constrained to (280–400px), separated by (36px). Panels and the cluster header use the panel inset token. The summary uses three columns in a (1.2fr 1fr 1fr) ratio, with horizontal rules rather than nested cards. Table cells use vertical row spacing and horizontal measurement spacing; the first column uses the panel inset. The notice reserves a minimum height of (57px), reducing jumps between messages.

At a viewport width of (760px) or less, page and panel side insets become the mobile inset, the header becomes (65px) tall, and its descriptive context text hides while the brand and read-only label remain. The connection grid becomes one column; cluster actions follow the heading. The leader summary spans a full row above two remaining values. The download button becomes more compact, the footer stacks, and change rows reduce their gap.

The member table keeps all seven columns and unbroken cell text. Its wrapper scrolls horizontally, is keyboard-focusable, and has an accessible region label. A visible narrow-screen hint explains the horizontal movement. It is not converted into cards or stripped of measurements. The member panel footnote has a maximum line length of (100ch).

## Elevation & Depth

The page has no shadows. Depth comes from white surfaces on a pale ground, fine borders, ruled rows, and the subtle table-heading/stale washes. Controls change background on hover without moving. The only authored transition is button background over (150ms), using `ease`; reduced-motion preference disables transitions and animated scrolling.

## Shapes

Containers use the softly rounded container token; controls use the smaller control token. The read-only label is a compact rectangular badge with the badge radius, not an interactive chip. Role markers are circular dots sized (7px). Borders are consistently (1px). The brand uses the existing inline grid-like SVG mark, with no image dependency.

## Components

### Buttons

Actions are compact and plainly labelled. The teal primary button connects; outlined white secondary buttons refresh or download; the muted text button disconnects. Buttons have a minimum height of (42px), a transparent or fine-rule border, and the frontmatter’s padding and radius. Disabled buttons use (0.5) opacity and a default cursor. The refresh button exposes busy state with `aria-busy` and a progress cursor. Preserve the shared keyboard focus outline of (3px) with a (3px) offset.

### Client token field

A full-width password field has a persistent visible label, white surface, stronger neutral stroke, and the standard focus outline. The field disables autocomplete and spellcheck. Submission clears its visible value; the token lives only in this tab’s JavaScript memory and requests remain same-origin. A blank token is described as appropriate only for an insecure development cluster. The form hides after a successful connection, returns after authentication failure, and receives focus after an explicit disconnect.

### Navigation and read-only label

The header contains a home/brand link, a short context label, and a right-aligned read-only badge. The existing decorative SVG is hidden from assistive technology. There is no menu or selected-tab system; the context text hides at the narrow breakpoint.

### Cluster panel and member table

A single white bordered panel groups cluster identity, sample timestamp, polling controls, summary, table, and advisory footnote. It is hidden until a successful sample exists. The table uses a caption, scoped column headings, member names above muted addresses, and aligned measurements. Role words remain explicit beside decorative colored dots; missing measurements use an em dash. Readiness is reported per member, separate from role and membership. The status notice uses a polite live region for connection and error messages.

Samples are advisory observations, and each row is a separate report. A unique ready leader is labelled as reporting ready; uncertain leadership remains explicit. The membership/quorum summary reports configuration, not current writable availability. The highest commit value is the highest observed report, not a synchronized cluster snapshot or a linearizable read.

### Freshness, polling, and download

Automatic polling runs every (2 seconds) while connected, enabled, and the document is visible; a request times out after (4 seconds). Pausing polling changes the sample-time wording without making a stale sample fresh. Request failures retain the last successful sample with stale wording and a tinted table ground. Authentication failure clears the active token and restores the form independently from cached rendering. Explicit disconnect clears the token, sample, comparison state, and visible change list. Download exports the last successful JSON observation, which may be stale; it is enabled only after a successful sample and disabled on explicit disconnect.

### Observed changes

A ruled list uses tabular timestamps in a fixed (75px) column and compact text. It is newest-first, limited to (20) entries, and belongs to the current tab. It records connection requests and observed changes in role, term, running state, or reachability; it is not durable audit storage. Preserve this scope alongside the heading.

## Do's and Don'ts

### Do:

- **Do** keep reported role, reported readiness, fixed membership, and sample freshness distinct.
- **Do** pair status color with explicit text and preserve full text contrast in stale samples.
- **Do** retain the table’s columns and its keyboard-focusable horizontal scroll region on narrow screens.
- **Do** keep token entry labelled, clear the submitted field, and preserve memory-only authentication.
- **Do** describe downloads as status observations and the change list as current-tab history.

### Don't:

- **Don’t** infer available quorum or linearizable status from member counts, leader color, or a successful observation request.
- **Don’t** dim cached data or replace a stale timestamp with a fresh-looking paused label.
- **Don’t** hide the connection form merely because an earlier sample exists after authentication fails.
- **Don’t** introduce remote fonts, decorative imagery, or management controls into this read-only page.
- **Don’t** present the bounded current-tab change list as durable cluster audit history.
