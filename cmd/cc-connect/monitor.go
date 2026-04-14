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
	"strconv"
	"strings"
	"time"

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
	case "register":
		runMonitorRegister(args[1:])
	case "list":
		runMonitorList(args[1:])
	case "info":
		runMonitorInfo(args[1:])
	case "stop":
		runMonitorStop(args[1:])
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
	ensureSocket(sockPath)

	payload, err := json.Marshal(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to encode monitor payload: %v\n", err)
		os.Exit(1)
	}

	resp, err := apiPost(sockPath, "/monitor/trigger", payload)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to connect: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusConflict || resp.StatusCode == http.StatusNotFound {
		var result map[string]any
		if json.Unmarshal(body, &result) == nil {
			if reason, ok := result["reason"].(string); ok && reason != "" {
				fmt.Printf("Monitor event suppressed: %s\n", reason)
				return
			}
		}
		fmt.Printf("Monitor event suppressed: %s\n", strings.TrimSpace(string(body)))
		return
	}
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "Error: %s\n", strings.TrimSpace(string(body)))
		os.Exit(1)
	}

	fmt.Println("Monitor event delivered successfully.")
}

func runMonitorRegister(args []string) {
	req, dataDir, err := parseMonitorRegisterArgs(args)
	if err != nil {
		if errors.Is(err, errMonitorUsage) {
			printMonitorRegisterUsage()
			return
		}
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		printMonitorRegisterUsage()
		os.Exit(1)
	}

	sockPath := resolveSocketPath(dataDir)
	ensureSocket(sockPath)

	payload, _ := json.Marshal(req)
	resp, err := apiPost(sockPath, "/monitor/register", payload)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "Error: %s\n", strings.TrimSpace(string(body)))
		os.Exit(1)
	}

	var spec core.MonitorSpec
	if err := json.Unmarshal(body, &spec); err != nil {
		fmt.Fprintf(os.Stderr, "Error: invalid response: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Monitor registered: %s\n", spec.ID)
	fmt.Printf("Project: %s\n", spec.Project)
	fmt.Printf("Session: %s\n", spec.SessionKey)
	if spec.EndsAt != nil {
		fmt.Printf("Ends at: %s\n", spec.EndsAt.Format(time.RFC3339))
	}
	if spec.MaxTriggers != nil {
		fmt.Printf("Max triggers: %d\n", *spec.MaxTriggers)
	}
	fmt.Printf("Stop on resolved: %t\n", spec.StopOnResolved)
}

func runMonitorList(args []string) {
	var project, dataDir string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--project", "-p":
			if i+1 < len(args) {
				i++
				project = args[i]
			}
		case "--data-dir":
			if i+1 < len(args) {
				i++
				dataDir = args[i]
			}
		case "--help", "-h":
			printMonitorListUsage()
			return
		}
	}
	if project == "" {
		project = os.Getenv("CC_PROJECT")
	}

	sockPath := resolveSocketPath(dataDir)
	ensureSocket(sockPath)

	url := "/monitor/list"
	if project != "" {
		url += "?project=" + project
	}
	body, status, err := apiGet(sockPath, url)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if status != http.StatusOK {
		fmt.Fprintf(os.Stderr, "Error: %s\n", strings.TrimSpace(string(body)))
		os.Exit(1)
	}
	var monitors []core.MonitorSpec
	if err := json.Unmarshal(body, &monitors); err != nil {
		fmt.Fprintf(os.Stderr, "Error: invalid response: %v\n", err)
		os.Exit(1)
	}
	if len(monitors) == 0 {
		fmt.Println("No monitors.")
		return
	}
	fmt.Printf("Monitors (%d):\n\n", len(monitors))
	for _, m := range monitors {
		state := "active"
		if !m.Enabled {
			state = "stopped"
		}
		title := m.Title
		if title == "" {
			title = m.Source
		}
		if title == "" {
			title = "(untitled monitor)"
		}
		fmt.Printf("  %s  %s  %s  triggers=%d\n", m.ID, state, title, m.TriggerCount)
	}
}

