package cli_test

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/attach"
	"baton/internal/cli"
	"baton/internal/config"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/tools/fakes3"
)

// TestAuditVerifyStoredFiles: baton audit verify checks the attachments'
// files in the store the server's own flags name, and only reads it. A file
// gone fails it. A store it cannot read, or the wrong one, as when a server
// with an S3 store is audited with --data alone, is reported as not
// checked, with why, and never as a check that holds.
func TestAuditVerifyStoredFiles(t *testing.T) {
	const check = "a stored file the rows do not account for (blob_present)"
	type result struct {
		OK     bool `json:"ok"`
		Checks []struct {
			Check      string `json:"check"`
			Error      string `json:"error"`
			NotChecked bool   `json:"not_checked"`
		} `json:"checks"`
	}
	// audit runs the command as text and as JSON, and returns its exit code,
	// the check's line and whether the JSON says it was not checked. No
	// other check may fail.
	audit := func(t *testing.T, args ...string) (code int, line string, notChecked bool) {
		t.Helper()
		text := run(t, append([]string{"audit", "verify", "--json=false"}, args...)...)
		asJSON := run(t, append([]string{"audit", "verify", "--json"}, args...)...)
		var res result
		decode(t, asJSON.stdout, &res)
		for _, c := range res.Checks {
			if c.Check == check {
				notChecked = c.NotChecked
				if (c.Error == "") != res.OK {
					t.Errorf("ok is %v, and the check's error %q", res.OK, c.Error)
				}
			} else if c.Error != "" {
				t.Errorf("%s: %s", c.Check, c.Error)
			}
		}
		for _, l := range strings.Split(text.stdout, "\n") {
			if rest, ok := strings.CutPrefix(l, check+": "); ok {
				line = rest
			}
		}
		if text.code != asJSON.code || (text.code == 0) != strings.Contains(text.stdout, "every chain and every check verifies") {
			t.Errorf("exit %d as text, %d as JSON:\n%s", text.code, asJSON.code, text.stdout)
		}
		return text.code, line, notChecked
	}
	files := func(t *testing.T, dir string) string {
		t.Helper()
		var names []string
		if err := filepath.WalkDir(filepath.Join(dir, "blobs"), func(path string, _ fs.DirEntry, err error) error {
			names = append(names, path)
			return err
		}); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return strings.Join(names, "\n")
	}
	world := func(t *testing.T, eng store.Engine, change func(c *config.Config)) (w *apitest.World, args []string) {
		t.Helper()
		w = apitest.NewReal(t, eng, apitest.WithConfig(change))
		var made struct {
			Ticket struct {
				Key string `json:"key"`
			} `json:"ticket"`
		}
		w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"title": "Checkout flow: wrong total", "type": "task"}).
			WantStatus(t, http.StatusCreated).JSON(t, &made)
		if r := w.Lead().Upload(made.Ticket.Key, "run.log", []byte("a log of the run\n"), apitest.UploadForm{}); r.Status != http.StatusCreated {
			t.Fatalf("the upload: %d %s", r.Status, r.Body)
		}
		args = []string{"--data", w.DataDir()}
		if eng == store.Postgres {
			args = append(args, "--database-url", w.Config().DatabaseURL)
		}
		return w, args
	}

	t.Run("disk", func(t *testing.T) {
		testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
			w, args := world(t, eng, func(*config.Config) {})
			before := files(t, w.DataDir())
			for _, more := range [][]string{nil, {"--storage", "disk"}} {
				if code, line, _ := audit(t, append(args, more...)...); code != 0 || line != "none" {
					t.Errorf("a sound store, %v: exit %d: %s", more, code, line)
				}
			}
			if after := files(t, w.DataDir()); after != before {
				t.Errorf("the audit changed the store:\n%s\nwas\n%s", after, before)
			}
			for _, f := range strings.Split(before, "\n") {
				if st, err := os.Stat(f); err == nil && st.Mode().IsRegular() {
					if err := os.Remove(f); err != nil {
						t.Fatal(err)
					}
				}
			}
			if code, line, notChecked := audit(t, args...); code != cli.ExitFailure || notChecked ||
				!strings.HasPrefix(line, "DOES NOT VERIFY: ") || !strings.Contains(line, "a live blob's bytes are missing") {
				t.Errorf("a file gone: exit %d, not checked %v: %s", code, notChecked, line)
			}
			// The whole folder gone may be an S3 server's, so it is not judged
			// until the operator names the disk store.
			if err := os.RemoveAll(filepath.Join(w.DataDir(), "blobs")); err != nil {
				t.Fatal(err)
			}
			if code, line, notChecked := audit(t, args...); code != cli.ExitFailure || !notChecked || !strings.HasPrefix(line, "NOT CHECKED: no --storage was given") {
				t.Errorf("the folder gone: exit %d, not checked %v: %s", code, notChecked, line)
			}
			if code, line, notChecked := audit(t, append(args, "--storage", "disk")...); code != cli.ExitFailure || notChecked ||
				!strings.HasPrefix(line, "DOES NOT VERIFY: ") {
				t.Errorf("the folder gone, with --storage disk: exit %d, not checked %v: %s", code, notChecked, line)
			}
		})
	})
	t.Run("s3", func(t *testing.T) {
		testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
			fake := fakes3.New("AKIDEXAMPLE0000000003", "fake-secret-for-the-audit-tests-0003", "", "baton")
			srv := httptest.NewServer(fake)
			t.Cleanup(srv.Close)
			t.Setenv("TEST_AUDIT_S3_ACCESS", "AKIDEXAMPLE0000000003")
			t.Setenv("TEST_AUDIT_S3_SECRET", "fake-secret-for-the-audit-tests-0003")
			_, args := world(t, eng, func(c *config.Config) {
				c.Storage = config.Storage{Kind: config.StorageS3, Endpoint: srv.URL, Bucket: "baton", PathStyle: true,
					AccessKeyEnv: "TEST_AUDIT_S3_ACCESS", SecretKeyEnv: "TEST_AUDIT_S3_SECRET"}
				c.OutboundAllow = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
			})
			s3 := append(args, "--storage", "s3", "--storage-endpoint", srv.URL, "--storage-bucket", "baton", "--storage-path-style",
				"--storage-access-key-env", "TEST_AUDIT_S3_ACCESS", "--storage-secret-key-env", "TEST_AUDIT_S3_SECRET")
			ranged := append(s3, "--outbound-allow-range", "127.0.0.0/8")
			if code, line, _ := audit(t, ranged...); code != 0 || line != "none" {
				t.Errorf("a sound bucket: exit %d: %s", code, line)
			}
			unchecked := func(what, want string, args ...string) {
				t.Helper()
				code, line, notChecked := audit(t, args...)
				if code != cli.ExitFailure || !notChecked || !strings.HasPrefix(line, "NOT CHECKED: "+want) {
					t.Errorf("%s: exit %d, not checked %v: %s", what, code, notChecked, line)
				}
			}
			unchecked("given --data alone", "no --storage was given", args...)
			unchecked("without the store's range", "the attachments' store could not be read", s3...)
			t.Setenv("TEST_AUDIT_S3_SECRET", "")
			unchecked("without its key", "the attachments' store could not be opened: the environment variables TEST_AUDIT_S3_ACCESS and", ranged...)
			t.Setenv("TEST_AUDIT_S3_SECRET", "fake-secret-for-the-audit-tests-0003")
			if r := run(t, append([]string{"audit", "verify", "--storage", "s3"}, args...)...); r.code != cli.ExitRefused ||
				!strings.Contains(r.stderr, "--storage-endpoint") || r.stdout != "" {
				t.Errorf("--storage s3 alone: exit %d: %s%s", r.code, r.stdout, r.stderr)
			}
			for _, key := range fake.Keys("baton") {
				if err := attach.Store().Delete(t.Context(), key); err != nil {
					t.Fatal(err)
				}
			}
			if code, line, notChecked := audit(t, ranged...); code != cli.ExitFailure || notChecked || !strings.HasPrefix(line, "DOES NOT VERIFY: ") {
				t.Errorf("an object gone: exit %d, not checked %v: %s", code, notChecked, line)
			}
		})
	})
}
