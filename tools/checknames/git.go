package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// gitCmd runs git in dir. GIT_OPTIONAL_LOCKS=0 stops "git diff" from
// refreshing the index on disk, so the check never takes the index lock that a
// concurrent commit in the same checkout needs.
func gitCmd(dir string, args ...string) *exec.Cmd {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	return cmd
}

// gitOut runs git and returns its standard output.
func gitOut(dir string, args ...string) ([]byte, error) {
	cmd := gitCmd(dir, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s failed: %v: %s", args[0], err, firstLine(stderr.String()))
	}
	return out, nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return s
}

// repoRoot returns the top of the work tree that holds dir.
func repoRoot(dir string) (string, error) {
	out, err := gitOut(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	root := strings.TrimRight(string(out), "\r\n")
	if root == "" {
		return "", errors.New("no work tree")
	}
	return root, nil
}

// gitIgnored reports whether .gitignore (or another exclude source) excludes
// the path, which is relative to root.
func gitIgnored(root, rel string) (bool, error) {
	cmd := gitCmd(root, "check-ignore", "-q", "--", rel)
	err := cmd.Run()
	if err == nil {
		return true, nil
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 1 {
		return false, nil
	}
	return false, fmt.Errorf("git check-ignore failed: %v", err)
}

// splitZ splits NUL-terminated output.
func splitZ(b []byte) []string {
	var out []string
	for _, f := range bytes.Split(b, []byte{0}) {
		if len(f) > 0 {
			out = append(out, string(f))
		}
	}
	return out
}

// catFile streams objects through one "git cat-file --batch" and calls fn with
// each object's type and content, in the order of ids.
func catFile(root string, ids []string, fn func(id, typ string, content []byte) error) error {
	if len(ids) == 0 {
		return nil
	}
	cmd := gitCmd(root, "cat-file", "--batch")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("git cat-file failed to start: %v", err)
	}
	// Writing from another goroutine keeps a full pipe in either direction
	// from blocking both processes.
	go func() {
		w := bufio.NewWriter(stdin)
		for _, id := range ids {
			fmt.Fprintln(w, id)
		}
		w.Flush()
		stdin.Close()
	}()
	r := bufio.NewReaderSize(stdout, 1<<16)
	var ferr error
	for _, id := range ids {
		header, err := r.ReadString('\n')
		if err != nil {
			ferr = fmt.Errorf("git cat-file ended early: %v: %s", err, firstLine(stderr.String()))
			break
		}
		f := strings.Fields(header)
		if len(f) != 3 {
			ferr = fmt.Errorf("git cat-file: object %s is missing", id)
			break
		}
		size, err := strconv.Atoi(f[2])
		if err != nil {
			ferr = fmt.Errorf("git cat-file: bad header for object %s", id)
			break
		}
		buf := make([]byte, size+1) // the content and its trailing newline
		if _, err := io.ReadFull(r, buf); err != nil {
			ferr = fmt.Errorf("git cat-file: object %s cut short: %v", id, err)
			break
		}
		if err := fn(id, f[1], buf[:size]); err != nil {
			ferr = err
			break
		}
	}
	if ferr != nil {
		cmd.Process.Kill()
		cmd.Wait()
		return ferr
	}
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("git cat-file failed: %v: %s", err, firstLine(stderr.String()))
	}
	return nil
}