func runMonitorInfo(args []string) {
	var dataDir, id string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--data-dir":
			if i+1 < len(args) {
				i++
				dataDir = args[i]
			}
		case "--help", "-h":
			printMonitorInfoUsage()
			return
		default:
			if id == "" {
				id = args[i]
			}
		}
	}
	if id == "" {
		fmt.Fprintln(os.Stderr, "Error: monitor ID is required")
		os.Exit(1)
	}

	sockPath := resolveSocketPath(dataDir)
	ensureSocket(sockPath)
	body, status, err := apiGet(sockPath, "/monitor/info?id="+id)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if status != http.StatusOK {
		fmt.Fprintf(os.Stderr, "Error: %s\n", strings.TrimSpace(string(body)))
		os.Exit(1)
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, body, "", "  "); err != nil {
		fmt.Fprintf(os.Stderr, "Error: invalid JSON response: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(pretty.String())
}

func runMonitorStop(args []string) {
	var dataDir, id, reason string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--data-dir":
			if i+1 < len(args) {
				i++
				dataDir = args[i]
			}
		case "--reason":
			if i+1 < len(args) {
				i++
				reason = args[i]
			}
		case "--help", "-h":
			printMonitorStopUsage()
			return
		default:
			if id == "" {
				id = args[i]
			}
		}
	}
	if id == "" {
		fmt.Fprintln(os.Stderr, "Error: monitor ID is required")
		os.Exit(1)
	}

	sockPath := resolveSocketPath(dataDir)
	ensureSocket(sockPath)
	payload, _ := json.Marshal(map[string]string{"id": id, "reason": reason})
	resp, err := apiPost(sockPath, "/monitor/stop", payload)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "Error: %s\n", strings.TrimSpace(string(body)))
		os.Exit(1)
	}
	fmt.Printf("Monitor %s stopped.\n", id)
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
		case "--monitor-id":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--monitor-id requires a value")
			}
			i++
			req.MonitorID = args[i]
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
		case "--resolved":
			req.Resolved = true
		case "--end-reason":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--end-reason requires a value")
			}
			i++
			req.EndReason = args[i]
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

	if strings.TrimSpace(req.MonitorID) == "" {
		if _, err := core.BuildMonitorInjectRequest(&req); err != nil {
			return req, "", err
		}
	}
	return req, dataDir, nil
}

func parseMonitorRegisterArgs(args []string) (core.MonitorRegisterRequest, string, error) {
	var req core.MonitorRegisterRequest
	var dataDir string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--id":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--id requires a value")
			}
			i++
			req.ID = args[i]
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
		case "--ends-at":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--ends-at requires a value")
			}
			i++
			req.EndsAt = args[i]
		case "--max-triggers":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--max-triggers requires a value")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil {
				return req, "", fmt.Errorf("invalid --max-triggers: %w", err)
			}
			req.MaxTriggers = &n
		case "--stop-on-resolved":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--stop-on-resolved requires true|false")
			}
			i++
			v, err := strconv.ParseBool(args[i])
			if err != nil {
				return req, "", fmt.Errorf("invalid --stop-on-resolved: %w", err)
			}
			req.StopOnResolved = &v
		case "--enabled":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--enabled requires true|false")
			}
			i++
			v, err := strconv.ParseBool(args[i])
			if err != nil {
				return req, "", fmt.Errorf("invalid --enabled: %w", err)
			}
			req.Enabled = &v
		case "--data-dir":
			if i+1 >= len(args) {
				return req, "", fmt.Errorf("--data-dir requires a value")
			}
			i++
			dataDir = args[i]
		case "--help", "-h":
			return req, "", errMonitorUsage
		default:
			return req, "", fmt.Errorf("unknown argument: %s", args[i])
		}
	}

	if req.Project == "" {
		req.Project = strings.TrimSpace(os.Getenv("CC_PROJECT"))
	}
	if req.SessionKey == "" {
		req.SessionKey = strings.TrimSpace(os.Getenv("CC_SESSION_KEY"))
	}
	if req.Project == "" || req.SessionKey == "" {
		return req, "", fmt.Errorf("project and session_key are required")
	}
	return req, dataDir, nil
}

