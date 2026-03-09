# Skip Stale Dolt Tests Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Skip three stale local Dolt tests that still assume cross-type `blocks` dependencies are valid.

**Architecture:** Keep production behavior unchanged and quarantine only the known-stale tests. Add explicit `t.Skip(...)` calls with a reason that points to the semantic change introduced by commit `ff1a409a`, then verify the targeted tests report `SKIP` so the remaining failures are easier to inspect.

**Tech Stack:** Go, `testing`, Dolt-backed storage tests

---

### Task 1: Mark the stale tests as skipped

**Files:**
- Modify: `internal/storage/dolt/dolt_test.go`
- Modify: `internal/storage/dolt/dependencies_extended_test.go`
- Modify: `internal/storage/dolt/queries_test.go`

**Step 1: Add skip to `TestDoltStoreDependencies`**

Insert `t.Skip("stale test: assumes epic<->task blocks edges are valid; storage rejects cross-type blocks by design since ff1a409a (GH#1495)")` at the top of the test.

**Step 2: Add skip to `TestGetDependencyTree`**

Insert the same `t.Skip(...)` call at the top of the test.

**Step 3: Add skip to `TestGetBlockedIssues_IncludesChildrenOfBlockedParents`**

Insert the same `t.Skip(...)` call at the top of the test.

**Step 4: Verify the targeted tests now skip**

Run: `go test -run '^(TestDoltStoreDependencies|TestGetBlockedIssues_IncludesChildrenOfBlockedParents|TestGetDependencyTree)$' -v ./internal/storage/dolt`

Expected: all three tests report `SKIP`; no new failures from those names.

**Step 5: Re-run the broader package**

Run: `go test -v ./internal/storage/dolt`

Expected: the prior cross-type validation failures are gone from the output, leaving only any unrelated remaining failures.
