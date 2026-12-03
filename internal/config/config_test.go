package config

import (
	"strings"
	"testing"

	"github.com/spf13/pflag"
)

// TestCLIDir: --cli-dir, or BATON_CLI_DIR when it is not given, names the
// directory /cli/ serves, made absolute; one that is not a directory
// refuses the start.
func TestCLIDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(EnvCLIDir, dir)
	c := Default()
	c.Data = t.TempDir()
	if err := c.Resolve(true); err != nil || c.CLIDir != dir {
		t.Fatalf("from the environment: %q, %v", c.CLIDir, err)
	}
	c = Default()
	c.Data, c.CLIDir = t.TempDir(), dir+"/missing"
	if err := c.Resolve(true); err == nil || !strings.Contains(err.Error(), "--cli-dir") {
		t.Fatalf("a missing directory: %v", err)
	}
	t.Setenv(EnvCLIDir, "")
	c = Default()
	c.Data = t.TempDir()
	if err := c.Resolve(true); err != nil || c.CLIDir != "" {
		t.Fatalf("none: %q, %v", c.CLIDir, err)
	}
}

// TestCLIDownloadRate: a client address's CLI build downloads an hour are
// 30 by default, --cli-download-rate sets them, and a value outside 1 to
// RateLimit refuses the start.
func TestCLIDownloadRate(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want int
		err  bool
	}{{nil, 30, false}, {[]string{"--cli-download-rate", "5"}, 5, false}, {[]string{"--cli-download-rate", "0"}, 0, true}, {[]string{"--cli-download-rate", "1000001"}, 0, true}} {
		c := Default()
		fs := pflag.NewFlagSet("serve", pflag.ContinueOnError)
		c.BindServe(fs)
		if err := fs.Parse(tc.args); err != nil {
			t.Fatal(err)
		}
		c.Data = t.TempDir()
		err := c.Resolve(true)
		if tc.err {
			if err == nil || !strings.Contains(err.Error(), "--cli-download-rate") {
				t.Errorf("%v: %v", tc.args, err)
			}
		} else if err != nil || c.CLIDownloadRate != tc.want {
			t.Errorf("%v: %d, %v", tc.args, c.CLIDownloadRate, err)
		}
	}
}

// TestStorageEndpointKeys (review round 2, N1): an S3 endpoint with a key
// written in it is refused, and the error names its scheme and host alone,
// so the key never reaches a log.
func TestStorageEndpointKeys(t *testing.T) {
	for _, endpoint := range []string{"https://AKEXAMPLE:SKEXAMPLE@s3.example.org", "ftp://AKEXAMPLE:SKEXAMPLE@s3.example.org"} {
		c := Config{Data: t.TempDir(), Listen: "127.0.0.1:8899", MaxPollWait: 30,
			Storage: Storage{Kind: StorageS3, Endpoint: endpoint, Bucket: "baton", AccessKeyEnv: "A", SecretKeyEnv: "S"}}
		err := c.Resolve(true)
		if err == nil {
			t.Fatalf("%s: accepted", endpoint)
		}
		if strings.Contains(err.Error(), "AKEXAMPLE") || strings.Contains(err.Error(), "SKEXAMPLE") {
			t.Errorf("the error prints the key: %v", err)
		}
	}
}
