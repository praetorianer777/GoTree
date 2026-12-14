package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/praetorianer777/gotree/internal/config"
	"github.com/praetorianer777/gotree/internal/db"
	"github.com/praetorianer777/gotree/internal/store"
)

// cli is what the account commands talk to, so tests can stand in for the
// terminal.
type cli struct {
	getenv func(string) string
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
	// readPassword reads a line from the terminal without echoing it, after
	// writing prompt to stderr. Nil when stdin is not a terminal.
	readPassword func(prompt string) (string, error)
}

// runResetPassword implements `gotree reset-password <username>`. The new
// password never comes from an argument, where it would end up in the
// shell history and the process list: it is typed twice without echo, or
// piped in with --stdin.
func (c cli) runResetPassword(args []string) int {
	fs, dataDir, err := c.flags("reset-password")
	if err != nil {
		return c.fail(err)
	}
	fromStdin := fs.Bool("stdin", false, "read the new password from the first line of standard input")
	admin := fs.Bool("admin", false, "also make the user an instance administrator")
	fs.Usage = func() {
		fmt.Fprintln(c.stderr, "usage: gotree reset-password [-data-dir DIR] [-stdin] [-admin] USERNAME")
		fs.PrintDefaults()
	}
	pos, err := parseInterspersed(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 {
		fs.Usage()
		return 2
	}

	ctx := context.Background()
	st, closeDB, err := openStore(ctx, *dataDir)
	if err != nil {
		return c.fail(err)
	}
	defer closeDB()
	u, err := st.UserByUsername(ctx, pos[0])
	if errors.Is(err, store.ErrNotFound) {
		return c.fail(fmt.Errorf("there is no user %q; `gotree users` lists them", pos[0]))
	}
	if err != nil {
		return c.fail(err)
	}
	if u.Kind != store.UserKindPerson {
		return c.fail(fmt.Errorf("%s is a service account, which has no password; it works only with API tokens", u.Username))
	}

	password, err := c.newPassword(u.Username, *fromStdin)
	if err != nil {
		return c.fail(err)
	}
	revoked, err := st.SetPassword(ctx, u.ID, password)
	if err != nil {
		return c.fail(err)
	}
	fmt.Fprintf(c.stdout, "Changed the password of %s, signed them out everywhere and revoked their API tokens (%d).\n", u.Username, revoked)
	if full, err := st.GetUser(ctx, u.ID); err == nil && full.DisabledAt != nil {
		fmt.Fprintf(c.stdout, "Note: the account is disabled; an administrator can enable it under Settings → Users.\n")
	}
	if *admin && u.Role != store.UserRoleAdmin {
		if err := st.SetUserRole(ctx, u.ID, store.UserRoleAdmin); err != nil {
			return c.fail(err)
		}
		fmt.Fprintf(c.stdout, "%s is now an administrator.\n", u.Username)
	}
	return 0
}

func (c cli) newPassword(username string, fromStdin bool) (string, error) {
	if fromStdin {
		line, err := bufio.NewReader(c.stdin).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		password := strings.TrimRight(line, "\r\n")
		if password == "" {
			return "", errors.New("no password on standard input")
		}
		return password, store.ValidatePassword(password)
	}
	if c.readPassword == nil {
		return "", errors.New("standard input is not a terminal; pipe the password in with -stdin")
	}
	password, err := c.readPassword("New password for " + username + ": ")
	if err != nil {
		return "", err
	}
	// Checked before the second prompt, so a too short password does not
	// have to be typed twice to find out.
	if err := store.ValidatePassword(password); err != nil {
		return "", err
	}
	again, err := c.readPassword("Repeat the password: ")
	if err != nil {
		return "", err
	}
	if again != password {
		return "", errors.New("the passwords do not match; nothing was changed")
	}
	return password, nil
}

// runUsers implements `gotree users`: the accounts, to find the name for
// reset-password.
func (c cli) runUsers(args []string) int {
	fs, dataDir, err := c.flags("users")
	if err != nil {
		return c.fail(err)
	}
	fs.Usage = func() {
		fmt.Fprintln(c.stderr, "usage: gotree users [-data-dir DIR]")
		fs.PrintDefaults()
	}
	if pos, err := parseInterspersed(fs, args); err != nil || len(pos) > 0 {
		if err == nil {
			fs.Usage()
		}
		return 2
	}
	ctx := context.Background()
	st, closeDB, err := openStore(ctx, *dataDir)
	if err != nil {
		return c.fail(err)
	}
	defer closeDB()
	users, err := st.ListUsers(ctx)
	if err != nil {
		return c.fail(err)
	}
	w := tabwriter.NewWriter(c.stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "USERNAME\tNAME\tKIND\tROLE\tSTATUS\tLAST SIGN-IN")
	for _, u := range users {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", u.Username, orDash(u.DisplayName), u.Kind, u.Role, status(u), signInTime(u.LastLoginAt))
	}
	if err := w.Flush(); err != nil {
		return c.fail(err)
	}
	return 0
}

// flags starts a flag set with -data-dir, defaulting to what the server
// would use.
func (c cli) flags(name string) (*flag.FlagSet, *string, error) {
	cfg, err := config.Load(nil, c.getenv)
	if err != nil {
		return nil, nil, err
	}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(c.stderr)
	dataDir := fs.String("data-dir", cfg.DataDir, "directory of the database (env GOTREE_DATA_DIR)")
	return fs, dataDir, nil
}

func (c cli) fail(err error) int {
	var ve *store.ValidationError
	if errors.As(err, &ve) {
		for field, msg := range ve.Fields {
			fmt.Fprintf(c.stderr, "%s: %s\n", field, msg)
		}
		return 1
	}
	fmt.Fprintln(c.stderr, err)
	return 1
}

// parseInterspersed allows flags after the positional arguments, as in
// `gotree reset-password admin -stdin`, which the flag package alone stops
// parsing at "admin".
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		if fs.NArg() == 0 {
			return pos, nil
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

// openStore opens the database of an existing data directory. It refuses a
// directory without one, which is almost always a wrong -data-dir, instead
// of creating an empty database there.
func openStore(ctx context.Context, dataDir string) (*store.Store, func(), error) {
	path := config.Config{DataDir: dataDir}.DBPath()
	if _, err := os.Stat(path); err != nil {
		return nil, nil, fmt.Errorf("no GoTree database at %s; set -data-dir or GOTREE_DATA_DIR to the server's data directory", path)
	}
	conn, err := db.Open(ctx, path)
	if err != nil {
		return nil, nil, err
	}
	return store.New(conn), func() { _ = conn.Close() }, nil
}

func status(u store.UserSummary) string {
	switch {
	case u.DisabledAt != nil:
		return "disabled"
	case u.PendingLink != nil && u.PendingLink.Purpose == store.LinkInvite:
		return "invited"
	case u.PendingLink != nil:
		return "reset pending"
	default:
		return "active"
	}
}

func signInTime(at *string) string {
	if at == nil {
		return "never"
	}
	t, err := time.Parse(time.RFC3339Nano, *at)
	if err != nil {
		return *at
	}
	return t.UTC().Format("2006-01-02 15:04 UTC")
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
