// Package config holds the settings of `baton serve` and of the local
// commands that open the store (migrate, admin setup-link, audit verify):
// their flags, their environment variables and their validation.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/pflag"
)

// The environment variables config reads.
const (
	EnvDatabaseURL = "BATON_DATABASE_URL"
	EnvCLIDir      = "BATON_CLI_DIR"
)

// Config is one server's or local command's settings.
type Config struct {
	// Data is the data directory: the SQLite database, the setup-link file,
	// and later the backups and attachments. Required on both engines.
	Data string
	// DatabaseURL selects PostgreSQL; empty means SQLite in Data.
	DatabaseURL string
	// Listen is the address to serve on (default 127.0.0.1:8080).
	Listen string
	// PublicURL is the server's own origin: the setup link, the CSRF origin
	// check and the Host check use it. It defaults to http://localhost:PORT
	// only when Listen is a loopback address.
	PublicURL string
	// TrustedProxies are the peers whose forwarding header is believed
	// (default: loopback only). With the default, any process on this host
	// is trusted to name the client's address.
	TrustedProxies []netip.Prefix
	// TrustedProxiesExplicit says --trusted-proxy named them. Without it
	// the default loopback trust is implicit: any local process may name
	// an address, so an address it names is marked as such and is never a
	// trust signal (finding r-11).
	TrustedProxiesExplicit bool
	// TrustedProxyHeader is the one forwarding header read from a trusted
	// proxy: HeaderXForwardedFor (the default), HeaderForwarded or
	// HeaderCFConnectingIP. The others are ignored, since a proxy that
	// appends to one passes a client-sent copy of another through
	// untouched.
	TrustedProxyHeader string
	// Demo seeds Project A on an empty instance.
	Demo bool
	// AllowPlainHTTP permits a non-loopback Listen without TLS (G3).
	AllowPlainHTTP bool
	// DevOrigins are extra origins the same-origin check accepts: the Vite
	// development server's. Loopback origins only.
	DevOrigins []string
	// MaxPollWait is the longest a long-poll (event.read's or event.list's
	// wait) is held, in seconds: 1 to 600, 600 by default. Behind Cloudflare it is 90,
	// under the time Cloudflare waits for an answer. Zero, as a Config
	// built by hand has it, means 600.
	MaxPollWait int
	// RateRequests and RateWrites are A13's rate limits: a credential's
	// requests and writes a minute (a write counts against the writes only),
	// a session token's counted with its connection's; an actor's across its
	// credentials are four times these.
	// --request-rate and --write-rate set them, 1 to RateLimit; default 600
	// and 120; zero, as a Config built by hand has it, limits nothing.
	RateRequests, RateWrites int
	// LockTimeout, WriteTimeout and ReadTimeout are the write path's limits
	// (design 1.3; rulings R5): 5 s, 15 s and 5 s.
	LockTimeout, WriteTimeout, ReadTimeout time.Duration
	// SQLiteMap is how much of the SQLite database file the server's reads
	// map into memory, in MB: 0, as a Config built by hand has it, maps none.
	SQLiteMap int
	// NonDurable leaves out SQLite's fullfsync on macOS. For measurements
	// only; never for real data.
	NonDurable bool
	// Storage is where attachments' bytes are kept (appendix G9): the
	// disk store in the data directory's blobs/ by default, or an
	// S3-compatible store.
	Storage Storage
	// CLIDir is a directory of baton CLI builds and the SHA256SUMS that
	// names them, served at /cli/ for agents to download: only the files
	// SHA256SUMS lists. Empty serves none.
	CLIDir string
	// CLIDownloadRate is how many builds one client address may download
	// from /cli/ an hour, refilled evenly (an IPv6 address counted by its
	// /64); the list and SHA256SUMS are not counted. --cli-download-rate
	// sets it, 1 to RateLimit; default 30; zero, as a Config built by hand
	// has it, limits nothing.
	CLIDownloadRate int
	// OutboundAllow are the address ranges the outbound client may reach
	// although they are loopback, link-local, private or the host's own
	// (outbound.allow_ranges; appendix G10): none by default.
	OutboundAllow []netip.Prefix
}

