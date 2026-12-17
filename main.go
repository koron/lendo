package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/user"
	"path/filepath"
	"time"
)

func main() {
	if err := lendoRun(context.Background(), os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func findCommand(name string, path []string) (string, error) {
	for _, dir := range path {
		command := filepath.Join(dir, name)
		if err := checkCommand(command); err == nil {
			return command, nil
		}
	}
	return "", fmt.Errorf("command %q not found in path: %+v", name, path)
}

func checkUser(name string) error {
	_, err := user.Lookup(name)
	return err
}

func checkCommand(command string) error {
	if !filepath.IsAbs(command) {
		return fmt.Errorf("must be absolute: %s", command)
	}
	info, err := os.Stat(command)
	if err != nil {
		return fmt.Errorf("failed to stat: %s: %w", command, err)
	}
	if info.IsDir() || info.Mode().Perm()&0111 == 0 {
		return fmt.Errorf("not executable: %s", command)
	}
	return nil
}

type lendoParam struct {
	user    string
	command string
	runas   string
	limit   int
	timeout time.Duration
}

func lendoRun(ctx context.Context, args []string) error {
	if err := verifyPreconditionCommands(); err != nil {
		return err
	}

	var param lendoParam

	// Parse flags and arguments
	fs := flag.NewFlagSet("lendo", flag.ExitOnError)
	fs.StringVar(&param.runas, "runas", "root", `user run as`)
	fs.IntVar(&param.limit, "limit", 1, `limit count allowing run`)
	fs.DurationVar(&param.timeout, "timeout", 100*time.Second, `timeout to permit`)
	fs.Parse(args)
	if fs.NArg() < 2 {
		return fmt.Errorf("required 2 args: {target-user} {command-path}")
	}
	param.user, param.command = fs.Arg(0), fs.Arg(1)

	// Check parameters
	if err := checkUser(param.user); err != nil {
		return fmt.Errorf("not found target user: %s: %w", param.user, err)
	}
	if err := checkCommand(param.command); err != nil {
		return fmt.Errorf("invalid command-path: %w", err)
	}
	if err := checkUser(param.runas); err != nil {
		return fmt.Errorf("not found run-as user: %s: %w", param.runas, err)
	}
	if param.limit < 1 {
		return fmt.Errorf("limit should be 1 or greater: %d", param.limit)
	}
	if param.timeout < time.Second {
		log.Printf("WARN: timeout is too short: %s", param.timeout)
	}

	return lendo(ctx, param)
}

var (
	sudoCmd   string
	visudoCmd string
)

// verifyPreconditionCommands verifies that `sudo` and `visudo` are present.
func verifyPreconditionCommands() error {
	var err error
	sudoCmd, err = findCommand("sudo", []string{
		"/usr/bin", "/usr/local/bin",
	})
	if err != nil {
		return err
	}
	visudoCmd, err = findCommand("visudo", []string{
		"/usr/sbin", "/usr/local/sbin",
	})
	if err != nil {
		return err
	}
	return nil
}

func lendo(ctx context.Context, param lendoParam) error {
	// TODO:
	return nil
}
