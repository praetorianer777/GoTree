// Package config resolves the runtime settings from flags and environment.
package config

import (
	"errors"
	"flag"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config holds everything the server needs to start.
type Config struct {
	// DataDir holds the SQLite database and uploaded media.
	DataDir string
	// ListenAddr is the address the HTTP server binds to, e.g. ":8080". The
	// default, 127.0.0.1:8080, keeps a fresh instance off the network; the
	// container image sets :8080 and compose publishes it on 127.0.0.1.
	ListenAddr string
	// AdminUser and AdminPassword create the first account on startup when
	// there is none yet, instead of the setup screen. Ignored afterwards.
	// AdminPasswordFile names a file holding the password instead, such as
	// a Docker secret; at most one of the two is set.
	AdminUser         string
	AdminPassword     string
	AdminPasswordFile string
	// MaxUploadMB limits the size of one uploaded file.
	MaxUploadMB int
	// TrustedProxies are the reverse proxies whose X-Forwarded-For header
	// is believed when counting failed logins per client.
	TrustedProxies []netip.Prefix
}

// MediaDir is where uploaded files are kept inside DataDir.
func (c Config) MediaDir() string {
	return filepath.Join(c.DataDir, "media")
}

// TempDir holds working copies of the database inside DataDir. Nothing in
// it outlives a request, so it is emptied at startup.
func (c Config) TempDir() string {
	return filepath.Join(c.DataDir, "tmp")
}

// DBPath is the location of the SQLite database inside DataDir.
func (c Config) DBPath() string {
	return filepath.Join(c.DataDir, "gotree.db")
}

// ErrUsage marks a command line Load cannot read. It has already printed
// what is wrong and how to call gotree.
var ErrUsage = errors.New("invalid command line")

// Load parses args (without the program name). Flags win over environment
// variables, which win over the defaults.
func Load(args []string, getenv func(string) string) (Config, error) {
	cfg := Config{
		DataDir:           envOr(getenv, "GOTREE_DATA_DIR", "data"),
		ListenAddr:        envOr(getenv, "GOTREE_LISTEN_ADDR", "127.0.0.1:8080"),
		AdminUser:         envOr(getenv, "GOTREE_ADMIN_USER", "admin"),
		AdminPassword:     getenv("GOTREE_ADMIN_PASSWORD"),
		AdminPasswordFile: getenv("GOTREE_ADMIN_PASSWORD_FILE"),
		MaxUploadMB:       100,
	}
	if cfg.AdminPassword != "" && cfg.AdminPasswordFile != "" {
		return Config{}, errors.New("set GOTREE_ADMIN_PASSWORD or GOTREE_ADMIN_PASSWORD_FILE, not both")
	}
	proxies, err := parseProxies(getenv("GOTREE_TRUSTED_PROXIES"))
	if err != nil {
		return Config{}, err
	}
	cfg.TrustedProxies = proxies
	if v := getenv("GOTREE_MAX_UPLOAD_MB"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			return Config{}, errors.New("GOTREE_MAX_UPLOAD_MB must be a positive number")
		}
		cfg.MaxUploadMB = n
	}

	fs := flag.NewFlagSet("gotree", flag.ContinueOnError)
	fs.StringVar(&cfg.DataDir, "data-dir", cfg.DataDir, "directory for the database and media (env GOTREE_DATA_DIR)")
	fs.StringVar(&cfg.ListenAddr, "listen", cfg.ListenAddr, "HTTP listen address (env GOTREE_LISTEN_ADDR)")
	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		return Config{}, err
	} else if err != nil {
		return Config{}, fmt.Errorf("%w: %w", ErrUsage, err)
	}
	// Without this, "gotree -data-dir X reset-password admin" would start
	// the server instead of resetting the password.
	if fs.NArg() > 0 {
		fmt.Fprintf(fs.Output(), "unexpected argument %q; a command goes first, as in: gotree reset-password -data-dir DIR USERNAME\n", fs.Arg(0))
		fs.Usage()
		return Config{}, fmt.Errorf("%w: unexpected argument %q", ErrUsage, fs.Arg(0))
	}

	if cfg.DataDir == "" {
		return Config{}, errors.New("data dir must not be empty")
	}
	if cfg.ListenAddr == "" {
		return Config{}, errors.New("listen address must not be empty")
	}
	return cfg, nil
}

// parseProxies reads a comma-separated list of CIDR ranges; a bare address
// stands for itself.
func parseProxies(list string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, item := range strings.Split(list, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if !strings.Contains(item, "/") {
			addr, err := netip.ParseAddr(item)
			if err != nil {
				return nil, fmt.Errorf("GOTREE_TRUSTED_PROXIES: %q is not an address or CIDR range", item)
			}
			addr = addr.Unmap()
			out = append(out, netip.PrefixFrom(addr, addr.BitLen()))
			continue
		}
		p, err := netip.ParsePrefix(item)
		if err != nil {
			return nil, fmt.Errorf("GOTREE_TRUSTED_PROXIES: %q is not an address or CIDR range", item)
		}
		if p.Addr().Is4In6() {
			p = netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-96)
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

// ReadAdminPassword returns the bootstrap administrator's password from
// AdminPassword or the file AdminPasswordFile, without the line break a
// file usually ends with.
func (c Config) ReadAdminPassword() (string, error) {
	if c.AdminPasswordFile == "" {
		return c.AdminPassword, nil
	}
	b, err := os.ReadFile(c.AdminPasswordFile)
	if err != nil {
		return "", fmt.Errorf("GOTREE_ADMIN_PASSWORD_FILE: %w", err)
	}
	password := strings.TrimRight(string(b), "\r\n")
	if password == "" {
		return "", errors.New("GOTREE_ADMIN_PASSWORD_FILE: the file is empty")
	}
	return password, nil
}

// FromOS loads the configuration from the process arguments and environment.
func FromOS() (Config, error) {
	return Load(os.Args[1:], os.Getenv)
}

func envOr(getenv func(string) string, key, fallback string) string {
	if v := getenv(key); v != "" {
		return v
	}
	return fallback
}
