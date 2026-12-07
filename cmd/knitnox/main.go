// Command knitnox runs the Knitnox server.
//
//	knitnox                         start the server (same as "knitnox serve")
//	knitnox account                 show the account's username (for a forgotten one)
//	knitnox create-account USER PASS  make the account, while there is none yet
//	knitnox reset-password PASS     set a new password and sign out everywhere
//	knitnox rename USER             change the username
//	knitnox backup DIR              snapshot database, secret key and uploads into DIR/knitnox-<time>/
//
// Configuration (environment variables):
//
//	KNITNOX_ADDR            listen address            (default ":8080")
//	KNITNOX_DATA            data directory            (default "./data")
//	KNITNOX_SECRET          encryption passphrase     (default: generated into DATA/secret.key)
//	KNITNOX_SECURE_COOKIES  "1" when served over HTTPS
//	KNITNOX_LOG_FILE        also write the log to this file (10 MB, one older file kept)
//	KNITNOX_BACKUP_DIR      automatic backups         (default DATA/backups; "off" disables them)
//	KNITNOX_LOG             "debug" | "info" | "warn"  (default "info")
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/bcrypt"

	"knitnox/internal/engine"
	"knitnox/internal/hub"
	"knitnox/internal/secret"
	"knitnox/internal/store"
	"knitnox/internal/web"
)

// env reads KNITNOX_* and, for installs from before the rename, falls back
// to the matching PARLEY_* variable.
func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	if old, ok := strings.CutPrefix(key, "KNITNOX_"); ok {
		if v := os.Getenv("PARLEY_" + old); v != "" {
			return v
		}
	}
	return def
}

// dbPath returns DATA/knitnox.db. A database from before the rename
// (parley.db, plus its -wal/-shm files) is renamed once, at startup.
func dbPath(dataDir string, log *slog.Logger) string {
	newPath := filepath.Join(dataDir, "knitnox.db")
	oldPath := filepath.Join(dataDir, "parley.db")
	if _, err := os.Stat(newPath); err == nil {
		return newPath
	}
	if _, err := os.Stat(oldPath); err != nil {
		return newPath
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if _, err := os.Stat(oldPath + suffix); err != nil {
			continue
		}
		if err := os.Rename(oldPath+suffix, newPath+suffix); err != nil {
			if log != nil {
				log.Warn("could not rename parley.db to knitnox.db; keeping the old name", "err", err)
			}
			return oldPath
		}
	}
	if log != nil {
		log.Info("renamed database parley.db to knitnox.db")
	}
	return newPath
}