// Storage is the instance's one store for attachments' bytes (appendix
// G9; slice 4 plan, section 3).
type Storage struct {
	// Kind is "disk" (the default) or "s3".
	Kind string
	// Named says --storage gave Kind. Without it the disk store is only
	// the default: a local command cannot tell from its own flags which
	// store the server was started with.
	Named bool
	// Endpoint, Bucket, Region and PathStyle name an S3-compatible store;
	// AccessKeyEnv and SecretKeyEnv name the environment variables holding
	// its keys, never the keys.
	Endpoint, Bucket, Region   string
	PathStyle                  bool
	AccessKeyEnv, SecretKeyEnv string
	// MinFreeBytes is the disk store's free-space floor: an upload that
	// would leave less is refused (507 storage_full). Zero, as a Config
	// built by hand has it, means DefaultMinFreeBytes; a negative value
	// sets no floor.
	MinFreeBytes int64
}

// The storage kinds.
const (
	StorageDisk = "disk"
	StorageS3   = "s3"
)

// DefaultMinFreeBytes is the disk store's free-space floor by default: 5
// GiB (slice 4 plan, ruling 35).
const DefaultMinFreeBytes = 5 << 30

// MinFree is the disk store's free-space floor in bytes, or 0 for none.
func (s Storage) MinFree() int64 {
	switch {
	case s.MinFreeBytes < 0:
		return 0
	case s.MinFreeBytes == 0:
		return DefaultMinFreeBytes
	}
	return s.MinFreeBytes
}

// The forwarding headers a trusted proxy may set (TrustedProxyHeader).
// HeaderCFConnectingIP is Cloudflare's: its edge sets it to the one
// address that connected to it, overwriting any copy a visitor sent.
const (
	HeaderXForwardedFor  = "x-forwarded-for"
	HeaderForwarded      = "forwarded"
	HeaderCFConnectingIP = "cf-connecting-ip"
)

// MaxPollWaitLimit is the largest --max-poll-wait, in seconds: event.read's
// own maximum wait (appendix A9).
const MaxPollWaitLimit = 600

// ReadTimeoutLimit is the largest --read-timeout, in seconds (ruling R225).
const ReadTimeoutLimit = 60

// SQLiteMapLimit is the largest --sqlite-map, in MB: SQLite maps no more
// than two gigabytes of a file.
const SQLiteMapLimit = 2047

// defaultSQLiteMap is --sqlite-map unless set: on macOS, which drops the
// parts of a file read without a map when it is short of memory, a
// gigabyte. Elsewhere nothing is mapped unless asked: the gain was measured
// on macOS only, and an error of the disk under a map stops the server. On
// Windows a mapped file cannot be made smaller either (a VACUUM leaves its
// free space at the end).
func defaultSQLiteMap() int {
	if runtime.GOOS == "darwin" {
		return 1024
	}
	return 0
}

// RateLimit is the largest --write-rate and --request-rate, a credential's
// writes or requests a minute (ruling R242).
const RateLimit = 1_000_000

// seconds is a duration flag given in whole seconds.
type seconds struct{ d *time.Duration }

func (s seconds) String() string {
	if s.d == nil {
		return "0"
	}
	return strconv.FormatInt(int64(*s.d/time.Second), 10)
}

func (s seconds) Set(v string) error {
	n, err := strconv.Atoi(v)
	if err != nil {
		return fmt.Errorf("%q is not a whole number of seconds", v)
	}
	*s.d = time.Duration(n) * time.Second
	return nil
}

func (s seconds) Type() string { return "seconds" }

// Default returns the defaults.
func Default() Config {
	return Config{
		Listen:             "127.0.0.1:8080",
		TrustedProxies:     []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128")},
		TrustedProxyHeader: HeaderXForwardedFor,
		MaxPollWait:        MaxPollWaitLimit,
		RateRequests:       600,
		RateWrites:         120,
		CLIDownloadRate:    30,
		LockTimeout:        5 * time.Second,
		WriteTimeout:       15 * time.Second,
		ReadTimeout:        5 * time.Second,
		SQLiteMap:          defaultSQLiteMap(),
		Storage:            Storage{Kind: StorageDisk, MinFreeBytes: DefaultMinFreeBytes},
	}
}

// BindStore adds the flags every command that opens the store takes.
func (c *Config) BindStore(fs *pflag.FlagSet) {
	fs.StringVar(&c.Data, "data", c.Data, "data directory (required): the SQLite database, the setup-link file")
	fs.StringVar(&c.DatabaseURL, "database-url", c.DatabaseURL, "PostgreSQL URL; empty means SQLite in --data (env "+EnvDatabaseURL+")")
}

