// Command gotree runs the GoTree server: the JSON API and the embedded web UI.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/praetorianer777/gotree/internal/api"
	"github.com/praetorianer777/gotree/internal/config"
	"github.com/praetorianer777/gotree/internal/db"
	"github.com/praetorianer777/gotree/internal/media"
	"github.com/praetorianer777/gotree/internal/store"
	"github.com/praetorianer777/gotree/web"
	"golang.org/x/term"
)

// version is set at build time with -ldflags "-X main.version=…".
var version = "dev"

func main() {
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		os.Exit(runCommand(os.Args[1], os.Args[2:]))
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	cfg, err := config.FromOS()
	if err != nil {
		os.Exit(configFailure(err, log))
	}
	if err := run(cfg, log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

// configFailure reports a configuration gotree cannot start with and
// returns the exit code: 0 after -h, 2 for a command line that config has
// already explained, 1 for anything else.
func configFailure(err error, log *slog.Logger) int {
	switch {
	case errors.Is(err, flag.ErrHelp):
		return 0
	case errors.Is(err, config.ErrUsage):
		return 2
	}
	log.Error("fatal", "err", err)
	return 1
}

// runCommand runs a subcommand instead of the server. An unknown one is an
// error rather than a server start, so a typo does not launch a second
// server next to the running one.
func runCommand(name string, args []string) int {
	c := cli{getenv: os.Getenv, stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr}
	if fd := int(os.Stdin.Fd()); term.IsTerminal(fd) {
		c.readPassword = func(prompt string) (string, error) {
			fmt.Fprint(os.Stderr, prompt)
			b, err := term.ReadPassword(fd)
			fmt.Fprintln(os.Stderr)
			return string(b), err
		}
	}
	switch name {
	case "healthcheck":
		return runHealthcheck(args, os.Getenv, os.Stderr)
	case "reset-password":
		return c.runResetPassword(args)
	case "users":
		return c.runUsers(args)
	default:
		fmt.Fprintf(os.Stderr, "gotree: unknown command %q\ncommands: healthcheck, reset-password, users; without one, gotree runs the server\n", name)
		return 2
	}
}

// clearTemp removes the database copies and partial uploads that a crash
// or restart left behind, and creates an empty, owner-only temp directory.
func clearTemp(cfg config.Config, files media.Files) error {
	if err := files.ClearTemp(); err != nil {
		return fmt.Errorf("clear media temp dir: %w", err)
	}
	if err := os.RemoveAll(cfg.TempDir()); err != nil {
		return fmt.Errorf("clear temp dir: %w", err)
	}
	if err := os.Mkdir(cfg.TempDir(), 0o700); err != nil {
		return fmt.Errorf("create temp dir: %w", err)
	}
	return nil
}

func run(cfg config.Config, log *slog.Logger) error {
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}

	// sigs is for the running server; ctx cancels the start-up.
	sigs := make(chan os.Signal, 2)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigs)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	conn, err := db.Open(ctx, cfg.DBPath())
	if err != nil {
		return err
	}
	defer conn.Close()

	files := media.Files{Root: cfg.MediaDir()}
	if err := clearTemp(cfg, files); err != nil {
		return err
	}
	st := store.New(conn)
	st.TempDir = cfg.TempDir()
	if err := bootstrapAdmin(ctx, st, cfg, log); err != nil {
		return err
	}
	if err := st.PruneSessions(ctx); err != nil {
		return err
	}
	setupCode := api.NewSetupCode()
	if need, err := st.NeedsSetup(ctx); err != nil {
		return err
	} else if need {
		log.Warn("GoTree is not set up yet: open it in a browser to create the administrator. "+
			"Opened from another machine, the setup screen asks for this setup code", "setupCode", setupCode)
	}

	srv := &http.Server{
		Addr: cfg.ListenAddr,
		Handler: (&api.Server{
			Store:          st,
			Files:          files,
			MaxUpload:      int64(cfg.MaxUploadMB) << 20,
			Version:        version,
			Frontend:       web.Dist(),
			Log:            log,
			TrustedProxies: cfg.TrustedProxies,
			SetupCode:      setupCode,
		}).Handler(),
		// No ReadTimeout or WriteTimeout: they would cut off large uploads,
		// imports, backups and streamed audio. Request bodies get a deadline
		// that moves with their progress instead (see the api package).
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	ln, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		return err
	}
	log.Info("gotree listening", "addr", cfg.ListenAddr, "version", version, "data", cfg.DataDir)
	return serve(srv, ln, sigs, shutdownGrace, log)
}

// shutdownGrace is how long a stop waits for running requests, such as an
// import or a backup download, to finish. compose.yaml gives the container
// a little longer before Docker kills it.
const shutdownGrace = time.Minute

// serve runs srv on ln until it fails or a signal comes. Then it waits up
// to grace for the running requests; a second signal stops it at once.
func serve(srv *http.Server, ln net.Listener, sigs <-chan os.Signal, grace time.Duration, log *slog.Logger) error {
	var handlers sync.WaitGroup
	inner := srv.Handler
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlers.Add(1)
		defer handlers.Done()
		inner.ServeHTTP(w, r)
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv.BaseContext = func(net.Listener) context.Context { return ctx }

	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-sigs:
	}

	log.Info("shutting down; waiting for running requests, a second Ctrl-C stops at once", "grace", grace)
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), grace)
	defer cancelShutdown()
	done := make(chan error, 1)
	go func() { done <- srv.Shutdown(shutdownCtx) }()
	var err error
	select {
	case err = <-done:
	case <-sigs:
		err = errors.New("stopped before the running requests finished")
	}
	if err == nil {
		return nil
	}
	// Cancelling the requests' context makes the handlers drop their
	// database work, so the caller closes the database under as few of
	// them as possible.
	cancel()
	srv.Close()
	stopped := make(chan struct{})
	go func() {
		handlers.Wait()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(handlerStop):
	case <-sigs:
	}
	return fmt.Errorf("shutdown: %w", err)
}

// handlerStop is how long cancelled handlers get to return.
const handlerStop = 5 * time.Second

// bootstrapAdmin creates the first account from the environment, for
// unattended installs. Without GOTREE_ADMIN_PASSWORD(_FILE) the web UI asks
// for it. The administrator has to choose a new password after signing in,
// so the one in the environment stops working.
func bootstrapAdmin(ctx context.Context, st *store.Store, cfg config.Config, log *slog.Logger) error {
	if cfg.AdminPassword == "" && cfg.AdminPasswordFile == "" {
		return nil
	}
	need, err := st.NeedsSetup(ctx)
	if err != nil {
		return err
	}
	if !need {
		log.Info("an account exists, so the bootstrap admin password from the environment is ignored; you can remove it")
		return nil
	}
	password, err := cfg.ReadAdminPassword()
	if err != nil {
		return err
	}
	in := store.SetupInput{Username: cfg.AdminUser, Password: password, MustChangePassword: true}
	if _, err := st.Setup(ctx, in); err != nil {
		return fmt.Errorf("create admin from the environment: %w", err)
	}
	log.Info("created admin account from the environment; it must choose a new password after signing in", "user", cfg.AdminUser)
	return nil
}
