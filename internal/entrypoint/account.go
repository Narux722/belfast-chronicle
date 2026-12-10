package entrypoint

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gateway"
)

// accountCommand is `belfast account ...`: the accounts of the client's own
// login (its username / password panel, used instead of the publisher's SDK
// when the device has server_config.txt or the gateway is on 10.0.x.x), from
// the command line, next to a running server or not: the gateway reads them
// at each login.
//
//   - account list: every account with its commander;
//   - account link <username> --commander N: the username logs into an
//     existing commander, whatever account that commander was made with. A
//     commander has one username: linking another replaces it. The password
//     is the first line of standard input;
//   - account unlink <username>: the username stops existing. The commander
//     stays, with the account it was made with.
func accountCommand(dbPath *string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "account",
		Short: "List, link and unlink the accounts of the client's own login",
	}
	list := &cobra.Command{
		Use:   "list",
		Short: "List the own-login accounts with their commander",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			lines, err := runAccountList(*dbPath)
			printOrFail("account list", lines, err)
		},
	}
	var commander uint
	link := &cobra.Command{
		Use:   "link <username>",
		Short: "Make a username log into an existing commander (the password is read from standard input)",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			password, err := readPassword(os.Stdin, os.Stderr)
			if err != nil {
				printOrFail("account link", nil, err)
			}
			lines, err := runAccountLink(*dbPath, args[0], uint32(commander), password, time.Now())
			printOrFail("account link", lines, err)
		},
	}
	link.Flags().UintVar(&commander, "commander", 0, "the commander the username logs into")
	link.MarkFlagRequired("commander")
	unlink := &cobra.Command{
		Use:   "unlink <username>",
		Short: "Remove an own-login account (its commander stays)",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			lines, err := runAccountUnlink(*dbPath, args[0])
			printOrFail("account unlink", lines, err)
		},
	}
	cmd.AddCommand(list, link, unlink)
	return cmd
}

func printOrFail(what string, lines []string, err error) {
	for _, line := range lines {
		fmt.Println(line)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, what+":", err)
		os.Exit(1)
	}
}

// readPassword reads the password from in: its first line, without the line
// end. It is not echoed back nor kept anywhere but as its hash.
func readPassword(in io.Reader, prompt io.Writer) (string, error) {
	fmt.Fprint(prompt, "password (first line of standard input): ")
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !(errors.Is(err, io.EOF) && line != "") {
		return "", fmt.Errorf("no password on standard input")
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func runAccountList(dbPath string) ([]string, error) {
	store, err := db.Open(dbPath)
	if err != nil {
		return nil, fmt.Errorf("database %s: %w", dbPath, err)
	}
	defer store.Close()
	rows, err := store.AdminListInnerAccounts(context.Background())
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []string{"no own-login accounts"}, nil
	}
	var lines []string
	for _, row := range rows {
		commander := "no commander yet"
		if c, err := store.GetCommanderByAccount(context.Background(), row.AccountID); err == nil {
			commander = fmt.Sprintf("commander %d %q, level %d", c.ID, c.Name, c.Level)
		}
		lines = append(lines, fmt.Sprintf("%s: account %d, %s", row.Username, row.AccountID, commander))
	}
	return lines, nil
}

// runAccountLink makes username log into the commander: an own-login account
// with the commander's account id. The username a commander had before is
// replaced; a username that logs into another commander is refused.
func runAccountLink(dbPath, username string, commanderID uint32, password string, now time.Time) ([]string, error) {
	if strings.TrimSpace(username) == "" || username != strings.TrimSpace(username) {
		return nil, fmt.Errorf("the username can't be empty nor start or end with spaces")
	}
	if password == "" {
		return nil, fmt.Errorf("the password can't be empty")
	}
	store, err := db.Open(dbPath)
	if err != nil {
		return nil, fmt.Errorf("database %s: %w", dbPath, err)
	}
	defer store.Close()
	ctx := context.Background()
	commander, err := store.GetCommander(ctx, commanderID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("no commander %d", commanderID)
	}
	if err != nil {
		return nil, err
	}
	hash, err := gateway.InnerPasswordHash(password)
	if err != nil {
		return nil, err
	}
	var lines []string
	err = store.InTx(ctx, func(queries *db.Queries) error {
		taken, err := queries.GetInnerAccount(ctx, username)
		switch {
		case err == nil && taken.AccountID != commander.AccountID:
			return fmt.Errorf("the username %q logs into another account (%d): unlink it first", username, taken.AccountID)
		case err != nil && !errors.Is(err, sql.ErrNoRows):
			return err
		}
		if before, err := queries.AdminGetInnerAccount(ctx, commander.AccountID); err == nil && before.Username != username {
			lines = append(lines, fmt.Sprintf("the commander's username %q is replaced", before.Username))
		} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err := queries.AdminDeleteInnerAccount(ctx, commander.AccountID); err != nil {
			return err
		}
		created, err := queries.CreateInnerAccount(ctx, db.CreateInnerAccountParams{
			Username:     username,
			PasswordHash: hash,
			AccountID:    commander.AccountID,
			RegisteredAt: now.Unix(),
		})
		if err == nil && created == 0 {
			err = fmt.Errorf("the account could not be stored")
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return append(lines, fmt.Sprintf("%s now logs into commander %d %q (account %d)", username, commander.ID, commander.Name, commander.AccountID)), nil
}

func runAccountUnlink(dbPath, username string) ([]string, error) {
	store, err := db.Open(dbPath)
	if err != nil {
		return nil, fmt.Errorf("database %s: %w", dbPath, err)
	}
	defer store.Close()
	ctx := context.Background()
	account, err := store.GetInnerAccount(ctx, username)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("no own-login account %q", username)
	}
	if err != nil {
		return nil, err
	}
	if err := store.AdminDeleteInnerAccount(ctx, account.AccountID); err != nil {
		return nil, err
	}
	return []string{fmt.Sprintf("%s removed (account %d keeps its commander)", username, account.AccountID)}, nil
}
