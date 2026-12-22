package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"syscall"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := lendoRun(ctx, os.Args[1:]); err != nil {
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

type monitorType int

const (
	monitorTypeAuthlog monitorType = iota + 1
	monitorTypeJournald
)

var (
	sudoersFile string
	sudoersDir  string

	sudoCmd   string
	visudoCmd string

	monitor       monitorType = monitorTypeAuthlog
	journalctlCmd string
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

	// Check sudoers and sudoers.d are in same dir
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

	if runtime.GOOS == "linux" {
		journalctlCmd, err = findCommand("journalctl", []string{"/usr/bin"})
		if err != nil {
			return err
		}
		monitor = monitorTypeJournald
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
	if err := cleanupStaleSudoers(sudoersDir); err != nil {
		return fmt.Errorf("fatal error on cleaning stale sudoers: %w", err)
	}

	tmpName := filepath.Join(sudoersDir, fmt.Sprintf(".lendo-%d", os.Getpid()))
	sudoersName := filepath.Join(sudoersDir, fmt.Sprintf("lendo-%d", os.Getpid()))

	// Generate a sudoers file as temporal
	if err := generateTemporalSudoers(param, tmpName); err != nil {
		return fmt.Errorf("failed to generate temporal sudoers: %w", err)
	}

	// Check the temporal sudoers file
	if err := checkSudoers(ctx, tmpName); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("failed to check temporal sudoers: %w", err)
	}

	// Monitor sudo's log file for limit
	ctx2, cancel := context.WithTimeout(ctx, param.timeout)
	defer cancel()
	ch := make(chan error, 1)
	go monitorSudoLog(ctx2, param, ch)

	// Move/Install the file to sudoersDir
	if err := installSudoers(tmpName, sudoersName); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("failed to install sudoers: %w", err)
	}

	// Remove the file at the end of the function
	defer func() {
		err := os.Remove(sudoersName)
		if err != nil {
			log.Printf("WARN: failed to remove the sudoers file, try to remove it manually: %q: %s", sudoersName, err)
		}
	}()

	select {
	case err := <-ch:
		if err != nil {
			return fmt.Errorf("failed to monitoring sudo log: %w", err)
		}
	case <-ctx2.Done():
	}

	return nil
}

func cleanupStaleSudoers(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		pid, ok := extractPid(entry.Name())
		if !ok {
			continue
		}
		proc, err := os.FindProcess(pid)
		if err != nil {
			continue
		}
		err = proc.Signal(syscall.Signal(0))
		if err == nil || (!errors.Is(err, os.ErrProcessDone) && !errors.Is(err, syscall.ESRCH)) {
			continue
		}
		name := filepath.Join(dir, entry.Name())
		if err := os.Remove(name); err != nil {
			log.Printf("WARN: failed to delete stale sudoers: %q: %s", name, err)
		}
	}
	return nil
}

func extractPid(name string) (int, bool) {
	var pid int
	if n, err := fmt.Sscanf(name, "lendo-%d", &pid); err == nil && n == 1 {
		return pid, true
	}
	if n, err := fmt.Sscanf(name, ".lendo-%d", &pid); err == nil && n == 1 {
		return pid, true
	}
	return 0, false
}

func generateTemporalSudoers(param lendoParam, name string) error {
	tmpfile, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC|os.O_EXCL, 0440)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(tmpfile, "%s ALL=(%s) NOPASSWD: %s\n", param.user, param.runas, param.command)
	if err != nil {
		tmpfile.Close()
		os.Remove(name)
		return err
	}
	if err := tmpfile.Close(); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

func checkSudoers(ctx context.Context, name string) error {
	cmd := exec.CommandContext(ctx, visudoCmd, "-cqf", name)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("sudoers syntax error: %w", err)
	}
	return nil
}

func installSudoers(src, dst string) error {
	return os.Rename(src, dst)
}

func monitorSudoLog(ctx context.Context, param lendoParam, ch chan<- error) {
	switch monitor {
	case monitorTypeAuthlog:
		monitorAuthlog(ctx, param, ch)
	case monitorTypeJournald:
		monitorJournald(ctx, param, ch)
	}
}

func monitorAuthlog(ctx context.Context, param lendoParam, ch chan<- error) {
	rx, err := regexp.Compile(fmt.Sprintf(`\bsudo\b.*:\s*%s\s*:.* ; USER=%s ; COMMAND=%s(?:\s*|$)`,
		regexp.QuoteMeta(param.user), regexp.QuoteMeta(param.runas), regexp.QuoteMeta(param.command)))
	if err != nil {
		ch <- err
		return
	}

	authlog := "/var/log/auth.log"
	f, err := os.Open(authlog)
	if err != nil {
		ch <- err
		return
	}
	defer f.Close()
	if _, err := f.Seek(0, io.SeekEnd); err != nil {
		ch <- err
		return
	}

	reader := bufio.NewReader(f)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	// Terminate once the number of `sudo` executions reaches the limit
	var count int
	buf := &bytes.Buffer{}
	for {
		select {
		case <-ctx.Done():
			ch <- nil
			return

		case <-ticker.C:
			for {
				line, err := reader.ReadBytes('\n')
				if len(line) > 0 {
					buf.Write(line)
				}
				if err != nil {
					if errors.Is(err, io.EOF) {
						// Save unterminated line to buf
						break
					}
					ch <- err
					return
				}

				if rx.Match(buf.Bytes()) {
					count++
					if count >= param.limit {
						ch <- nil
						return
					}
				}
				buf.Reset()
			}
		}
	}
}

type journalRecord struct {
	Comm    string `json:"_COMM"`
	Message string `json:"MESSAGE"`
}

func monitorJournald(ctx context.Context, param lendoParam, ch chan<- error) {
	rx, err := regexp.Compile(fmt.Sprintf(`%s :.* ; USER=%s ; COMMAND=%s(?:\s*|$)`,
		regexp.QuoteMeta(param.user), regexp.QuoteMeta(param.runas), regexp.QuoteMeta(param.command)))
	if err != nil {
		ch <- err
		return
	}

	ctx2, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(ctx2, journalctlCmd, "-n", "0", "-f", "-o", "json", "_COMM=sudo")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		ch <- err
		return
	}
	if err := cmd.Start(); err != nil {
		cancel()
		ch <- err
		return
	}
	defer func() {
		cancel()
		cmd.Wait()
	}()

	reader := bufio.NewReader(stdout)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	// Terminate once the number of `sudo` executions reaches the limit
	var count int
	buf := &bytes.Buffer{}
	for {
		select {
		case <-ctx.Done():
			ch <- nil
			return

		case <-ticker.C:
			for {
				line, err := reader.ReadBytes('\n')
				if len(line) > 0 {
					buf.Write(line)
				}
				if err != nil {
					if errors.Is(err, io.EOF) {
						// Save unterminated line to buf
						break
					}
					ch <- err
					return
				}

				var record journalRecord
				if err := json.Unmarshal(buf.Bytes(), &record); err != nil {
					ch <- err
					return
				}
				buf.Reset()

				if record.Comm == "sudo" && rx.MatchString(record.Message) {
					count++
					if count >= param.limit {
						ch <- nil
						return
					}
				}
			}
		}
	}
}
