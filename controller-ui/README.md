# Controller UI (RDE + Agents)

This UI is the primary operator surface for ZTNA controller workflows.

## Views

1. `RDE`
   - start discovery scan
   - inspect discovered resources
   - assign agent and run protect/unprotect (`delivery_mode=connector`)
2. `Agents`
   - list agents and statuses
   - inspect agent details (policies + recent commands)
   - send direct commands (ping/protect/unprotect)

## Run

1. Start controller (HTTP API on `:8080`, gRPC on `:50051`).
2. Start connector.
3. Start at least one agent runtime.
4. Run UI:

```bash
cd RDE/controller-ui
npm install
npm run dev
```

Open the URL printed by Vite (default: `http://localhost:5173`).

## Build

```bash
cd RDE/controller-ui
npm run build
```

## API dependency

The app currently targets controller API at:

- `http://localhost:8080`

If controller is on a different host/port, update `API_BASE` in `src/App.jsx`.
