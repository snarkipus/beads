package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// setupTestRepo creates a temporary git repository for testing.
func setupTestRepo(t *testing.T) (repoPath string, cleanup func()) {
	t.Helper()
	tmpDir := t.TempDir()
	repoPath = filepath.Join(tmpDir, "test-repo")
	if err := os.MkdirAll(repoPath, 0750); err != nil {
		t.Fatalf("Failed to create test repo directory: %v", err)
	}
	cmd := exec.Command("git", "init")
	cmd.Dir = repoPath
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Failed to init git repo: %v\nOutput: %s", err, string(output))
	}
	cmd = exec.Command("git", "config", "user.email", "test@example.com")
	cmd.Dir = repoPath
	_ = cmd.Run()
	cmd = exec.Command("git", "config", "user.name", "Test User")
	cmd.Dir = repoPath
	_ = cmd.Run()
	beadsDir := filepath.Join(repoPath, ".beads")
	_ = os.MkdirAll(beadsDir, 0750)
	_ = os.WriteFile(filepath.Join(beadsDir, "test.jsonl"), []byte("test data\n"), 0644)
	_ = os.WriteFile(filepath.Join(repoPath, "other.txt"), []byte("other data\n"), 0644)
	cmd = exec.Command("git", "add", ".")
	cmd.Dir = repoPath
	_ = cmd.Run()
	cmd = exec.Command("git", "commit", "-m", "Initial commit")
	cmd.Dir = repoPath
	_, _ = cmd.CombinedOutput()
	cleanup = func() {}
	return repoPath, cleanup
}

func setupBareTestRepo(t *testing.T) (repoPath string, cleanup func()) {
	t.Helper()
	tmpDir := t.TempDir()
	repoPath = filepath.Join(tmpDir, "test-repo.git")
	cmd := exec.Command("git", "init", "--bare", repoPath)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Failed to init bare git repo: %v\nOutput: %s", err, string(output))
	}
	return repoPath, func() {}
}

func assertRevParseFails(t *testing.T, dir string) {
	t.Helper()
	cmd := exec.Command("git", "rev-parse", "--git-dir", "--git-common-dir", "--show-toplevel")
	cmd.Dir = dir
	if err := cmd.Run(); err == nil {
		t.Fatal("expected git rev-parse to fail, but it succeeded")
	}
}

func TestGetGitHooksDirTildeExpansion(t *testing.T) {
	// Use an explicit temporary HOME so tilde expansion is deterministic
	// regardless of the environment (CI, containers, overridden HOME, etc.).
	fakeHome := t.TempDir()

	tests := []struct {
		name      string
		hooksPath string
		// wantDir is either an absolute path or "REPO_RELATIVE:" prefix
		// meaning the expected path is relative to the subtest's repo root.
		wantDir string
	}{
		{
			name:      "tilde with forward slash",
			hooksPath: "~/.githooks",
			wantDir:   filepath.Join(fakeHome, ".githooks"),
		},
		{
			name:      "tilde with backslash",
			hooksPath: `~\.githooks`,
			wantDir:   filepath.Join(fakeHome, ".githooks"),
		},
		{
			name:      "bare tilde",
			hooksPath: "~",
			wantDir:   fakeHome,
		},
		{
			name:      "relative path without tilde",
			hooksPath: ".beads/hooks",
			wantDir:   "REPO_RELATIVE:.beads/hooks",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Each subtest gets its own repo to avoid git config corruption.
			// Setting core.hooksPath to a backslash-tilde path (e.g. ~\.githooks)
			// causes all subsequent git commands to fail with "failed to expand
			// user dir", and even `git config --unset` cannot recover.
			//
			// IMPORTANT: setupTestRepo must run BEFORE overriding HOME, because
			// git init/commit need the real HOME for global config access
			// (e.g. safe.directory on CI). Overriding HOME too early causes
			// git config to fail with exit status 128 on some environments.
			subRepoPath, subCleanup := setupTestRepo(t)
			defer subCleanup()

			// Override HOME after repo setup so tilde expansion resolves
			// to fakeHome deterministically for the code under test.
			origHome := os.Getenv("HOME")
			os.Setenv("HOME", fakeHome)
			t.Cleanup(func() {
				if origHome != "" {
					os.Setenv("HOME", origHome)
				} else {
					os.Unsetenv("HOME")
				}
			})

			ResetCaches()

			cmd := exec.Command("git", "config", "core.hooksPath", tt.hooksPath)
			cmd.Dir = subRepoPath
			if err := cmd.Run(); err != nil {
				t.Skipf("git config rejected core.hooksPath %q: %v", tt.hooksPath, err)
			}

			originalDir, err := os.Getwd()
			if err != nil {
				t.Fatalf("Failed to get working directory: %v", err)
			}
			if err := os.Chdir(subRepoPath); err != nil {
				t.Fatalf("Failed to chdir to test repo: %v", err)
			}
			t.Cleanup(func() { os.Chdir(originalDir) })

			gotDir, err := GetGitHooksDir()
			if err != nil {
				t.Fatalf("GetGitHooksDir() returned error: %v", err)
			}

			wantDir := tt.wantDir
			const repoRelPrefix = "REPO_RELATIVE:"
			if len(wantDir) > len(repoRelPrefix) && wantDir[:len(repoRelPrefix)] == repoRelPrefix {
				wantDir = filepath.Join(subRepoPath, wantDir[len(repoRelPrefix):])
			}

			// On macOS, /var is a symlink to /private/var, so we need to resolve
			// symlinks before comparing paths for equality.
			gotDirResolved, _ := filepath.EvalSymlinks(gotDir)
			wantDirResolved, _ := filepath.EvalSymlinks(wantDir)
			if gotDirResolved != wantDirResolved {
				t.Errorf("GetGitHooksDir() = %q (resolved: %q), want %q (resolved: %q)",
					gotDir, gotDirResolved, wantDir, wantDirResolved)
			}
		})
	}
}

