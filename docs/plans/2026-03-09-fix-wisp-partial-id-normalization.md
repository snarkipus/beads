# Wisp Partial ID Normalization Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Make `ResolvePartialID` accept `wisp-<hash>` shorthand and resolve it to the canonical stored ID under the configured repo prefix.

**Architecture:** Keep the existing resolution pipeline, but add a small normalization path for wisp shorthand before generic cross-prefix handling. Reuse the current exact-match and partial-match search flow so the fix stays narrow and does not change unrelated prefix semantics.

**Tech Stack:** Go, Go test, beads, internal storage test helpers

---

### Task 1: Prove the bug with the existing regression test

**Files:**
- Test: `internal/utils/id_parser_test.go`

**Step 1: Use the existing failing regression test**

The existing subtest already captures the bug:

```go
{
	name:     "wisp prefix with hash",
	input:    "wisp-t3st",
	expected: "bd-wisp-t3st",
}
```

**Step 2: Run test to verify it fails**

Run: `go test -run '^TestResolvePartialID_Wisp$' -v ./internal/utils`
Expected: FAIL in `wisp_prefix_with_hash` with `no issue found matching "wisp-t3st"`

**Step 3: Commit nothing yet**

Do not change code until the failing test output is observed.

### Task 2: Implement minimal wisp shorthand normalization

**Files:**
- Modify: `internal/utils/id_parser.go`
- Test: `internal/utils/id_parser_test.go`

**Step 1: Add a canonical wisp candidate before generic cross-prefix handling**

Implement logic in `ResolvePartialID` that recognizes input of the form `wisp-<hash>` and also tries `<configured-prefix>-wisp-<hash>` as an exact-match candidate.

Suggested shape:

```go
var exactCandidates []string
exactCandidates = append(exactCandidates, input)

if strings.HasPrefix(input, "wisp-") {
	canonicalWispID := prefixWithHyphen + input
	exactCandidates = append(exactCandidates, canonicalWispID)
}
```

Then run the existing exact-match lookup across candidates before falling back to substring search.

**Step 2: Keep cross-prefix behavior unchanged**

Do not alter `looksLikePrefixedID` semantics globally. The fix must be narrow to wisp shorthand so other cross-prefix IDs continue to resolve as they do today.

**Step 3: Reuse the current hash extraction flow**

Once the canonical wisp ID is chosen, continue using the existing `hashPart`, `SearchIssues`, and explicit ephemeral fallback logic.

### Task 3: Verify and land the fix

**Files:**
- Modify: `internal/utils/id_parser.go`
- Verify: `internal/utils/id_parser_test.go`

**Step 1: Run the focused test**

Run: `go test -run '^TestResolvePartialID_Wisp$' -v ./internal/utils`
Expected: PASS

**Step 2: Run the package tests**

Run: `go test ./internal/utils`
Expected: PASS

**Step 3: Run the full suite**

Run: `make test`
Expected: PASS

**Step 4: Update beads**

Run: `bd update bd-x6j --status closed --json` if `bd close` hits the known routing quirk.

**Step 5: Commit and push**

```bash
git add internal/utils/id_parser.go internal/utils/id_parser_test.go docs/plans/2026-03-09-fix-wisp-partial-id-normalization.md
git commit -m "fix(utils): normalize wisp partial IDs"
git push -u origin fix-wisp-partial-id-normalization
```
