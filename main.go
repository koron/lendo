package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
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

func findFile(name string, path []string) (string, error) {
	for _, dir := range path {
		p := filepath.Join(dir, name)
		info, err := os.Stat(p)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return "", err
		}
		if !info.IsDir() {
			return p, nil
		}
	}
	return "", fmt.Errorf("file %q not found in path: %+v", name, path)
}

func findDir(name string, path []string) (string, error) {
	for _, dir := range path {
		p := filepath.Join(dir, name)
		info, err := os.Stat(p)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return "", err
		}
		if info.IsDir() {
			return p, nil
		}
	}
	return "", fmt.Errorf("dir %q not found in path: %+v", name, path)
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
	if err := verifyPrecondLendo(); err != nil {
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
	sudoersFile string
	sudoersDir  string

	sudoCmd   string
	visudoCmd string
)

// verifyPrecondLendo verifies preconditions to run "lendo"
func verifyPrecondLendo() error {
	var err error

	// Check paths of sudoers and sudoers.d
	sudoersPath := []string{"/etc", "/usr/local/etc"}
	sudoersDir, err = findDir("sudoers.d", sudoersPath)
	if err != nil {
		return err
	}
	sudoersFile, err = findFile("sudoers", sudoersPath)
	if err != nil {
		return err
	}

	// Check sudoers and sudoers.d are in same dir.
	if filepath.Dir(sudoersDir) != filepath.Dir(sudoersFile) {
		return fmt.Errorf("sudoers.d (%s) and sudoers (%s) are expected to be in same dir", sudoersDir, sudoersFile)
	}

	// Check sudoers contains `includedir {sudoers.d} path
	if err := sudoersIncludeDir(sudoersFile, sudoersDir); err != nil {
		return err
	}

	// Check "sudo" command path
	sudoCmd, err = findCommand("sudo", []string{
		"/usr/bin", "/usr/local/bin",
	})
	if err != nil {
		return err
	}

	// Check "visudo" command path
	visudoCmd, err = findCommand("visudo", []string{
		"/usr/sbin", "/usr/local/sbin",
	})
	if err != nil {
		return err
	}
	return nil
}

func sudoersIncludeDir(name, dir string) error {
	rx, err := regexp.Compile(`^[@#]includedir\s+` + regexp.QuoteMeta(dir) + `/?\s*$`)
	if err != nil {
		return err
	}
	f, err := os.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if rx.Match(scanner.Bytes()) {
			return nil
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return fmt.Errorf("%s does not have \"@includedir %s\", lendo won't work", name, dir)
}

func lendo(ctx context.Context, param lendoParam) error {
	// TODO: implement lendo
	return nil
}
