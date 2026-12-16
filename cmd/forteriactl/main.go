package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"forteria.dev/forteria/internal/auth"
	"forteria.dev/forteria/internal/config"
	"forteria.dev/forteria/internal/database"
	"forteria.dev/forteria/internal/gitaly"
	"forteria.dev/forteria/internal/projects"
	"forteria.dev/forteria/internal/repositories"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "forteriactl:", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) < 3 {
		return errors.New("usage: forteriactl <user|project|pat|repositories> <command> [flags]")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	db, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return errors.New("database connection failed")
	}
	defer db.Close()
	gitalyClient, err := gitaly.Dial(cfg.GitalySocket, cfg.GitalyTokenFile)
	if err != nil {
		return errors.New("gitaly client initialization failed")
	}
	defer gitalyClient.Close()
	store := projects.NewStore(db.DB)
	lifecycle := repositories.NewLifecycle(db.DB, gitalyClient)
	tokens := auth.NewTokenService(db.DB)
	users := auth.NewService(db.DB)
	args := os.Args[3:]
	switch os.Args[1] + " " + os.Args[2] {
	case "user create":
		flags := flag.NewFlagSet("user create", flag.ContinueOnError)
		username := flags.String("username", "", "username")
		passwordStdin := flags.Bool("password-stdin", false, "read the browser password from standard input")
		if err := flags.Parse(args); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return errors.New("unexpected positional arguments")
		}
		if *passwordStdin {
			info, err := os.Stdin.Stat()
			if err != nil || info.Mode()&os.ModeCharDevice != 0 {
				return errors.New("password must be provided through a pipe or file on stdin")
			}
			password, err := readPassword(os.Stdin)
			if err != nil {
				return err
			}
			user, err := users.CreateWithPassword(ctx, *username, password)
			if err != nil {
				return err
			}
			return writeJSON(user)
		}
		user, err := store.CreateUser(ctx, *username)
		if err != nil {
			return err
		}
		return writeJSON(user)
	case "project create":
		flags := flag.NewFlagSet("project create", flag.ContinueOnError)
		owner := flags.String("owner", "", "owner username")
		path := flags.String("path", "", "project path")
		name := flags.String("name", "", "project name")
		visibility := flags.String("visibility", "private", "visibility")
		namespace := flags.String("namespace", "", "personal or group namespace full path")
		if err := flags.Parse(args); err != nil {
			return err
		}
		user, err := store.CreateUser(ctx, *owner)
		if err != nil {
			return err
		}
		var project projects.Project
		if *namespace == "" {
			project, err = store.CreateProject(ctx, user.ID, *path, *name, *visibility)
		} else {
			var namespaceID int64
			namespaceID, err = store.NamespaceIDByPath(ctx, *namespace)
			if err == nil {
				project, err = store.CreateProjectInNamespace(ctx, user.ID, namespaceID, *path, *name, *visibility)
			}
		}
		if err != nil {
			return err
		}
		if err := lifecycle.Create(ctx, project.ID); err != nil {
			return err
		}
		project, err = store.FindByID(ctx, project.ID)
		if err != nil {
			return err
		}
		return writeJSON(project)
	case "project get":
		id, err := parseIDFlags("project get", args)
		if err != nil {
			return err
		}
		project, err := store.FindByID(ctx, id)
		if err != nil {
			return err
		}
		return writeJSON(project)
	case "project delete":
		id, err := parseIDFlags("project delete", args)
		if err != nil {
			return err
		}
		if err := lifecycle.Delete(ctx, id); err != nil {
			return err
		}
		project, err := store.FindByID(ctx, id)
		if err != nil {
			return err
		}
		return writeJSON(project)
	case "pat create":
		flags := flag.NewFlagSet("pat create", flag.ContinueOnError)
		username := flags.String("user", "", "username")
		name := flags.String("name", "integration", "token name")
		scopes := flags.String("scopes", "read_repository", "comma-separated scopes")
		expires := flags.String("expires-at", time.Now().Add(30*24*time.Hour).UTC().Format(time.RFC3339), "RFC3339 expiration")
		if err := flags.Parse(args); err != nil {
			return err
		}
		user, err := store.CreateUser(ctx, *username)
		if err != nil {
			return err
		}
		expiresAt, err := time.Parse(time.RFC3339, *expires)
		if err != nil {
			return errors.New("invalid expiration")
		}
		token, secret, err := tokens.Create(ctx, user.ID, *name, strings.Split(*scopes, ","), expiresAt)
		if err != nil {
			return err
		}
		return writeJSON(struct {
			Token     any    `json:"token_metadata"`
			Secret    string `json:"token"`
			ExpiresAt any    `json:"expires_at"`
		}{Token: token, Secret: secret, ExpiresAt: token.ExpiresAt})
	case "pat revoke":
		flags := flag.NewFlagSet("pat revoke", flag.ContinueOnError)
		username := flags.String("user", "", "username")
		id := flags.Int64("id", 0, "token id")
		if err := flags.Parse(args); err != nil {
			return err
		}
		user, err := store.CreateUser(ctx, *username)
		if err != nil {
			return err
		}
		return tokens.Revoke(ctx, user.ID, *id)
	case "repositories reconcile":
		return lifecycle.Reconcile(ctx)
	default:
		return errors.New("unknown command")
	}
}

func readPassword(input io.Reader) (string, error) {
	contents, err := io.ReadAll(io.LimitReader(input, 130))
	if err != nil || len(contents) > 129 {
		return "", errors.New("invalid password input")
	}
	password := string(contents)
	if strings.HasSuffix(password, "\n") {
		password = strings.TrimSuffix(password, "\n")
		password = strings.TrimSuffix(password, "\r")
	}
	if strings.ContainsAny(password, "\r\n") {
		return "", errors.New("password input must contain exactly one line")
	}
	return password, nil
}

func parseIDFlags(name string, args []string) (int64, error) {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	value := flags.String("id", "", "project id")
	if err := flags.Parse(args); err != nil {
		return 0, err
	}
	id, err := strconv.ParseInt(*value, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("valid project id is required")
	}
	return id, nil
}

func writeJSON(value any) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}
