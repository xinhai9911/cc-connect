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

func runMonitor(args []string) {
	if len(args) == 0 {
		printMonitorUsage()
		return
	}

	switch args[0] {
	case "trigger":
		runMonitorTrigger(args[1:])
	case "--help", "-h", "help":
		printMonitorUsage()
	default:
		fmt.Fprintf(os.Stderr, "Unknown monitor subcommand: %s\n", args[0])
		printMonitorUsage()
		os.Exit(1)
	}
}

func runMonitorTrigger(args []string) {
	req, dataDir, err := parseMonitorTriggerArgs(args)
	if err != nil {
		if errors.Is(err, errMonitorUsage) {
			printMonitorTriggerUsage()
			return
		}
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		printMonitorTriggerUsage()
		os.Exit(1)
	}

	sockPath := resolveSocketPath(dataDir)
	if _, err := os.Stat(sockPath); os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Error: cc-connect is not running (socket not found: %s)\n", sockPath)
		os.Exit(1)
	}

	injectReq, err := core.BuildMonitorInjectRequest(&req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: invalid monitor request: %v\n", err)
		os.Exit(1)
	}

	payload, err := json.Marshal(injectReq)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to encode monitor payload: %v\n", err)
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

	fmt.Println("Monitor event delivered successfully.")
}

var errMonitorUsage = errors.New("show monitor usage")

func parseMonitorTriggerArgs(args []string) (core.MonitorTriggerRequest, string, error) {
	var req core.MonitorTriggerRequest
	var dataDir string
	var stdinRaw bool
	var stdinJSON bool
	var jsonFile string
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
		case "--source":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--source requires a value")
			}
			i++
			req.Source = args[i]
		case "--title":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--title requires a value")
			}
			i++
			req.Title = args[i]
		case "--severity":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--severity requires a value")
			}
			i++
			req.Severity = args[i]
		case "--summary":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--summary requires a value")
			}
			i++
			req.Summary = args[i]
		case "--details":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--details requires a value")
			}
			i++
			req.Details = args[i]
		case "--message", "-m":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--message requires a value")
			}
			i++
			req.Message = args[i]
		case "--stdin":
			stdinRaw = true
		case "--stdin-json":
			stdinJSON = true
		case "--json-file":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--json-file requires a path")
			}
			i++
			jsonFile = args[i]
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
			return req, "", errMonitorUsage
		default:
			positional = append(positional, args[i])
		}
	}

	if stdinRaw && stdinJSON {
		return req, "", fmt.Errorf("--stdin and --stdin-json are mutually exclusive")
	}
	if jsonFile != "" && stdinJSON {
		return req, "", fmt.Errorf("--json-file and --stdin-json are mutually exclusive")
	}

	if jsonFile != "" {
		data, err := os.ReadFile(jsonFile)
		if err != nil {
			return req, "", fmt.Errorf("reading %s: %w", jsonFile, err)
		}
		if err := json.Unmarshal(data, &req); err != nil {
			return req, "", fmt.Errorf("invalid monitor JSON in %s: %w", jsonFile, err)
		}
	}
	if stdinJSON {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return req, "", fmt.Errorf("reading stdin: %w", err)
		}
		if err := json.Unmarshal(data, &req); err != nil {
			return req, "", fmt.Errorf("invalid monitor JSON from stdin: %w", err)
		}
	}
	if stdinRaw {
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
	if req.Source == "" {
		req.Source = "monitor"
	}
	if req.Message == "" && len(positional) > 0 {
		req.Message = strings.Join(positional, " ")
	}

	if _, err := core.BuildMonitorInjectRequest(&req); err != nil {
		return req, "", err
	}
	return req, dataDir, nil
}

func printMonitorUsage() {
	fmt.Print(`Usage: cc-connect monitor <subcommand> [options]

Subcommands:
  trigger    Deliver a monitor event into an IM session
`)
}

func printMonitorTriggerUsage() {
	fmt.Println(`Usage: cc-connect monitor trigger [options]
       cc-connect monitor trigger [options] <message>
       cc-connect monitor trigger [options] --stdin < file
       cc-connect monitor trigger [options] --stdin-json < event.json
       cc-connect monitor trigger [options] --json-file /path/to/event.json

Deliver a generic monitor event into the target IM session. This is the
high-level contract for arbitrary watcher processes.

Options:
  -p, --project <name>      Target project (optional if CC_PROJECT is set)
  -s, --session <key>       Target session key (optional if CC_SESSION_KEY is set)
      --source <name>       Monitor source label (default: monitor)
      --title <text>        Human-readable monitor title
      --severity <level>    Severity label such as info|warning|critical
      --summary <text>      Short summary of the event
      --details <text>      Longer details or probe output
  -m, --message <text>      Raw monitor prompt/message to inject directly
      --stdin               Read raw message from stdin
      --stdin-json          Read monitor event JSON from stdin
      --json-file <path>    Read monitor event JSON from a file
      --session-mode <m>    reuse (default) or new_per_run
      --mode <mode>         Per-run agent mode override
      --data-dir <dir>      cc-connect data dir (default: ~/.cc-connect)
  -h, --help                Show this help message

JSON envelope fields:
  project, session_key, source, title, severity, summary, details, message,
  metadata, session_mode, mode

Examples:
  cc-connect monitor trigger --source river --title "RIVER OI spike" --summary "OI +25%% in 5m" --details "Funding flat, spot lagging"
  printf '{"title":"CI failure","summary":"main build failed","details":"job #3812"}' | cc-connect monitor trigger --stdin-json
  cc-connect monitor trigger --json-file /tmp/monitor-event.json`)
}
