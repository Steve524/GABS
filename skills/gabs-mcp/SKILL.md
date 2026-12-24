---
name: gabs-mcp
description: Use when working with the GABS MCP server to inspect configured games, start or reconnect game bridges, discover mirrored GABP tools through the stable core surface, call game-specific tools, or debug game-development loops through GABS.
---

# GABS MCP

Use GABS as the stable control surface for a local game-development loop. GABS starts configured games, connects to GABP-compatible bridges, mirrors bridge tools into MCP, and keeps game-specific discovery/calls on the stable core path through `games_tool_names` and `games_call_tool`.

## Cheat Sheet

1. **Look.** `games_status` with the `gameId`. Get IDs from `games_list`.
2. **Reuse the running game.** If it is running but not connected, use `games_connect`. Use `games_start` when it is stopped. Restart only when something requires it, such as a rebuilt bridge: waiting for the game is usually the slowest step.
3. **Find tools.** `games_tool_names {"gameId": "factory", "brief": true, "query": "save|load"}`. `query` matches the start of words in tool names, not descriptions. Results come 50 at a time; continue with `nextCursor`.
4. **Inspect in one batch.** `games_tool_detail {"gameId": "factory", "tools": ["factory_save", "factory_load"]}` takes up to 25 names. Fetch every tool you expect to use, and note any compact, summary, filter, limit, or paging parameters.
5. **Ask for small replies.** Call through `games_call_tool` with those parameters set from the first call; every reply may be re-sent with each later request. Widen only when the reply lacks something you need.
6. **Keep what you learned.** Tool names and schemas still work after a stop, start, or reconnect, so call them directly. Discover again only when a call reports a missing tool or rejects its arguments, or when the bridge itself changed. If you can save notes between sessions, save the tool names and small-reply parameters you use, then start the next session at step 5 once the game is connected.

## The Edit Contract

Edit GABS config only when **(a)** the failure's `causeClass` is `config`, **(b)** you are setting up a game that has never launched successfully, or **(c)** the user explicitly asked for a config change. A failure with class `environment`, `game`, or `state` on a context with a positive track record is never a config problem: follow the result's `nextActions`, retry within reason, then report to the user. Treat a result's "this context has started N×" line as authoritative history — do not second-guess a proven config because of one bad run.

## Profiles and Launch Inputs

- Check `games_show` before choosing a profile or supplying a launch input: it lists the declared profiles, the declared inputs (with types), and the per-context track record. Choose from what is declared; never invent a profile name or an input.
- Prefer a **profile** over duplicating a game under a second ID only when the target and launchMode are the same — profiles parameterize one game; separate IDs are for genuinely different games and keep independent concurrency.
- Pass a **launch input** only when the user explicitly asked for that variation. Inputs parameterize the launch (a seed, a world name); they are never a substitute for calling a GABP tool to act inside a running game.
- Config edits apply automatically (hot reload) — after editing, verify with `games_show` rather than restarting GABS or the client.
- `games_stop` and `games_kill` never take a profile: they act on whatever launch is currently claimed.

## Outcomes That Are Not Failures

- `started_bridge_pending` (the workload verified but the bridge has not connected yet) and `unobserved` (nothing observable within the start budget) are **not** failures. Follow the returned `nextActions` — poll `games_status`, then `games_connect` — and never relaunch or switch profiles in response.
- `started_attachment_deferred` means a CLI `gabs games start` verified the workload and left the claim active without attaching; pick it up with `games_connect`.
- On `operation_in_progress`, re-check `games_status` after the reported deadline; do not start a duplicate.
- On `unknown` liveness, follow the returned next action (inspect evidence; `repair --forget-runtime` only if provably stale) — never start a duplicate.

## Tool Rules