func TestGetGitDirWithBrokenHookTildeConfigFallback(t *testing.T) {
	fakeHome := t.TempDir()
	subRepoPath, cleanup := setupTestRepo(t)
	defer cleanup()

	origHome := os.Getenv("HOME")
	os.Setenv("HOME", fakeHome)
	t.Cleanup(func() {
		if origHome != "" {
			os.Setenv("HOME", origHome)
		} else {
			os.Unsetenv("HOME")
		}
	})

	ResetCaches()

	cmd := exec.Command("git", "config", "core.hooksPath", `~\.githooks`)
	cmd.Dir = subRepoPath
	if err := cmd.Run(); err != nil {
		t.Skipf("git config rejected broken hooksPath fixture: %v", err)
	}
	assertRevParseFails(t, subRepoPath)

	originalDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("Failed to get working directory: %v", err)
	}
	if err := os.Chdir(subRepoPath); err != nil {
		t.Fatalf("Failed to chdir to test repo: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(originalDir) })

	gotGitDir, err := GetGitDir()
	if err != nil {
		t.Fatalf("GetGitDir() returned error: %v", err)
	}

	wantGitDir := filepath.Join(subRepoPath, ".git")
	gotResolved, _ := filepath.EvalSymlinks(gotGitDir)
	wantResolved, _ := filepath.EvalSymlinks(wantGitDir)
	if gotResolved != wantResolved {
		t.Fatalf("GetGitDir() = %q (resolved: %q), want %q (resolved: %q)", gotGitDir, gotResolved, wantGitDir, wantResolved)
	}
}

func TestGetGitContextFallbackInWorktree(t *testing.T) {
	fakeHome := t.TempDir()
	mainRepoPath, cleanup := setupTestRepo(t)
	defer cleanup()
	worktreePath := filepath.Join(t.TempDir(), "worktree")

	cmd := exec.Command("git", "worktree", "add", worktreePath)
	cmd.Dir = mainRepoPath
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Failed to create worktree: %v\nOutput: %s", err, string(output))
	}

	origHome := os.Getenv("HOME")
	os.Setenv("HOME", fakeHome)
	t.Cleanup(func() {
		if origHome != "" {
			os.Setenv("HOME", origHome)
		} else {
			os.Unsetenv("HOME")
		}
	})

	ResetCaches()

	cmd = exec.Command("git", "config", "core.hooksPath", `~\.githooks`)
	cmd.Dir = mainRepoPath
	if err := cmd.Run(); err != nil {
		t.Skipf("git config rejected broken hooksPath fixture: %v", err)
	}
	assertRevParseFails(t, worktreePath)

	originalDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("Failed to get working directory: %v", err)
	}
	if err := os.Chdir(worktreePath); err != nil {
		t.Fatalf("Failed to chdir to worktree: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(originalDir) })

	gitDir, err := GetGitDir()
	if err != nil {
		t.Fatalf("GetGitDir() returned error: %v", err)
	}
	commonDir, err := GetGitCommonDir()
	if err != nil {
		t.Fatalf("GetGitCommonDir() returned error: %v", err)
	}
	mainRepoRoot, err := GetMainRepoRoot()
	if err != nil {
		t.Fatalf("GetMainRepoRoot() returned error: %v", err)
	}
	if !IsWorktree() {
		t.Fatal("IsWorktree() = false, want true")
	}

	gitFile, err := os.ReadFile(filepath.Join(worktreePath, ".git"))
	if err != nil {
		t.Fatalf("Failed to read worktree .git file: %v", err)
	}
	gitDirPrefix := "gitdir: "
	gitDirText := string(gitFile)
	if !strings.HasPrefix(gitDirText, gitDirPrefix) {
		t.Fatalf("unexpected .git file contents: %q", gitDirText)
	}
	wantGitDir := strings.TrimSpace(gitDirText[len(gitDirPrefix):])
	wantCommonDir := filepath.Join(mainRepoPath, ".git")

	if gitDir != wantGitDir {
		t.Fatalf("GetGitDir() = %q, want %q", gitDir, wantGitDir)
	}
	if commonDir != wantCommonDir {
		t.Fatalf("GetGitCommonDir() = %q, want %q", commonDir, wantCommonDir)
	}
	if mainRepoRoot != mainRepoPath {
		t.Fatalf("GetMainRepoRoot() = %q, want %q", mainRepoRoot, mainRepoPath)
	}
}

func TestGetGitCommonDirFallbackInBareRepo(t *testing.T) {
	bareRepoPath, cleanup := setupBareTestRepo(t)
	defer cleanup()

	ResetCaches()
	assertRevParseFails(t, bareRepoPath)

	originalDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("Failed to get working directory: %v", err)
	}
	if err := os.Chdir(bareRepoPath); err != nil {
		t.Fatalf("Failed to chdir to bare repo: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(originalDir) })

	gitDir, err := GetGitDir()
	if err != nil {
		t.Fatalf("GetGitDir() returned error: %v", err)
	}
	commonDir, err := GetGitCommonDir()
	if err != nil {
		t.Fatalf("GetGitCommonDir() returned error: %v", err)
	}
	mainRepoRoot, err := GetMainRepoRoot()
	if err != nil {
		t.Fatalf("GetMainRepoRoot() returned error: %v", err)
	}
	if IsWorktree() {
		t.Fatal("IsWorktree() = true, want false")
	}

	if gitDir != bareRepoPath {
		t.Fatalf("GetGitDir() = %q, want %q", gitDir, bareRepoPath)
	}
	if commonDir != bareRepoPath {
		t.Fatalf("GetGitCommonDir() = %q, want %q", commonDir, bareRepoPath)
	}
	if mainRepoRoot != bareRepoPath {
		t.Fatalf("GetMainRepoRoot() = %q, want %q", mainRepoRoot, bareRepoPath)
	}
}

func TestGetMainRepoRootFallbackInBareRepoWorktree(t *testing.T) {
	fakeHome := t.TempDir()
	bareRepoPath, cleanup := setupBareTestRepo(t)
	defer cleanup()
	worktreePath := filepath.Join(t.TempDir(), "worktree")

	cmd := exec.Command("git", "--git-dir", bareRepoPath, "worktree", "add", worktreePath)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Failed to create bare worktree: %v\nOutput: %s", err, string(output))
	}

	origHome := os.Getenv("HOME")
	os.Setenv("HOME", fakeHome)
	t.Cleanup(func() {
		if origHome != "" {
			os.Setenv("HOME", origHome)
		} else {
			os.Unsetenv("HOME")
		}
	})

	ResetCaches()

	cmd = exec.Command("git", "config", "core.hooksPath", `~\.githooks`)
	cmd.Dir = bareRepoPath
	if err := cmd.Run(); err != nil {
		t.Skipf("git config rejected broken hooksPath fixture: %v", err)
	}
	assertRevParseFails(t, worktreePath)

	originalDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("Failed to get working directory: %v", err)
	}
	if err := os.Chdir(worktreePath); err != nil {
		t.Fatalf("Failed to chdir to worktree: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(originalDir) })

	mainRepoRoot, err := GetMainRepoRoot()
	if err != nil {
		t.Fatalf("GetMainRepoRoot() returned error: %v", err)
	}
	if !IsWorktree() {
		t.Fatal("IsWorktree() = false, want true")
	}
	if mainRepoRoot != bareRepoPath {
		t.Fatalf("GetMainRepoRoot() = %q, want %q", mainRepoRoot, bareRepoPath)
	}
}

func setupSeparateGitDirWorktree(t *testing.T) (mainRepoPath, separateGitDir, worktreePath string) {
	t.Helper()
	tmpDir := t.TempDir()
	mainRepoPath = filepath.Join(tmpDir, "main")
	separateGitDir = filepath.Join(tmpDir, "gitdir")
	worktreePath = filepath.Join(tmpDir, "worktree")

	cmd := exec.Command("git", "init", "--separate-git-dir", separateGitDir, mainRepoPath)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Failed to init repo with separate git dir: %v\nOutput: %s", err, string(output))
	}
	cmd = exec.Command("git", "config", "user.email", "test@example.com")
	cmd.Dir = mainRepoPath
	_ = cmd.Run()
	cmd = exec.Command("git", "config", "user.name", "Test User")
	cmd.Dir = mainRepoPath
	_ = cmd.Run()
	if err := os.WriteFile(filepath.Join(mainRepoPath, "file.txt"), []byte("data\n"), 0644); err != nil {
		t.Fatalf("Failed to write test file: %v", err)
	}
	cmd = exec.Command("git", "add", "file.txt")
	cmd.Dir = mainRepoPath
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Failed to git add: %v\nOutput: %s", err, string(output))
	}
	cmd = exec.Command("git", "commit", "-m", "init")
	cmd.Dir = mainRepoPath
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Failed to git commit: %v\nOutput: %s", err, string(output))
	}
	cmd = exec.Command("git", "--git-dir", separateGitDir, "--work-tree", mainRepoPath, "worktree", "add", worktreePath)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Failed to create separate-git-dir worktree: %v\nOutput: %s", err, string(output))
	}

	return mainRepoPath, separateGitDir, worktreePath
}

