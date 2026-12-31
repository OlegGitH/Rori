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
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/OlegGitH/Rori/internal/envcompat"
	"github.com/OlegGitH/Rori/internal/state"
	"github.com/OlegGitH/Rori/internal/terminal"
)

func main() {
	envcompat.Apply()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() { <-ctx.Done(); _ = os.Stdin.Close() }()
	if err := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "rori:", err)
		os.Exit(1)
	}
}
func run(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer) error {
	f := flag.NewFlagSet("rori", flag.ContinueOnError)
	f.SetOutput(errOut)
	base := os.Getenv("RORI_API_URL")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	server := f.String("server", base, "backend URL")
	session := f.String("session", "", "resume this session ID")
	project := f.String("project", "", "associate new runs with a project ID/reference")
	objective := f.String("objective", "", "associate new runs with an objective ID/reference")
	modelName := f.String("model", "", "override the backend default model for new runs")
	prompt := f.String("prompt", "", "submit one question and wait for the result")
	jsonOutput := f.Bool("json", false, "write the final -prompt result as one JSON object")
	requestID := f.String("request-id", "", "idempotency key for retrying an uncertain submission (use the same -session)")
	timeout := f.Duration("timeout", 5*time.Minute, "how long the CLI waits; timeout detaches without canceling work")
	tracePath := f.String("trace", "", "append run events as JSONL to a file, or - for stderr")
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if f.NArg() != 0 {
		return errors.New("unexpected arguments; use -prompt")
	}
	if *jsonOutput && *prompt == "" {
		return errors.New("-json requires -prompt")
	}
	if *timeout <= 0 {
		return errors.New("timeout must be positive")
	}
	client, err := terminal.New(*server, os.Getenv("RORI_API_TOKEN"))
	if err != nil {
		return err
	}
	var trace io.Writer
	if *tracePath == "-" {
		trace = errOut
	} else if *tracePath != "" {
		file, err := os.OpenFile(*tracePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		defer file.Close()
		trace = file
	}
	do := func(method, path string, input any) (json.RawMessage, error) {
		return client.Do(ctx, method, path, "", input)
	}
	printJSON := func(data json.RawMessage) error {
		var b bytes.Buffer
		if err := json.Indent(&b, data, "", "  "); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, b.String())
		return err
	}
	newSession := func(title string) error {
		data, err := do("POST", "/v1/sessions", map[string]string{"title": title})
		if err != nil {
			return err
		}
		var value struct {
			ID string `json:"id"`
		}
		if err = json.Unmarshal(data, &value); err != nil {
			return err
		}
		*session = value.ID
		fmt.Fprintln(errOut, "Session:", *session)
		return nil
	}
	wait := func(id string) error {
		waitCtx, cancel := context.WithTimeout(ctx, *timeout)
		defer cancel()
		result, err := client.Wait(waitCtx, id, trace)
		if err != nil {
			return err
		}
		if *jsonOutput {
			if err := json.NewEncoder(out).Encode(map[string]string{
				"session_id": *session,
				"run_id":     id,
				"status":     result.Status,
				"answer":     result.Answer,
			}); err != nil {
				return err
			}
		}
		if result.Status != "completed" {
			return fmt.Errorf("run %s %s: %s", id, result.Status, result.Error)
		}
		if !*jsonOutput {
			_, err = fmt.Fprintln(out, result.Answer)
		}
		return err
	}
	ask := func(message string) error {
		if strings.TrimSpace(message) == "" || len(message) > 32<<10 {
			return errors.New("message must contain 1-32768 bytes")
		}
		if *session == "" {
			if err := newSession(""); err != nil {
				return err
			}
		}
		key := *requestID
		if key == "" {
			key = state.ID()
		}
		fmt.Fprintln(errOut, "Submission key:", key)
		data, err := client.Do(ctx, "POST", "/v1/runs", key, state.Submit{SessionID: *session, Message: message, ProjectID: *project, ObjectiveID: *objective, Model: *modelName})
		if err != nil {
			return fmt.Errorf("submission failed; retain session %s and request-id %s to retry: %w", *session, key, err)
		}
		var value struct {
			ID string `json:"id"`
		}
		if err = json.Unmarshal(data, &value); err != nil {
			return err
		}
		fmt.Fprintln(errOut, "Run:", value.ID)
		return wait(value.ID)
	}
	if *session != "" {
		if _, err = do("GET", "/v1/sessions/"+url.PathEscape(*session), nil); err != nil {
			return err
		}
	}
	if *prompt != "" {
		return ask(*prompt)
	}
	fmt.Fprintln(errOut, "Rori · Go V0.2\n/help: commands · /new: new session · /quit: detach and exit")
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 4096), (32<<10)+2)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		fmt.Fprint(errOut, "\nYou> ")
		if !scanner.Scan() {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return scanner.Err()
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if line == "/quit" || line == "/exit" {
			return nil
		}
		var commandErr error
		if !strings.HasPrefix(line, "/") {
			commandErr = ask(line)
		} else {
			name, rest, _ := strings.Cut(line, " ")
			rest = strings.TrimSpace(rest)
			get := func(path string) error {
				data, err := do("GET", path, nil)
				if err != nil {
					return err
				}
				return printJSON(data)
			}
			switch name {
			case "/help":
				fmt.Fprintln(errOut, help)
			case "/new":
				commandErr = newSession(rest)
			case "/sessions":
				commandErr = get("/v1/sessions")
			case "/resume":
				if rest == "" {
					commandErr = errors.New("usage: /resume SESSION_ID")
					break
				}
				if _, commandErr = do("GET", "/v1/sessions/"+url.PathEscape(rest), nil); commandErr == nil {
					*session = rest
					fmt.Fprintln(errOut, "Session:", rest)
				}
			case "/messages":
				if *session == "" {
					commandErr = errors.New("create or resume a session first")
				} else {
					commandErr = get("/v1/sessions/" + url.PathEscape(*session) + "/messages")
				}
			case "/runs":
				commandErr = get("/v1/runs?session_id=" + url.QueryEscape(*session))
			case "/status":
				if rest == "" {
					commandErr = errors.New("usage: /status RUN_ID")
				} else {
					commandErr = get("/v1/runs/" + url.PathEscape(rest))
				}
			case "/wait":
				if rest == "" {
					commandErr = errors.New("usage: /wait RUN_ID")
				} else {
					commandErr = wait(rest)
				}
			case "/cancel":
				if rest == "" {
					commandErr = errors.New("usage: /cancel RUN_ID")
					break
				}
				data, e := do("POST", "/v1/runs/"+url.PathEscape(rest)+"/cancel", nil)
				commandErr = e
				if e == nil {
					commandErr = printJSON(data)
				}
			case "/resume-run":
				if rest == "" {
					commandErr = errors.New("usage: /resume-run RUN_ID")
					break
				}
				data, e := do("POST", "/v1/runs/"+url.PathEscape(rest)+"/resume", nil)
				commandErr = e
				if e == nil {
					commandErr = printJSON(data)
				}
			case "/models":
				commandErr = get("/v1/models")
			case "/budget":
				commandErr = get("/v1/budgets")
			case "/run-budget":
				runID, amount, _ := strings.Cut(rest, " ")
				limit, parseErr := strconv.ParseFloat(strings.TrimSpace(amount), 64)
				if runID == "" || parseErr != nil || limit <= 0 {
					commandErr = errors.New("usage: /run-budget RUN_ID USD")
					break
				}
				data, e := do("PATCH", "/v1/runs/"+url.PathEscape(runID)+"/budget", map[string]any{"limit_usd": limit})
				commandErr = e
				if e == nil {
					commandErr = printJSON(data)
				}
			case "/jobs":
				commandErr = get("/v1/jobs?run_id=" + url.QueryEscape(rest))
			case "/job", "/results", "/evidence", "/artifacts":
				table := strings.TrimPrefix(name, "/")
				if name == "/job" {
					table = "jobs"
				}
				if rest == "" {
					commandErr = errors.New("supply a record ID/reference")
				} else {
					commandErr = get("/v1/" + table + "/" + url.PathEscape(rest))
				}
			case "/projects", "/objectives":
				table := strings.TrimPrefix(name, "/")
				verb, payload, _ := strings.Cut(rest, " ")
				payload = strings.TrimSpace(payload)
				if verb == "use" {
					if payload == "" {
						commandErr = errors.New("supply an ID/reference or - to clear")
						break
					}
					if payload == "-" {
						payload = ""
					} else {
						if _, commandErr = do("GET", "/v1/"+table+"/"+url.PathEscape(payload), nil); commandErr != nil {
							break
						}
					}
					if table == "projects" {
						*project = payload
						*objective = ""
					} else {
						*objective = payload
					}
					fmt.Fprintln(errOut, "Selected", table, payload)
				} else {
					commandErr = recordCommand(client, ctx, table, verb, payload, out)
				}
			case "/decisions":
				verb, payload, _ := strings.Cut(rest, " ")
				commandErr = recordCommand(client, ctx, "decisions", verb, strings.TrimSpace(payload), out)
			case "/devices":
				commandErr = get("/v1/devices")
			case "/device-jobs":
				path := "/v1/device-jobs"
				if rest != "" {
					path += "?device_id=" + url.QueryEscape(rest)
				}
				commandErr = get(path)
			case "/device-job":
				if rest == "" {
					commandErr = errors.New("usage: /device-job ID")
				} else {
					commandErr = get("/v1/device-jobs/" + url.PathEscape(rest))
				}
			case "/device-run":
				if !json.Valid([]byte(rest)) {
					commandErr = errors.New("usage: /device-run {JSON}")
					break
				}
				data, e := client.Do(ctx, "POST", "/v1/device-jobs", state.ID(), json.RawMessage(rest))
				commandErr = e
				if e == nil {
					commandErr = printJSON(data)
				}
			case "/device-cancel":
				if rest == "" {
					commandErr = errors.New("usage: /device-cancel DEVICE_JOB_ID")
					break
				}
				data, e := do("POST", "/v1/device-jobs/"+url.PathEscape(rest)+"/cancel", nil)
				commandErr = e
				if e == nil {
					commandErr = printJSON(data)
				}
			default:
				commandErr = errors.New("unknown command; use /help")
			}
		}
		if commandErr != nil {
			fmt.Fprintln(errOut, "Request failed:", commandErr)
			if ctx.Err() != nil {
				return ctx.Err()
			}
		}
	}
}

