// Command spike is the smallest program that links the spike's whole stack,
// both database drivers included: it opens a database on either engine,
// applies the migrations, prints the engine's version, and with -listen
// serves the HTTP API. It exists to check that every release target builds
// with CGO_ENABLED=0 and to measure the binary's size (design 13, H2).
//
//	spike -engine sqlite -dsn ./baton.db
//	spike -engine postgres -dsn postgres://user@host/db -listen 127.0.0.1:8080
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"time"

	"baton/spike/internal/core"
	"baton/spike/internal/httpapi"
	"baton/spike/internal/store"
)

func main() {
	engine := flag.String("engine", "sqlite", "sqlite or postgres")
	dsn := flag.String("dsn", "", "a SQLite file path or a PostgreSQL URL")
	listen := flag.String("listen", "", "serve the HTTP API on this address")
	flag.Parse()
	if *dsn == "" {
		fmt.Fprintln(os.Stderr, "spike: -dsn is required")
		os.Exit(2)
	}
	ctx := context.Background()
	svc, err := core.Open(ctx, core.Config{Engine: store.Engine(*engine), DSN: *dsn})
	if err != nil {
		fmt.Fprintln(os.Stderr, "spike:", err)
		os.Exit(1)
	}
	defer svc.Close()
	v, err := svc.DB().Version(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "spike:", err)
		os.Exit(1)
	}
	fmt.Printf("%s; migrations applied; %s %s/%s\n", v, runtime.Version(), runtime.GOOS, runtime.GOARCH)
	if *listen != "" {
		srv := &http.Server{Addr: *listen, Handler: httpapi.New(svc), ReadHeaderTimeout: 10 * time.Second}
		fmt.Println("serving on", *listen)
		if err := srv.ListenAndServe(); err != nil {
			fmt.Fprintln(os.Stderr, "spike:", err)
			os.Exit(1)
		}
	}
}
