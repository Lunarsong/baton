// Command cmd runs tools/fakes3's S3-compatible store in memory on a
// loopback port, for slice 4's demo and soak:
//
//	go run ./tools/fakes3/cmd --listen 127.0.0.1:0 --bucket baton \
//	  --access-key-env BATON_S3_ACCESS --secret-key-env BATON_S3_SECRET
//
// It reads the keys from the environment variables named, prints the
// store's address on standard output, and serves until it is stopped.
// GET /_keys answers the bucket's keys as a JSON list, unsigned, for the
// demo to see what the store holds (no bucket's name starts with _).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"

	"baton/tools/fakes3"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:0", "the loopback address to serve on")
	bucket := flag.String("bucket", "baton", "the bucket it holds")
	region := flag.String("region", "us-east-1", "its region")
	accessEnv := flag.String("access-key-env", "BATON_S3_ACCESS", "the environment variable holding the access key id")
	secretEnv := flag.String("secret-key-env", "BATON_S3_SECRET", "the environment variable holding the secret key")
	flag.Parse()
	access, secret := os.Getenv(*accessEnv), os.Getenv(*secretEnv)
	if access == "" || secret == "" {
		fmt.Fprintf(os.Stderr, "fakes3: %s and %s must hold the keys\n", *accessEnv, *secretEnv)
		os.Exit(2)
	}
	host, _, err := net.SplitHostPort(*listen)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fakes3:", err)
		os.Exit(2)
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		fmt.Fprintln(os.Stderr, "fakes3: it serves on a loopback address only")
		os.Exit(2)
	}
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fakes3:", err)
		os.Exit(1)
	}
	fmt.Printf("http://%s\n", ln.Addr())
	fake := fakes3.New(access, secret, *region, *bucket)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /_keys", func(w http.ResponseWriter, r *http.Request) {
		keys := fake.Keys(*bucket)
		if keys == nil {
			keys = []string{}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(keys)
	})
	mux.Handle("/", fake)
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	if err := srv.Serve(ln); err != nil {
		fmt.Fprintln(os.Stderr, "fakes3:", err)
		os.Exit(1)
	}
}