func TestGetMainRepoRootWithSeparateGitDirWorktree(t *testing.T) {
	mainRepoPath, _, worktreePath := setupSeparateGitDirWorktree(t)

	ResetCaches()

	originalDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("Failed to get working directory: %v", err)
	}
	if err := os.Chdir(worktreePath); err != nil {
		t.Fatalf("Failed to chdir to worktree: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(originalDir) })

	mainRepoRoot, err := GetMainRepoRoot()
	if err == nil {
		t.Fatalf("GetMainRepoRoot() = %q, want error for separate-git-dir worktree based on %q", mainRepoRoot, mainRepoPath)
	}
	if !IsWorktree() {
		t.Fatal("IsWorktree() = false, want true")
	}
}

func TestGetMainRepoRootWithSeparateGitDirWorktreeFallback(t *testing.T) {
	fakeHome := t.TempDir()
	mainRepoPath, _, worktreePath := setupSeparateGitDirWorktree(t)

	origHome := os.Getenv("HOME")
	os.Setenv("HOME", fakeHome)
	t.Cleanup(func() {
		if origHome != "" {
			os.Setenv("HOME", origHome)
		} else {
			os.Unsetenv("HOME")
		}
	})

	ResetCaches()

	cmd := exec.Command("git", "config", "core.hooksPath", `~\.githooks`)
	cmd.Dir = mainRepoPath
	if err := cmd.Run(); err != nil {
		t.Skipf("git config rejected broken hooksPath fixture: %v", err)
	}
	assertRevParseFails(t, worktreePath)

	originalDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("Failed to get working directory: %v", err)
	}
	if err := os.Chdir(worktreePath); err != nil {
		t.Fatalf("Failed to chdir to worktree: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(originalDir) })

	mainRepoRoot, err := GetMainRepoRoot()
	if err == nil {
		t.Fatalf("GetMainRepoRoot() = %q, want error for separate-git-dir worktree based on %q", mainRepoRoot, mainRepoPath)
	}
	if !IsWorktree() {
		t.Fatal("IsWorktree() = false, want true")
	}
}
