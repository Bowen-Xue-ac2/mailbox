package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"time"

	"github.com/floatpane/matcha/backend"
	"github.com/floatpane/matcha/config"
	"github.com/floatpane/matcha/fetcher"
)

// ListJSON defines the structure for a single email in the JSON output.
type ListJSON struct {
	UID     uint32    `json:"uid"`
	From    string    `json:"from"`
	Subject string    `json:"subject"`
	Date    time.Time `json:"date"`
	IsRead  bool      `json:"is_read"`
}

// RunList implements the "list" subcommand.
func RunList(args []string) error {
	return runMailbox("list", args, fetcher.SyncFolderEmails)
}

func RunFetch(args []string) error {
	return runMailbox("fetch", args, fetcher.SyncFolderEmails)
}

func RunRefresh(args []string) error {
	return runMailbox("refresh", args, fetcher.SyncFolderEmails)
}

type folderSync func(*config.Account, string) ([]fetcher.Email, error)

type mailboxOptions struct {
	command, folder, from string
	json, cached          bool
	limit, offset         uint32
}

func parseMailbox(command string, args []string, stderr io.Writer) (mailboxOptions, error) {
	opts := mailboxOptions{command: command, folder: inboxFolder}
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&opts.from, "from", "", "Email address of the account to use")
	fs.BoolVar(&opts.json, "json", false, "Output in JSON format")
	var limit, offset uint64
	if command != "refresh" {
		fs.BoolVar(&opts.cached, "cached", false, "Read only the local folder snapshot, without a server request")
		fs.Uint64Var(&limit, "limit", 50, "Number of messages (1–1000)")
		fs.Uint64Var(&offset, "offset", 0, "Messages to skip")
	}
	fs.Usage = func() {
		fprintln(stderr, "Usage: x_mail "+command+" [folder] [options]")
		fs.PrintDefaults()
	}
	positionals, err := parseInterspersed(fs, args)
	if err != nil {
		return opts, err
	}
	if len(positionals) > 1 {
		return opts, fmt.Errorf("unexpected arguments: %v", positionals[1:])
	}
	if len(positionals) > 0 {
		opts.folder = NormalizeFolder(positionals[0])
	}
	if command != "refresh" {
		if limit < 1 || limit > 1000 {
			return opts, errors.New("--limit must be between 1 and 1000")
		}
		if offset > math.MaxUint32-limit {
			return opts, errors.New("--offset is too large")
		}
		opts.limit, opts.offset = uint32(limit), uint32(offset)
	}
	return opts, nil
}

func runMailbox(command string, args []string, syncFolder folderSync) error {
	opts, err := parseMailbox(command, args, ErrOut)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	cfg, account, err := resolveAccount(opts.from)
	if err != nil {
		return err
	}
	return opts.run(cfg, account, syncFolder, config.LoadFolderEmailCache, Out)
}

func (opts mailboxOptions) run(cfg *config.Config, account *config.Account, syncFolder folderSync, load func(string) ([]config.CachedEmail, error), out io.Writer) error {
	folder := opts.folder
	if opts.command == "refresh" {
		// Use the same incremental sync and cache as the interactive inbox.
		emails, err := syncFolder(account, folder)
		if err != nil {
			return fmt.Errorf("could not sync folder: %w", err)
		}
		unread := 0
		for _, email := range emails {
			if !email.IsRead {
				unread++
			}
		}
		if opts.json {
			return json.NewEncoder(out).Encode(map[string]any{
				"folder": folder, "total": len(emails), "unread": unread,
			})
		}
		fprintf(out, "X_mail  /  %s  ·  %d messages  ·  %d unread  ·  synced %s\n",
			sanitizeTextForTable(folder), len(emails), unread, time.Now().Format("15:04:05"))
		return nil
	}

	if opts.cached {
		if account.ID == "" {
			return errors.New("a stable account ID is required for cached reads")
		}
		rows, err := load(folder)
		if err != nil {
			return fmt.Errorf("could not read folder cache; run x_mail refresh first: %w", err)
		}
		// Folders are shared by several accounts. Filter before applying the offset.
		page := make([]backend.Email, 0, opts.limit)
		for i := range rows {
			e := &rows[i]
			if e.AccountID != account.ID {
				continue
			}
			if opts.offset > 0 {
				opts.offset--
				continue
			}
			page = append(page, backend.Email{UID: e.UID, From: e.From, Subject: e.Subject, Date: e.Date, IsRead: e.IsRead})
			if len(page) == int(opts.limit) {
				break
			}
		}
		if !opts.json {
			fprintln(out, "X_mail  /  local cache  ·  use refresh to sync")
		}
		return writeEmails(out, page, opts.json)
	}

	// Keep one-shot fetches independent of daemon startup.
	svc := NewServiceFunc(cfg, false)
	defer func() { _ = svc.Close() }()

	emails, err := svc.FetchEmails(account.ID, folder, opts.limit, opts.offset)
	if err != nil {
		return fmt.Errorf("could not fetch emails: %w", err)
	}

	return writeEmails(out, emails, opts.json)
}