func printMonitorUsage() {
	fmt.Print(`Usage: cc-connect monitor <subcommand> [options]

Subcommands:
  register   Register or update a durable monitor lease
  trigger    Deliver a monitor event into an IM session
  list       List registered monitors
  info       Show a monitor's current state
  stop       Stop a monitor explicitly
`)
}

func printMonitorTriggerUsage() {
	fmt.Println(`Usage: cc-connect monitor trigger [options]
       cc-connect monitor trigger [options] <message>
       cc-connect monitor trigger [options] --stdin < file
       cc-connect monitor trigger [options] --stdin-json < event.json
       cc-connect monitor trigger [options] --json-file /path/to/event.json

Deliver a generic monitor event into the target IM session. Busy sessions are
queued by default instead of being interrupted.

Options:
  -p, --project <name>      Target project (optional if CC_PROJECT is set)
  -s, --session <key>       Target session key (optional if CC_SESSION_KEY is set)
      --monitor-id <id>     Registered monitor lease to enforce before delivery
      --source <name>       Monitor source label (default: monitor)
      --title <text>        Human-readable monitor title
      --severity <level>    Severity label such as info|warning|critical
      --summary <text>      Short summary of the event
      --details <text>      Longer details or probe output
  -m, --message <text>      Raw monitor prompt/message to inject directly
      --resolved            Mark the monitor resolved after this delivery
      --end-reason <text>   Stop reason to persist when --resolved is used
      --stdin               Read raw message from stdin
      --stdin-json          Read monitor event JSON from stdin
      --json-file <path>    Read monitor event JSON from a file
      --session-mode <m>    reuse (default) or new_per_run
      --mode <mode>         Per-run agent mode override
      --data-dir <dir>      cc-connect data dir (default: ~/.cc-connect)
  -h, --help                Show this help message

JSON envelope fields:
  project, session_key, monitor_id, source, title, severity, summary, details,
  message, metadata, resolved, end_reason, session_mode, mode`)
}

func printMonitorRegisterUsage() {
	fmt.Println(`Usage: cc-connect monitor register [options]

Register or update a monitor lease so repeated trigger calls can be stopped
explicitly, at a specific time, or after a bounded number of deliveries.

Options:
      --id <id>                 Stable monitor ID (omit to auto-generate)
  -p, --project <name>          Target project (optional if CC_PROJECT is set)
  -s, --session <key>           Target session key (optional if CC_SESSION_KEY is set)
      --source <name>           Source label
      --title <text>            Human-readable title
      --ends-at <RFC3339>       Stop this monitor after the given time
      --max-triggers <n>        Stop after n successful deliveries
      --stop-on-resolved <b>    Auto-stop when trigger is sent with --resolved (default true)
      --enabled <b>             Explicit enabled state (default true)
      --data-dir <dir>          cc-connect data dir (default: ~/.cc-connect)
  -h, --help                    Show this help message`)
}

func printMonitorListUsage() {
	fmt.Println(`Usage: cc-connect monitor list [--project <name>] [--data-dir <dir>]`)
}

func printMonitorInfoUsage() {
	fmt.Println(`Usage: cc-connect monitor info <id> [--data-dir <dir>]`)
}

func printMonitorStopUsage() {
	fmt.Println(`Usage: cc-connect monitor stop <id> [--reason <text>] [--data-dir <dir>]`)
}

func ensureSocket(sockPath string) {
	if _, err := os.Stat(sockPath); os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Error: cc-connect is not running (socket not found: %s)\n", sockPath)
		os.Exit(1)
	}
}

func apiGet(sockPath, path string) ([]byte, int, error) {
	client := &http.Client{
		Transport: &http.Transport{
			DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
				return net.Dial("unix", sockPath)
			},
		},
	}
	resp, err := client.Get("http://unix" + path)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return body, resp.StatusCode, nil
}
