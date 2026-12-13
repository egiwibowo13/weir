---
name: weir-ui
description: Design, copy and structure rules for the Weir dashboard (web/). Use whenever creating or changing dashboard screens or components.
user-invocable: false
---

# Weir dashboard rules

## Design source
Designs live in `docs/design/*.dc.html` (see `docs/design/README.md` for the screen list). Read the named file fully before coding. Inline styles give exact colors, spacing, radius and copy. `Sidebar.dc.html` is the shared navigation. Numbers are sample data: replace with API data.

## Tokens
| Token | Value |
|---|---|
| ink / sidebar | `#0F1B2D` |
| primary (teal) | `#0B6E6E`, hover `#084F4F`, soft bg `#E8F3F1` / `#F2F8F7` |
| local (blue) | `#1E4FD8`, soft `#F3F6FE` |
| danger (red) | `#B42318`, soft `#FDECEA` |
| warning (amber) | `#9A4B00`, soft `#FDF1E3` |
| page bg | `#F6F7F9` |
| border | `#E3E6EB`, inner `#EEF0F3`, input `#D5DAE1` |
| muted text | `#5B6576`, secondary `#3A4555` |
| radius | cards 12px, inputs/buttons 8px, dialogs 16px, chips 999px |
| fonts | IBM Plex Sans (UI), IBM Plex Mono (ids, numbers, code), bundled via @fontsource |

Data class chips: Public teal, Internal gray, Confidential amber, Restricted red. Decisions: Allowed gray, Masked teal, Kept local blue, Blocked red.

## Structure (plan 4.3)
- `web/src/app` router and layout, `web/src/shared` components and API client, `web/src/features/<feature>` pages, components, `api.ts` hooks.
- Features never import from other features.
- Dialogs (New application, Create key, Revoke key, Set budget, Publish policy, etc.) open over their parent page with a dimmed backdrop, as in the designs. Never put several forms on one page.

## Copy rules
- English, short, professional, easy to understand.
- **No hyphen characters** in any user facing text. Rephrase instead ("Sign in", "Set up", "Two step"). `pnpm lint:copy` must pass.
- Use the design's wording unless the task says otherwise.

## Quality
- Loading, empty and error state on every data view.
- Real `<button>`, `<a>`, `<input>` with `<label>`. `aria-label` on icon only buttons. Contrast 4.5:1.
- Tables are plain `<table>` with `<th scope>`; wide tables scroll horizontally.
- Pages work at phone width: sidebar stacks, toolbars wrap.
