# Changelog

## [Unreleased]

### Added

- **The editor can fill its parent (#91).** An editor with no `Width` or
  `Height` now takes the space its parent gives it, and follows resizes. A
  positive `Width` or `Height` still fixes that axis, so existing callers see no
  change. The new `EditorCfg.Sizing` field overrides this rule. The editor root
  is now a `gui.Stack`, and the cursor overlay is no longer a float.

### Changed

- **Bump go-gui v0.99.1 to v0.102.0 and go-glyph v1.29.2 to v1.31.0.** Also bump
  `golang.org/x/text` to v0.45.0, the indirect modules, and the pinned
  golangci-lint to v2.16.0.

## [v0.12.0] - 2026-10-12

### Changed

- **BREAKING: `EditorCfg.SizeBorder` takes a `gui.Border` (go-gui v0.82.0).**
  Bump go-gui v0.81.0 → v0.82.0. The field changed from `gui.Opt[float32]` to
  match the go-gui Cfg fields. Migration: `gui.Some[float32](0)` →
  `gui.NoBorder`, `gui.SomeF(1)` → `gui.BorderThin` (follows the theme),
  `gui.SomeF(n)` → `gui.BorderPx(n)`.

### Fixed

- **CJK and other composing input methods work again.** Bump go-gui to v0.88.1.
  The editor's focus container now sets `ContainerCfg.AcceptsTextInput`, so
  go-gui starts the platform input method (IME) while the editor holds focus.
  Before this, go-gui started the input method only for widgets with a built-in
  text shape, and composed text could not be typed into the editor (go-gui
  #999). A read-only editor does not set the flag.
- **Text being composed is visible.** The editor read the IME preedit every
  frame but never drew it, so a composition stayed invisible until it was
  committed. The preedit now draws at the caret, with a thin underline, a thick
  underline under the selected clause, and the input method's caret.
- **Unicode spaces insert.** Space in a Japanese input method sends U+3000
  IDEOGRAPHIC SPACE, which the editor dropped. Typed characters are now filtered
  with `unicode.IsGraphic` instead of `unicode.IsPrint`, so U+3000, NBSP and the
  other Unicode spaces insert.

## [v0.11.0] - 2026-09-21

### Changed

- Migrate mono rungs to go-gui semantic text roles (`M5` → `TextStyleCodeSmall`)
  and bump go-gui v0.77.0 → v0.78.0.
- **BREAKING: event callbacks take a single `gui.EventCtx`.** deps: bump go-gui
  to v0.52.0. Callbacks that took `(*gui.Layout, *gui.Event, *gui.Window)` now
  take `func(gui.EventCtx)`, exposing the three as `ctx.Layout`, `ctx.Event` and
  `ctx.Window`.
- **Consume-class callbacks are handled by default.** `OnClick`, `OnChar` and
  `OnFileDrop` are marked handled by dispatch before the callback runs. Five
  editor paths that previously fell through without consuming now say so
  explicitly with `ctx.Bubble()`: a read-only editor rejecting typed input (two
  paths), a non-printable character, a click before the first layout pass, and
  an empty file drop. Without those the editor would have swallowed Tab
  traversal and accelerators.
- Migration guide upstream: `docs/migration-eventctx.md` in go-gui.

## [v0.10.3] - 2026-05-24

- scroll: keep cursor 8px from horizontal viewport edge.
- deps: bump go-gui to v0.20.2, go-glyph to v1.8.0.

## v0.10.2 — 2026-05-17

- deps: bump go-gui to v0.19.1 (scroll phase bridge, context menu focus fix).
- deps: bump go-gui to v0.19.0, go-glyph to v1.7.1 (animation heartbeat, Metal
  autorelease fix).
- lint: use `slices.Backward` for reverse loops in undo and fold.

## v0.10.1 — 2026-05-01

- buffer/watcher: emit `WatchDeleted` once and unwatch missing paths.
- buffer/watcher: detect external edits by `(modTime, size)`.
- buffer/save: stream `(*Buffer).WriteTo` via `io.Copy`; surface short writes as
  `io.ErrShortWrite`.
- buffer/save: snapshot + recheck symlink target before atomic commit; fail on
  mid-save target changes.
- buffer: cut multiline insert allocations via in-place splice.

## v0.10.0 — 2026-04-30

- editor: harden `EditorCfg.Font` override. Empty `Family` borrows
  `theme.M5.Family`; NaN / Inf / non-positive `Size` borrows `theme.M5.Size`;
  oversized `Size` clamped to 1024. Prevents proportional-font fallback and
  huge-glyph allocations from hostile or partially-populated configs.
- editor: per-widget `Font` override (`EditorCfg.Font`) for callers that want a
  non-theme monospace style (e.g. npad uses SF Mono Terminal).
- deps: bump go-gui v0.12.5 → v0.17.0, go-glyph → v1.7.0; drop local `replace`
  directives now that go-gui carries the upstream `TextMeasurer` surface.

## v0.9.0

Initial tagged release.