// version is set by the release build (-ldflags "-X main.version=1.2.0");
// a plain `go build` or `go run` leaves it as "dev".
var version = "dev"

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "version" || os.Args[1] == "--version") {
		fmt.Println("knitnox", version)
		return
	}
	level := slog.LevelInfo
	switch env("KNITNOX_LOG", "info") {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	}
	var out io.Writer = os.Stderr
	// Only the server writes the log file; the short commands print to the screen.
	if path := env("KNITNOX_LOG_FILE", ""); path != "" && (len(os.Args) < 2 || os.Args[1] == "serve") {
		lf, err := openLogFile(path, 10<<20)
		if err != nil {
			fmt.Fprintln(os.Stderr, "cannot open the log file:", err)
			os.Exit(1)
		}
		out = io.MultiWriter(os.Stderr, lf)
	}
	log := slog.New(slog.NewTextHandler(out, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(log)

	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve(log)
	case "create-account", "create-admin": // create-admin: the name from when there were several accounts
		if len(os.Args) != 4 {
			fmt.Fprintln(os.Stderr, "usage: knitnox create-account USERNAME PASSWORD")
			os.Exit(2)
		}
		err = createAccount(os.Args[2], os.Args[3])
	case "reset-password":
		if len(os.Args) != 3 && len(os.Args) != 4 { // the old form named the account first
			fmt.Fprintln(os.Stderr, "usage: knitnox reset-password NEW_PASSWORD")
			os.Exit(2)
		}
		err = resetPassword(os.Args[len(os.Args)-1])
	case "account", "list-users":
		err = showAccount()
	case "rename", "rename-user":
		if len(os.Args) != 3 && len(os.Args) != 4 {
			fmt.Fprintln(os.Stderr, "usage: knitnox rename NEW_USERNAME")
			os.Exit(2)
		}
		err = renameAccount(os.Args[len(os.Args)-1])
	case "backup":
		if len(os.Args) != 3 {
			fmt.Fprintln(os.Stderr, "usage: knitnox backup DIR")
			os.Exit(2)
		}
		err = backup(os.Args[2])
	default:
		fmt.Fprintln(os.Stderr, "usage: knitnox [serve | version | account | create-account USER PASS | reset-password PASS | rename USER | backup DIR]")
		os.Exit(2)
	}
	if err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func openStore() (*store.Store, error) {
	dataDir := env("KNITNOX_DATA", "./data")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	pass := env("KNITNOX_SECRET", "")
	if pass == "" {
		var err error
		if pass, err = secret.LoadOrCreateKeyFile(filepath.Join(dataDir, "secret.key")); err != nil {
			return nil, fmt.Errorf("secret key: %w", err)
		}
	}
	box, err := secret.New(pass)
	if err != nil {
		return nil, err
	}
	return store.Open(dbPath(dataDir, slog.Default()), box)
}

func serve(log *slog.Logger) error {
	st, err := openStore()
	if err != nil {
		return err
	}
	defer st.Close()
	if env("KNITNOX_SECRET", "") == "" {
		log.Warn("KNITNOX_SECRET not set; using generated key file in the data directory. Back it up: losing it makes stored API keys unreadable.")
	}

	h := hub.New()
	eng := engine.New(st, h, log)
	if err := eng.Start(); err != nil {
		return err
	}
	dataDir := env("KNITNOX_DATA", "./data")
	backupDir := env("KNITNOX_BACKUP_DIR", filepath.Join(dataDir, "backups"))
	if backupDir == "off" {
		backupDir = ""
	} else {
		log.Info("automatic backups", "dir", backupDir, "hint", "keep this folder on another disk than the data, or copy it elsewhere")
	}
	srv, err := web.New(st, eng, h, log, web.Options{SecureCookies: env("KNITNOX_SECURE_COOKIES", "") == "1",
		DataDir: dataDir, BackupDir: backupDir})
	if err != nil {
		return err
	}

	// Cancelling baseCtx ends long-lived SSE requests during shutdown.
	baseCtx, cancelBase := context.WithCancel(context.Background())
	defer cancelBase()
	srv.StartJanitor(baseCtx)

	httpSrv := &http.Server{
		Addr:              env("KNITNOX_ADDR", ":8080"),
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		// No WriteTimeout: SSE streams are long-lived.
		BaseContext: func(net.Listener) context.Context { return baseCtx },
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("knitnox listening", "addr", httpSrv.Addr)
		errCh <- httpSrv.ListenAndServe()
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case s := <-sig:
		log.Info("shutting down", "signal", s.String())
	}

	cancelBase()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	httpSrv.Shutdown(ctx)
	eng.Shutdown(10 * time.Second)
	log.Info("bye")
	return nil
}

// backup writes a consistent snapshot while the server may keep running.
func backup(dir string) error {
	st, err := openStore()
	if err != nil {
		return err
	}
	defer st.Close()
	out, err := st.Backup(env("KNITNOX_DATA", "./data"), dir)
	if err != nil {
		return err
	}
	fmt.Println("backup written to", out)
	return nil
}

// hashNew checks a new password and returns its hash.
func hashNew(password string) (string, error) {
	if len(password) < 8 {
		return "", errors.New("password must be at least 8 characters")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

// createAccount makes the one account from the command line, instead of on
// the set-up page. It works only while there is none.
func createAccount(username, password string) error {
	hash, err := hashNew(password)
	if err != nil {
		return err
	}
	st, err := openStore()
	if err != nil {
		return err
	}
	defer st.Close()
	if _, err := st.CreateOwner(strings.TrimSpace(username), hash); err != nil {
		if errors.Is(err, store.ErrOwnerExists) {
			return errors.New("this Knitnox already has its account (see: knitnox account); use reset-password or rename to change it")
		}
		return err
	}
	fmt.Println("account created:", strings.TrimSpace(username))
	return nil
}

// resetPassword sets a new password for the account and signs it out everywhere.
func resetPassword(password string) error {
	hash, err := hashNew(password)
	if err != nil {
		return err
	}
	st, err := openStore()
	if err != nil {
		return err
	}
	defer st.Close()
	u, err := st.Owner()
	if err != nil {
		return errors.New("there is no account yet; make it with: knitnox create-account USERNAME PASSWORD")
	}
	if err := st.SetPassword(u.ID, hash); err != nil {
		return err
	}
	if err := st.DeleteUserSessions(u.ID); err != nil { // whoever knew the old password is signed out
		return err
	}
	fmt.Println("password reset and signed out everywhere:", u.Username)
	return nil
}

// showAccount prints the username, so a forgotten one can be looked up.
func showAccount() error {
	st, err := openStore()
	if err != nil {
		return err
	}
	defer st.Close()
	u, err := st.Owner()
	if err != nil {
		fmt.Println("no account yet; open Knitnox in a browser to make it, or run: knitnox create-account USERNAME PASSWORD")
		return nil
	}
	fmt.Println("username:", u.Username)
	return nil
}

// renameAccount changes the username from the command line.
func renameAccount(newName string) error {
	st, err := openStore()
	if err != nil {
		return err
	}
	defer st.Close()
	u, err := st.Owner()
	if err != nil {
		return errors.New("there is no account yet")
	}
	if err := st.SetUsername(u.ID, newName); err != nil {
		return err
	}
	fmt.Printf("renamed %s to %s\n", u.Username, strings.TrimSpace(newName))
	return nil
}
