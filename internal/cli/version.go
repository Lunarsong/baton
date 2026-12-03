package cli

import (
	"fmt"
	"runtime"
	"runtime/debug"

	"github.com/spf13/cobra"
)

// Version is the client's version, sent as client_version at session start
// and at enrolment, and in Baton-Client. A release build sets it with
// -ldflags "-X baton/internal/cli.Version=1.0.0".
var Version = "0.2.0-dev"

// clientName is what the CLI sends as Baton-Client.
func clientName() string { return "cli/" + Version }

// versionInfo is what `baton version` prints.
type versionInfo struct {
	Version    string `json:"version"`
	Commit     string `json:"commit,omitempty"`
	CommitTime string `json:"commit_time,omitempty"`
	Modified   bool   `json:"modified,omitempty"`
	Go         string `json:"go"`
	OS         string `json:"os"`
	Arch       string `json:"arch"`
}

func buildInfo() versionInfo {
	v := versionInfo{Version: Version, Go: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH}
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				v.Commit = s.Value
			case "vcs.time":
				v.CommitTime = s.Value
			case "vcs.modified":
				v.Modified = s.Value == "true"
			}
		}
	}
	return v
}

// newVersion is `baton version`: the version and build information.
func newVersion(g *Globals) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version and build information",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			v := buildInfo()
			if g.JSON {
				return printJSON(cmd.OutOrStdout(), v)
			}
			commit := v.Commit
			if len(commit) > 12 {
				commit = commit[:12]
			}
			if commit == "" {
				commit = "unknown commit"
			} else if v.Modified {
				commit += ", modified"
			}
			fmt.Fprintf(cmd.OutOrStdout(), "baton %s (%s; %s %s/%s)\n", v.Version, commit, v.Go, v.OS, v.Arch)
			return nil
		},
	}
}
