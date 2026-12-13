# Weir dashboard design (v0.1)

Exported from the design canvas. Each `*.dc.html` file is one screen. Read them as layout and copy
reference: inline styles carry the exact colors, spacing and text. `Sidebar.dc.html` is the shared
navigation used by every page through `<dc-import name="Sidebar">`. Logic inside
`<script type="text/x-dc">` shows simple interactions (tabs, toggles, wizard steps).
Numbers in the designs are sample data.

| File | Screen |
|---|---|
| Login | Sign in |
| Setup | First time setup wizard |
| EmptyOverview | Overview before any traffic |
| Main | Overview |
| Applications, NewApplication, EditApplication | Applications |
| CreateKey, RevokeKey | API keys |
| Providers, ConnectProvider | Providers and models |
| Routes, NewRoute | Routes |
| Policies, AddRule, PublishPolicy, PolicyVersions | Policies |
| Detectors | Detectors and data classes |
| Activity, EventDetail | Audit activity |
| Usage, SetBudget | Usage, cost and budget |
| Settings, Admins | Settings |
