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
	if err := run(); err != nil {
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
	sudoCmd   string
	visudoCmd string

	user    string
	command string
	runas   string
	limit   int
	timeout time.Duration
}

func run() error {
	var param lendoParam

	// Verify that `sudo` and `visudo` are present.
	sudoCmd, err := findCommand("sudo", []string{
		"/usr/bin", "/usr/local/bin",
	})
	if err != nil {
		return err
	}
	param.sudoCmd = sudoCmd
	visudoCmd, err := findCommand("visudo", []string{
		"/usr/sbin", "/usr/local/sbin",
	})
	if err != nil {
		return err
	}
	param.visudoCmd = visudoCmd

	// Parse flags and arguments
	flag.StringVar(&param.runas, "runas", "root", `user run as`)
	flag.IntVar(&param.limit, "limit", 1, `limit count allowing run`)
	flag.DurationVar(&param.timeout, "timeout", 10*time.Second, `timeout to permit`)
	flag.Parse()
	if flag.NArg() < 2 {
		return fmt.Errorf("required 2 args: {target-user} {command-path}")
	}
	param.user, param.command = flag.Arg(0), flag.Arg(1)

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

	return lendoRun(context.Background(), param)
}

func lendoRun(ctx context.Context, param lendoParam) error {
	// TODO:
	return nil
}