func recordCommand(c *terminal.Client, ctx context.Context, table, verb, payload string, out io.Writer) error {
	method, path := "GET", "/v1/"+table
	var input any
	switch verb {
	case "":
	case "get":
		if payload == "" {
			return errors.New("supply an ID/reference")
		}
		path += "/" + url.PathEscape(payload)
	case "create", "propose":
		if (table == "decisions") != (verb == "propose") {
			return errors.New("use create for projects/objectives or propose for decisions")
		}
		method = "POST"
		if !json.Valid([]byte(payload)) {
			return errors.New("supply a JSON object")
		}
		input = json.RawMessage(payload)
	case "update":
		if table == "decisions" {
			return errors.New("create a new proposal to revise a decision")
		}
		id, body, _ := strings.Cut(payload, " ")
		if id == "" || !json.Valid([]byte(body)) {
			return errors.New("usage: update ID {JSON}")
		}
		method = "PATCH"
		path += "/" + url.PathEscape(id)
		input = json.RawMessage(body)
	case "accept", "reject", "supersede":
		if table != "decisions" || payload == "" {
			return errors.New("supply a decision ID/reference")
		}
		method = "POST"
		path += "/" + url.PathEscape(payload) + "/" + verb
	default:
		return errors.New("unknown operation; use /help")
	}
	data, err := c.Do(ctx, method, path, "", input)
	if err != nil {
		return err
	}
	var b bytes.Buffer
	if err = json.Indent(&b, data, "", "  "); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, b.String())
	return err
}

const help = `/sessions | /new [title] | /resume SESSION_ID | /messages
/runs | /status RUN_ID | /wait RUN_ID | /cancel RUN_ID | /resume-run RUN_ID
/models | /budget | /run-budget RUN_ID USD
/jobs [RUN_ID] | /job JOB_ID | /results ID | /evidence ID | /artifacts ID
/projects | /projects create {"title":"My project"} | /projects update ID {JSON}
/projects use ID (or - to clear) | /projects get ID
/objectives | /objectives create {"title":"Goal","project_id":"PRJ-001"}
/objectives update ID {JSON} | /objectives use ID | /objectives get ID
/decisions | /decisions get ID | /decisions propose {JSON}
/decisions accept ID | /decisions reject ID | /decisions supersede NEW_PROPOSAL_ID
/devices | /device-jobs [DEVICE_ID] | /device-job DEVICE_JOB_ID
/device-run {"device_id":"DEV-001","action":"system.info","input":{}}
/device-cancel DEVICE_JOB_ID
/quit — detach; submitted work continues. Only /cancel cancels a run.`
