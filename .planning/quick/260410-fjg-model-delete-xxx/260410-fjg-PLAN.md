---
phase: quick-260410-fjg-model-delete-xxx
plan: 01
type: execute
wave: 1
depends_on: []
files_modified:
  - core/engine.go
  - core/i18n.go
  - core/engine_test.go
  - platform/feishu/feishu.go
  - platform/feishu/platform_test.go
autonomous: true
requirements:
  - runtime-ux-feishu-card
  - runtime-ux-model-card
must_haves:
  truths:
    - "飞书卡片模式下点击 /model 新模型后，原卡片会立即刷新为“正在切换中”状态。"
    - "模型切换完成后，同一张卡片会刷新为“模型已切换为 xxx”，而不是额外发送文本回复。"
    - "模型切换失败时，同一张卡片会刷新为失败结果，用户不会停留在无结果的 loading/toast 状态。"
  artifacts:
    - path: core/engine.go
      provides: "/model 卡片切换的异步状态流转与结果刷新"
    - path: core/i18n.go
      provides: "模型切换中/成功/失败卡片文案的多语言定义"
    - path: platform/feishu/feishu.go
      provides: "Feishu act:/model 回调返回卡片刷新而非 toast-only"
    - path: core/engine_test.go
      provides: "核心异步模型切换回归测试"
    - path: platform/feishu/platform_test.go
      provides: "Feishu 卡片回调回归测试"
  key_links:
    - from: platform/feishu/feishu.go
      to: core/engine.go
      via: cardNavHandler on act:/model
      pattern: "act:/model.*handleCardNav"
    - from: core/engine.go
      to: platform/feishu/card.go
      via: CardRefresher.RefreshCard
      pattern: "RefreshCard"
---

<objective>
让飞书卡片模式下的 `/model` 切换体验与 `/delete` 一样走“卡片即时刷新 → 异步完成后原位更新结果”的流程。

Purpose: 消除当前 `/model` 选择后只发文本回复的割裂体验，统一 Feishu card-mode 的状态型操作反馈。
Output: 一个可执行的单计划实现，覆盖核心异步状态、Feishu 回调接线、以及回归测试。
</objective>

<execution_context>
@/Users/qiuwen/Documents/cc-connect/AGENTS.md
</execution_context>

<context>
@.planning/PROJECT.md
@.planning/STATE.md
@.planning/ROADMAP.md
@core/engine.go
@core/i18n.go
@core/interfaces.go
@platform/feishu/feishu.go
@platform/feishu/card.go
@core/engine_test.go
@platform/feishu/platform_test.go

<interfaces>
From core/interfaces.go:

```go
type CardNavigationHandler func(action string, sessionKey string) *Card

type CardRefresher interface {
    RefreshCard(ctx context.Context, sessionKey string, card *Card) error
}
```

From core/engine.go:

```go
func (e *Engine) handleCardNav(action string, sessionKey string) *Card
func (e *Engine) executeCardAction(cmd, args, sessionKey string)
func (e *Engine) renderModelCard(sessionKey string) *Card
```

Today `executeCardAction("/model", ...)` switches immediately, clears session state, and returns the normal model card on rerender. `platform/feishu/feishu.go` also special-cases `act:/model` to dispatch a text command asynchronously and only returns a toast:

```go
if strings.HasPrefix(actionVal, "act:/model ") {
    go p.handler(... Content: cmdText ...)
    return &callback.CardActionTriggerResponse{Toast: ..."正在切换模型"...}, nil
}
```

The new implementation should stop relying on that toast-only path and instead mirror the delete-mode pattern: immediate switching card, then `RefreshCard(...)` with final result.
</interfaces>
</context>

<tasks>

