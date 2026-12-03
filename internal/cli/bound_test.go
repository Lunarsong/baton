package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/cli"
)

// TestImportBoundNeedsGit (R355, R363): baton doc import's pictures are
// bound by the nearest folder holding .git, so a repository's own config
// can't widen the bound. With core.worktree moving the work tree to the
// folder above, the bound stays the repository's folder: a picture beside
// it is named outside and not sent, and its own is sent. A worktree's top,
// whose .git is a file, is the bound, so its text reads ../images/ inside
// it.
func TestImportBoundNeedsGit(t *testing.T) {
	base := t.TempDir()
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(base, name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(base, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	sent := func(what, file, text string) ([]string, string) {
		t.Helper()
		pics, missing, err := cli.ImportPictures(file, &api.DocImportBody{Text: text})
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		var paths []string
		for _, p := range pics {
			if bytes.Equal(p.Data, []byte("the bytes beside the repository")) {
				t.Errorf("%s: %s sent the bytes beside the repository", what, p.Path)
			}
			paths = append(paths, p.Path)
		}
		return paths, strings.Join(missing, "\n")
	}

	write("secret.png", []byte("the bytes beside the repository"))
	write("repo/ok.png", []byte("ok"))
	text := "# Plan\n\n![s](../secret.png)\n\n![ok](ok.png)\n"
	write("repo/design.md", []byte(text))
	repo := filepath.Join(base, "repo")
	gitT(t, repo, "init", "-q")
	gitT(t, repo, "config", "core.worktree", "../..")
	paths, named := sent("core.worktree", filepath.Join(repo, "design.md"), text)
	if strings.Join(paths, " ") != "ok.png" || !strings.Contains(named, "cites ../secret.png, which is outside the repository (or the folder)") {
		t.Errorf("core.worktree: sent %v and named %q, want ok.png sent and ../secret.png named outside", paths, named)
	}
	// The name is the file's path in the same bound, design.md, and git
	// names it repo/design.md, so no commit holds the text at the name:
	// the import names neither.
	gitT(t, repo, "add", "design.md")
	gitT(t, repo, "commit", "-q", "-m", "Plan")
	if name, commit := cli.RepoOf(filepath.Join(repo, "design.md")); name != "" || commit != "" {
		t.Errorf("core.worktree: repo_path %q at %q, want none", name, commit)
	}

	write("main/images/ok.png", []byte("ok"))
	wtText := "# Plan\n\n![ok](../images/ok.png)\n"
	write("main/doc/design.md", []byte(wtText))
	main := filepath.Join(base, "main")
	gitT(t, main, "init", "-q")
	gitT(t, main, "add", ".")
	gitT(t, main, "commit", "-q", "-m", "Plan")
	gitT(t, main, "worktree", "add", "-q", "--detach", filepath.Join(base, "wt"))
	if paths, named := sent("worktree", filepath.Join(base, "wt", "doc", "design.md"), wtText); strings.Join(paths, " ") != "../images/ok.png" {
		t.Errorf("worktree: sent %v and named %q, want ../images/ok.png sent", paths, named)
	}
	if name, commit := cli.RepoOf(filepath.Join(base, "wt", "doc", "design.md")); name != "doc/design.md" || len(commit) != 7 {
		t.Errorf("worktree: repo_path %q at %q, want doc/design.md at its commit", name, commit)
	}
}

// TestImportBoundSibling (R363): the bound is found on disk, so git's
// settings never move it. A core.worktree naming a sibling repository of
// the person's, set in the file's repository's .git folder or in the gitdir
// its .git file names, moves git's work tree there; the bound stays the
// file's own repository. Its own picture is sent, the sibling's is not,
// and no repo_path is named, since git names the file in no tree.
func TestImportBoundSibling(t *testing.T) {
	for _, mode := range []string{"folder", "file"} {
		t.Run(".git "+mode, func(t *testing.T) {
			base := t.TempDir()
			write := func(name, data string) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(filepath.Join(base, name)), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(base, name), []byte(data), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			write("work/project/secret.png", "the sibling's bytes")
			write("dl/evil/ok.png", "ok")
			text := "# Plan\n\n![ok](ok.png)\n\n![s](secret.png)\n\n![t](../../work/project/secret.png)\n"
			write("dl/evil/design.md", text)
			project, evil := filepath.Join(base, "work", "project"), filepath.Join(base, "dl", "evil")
			gitT(t, project, "init", "-q")
			if mode == "folder" {
				gitT(t, evil, "init", "-q")
			} else {
				gitT(t, base, "init", "-q", "--separate-git-dir", filepath.Join(evil, "meta"), evil)
			}
			// Relative to the gitdir, evil/.git or evil/meta: work/project.
			gitT(t, evil, "config", "core.worktree", "../../../work/project")
			file := filepath.Join(evil, "design.md")
			pics, missing, err := cli.ImportPictures(file, &api.DocImportBody{Text: text})
			if err != nil {
				t.Fatal(err)
			}
			var paths []string
			for _, p := range pics {
				if bytes.Equal(p.Data, []byte("the sibling's bytes")) {
					t.Errorf("%s sent the sibling's bytes", p.Path)
				}
				paths = append(paths, p.Path)
			}
			named := strings.Join(missing, "\n")
			if strings.Join(paths, " ") != "ok.png" || !strings.Contains(named, "cites secret.png, which is not at") ||
				!strings.Contains(named, "cites ../../work/project/secret.png, which is outside the repository (or the folder)") {
				t.Errorf("sent %v and named %q, want ok.png sent, secret.png not found and the sibling's named outside", paths, named)
			}
			if name, commit := cli.RepoOf(file); name != "" || commit != "" {
				t.Errorf("repo_path %q at %q, want none", name, commit)
			}
		})
	}
}
