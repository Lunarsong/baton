// Command baton is Baton's one shipped binary: the server (`baton serve`), the
// local administration commands and the client.
package main

import (
	"context"
	"os"

	"baton/internal/cli"
)

func main() {
	os.Exit(cli.Main(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}