<task type="auto" tdd="true">
  <name>Task 1: Add async /model card state and in-place result refresh in core</name>
  <files>core/engine.go, core/i18n.go, core/engine_test.go</files>
  <behavior>
    - Test 1: `act:/model switch 1` returns a “switching” card immediately, then refreshes to a result card containing the resolved target model.
    - Test 2: workspace-scoped `/model` card actions only mutate the workspace agent/session state, matching existing workspace behavior.
    - Test 3: if model switching fails, the final refreshed card shows failure copy instead of leaving the user on loading state.
  </behavior>
  <action>Refactor the `/model` card-action path in `core/engine.go` to follow the existing `/delete-mode` async refresh pattern, but keep direct text-command `/model switch ...` behavior unchanged outside card navigation. Add a lightweight model-switch state on `interactiveState` (separate from delete-mode), store the selected/resolved target model, render a dedicated “switching” card immediately, then finish the actual switch in a background goroutine that reuses `switchModelOnAgent`, session reset, and workspace-aware cleanup. After completion, render a final result card that says “模型已切换为 xxx” on success or the localized failure message on error. Add any new user-facing copy to `core/i18n.go` for all supported languages; do not leave hardcoded Chinese/English strings in core.</action>
  <verify>
    <automated>go test ./core -run 'TestHandleCardNav_Model|TestExecuteCardAction_Model|TestModelCard' -count=1</automated>
  </verify>
  <done>Core card navigation can produce a switching card and later refresh it to success/failure for `/model`, with regression tests covering the async flow and workspace context.</done>
</task>

<task type="auto" tdd="true">
  <name>Task 2: Wire Feishu act:/model callbacks to return cards instead of toast-only replies</name>
  <files>platform/feishu/feishu.go, platform/feishu/platform_test.go</files>
  <behavior>
    - Test 1: Feishu `act:/model switch 1` callback returns a card payload for immediate refresh, not only a toast.
    - Test 2: the callback stores the originating card message ID so the later async `RefreshCard` call can patch the same card.
    - Test 3: delete-mode toggle keeps its current toast-only optimization and is not regressed by the `/model` change.
  </behavior>
  <action>Remove the current Feishu special-case that converts `act:/model` into an async text command plus toast-only response. Route model actions through the normal `cardNavHandler` path so core can render the immediate switching card and own the async completion flow. Before returning the callback response, keep tracking `messageID` in `cardActionMsgIDs` for this session so the final `CardRefresher.RefreshCard(...)` updates the same Feishu card in place. Preserve existing delete-mode toggle behavior and other card actions. Add focused platform tests proving `/model` now returns a card update and still preserves message tracking for later refresh.</action>
  <verify>
    <automated>go test ./platform/feishu -run 'TestInteractivePlatform_.*Model.*|TestInteractivePlatform_.*delete.*' -count=1</automated>
  </verify>
  <done>Feishu `/model` card actions immediately refresh the card, keep the card message ID for patching, and no longer depend on a separate plain-text reply path.</done>
</task>

</tasks>

<threat_model>
## Trust Boundaries

| Boundary | Description |
|----------|-------------|
| Feishu card callback → engine action parser | Untrusted callback payload chooses which model-switch action runs |
| Engine async completion → Feishu Patch API | Final model-switch result is pushed back onto an existing message |

## STRIDE Threat Register

| Threat ID | Category | Component | Disposition | Mitigation Plan |
|-----------|----------|-----------|-------------|-----------------|
| T-quick-model-01 | T | `act:/model` parsing in `core/engine.go` | mitigate | Reuse existing `parseModelSwitchArgs`, `resolveModelSwitchTarget`, and `AvailableModels` lookup so arbitrary callback values cannot bypass normal model validation. |
| T-quick-model-02 | R | async model-switch result refresh | mitigate | Keep session/message correlation via `sessionKey` + tracked Feishu `messageID`, and cover with regression tests that the final card refresh targets the same originating card. |
| T-quick-model-03 | I | model-switch result text | accept | Result only exposes selected model name and localized status; no secrets or sensitive session content are surfaced. |
</threat_model>

<verification>
- `go test ./core -run 'TestHandleCardNav_Model|TestExecuteCardAction_Model|TestModelCard' -count=1`
- `go test ./platform/feishu -run 'TestInteractivePlatform_.*Model.*|TestInteractivePlatform_.*delete.*' -count=1`
- Optional final confidence check: `go test ./...`
</verification>

<success_criteria>
- In Feishu card mode, selecting a model from `/model` immediately replaces the card content with a switching state.
- When the switch finishes, the same card is patched to a success/failure result card without sending a separate plain-text “model switched” reply.
- Existing `/delete-mode` card flow and workspace-scoped `/model` behavior remain covered by automated regression tests.
</success_criteria>

<output>
After completion, summarize the implemented quick task in `.planning/quick/260410-fjg-model-delete-xxx/260410-fjg-SUMMARY.md`.
</output>
