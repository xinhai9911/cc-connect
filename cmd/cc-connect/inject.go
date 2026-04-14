package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"

	"github.com/chenhg5/cc-connect/core"
)

func runInject(args []string) {
	req, dataDir, err := parseInjectArgs(args)
	if err != nil {
		if errors.Is(err, errInjectUsage) {
			printInjectUsage()
			return
		}
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		printInjectUsage()
		os.Exit(1)
	}

	sockPath := resolveSocketPath(dataDir)
	if _, err := os.Stat(sockPath); os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Error: cc-connect is not running (socket not found: %s)\n", sockPath)
		os.Exit(1)
	}

	payload, err := json.Marshal(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to encode inject payload: %v\n", err)
		os.Exit(1)
	}

	client := &http.Client{
		Transport: &http.Transport{
			DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
				return net.Dial("unix", sockPath)
			},
		},
	}

	resp, err := client.Post("http://unix/inject", "application/json", bytes.NewReader(payload))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to connect: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "Error: %s\n", strings.TrimSpace(string(body)))
		os.Exit(1)
	}

	fmt.Println("Message injected successfully.")
}

var errInjectUsage = errors.New("show inject usage")

func parseInjectArgs(args []string) (core.InjectRequest, string, error) {
	var req core.InjectRequest
	var dataDir string
	var useStdin bool
	var positional []string

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--project", "-p":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--project requires a value")
			}
			i++
			req.Project = args[i]
		case "--session", "--session-key", "-s":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--session requires a value")
			}
			i++
			req.SessionKey = args[i]
		case "--message", "-m":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--message requires a value")
			}
			i++
			req.Message = args[i]
		case "--stdin":
			useStdin = true
		case "--source":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--source requires a value")
			}
			i++
			req.Source = args[i]
		case "--user-id":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--user-id requires a value")
			}
			i++
			req.UserID = args[i]
		case "--user-name":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--user-name requires a value")
			}
			i++
			req.UserName = args[i]
		case "--session-mode":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--session-mode requires a value")
			}
			i++
			req.SessionMode = args[i]
		case "--mode":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--mode requires a value")
			}
			i++
			req.Mode = args[i]
		case "--data-dir":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--data-dir requires a value")
			}
			i++
			dataDir = args[i]
		case "--help", "-h":
			return req, "", errInjectUsage
		default:
			positional = append(positional, args[i])
		}
	}

	if useStdin {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return req, "", fmt.Errorf("reading stdin: %w", err)
		}
		req.Message = strings.TrimSpace(string(data))
	}
	if req.Project == "" {
		req.Project = strings.TrimSpace(os.Getenv("CC_PROJECT"))
	}
	if req.SessionKey == "" {
		req.SessionKey = strings.TrimSpace(os.Getenv("CC_SESSION_KEY"))
	}
	if req.Message == "" {
		req.Message = strings.Join(positional, " ")
	}
	req.Source = strings.TrimSpace(req.Source)
	if req.Source == "" {
		req.Source = "inject"
	}
	req.SessionMode = strings.TrimSpace(req.SessionMode)
	req.Mode = strings.TrimSpace(req.Mode)

	if req.Message == "" {
		return req, "", fmt.Errorf("message is required")
	}
	if req.SessionKey == "" {
		return req, "", fmt.Errorf("session key is required")
	}

	return req, dataDir, nil
}

func printInjectUsage() {
	fmt.Println(`Usage: cc-connect inject [options] <message>
       cc-connect inject [options] -m <message>
       cc-connect inject [options] --stdin < file

Inject a synthetic inbound message into an active cc-connect session so the
project agent handles it as part of the normal conversation flow.

Options:
  -m, --message <text>      Message to inject (preferred over positional args)
      --stdin               Read message from stdin
  -p, --project <name>      Target project (optional if CC_PROJECT is set)
  -s, --session <key>       Target session key (optional if CC_SESSION_KEY is set)
      --source <name>       Synthetic source label (default: inject)
      --user-id <id>        Override synthetic sender ID
      --user-name <name>    Override synthetic sender name
      --session-mode <m>    reuse (default) or new_per_run
      --mode <mode>         Per-inject agent mode override
      --data-dir <dir>      cc-connect data dir (default: ~/.cc-connect)
  -h, --help                Show this help message

Examples:
  cc-connect inject --source monitor --message "RIVER OI spiked 25%; analyze now."
  cc-connect inject --session-mode new_per_run "Review this monitor event."
  printf "Synthetic prompt" | cc-connect inject --stdin --source heartbeat`)
}