// BindStorage adds the flags that name where attachments' bytes are kept,
// for `baton serve` and for a local command that reads them (audit verify),
// so both find one store from the same flags.
func (c *Config) BindStorage(fs *pflag.FlagSet) {
	fs.Var(storageKind{&c.Storage}, "storage", "where attachments' bytes are kept: disk (blobs/ in --data) or s3; chosen before the first upload")
	fs.StringVar(&c.Storage.Endpoint, "storage-endpoint", c.Storage.Endpoint, "the S3-compatible store's address, as https://s3.example.org")
	fs.StringVar(&c.Storage.Bucket, "storage-bucket", c.Storage.Bucket, "the S3 bucket")
	fs.StringVar(&c.Storage.Region, "storage-region", c.Storage.Region, "the S3 region (default us-east-1)")
	fs.BoolVar(&c.Storage.PathStyle, "storage-path-style", c.Storage.PathStyle, "name the bucket in the path rather than the host name")
	fs.StringVar(&c.Storage.AccessKeyEnv, "storage-access-key-env", c.Storage.AccessKeyEnv, "the environment variable holding the S3 access key id")
	fs.StringVar(&c.Storage.SecretKeyEnv, "storage-secret-key-env", c.Storage.SecretKeyEnv, "the environment variable holding the S3 secret key")
	fs.Var(&prefixList{p: &c.OutboundAllow}, "outbound-allow-range", "CIDR the outbound client may reach although it is loopback, link-local or private, such as an S3 store's (repeatable; default none)")
}

// storageKind is --storage, which marks the store as named.
type storageKind struct{ s *Storage }

func (k storageKind) String() string {
	if k.s == nil {
		return ""
	}
	return k.s.Kind
}

func (k storageKind) Set(v string) error {
	k.s.Kind, k.s.Named = v, true
	return nil
}

func (k storageKind) Type() string { return "string" }

// BindServe adds `baton serve`'s flags, the stores' included.
func (c *Config) BindServe(fs *pflag.FlagSet) {
	c.BindStore(fs)
	c.BindStorage(fs)
	fs.StringVar(&c.Listen, "listen", c.Listen, "address to serve on")
	fs.StringVar(&c.PublicURL, "public-url", c.PublicURL, "the server's own origin (default http://localhost:PORT when listening on loopback)")
	fs.Var(&prefixList{p: &c.TrustedProxies, explicit: &c.TrustedProxiesExplicit}, "trusted-proxy", "CIDR of a proxy whose forwarding header is believed (repeatable; default loopback, which trusts every local process)")
	fs.StringVar(&c.TrustedProxyHeader, "trusted-proxy-header", c.TrustedProxyHeader, "the one forwarding header read from a trusted proxy: x-forwarded-for, forwarded or cf-connecting-ip (Cloudflare's, when its tunnel is the only proxy)")
	fs.IntVar(&c.MaxPollWait, "max-poll-wait", c.MaxPollWait, "the longest a long-poll (event.read's or event.list's wait) is held, in seconds: 1 to 600 (behind Cloudflare, 90)")
	fs.Var(seconds{&c.ReadTimeout}, "read-timeout", "the read limit: the longest one read runs before it answers busy, in seconds: 1 to 60 (the Dashboard shows what it read within it; a page whose read was stopped asks again by itself, for up to 30)")
	fs.IntVar(&c.SQLiteMap, "sqlite-map", c.SQLiteMap, "how much of the SQLite database file reads map into memory, in MB: 0 to 2047; 1024 on macOS unless set, elsewhere 0 (a computer short of memory then keeps the parts in use, and pages stay quick; an error of the disk under a mapped part stops the server, and with 0 it is answered instead)")
	fs.IntVar(&c.RateWrites, "write-rate", c.RateWrites, "a credential's writes a minute, past which it gets 429 rate_limited: 1 to 1000000 (an actor's across its credentials, four times this)")
	fs.IntVar(&c.RateRequests, "request-rate", c.RateRequests, "a credential's requests a minute, its writes aside (they count against --write-rate only), past which it gets 429 rate_limited: 1 to 1000000 (an actor's across its credentials, four times this)")
	fs.BoolVar(&c.Demo, "demo", c.Demo, "seed Project A on an empty instance")
	fs.BoolVar(&c.AllowPlainHTTP, "allow-plain-http", c.AllowPlainHTTP, "serve plain HTTP on a non-loopback address")
	fs.StringArrayVar(&c.DevOrigins, "dev-origin", c.DevOrigins, "extra loopback origin for the same-origin check (the UI's dev server; repeatable)")
	fs.Int64Var(&c.Storage.MinFreeBytes, "storage-min-free-bytes", c.Storage.MinFreeBytes, "the disk store's free-space floor in bytes: an upload that would leave less is refused (-1: none)")
	fs.StringVar(&c.CLIDir, "cli-dir", c.CLIDir, "a directory of baton CLI builds and their SHA256SUMS, served at /cli/ for agents to download; only the files SHA256SUMS lists (env "+EnvCLIDir+")")
	fs.IntVar(&c.CLIDownloadRate, "cli-download-rate", c.CLIDownloadRate, "the CLI builds one client address may download from /cli/ an hour, past which it gets 429 rate_limited: 1 to 1000000 (the list and SHA256SUMS are not counted)")
}

