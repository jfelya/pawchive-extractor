# Telegram bot for Pawchive Extractor — planning brief

Status: **implemented** (2026-11-26). This document is kept as the original
brief; current usage lives in `docs/TELEGRAM-BOT.md`.
Audience: the AI agent working in this repository.
Goal of this document: give you the verified context and the constraints, so you
can produce an implementation plan for the owner to approve.

---

## 1. What the owner wants

Run long downloads from the phone instead of sitting at the desktop app:

- Send a creator URL or a post URL to a Telegram bot.
- The bot queues the work on this PC, downloads with the existing engine, and
  reports progress.
- When the batch ends, one summary: how many posts, files, bytes, duplicates
  skipped, failures.
- Small set of commands: queue, status, pause/resume.

The bot is an extra frontend. The desktop app must keep working exactly as it
does today.

## 2. Verified facts about this repository

Do not re-derive these; verify only if something looks stale.

- `main.go` (repo root) is the Wails bootstrap; it embeds `frontend/`.
- `app.go` — 1,023 lines — is the orchestration layer bound to Wails. It holds:
  config load/save (`config.json` next to the app directory), the dedupe index
  (`idx`), post/creator lookup, and the download orchestration
  (`downloadPost`, `downloadSelected`, `downloadOne`, `fetchBest`), with progress
  reported through Wails runtime events (`progressFn`).
- Reusable packages live under `internal/`:
  - `pawchive/` — HTTP client, models, rate limiting.
  - `resolve/` — picks the best available resolution.
  - `download/` — the actual transfer, with progress callbacks.
  - `naming/` — file/folder naming rules.
  - `imageproc/` — WebP conversion (`cwebp.exe` embedded, SHA-256 pinned).
  - `store/` — dedupe index (records keyed by service/path, hashes, batch ops).
  - `winproc/` — Windows process helpers.
- Tests already exist for `download`, `imageproc`, `naming`, `pawchive`,
  `resolve`, `store`, and `app_test.go` at the root.
- `cmd/probe/` is a small standalone utility — precedent for adding another
  `cmd/` entrypoint.
- `build.ps1` produces the portable `PawchiveExtractor.exe`.

## 3. Architecture the plan should target

```
internal/core/     headless: config, index, queue, download orchestration
main.go            Wails app (unchanged behaviour)
cmd/bot/           Telegram bot process
```

- Extract the orchestration from `app.go` into `internal/core`, replacing Wails
  event calls with a plain progress callback.
- `app.go` becomes a thin Wails adapter over `core`.
- `cmd/bot` is a thin Telegram adapter over the same `core`.
- Business logic exists once, in `core`. The bot must not reimplement naming,
  dedupe, resolution choice, or WebP conversion.

## 4. Constraints

- **Read-only on the remote site**: keep using the existing HTTP/JSON client.
  Never render the site or execute its JavaScript.
- **No destructive commands from chat**: no delete, no clear-index, no arbitrary
  paths. Cleanup stays in the UI.
- **Allowlist**: only the owner's chat id; ignore and log anything else.
- **Secrets**: token and chat id outside the repo (DPAPI or environment);
  committed example config only.
- **One writer for the index**: if the desktop app is open, the bot must not
  write the index concurrently. Propose a concrete rule (file lock, or bot
  refuses to run while the app is open, or single-writer queue).
- **Runs on this PC**: if it is off or asleep, nothing downloads. State this in
  the bot's own status output.
- **Same delivery style as the rest of the owner's tools**: portable binary, no
  installer, no public ports (Telegram long polling only).

## 5. What the plan must cover

1. **Core extraction**: exact functions moved, new signatures, how progress and
   cancellation flow, what stays in `app.go`, and how existing tests are kept
   green.
2. **Queue**: where it lives, how it survives a restart, one worker or several,
   ordering, pause/resume semantics.
3. **Bot surface**: commands and replies, with the exact text of each. Include
   `/help` and a status that answers "what is happening now".
4. **Index sharing**: the chosen single-writer rule, and what happens when both
   processes are open.
5. **Errors and retries**: rate limits (`429` + `retry_after`), partial failures,
   what the summary reports.
6. **Security**: allowlist, argument validation, what is explicitly refused.
7. **Testing**: unit tests for the new `core` seams, plus a dry-run mode for the
   bot that exercises the router without network access.
8. **Rollout**: phased steps, each one shippable, with a check that the desktop
   app still builds and behaves the same after every phase.
9. **Risks and effort**: what is risky, what is mechanical, and an estimate.

## 6. Out of scope

- Following creators automatically or polling for new posts.
- Downloading on a schedule.
- Any UI in the bot beyond text replies and a couple of inline buttons.
- Deleting, moving, or reorganising existing files from chat.
- A Linux/VPS build.

## 7. Definition of done (for the eventual implementation)

- Send a post URL from the phone → files land in the configured folder, exactly
  where the desktop app would put them, with the same dedupe behaviour.
- Send a creator URL → all missing posts queue and complete.
- `/cola` and `/estado` answer truthfully at any moment.
- Killing the bot mid-batch loses nothing: on restart the queue resumes.
- The desktop app behaves identically before and after the refactor.
- No secret in the repository, no command that can delete data.

## 8. Open questions for the owner

Ask these in the plan, with a recommended answer for each:

1. Should the bot and the app share one index, or should the bot keep its own?
2. When both are open, who wins — the app, or the bot?
3. Default download folder for bot-queued work: same as the app, or a separate
   one?
4. Should the summary include a per-post list, or only totals?
