# CC-Connect Project Context

## What This Is

CC-Connect is a bridge service that connects AI coding agents with messaging platforms such as Feishu, Telegram, Discord, Slack, DingTalk, WeCom, QQ, and LINE. It lets users talk to their coding agent from the chat platform they already use while the Go service manages session routing, platform adapters, and agent adapters.

## Core Value

Give teams a single, reliable runtime that makes coding agents usable from chat platforms without rewriting platform-specific orchestration for each agent or transport.

## Requirements

### Validated

- [x] Route user messages between configured platforms and agent sessions through a shared core engine. - existing
- [x] Support multiple agent adapters and multiple messaging platform adapters through registry-based plugins. - existing
- [x] Expose management, webhook, bridge, and daemon capabilities around the same runtime. - existing

### Active

- [ ] Improve Feishu card-mode interaction flows so destructive and stateful actions refresh cards consistently instead of falling back to plain text replies.
- [ ] Keep `/model` switching feedback aligned with the existing card-driven UX patterns used elsewhere in the Feishu integration.

### Out of Scope

- Re-architecting the core plugin model. - Existing architecture is already established.
- Reworking non-Feishu platforms for this quick task. - The current need is scoped to Feishu card mode.

## Key Decisions

| Decision | Rationale | Outcome |
|----------|-----------|---------|
| Treat this repository as a brownfield GSD project | The codebase already exists and has a generated codebase map under `.planning/codebase/` | Accepted |
| Use minimal planning scaffolding first, then run quick tasks normally | Quick workflow requires `.planning` project files before task orchestration can proceed | Accepted |

## Evolution

This document evolves at phase transitions and milestone boundaries.

**After each phase transition** (via `/gsd-transition`):
1. Requirements invalidated? -> Move to Out of Scope with reason
2. Requirements validated? -> Move to Validated with phase reference
3. New requirements emerged? -> Add to Active
4. Decisions to log? -> Add to Key Decisions
5. "What This Is" still accurate? -> Update if drifted

**After each milestone** (via `/gsd-complete-milestone`):
1. Full review of all sections
2. Core Value check - still the right priority?
3. Audit Out of Scope - reasons still valid?
4. Update context with current state

---
*Last updated: 2026-04-10 after initialization*