// prefixList is a repeatable CIDR flag whose first use replaces the default.
type prefixList struct {
	p        *[]netip.Prefix
	explicit *bool
	set      bool
}

func (l *prefixList) String() string {
	var s []string
	for _, p := range *l.p {
		s = append(s, p.String())
	}
	return strings.Join(s, ",")
}

func (l *prefixList) Set(v string) error {
	p, err := netip.ParsePrefix(v)
	if err != nil {
		a, aerr := netip.ParseAddr(v)
		if aerr != nil {
			return fmt.Errorf("%q is not a CIDR or an address", v)
		}
		p = netip.PrefixFrom(a, a.BitLen())
	}
	if !l.set {
		*l.p, l.set = nil, true
		if l.explicit != nil {
			*l.explicit = true
		}
	}
	*l.p = append(*l.p, p.Masked())
	return nil
}

func (l *prefixList) Type() string { return "cidr" }

// Resolve reads the environment for unset settings and checks the result.
// serve says whether the serving settings matter.
func (c *Config) Resolve(serve bool) error {
	if c.DatabaseURL == "" {
		c.DatabaseURL = os.Getenv(EnvDatabaseURL)
	}
	if c.Data == "" {
		return errors.New("--data is required: the data directory")
	}
	if !serve {
		return c.resolveStorage()
	}
	switch c.TrustedProxyHeader = strings.ToLower(c.TrustedProxyHeader); c.TrustedProxyHeader {
	case "":
		c.TrustedProxyHeader = HeaderXForwardedFor
	case HeaderXForwardedFor, HeaderForwarded, HeaderCFConnectingIP:
	default:
		return fmt.Errorf("--trusted-proxy-header %q must be x-forwarded-for, forwarded or cf-connecting-ip", c.TrustedProxyHeader)
	}
	if c.MaxPollWait < 1 || c.MaxPollWait > MaxPollWaitLimit {
		return fmt.Errorf("--max-poll-wait %d must be 1 to %d seconds: event.read's and event.list's wait is at most %d", c.MaxPollWait, MaxPollWaitLimit, MaxPollWaitLimit)
	}
	if c.ReadTimeout < time.Second || c.ReadTimeout > ReadTimeoutLimit*time.Second {
		return fmt.Errorf("--read-timeout %d must be 1 to %d seconds: one read's limit is 5 by default", int64(c.ReadTimeout/time.Second), ReadTimeoutLimit)
	}
	if c.SQLiteMap < 0 || c.SQLiteMap > SQLiteMapLimit {
		return fmt.Errorf("--sqlite-map %d must be 0 to %d: the MB of the SQLite database file that reads map into memory, 0 for none", c.SQLiteMap, SQLiteMapLimit)
	}
	if c.RateWrites < 1 || c.RateWrites > RateLimit {
		return fmt.Errorf("--write-rate %d must be 1 to %d: a credential's writes a minute, 120 by default", c.RateWrites, RateLimit)
	}
	if c.RateRequests < 1 || c.RateRequests > RateLimit {
		return fmt.Errorf("--request-rate %d must be 1 to %d: a credential's requests a minute, 600 by default", c.RateRequests, RateLimit)
	}
	if c.CLIDownloadRate < 1 || c.CLIDownloadRate > RateLimit {
		return fmt.Errorf("--cli-download-rate %d must be 1 to %d: the CLI builds one client address may download an hour, 30 by default", c.CLIDownloadRate, RateLimit)
	}
	host, port, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return fmt.Errorf("--listen %q: %w", c.Listen, err)
	}
	loopback := IsLoopbackHost(host)
	if !loopback && !c.AllowPlainHTTP {
		return fmt.Errorf("--listen %s is not a loopback address: serving it needs TLS, which slice 1 does not have, or --allow-plain-http", c.Listen)
	}
	if c.PublicURL == "" {
		if !loopback {
			return errors.New("--public-url is required when listening on a non-loopback address")
		}
		if _, err := strconv.Atoi(port); err != nil {
			return fmt.Errorf("--listen %q: port %q", c.Listen, port)
		}
		c.PublicURL = "http://localhost:" + port
	}
	u, err := url.Parse(c.PublicURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" {
		return fmt.Errorf("--public-url %q must be an origin such as https://baton.example.org", c.PublicURL)
	}
	c.PublicURL = u.Scheme + "://" + u.Host
	if err := c.resolveStorage(); err != nil {
		return err
	}
	for _, o := range c.DevOrigins {
		du, err := url.Parse(o)
		if err != nil || du.Host == "" || !IsLoopbackHost(du.Hostname()) {
			return fmt.Errorf("--dev-origin %q must be a loopback origin such as http://localhost:5173", o)
		}
	}
	if c.CLIDir == "" {
		c.CLIDir = os.Getenv(EnvCLIDir)
	}
	if c.CLIDir != "" {
		if st, err := os.Stat(c.CLIDir); err != nil || !st.IsDir() {
			return fmt.Errorf("--cli-dir %q must be a directory: the baton CLI builds and their SHA256SUMS", c.CLIDir)
		}
		if c.CLIDir, err = filepath.Abs(c.CLIDir); err != nil {
			return fmt.Errorf("--cli-dir %q: %w", c.CLIDir, err)
		}
	}
	return nil
}

