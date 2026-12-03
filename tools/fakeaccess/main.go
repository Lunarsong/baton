// Command fakeaccess runs internal/edgetest's fake of Cloudflare's edge,
// Access and the tunnel in front of a running baton serve, for the hosting
// step's confirmation:
//
//	go run ./tools/fakeaccess --upstream http://127.0.0.1:PORT --listen 127.0.0.1:0 --dir DIR \
//	  --client-addr 198.51.100.7 --cut 5s --sign-in redirect
//
// DIR/token holds the fake service token's Client ID and Client Secret,
// one per line, which the confirmer writes; DIR/ca.pem is written, for
// --ca-file. The proxy admits only that token, blocks the API hostname's
// people-only paths for everyone, and forwards the rest to --upstream.
//
// A second loopback port takes the controls:
//
//	POST /fail?status=502&count=1&when=before|after   the next count admitted requests get that page
//	POST /cut?d=1s                                     answers slower than d become a 524 (0 never)
//	GET  /log                                          the requests so far, as JSON lines: method, path, whether
//	                                                   both Access headers were right, what the proxy did
//
// It prints the proxy's URL and the control port's on standard output, and
// never a token's value.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"baton/internal/edgetest"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "fakeaccess:", err)
		os.Exit(1)
	}
}

func run() error {
	upstream := flag.String("upstream", "", "Baton's loopback origin, such as http://127.0.0.1:8080 (required)")
	listen := flag.String("listen", "127.0.0.1:0", "the address the proxy serves https on")
	control := flag.String("control", "127.0.0.1:0", "the address of the control port")
	dir := flag.String("dir", "", "the directory holding token (two lines: the Client ID, then the Client Secret); ca.pem is written there (required)")
	clientAddr := flag.String("client-addr", "198.51.100.7", "the client's address: CF-Connecting-IP, and appended to X-Forwarded-For")
	extraHop := flag.String("extra-hop", "", "one more X-Forwarded-For hop after the client's")
	cut := flag.Duration("cut", 0, "answer 524 to an answer slower than this (0 never)")
	signIn := flag.String("sign-in", "redirect", "Access's answer to a request without the token: redirect or 401")
	flag.Parse()
	if *upstream == "" || *dir == "" {
		return errors.New("--upstream and --dir are required")
	}
	if *signIn != "redirect" && *signIn != "401" {
		return fmt.Errorf("--sign-in %q must be redirect or 401", *signIn)
	}
	b, err := os.ReadFile(filepath.Join(*dir, "token"))
	if err != nil {
		return err
	}
	lines := strings.Fields(string(b))
	if len(lines) != 2 {
		return fmt.Errorf("%s must hold two lines: the Client ID, then the Client Secret", filepath.Join(*dir, "token"))
	}
	p, err := edgetest.Start(edgetest.Options{Upstream: *upstream, Listen: *listen, ClientID: lines[0], ClientSecret: lines[1],
		ClientAddr: *clientAddr, ExtraHop: *extraHop, SignIn401: *signIn == "401", Cut: *cut})
	if err != nil {
		return err
	}
	defer p.Close()
	if err := p.WriteCA(filepath.Join(*dir, "ca.pem")); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", *control)
	if err != nil {
		return err
	}
	go func() { _ = http.Serve(ln, controls(p)) }()
	fmt.Printf("proxy %s\ncontrol http://%s\nca %s\n", p.URL, ln.Addr(), filepath.Join(*dir, "ca.pem"))
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	<-stop
	return nil
}

func controls(p *edgetest.Proxy) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /fail", func(w http.ResponseWriter, r *http.Request) {
		status, err := strconv.Atoi(r.URL.Query().Get("status"))
		if err != nil || status < 400 || status > 599 {
			http.Error(w, "status must be 400 to 599", http.StatusBadRequest)
			return
		}
		count := 1
		if c := r.URL.Query().Get("count"); c != "" {
			if count, err = strconv.Atoi(c); err != nil || count < 1 {
				http.Error(w, "count must be 1 or more", http.StatusBadRequest)
				return
			}
		}
		when := edgetest.When(r.URL.Query().Get("when"))
		if when == "" {
			when = edgetest.Before
		}
		if when != edgetest.Before && when != edgetest.After {
			http.Error(w, "when must be before or after", http.StatusBadRequest)
			return
		}
		p.Fail(status, count, when)
		fmt.Fprintf(w, "the next %d admitted requests get %d %s forwarding\n", count, status, when)
	})
	mux.HandleFunc("POST /cut", func(w http.ResponseWriter, r *http.Request) {
		d, err := time.ParseDuration(r.URL.Query().Get("d"))
		if err != nil || d < 0 {
			http.Error(w, "d must be a duration such as 1s", http.StatusBadRequest)
			return
		}
		p.SetCut(d)
		fmt.Fprintf(w, "answers slower than %s become a 524\n", d)
	})
	mux.HandleFunc("GET /log", func(w http.ResponseWriter, _ *http.Request) {
		enc := json.NewEncoder(w)
		for _, e := range p.Log() {
			_ = enc.Encode(e)
		}
	})
	return mux
}