- Prefer strict-safe names such as `games_status`, `games_tool_names`, and `games_call_tool`.
- Dotted names such as `games.status` may work as aliases, but do not use them as the first choice.
- Use `gameId` values from `games_list`; do not guess from display names.
- Use `games_show` when a game fails to start or stop, especially for Steam/Epic `stopProcessName` validation.
- Use `games_connect` after a game is already open, after a GABS restart, or when `games_start` says the process is running but GABP was not ready.
- Use normal `games_connect` to continue from a different live session after the previous session goes idle; GABS runtime ownership is a short active-use lease, not a permanent session lock.
- Use `games_connect` with `forceTakeover: true` only when intentionally moving ownership away from another active GABS session before its lease expires.
- For games with slow bridge startup, pass a larger `timeout` to `games_start` or configure `timeouts.startup.gabpConnectSeconds` to increase the total background connection budget. `games_start` still returns after a bounded initial wait; use `games_status` or `games_connect` while GABS keeps trying.
- On macOS, the same `games_start.timeout` independently caps the pre-spawn `SteamManaged` readiness wait. `store_client_not_ready` means the game was not spawned: repeat the original call with the same profile and launch inputs after Steam settles. Increase `timeout` only for `reason: readiness_timeout`; `reason: probe_unavailable` needs the Steam client library/helper problem resolved first. Never change a proven game config for this environment-class result.
- Do not inspect, edit, or base recovery on `bridge.json`; it is GABS' endpoint cache/debug artifact. Game-side bridge runtime configuration should come from `GABP_SERVER_PORT`, `GABP_TOKEN`, and `GABS_GAME_ID`.
- If `games_start` reports `endpoint_cache_in_use`, use `games_connect` to attach to the already-listening endpoint. Use `games_start` with `resetEndpoint: true` only after confirming the cached endpoint should be rotated for a new process.
- If `games_status` reports `process-bridge-environment-missing`, the running
  process is visible but lacks an attachable GABP environment. Do not keep
  retrying `games_connect`; inspect the config with `games_show` or
  `gabs games doctor <gameId>`. For Steam launcher URL configs, run `gabs games
  repair <gameId>` first. If managed Steam launch still loses the environment,
  use `DirectPath` or `CustomCommand`.

## Calling Game Tools

- Pass `name` from discovery unchanged as `tool`, and `gameId` with it. Single-game results carry `gameId` once at the top level; results across games carry it per entry.
- Pass `timeout` (seconds, default 30) for long-running actions, and `ackAttentionId` to acknowledge an open attention item and run the call in one round-trip.
- `maxResultChars` (e.g. `8192`) is a backstop for replies you cannot shrink with the tool's own parameters. It cuts the text mid-reply and drops the structured data. The tool has already run, so do not repeat an action just to see the rest.
- Fully qualified slash or dotted GABP names can be sent through `games_call_tool` before direct mirrored MCP tools appear.
- If a call is blocked by attention, use `games_get_attention`, decide what to do, then acknowledge with `games_ack_attention` when appropriate.
- While attention is open, diagnostic and lifecycle observation tools may still be callable through `games_call_tool`; use them to inspect bridge status, operations, logs, game-loaded state, or long-event idle state before acknowledging.
- If a call is blocked by `blocked_by_active_runtime_owner`, use `games_status` to inspect the owner lease and retry `games_connect` after the active session goes idle. Use `forceTakeover` only for deliberate immediate handoff.
- Bridge authors should mark such tools with generic tags like `diagnostic`, `read-only`, `status`, `health`, `lifecycle`, or `attention-bypass`; do not rely on bridge-specific tool names.

## Recovery

- For `store_client_not_ready`, do not use `games_connect` or edit the config — no game process or runtime claim exists. On macOS `SteamManaged`, GABS has already waited for Steam's configured-app subscription/install state and a successful process-local Steamworks API initialization, not merely its process or global-user connection. Reissue the original `games_start` request unchanged after Steam settles, preserving launch-input values from the original call rather than reconstructing them from diagnostics (GABS intentionally returns input names only).
- If `games_tool_detail` returns `bridge_pending` or `bridge_not_connected`, connect with `games_connect` (or start with `games_start`) instead of retrying discovery. If a tool is missing on a connected bridge, check the returned `candidates` first.
- If no bridge tools are listed, call `games_status` first, then `games_connect` if the game is running.
- If GABP disconnected, call `games_status` to inspect the last disconnect note, then `games_connect` after the bridge is ready.
- If `games_connect` returns `game_exited`, the tracked game process already terminated; restart with `games_start`.
- If a client rejected `tools/list`, check whether `stripOutputSchema` is enabled in GABS config.
- If stop or kill fails for launcher games, use `games_show` and fix `stopProcessName`.