// resolveStorage checks the flags that name the attachments' store.
func (c *Config) resolveStorage() error {
	switch c.Storage.Kind = strings.ToLower(c.Storage.Kind); c.Storage.Kind {
	case "", StorageDisk:
		c.Storage.Kind = StorageDisk
	case StorageS3:
		u, err := url.Parse(c.Storage.Endpoint)
		// An error names the endpoint by its scheme and host alone, so a
		// key written in it never reaches a log.
		shown := "(an address that does not parse)"
		if err == nil {
			shown = u.Scheme + "://" + u.Host
		}
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("--storage-endpoint %q must be an http or https address for --storage s3", shown)
		}
		if u.User != nil {
			return fmt.Errorf("--storage-endpoint %q holds a user name or key; name the keys' environment variables with --storage-access-key-env and --storage-secret-key-env", shown)
		}
		if c.Storage.Bucket == "" || c.Storage.AccessKeyEnv == "" || c.Storage.SecretKeyEnv == "" {
			return errors.New("--storage s3 needs --storage-bucket, --storage-access-key-env and --storage-secret-key-env")
		}
	default:
		return fmt.Errorf("--storage %q must be disk or s3", c.Storage.Kind)
	}
	return nil
}

// PollWaitCap is the longest a long-poll is held: MaxPollWait seconds, or
// 600 when it is not set.
func (c *Config) PollWaitCap() time.Duration {
	if c.MaxPollWait <= 0 || c.MaxPollWait > MaxPollWaitLimit {
		return MaxPollWaitLimit * time.Second
	}
	return time.Duration(c.MaxPollWait) * time.Second
}

// Engine is "postgres" with a database URL, else "sqlite".
func (c *Config) Engine() string {
	if c.DatabaseURL != "" {
		return "postgres"
	}
	return "sqlite"
}

// DSN is the database: the URL, or the SQLite file in the data directory.
func (c *Config) DSN() string {
	if c.DatabaseURL != "" {
		return c.DatabaseURL
	}
	return filepath.Join(c.Data, "baton.db")
}

// SetupLinkFile is where a running server writes its current setup link,
// owner-read-only (plan section 4).
func (c *Config) SetupLinkFile() string { return filepath.Join(c.Data, "setup-link") }

// IsLoopbackHost reports whether a host name or address is loopback:
// localhost, 127.0.0.0/8 or ::1.
func IsLoopbackHost(host string) bool {
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	a, err := netip.ParseAddr(host)
	return err == nil && a.IsLoopback()
}
