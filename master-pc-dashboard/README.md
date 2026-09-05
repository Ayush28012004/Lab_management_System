# MASTER-00 — Lab Control

A Next.js (App Router) + React + TypeScript + Tailwind CSS port of the
`master-pc-dashboard.html` prototype. Visual design (IBM Plex type, crosshair
corner panels, status pills, grid backdrop) is preserved 1:1; all interactivity
is reimplemented with React state instead of direct DOM manipulation.

## Run it

```bash
npm install
npm run dev
```

Open http://localhost:3000.

## Build

```bash
npm run build
npm start
```

## Structure

```
app/
  layout.tsx        Root layout, loads IBM Plex fonts
  globals.css        Tailwind layers + the crosshair-corner/toggle/progress component classes
  page.tsx           Client-only entry (avoids SSR hydration mismatch from randomized mock data)
components/
  Dashboard.tsx      Owns all app state (PCs, tiles, software, users, activity, toasts)
  Sidebar.tsx, Topbar.tsx, Panel.tsx, Pill.tsx, StatCard.tsx, Toast.tsx
  views/
    OverviewView.tsx   Stats + lab floor map + activity log
    PcsView.tsx        Searchable PC card grid with lock/restart/view actions
    TilesView.tsx      Tile activation toggles
    SoftwareView.tsx   Simulated push-install progress bars
    UsersView.tsx      Account creation + accounts table
lib/
  types.ts           Shared TypeScript types
  initialData.ts      Seed/mock data (ported from the original inline <script>)
  useToast.ts         Small hook for the bottom-right toast notification
```

## Notes

- All five views (Overview, Lab PCs, Tile Control, Software Push, Users) live
  in one route and are switched via component state, matching the original
  SPA-style tab behavior. If you'd rather have real routes (`/pcs`, `/tiles`,
  ...), each view component can be dropped into its own `app/<route>/page.tsx`
  with the state lifted into a shared context/provider.
- The 24 lab PCs are seeded with `Math.random()` on the client only
  (`app/page.tsx` loads `Dashboard` with `ssr: false`) so the randomized
  mock data can't cause a server/client markup mismatch.
- Software "push" progress is simulated with `setInterval`, mirroring the
  original script's fake progress ticks.
