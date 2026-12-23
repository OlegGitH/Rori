package connector

import (
	"context"
	"encoding/json"
	"errors"
	rp "github.com/OlegGitH/Rori/internal/runtimeprotocol"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type DoctorResult struct {
	Runtime string `json:"runtime"`
	Version string `json:"version"`
	State   string `json:"state"`
	SignIn  string `json:"sign_in"`
	Detail  string `json:"detail"`
}

// ChildEnvironment is deliberately an allowlist. Neither Rori credentials nor
// API/provider override variables enter the model process, including via dotenv.
func ChildEnvironment(source []string) []string {
	allowed := map[string]bool{"HOME": true, "PATH": true, "USER": true, "LOGNAME": true, "LANG": true, "LC_ALL": true, "TMPDIR": true, "TMP": true, "TEMP": true, "SYSTEMROOT": true, "WINDIR": true, "USERPROFILE": true, "LOCALAPPDATA": true, "APPDATA": true, "PATHEXT": true}
	out := []string{}
	for _, entry := range source {
		key, _, _ := strings.Cut(entry, "=")
		if allowed[strings.ToUpper(key)] {
			out = append(out, entry)
		}
	}
	return append(out, "NO_COLOR=1", "TERM=dumb")
}
func capture(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = ChildEnvironment(os.Environ())
	var output limitedBuffer
	output.limit = 128 * 1024
	cmd.Stdout = &output
	cmd.Stderr = &output
	err := cmd.Run()
	return output.String(), err
}
func Doctor(ctx context.Context, kind string) DoctorResult {
	result := DoctorResult{Runtime: kind, State: "missing_cli"}
	switch kind {
	case "codex":
		result.SignIn = "codex login"
	case "claude":
		result.SignIn = "claude auth login"
	case "gemini":
		result.SignIn = "gemini (choose Sign in with Google)"
	default:
		result.Detail = "Unknown runtime"
		return result
	}
	if _, err := exec.LookPath(kind); err != nil {
		result.Detail = "Install the official CLI, then sign in locally."
		return result
	}
	timeout, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	version, err := capture(timeout, kind, "--version")
	if err != nil {
		result.State = "unsupported_version"
		result.Detail = "Version check failed."
		return result
	}
	result.Version = strings.TrimSpace(version)
	if len(result.Version) > 100 {
		result.Version = result.Version[:100]
	}
	result.State = "needs_sign_in"
	result.Detail = "Sign in through the official client; no account credentials are collected by Rori."
	switch kind {
	case "codex":
		status, e := capture(timeout, kind, "-c", `forced_login_method="chatgpt"`, "login", "status")
		if e == nil && strings.Contains(strings.ToLower(status), "chatgpt") {
			result.State = "ready"
		}
		help, e := capture(timeout, kind, "exec", "--help")
		if e != nil || !strings.Contains(help, "--ignore-user-config") || !strings.Contains(help, "--output-schema") {
			result.State = "unsupported_version"
			result.Detail = "Upgrade Codex: isolated user configuration and structured output are required."
		}
	case "claude":
		status, e := capture(timeout, kind, "auth", "status")
		var auth struct {
			AuthMethod string `json:"authMethod"`
			LoggedIn   bool   `json:"loggedIn"`
		}
		if e == nil && json.Unmarshal([]byte(status), &auth) == nil && auth.AuthMethod == "claude.ai" && auth.LoggedIn {
			result.State = "ready"
		}
	case "gemini":
		home, e := os.UserHomeDir()
		if e != nil {
			break
		}
		raw, e := os.ReadFile(filepath.Join(home, ".gemini", "settings.json"))
		if e != nil {
			break
		}
		var settings struct {
			Security struct {
				Auth struct {
					SelectedType string `json:"selectedType"`
				} `json:"auth"`
			} `json:"security"`
		}
		if json.Unmarshal(raw, &settings) == nil && settings.Security.Auth.SelectedType == "oauth-personal" {
			if info, e := os.Stat(filepath.Join(home, ".gemini", "oauth_creds.json")); e == nil && info.Mode().IsRegular() {
				result.State = "ready"
				result.Detail = "Cached Google sign-in found; inference will verify access. No tokens were read."
			}
		}
	}
	if result.State == "ready" && kind != "gemini" {
		result.Detail = "Official CLI reports subscription sign-in; account allowance is verified by actual requests."
	}
	return result
}

type CommandSpec struct {
	Name  string
	Args  []string
	Env   []string
	Dir   string
	Input string
}

func BuildCommand(c Config, w rp.Worker, m *rp.Manifest, prompt string) (CommandSpec, error) {
	mode := "read-only"
	if c.Mode == "workspace-write" && w.AllowedMode == "workspace-write" {
		mode = "workspace-write"
	}
	spec := CommandSpec{Name: c.Runtime, Dir: c.Workspace, Env: ChildEnvironment(os.Environ()), Input: prompt}
	resume := ""
	if c.Resume && m != nil && m.Runtime == c.Runtime && m.WorkspaceRef == Digest(c.Workspace) && m.Mode == mode && m.PolicyVersion == w.PolicyVersion && rp.Reference.MatchString(m.SessionID) {
		resume = m.SessionID
	}
	switch c.Runtime {
	case "codex":
		schemaPath := filepath.Join(c.StateDir, "final-report-schema.json")
		if err := PrivateJSON(schemaPath, reportSchema()); err != nil {
			return spec, err
		}
		spec.Args = []string{"exec", "--ignore-user-config", "--sandbox", mode, "-c", `model_provider="openai"`, "-c", `forced_login_method="chatgpt"`, "-c", `approval_policy="never"`, "-c", "sandbox_workspace_write.network_access=false", "-c", "features.multi_agent=false", "--skip-git-repo-check", "--json", "--color", "never", "--output-schema", schemaPath}
		if c.Model != "" {
			spec.Args = append(spec.Args, "--model", c.Model)
		}
		if resume != "" {
			spec.Args = append(spec.Args, "resume", resume)
		}
		spec.Args = append(spec.Args, "-")
	case "claude":
		schema, err := json.Marshal(reportSchema())
		if err != nil {
			return spec, err
		}
		tools := "Read,Glob,Grep"
		if mode == "workspace-write" {
			tools += ",Edit,Write"
		}
		spec.Args = []string{"--print", "--verbose", "--output-format", "stream-json", "--permission-mode", "dontAsk", "--permission-prompts", "none", "--tools", tools, "--allowedTools", tools, "--strict-mcp-config", "--mcp-config", `{"mcpServers":{}}`, "--setting-sources", "", "--max-turns", "20", "--json-schema", string(schema)}
		if c.Model != "" {
			spec.Args = append(spec.Args, "--model", c.Model)
		}
		if resume != "" {
			spec.Args = append(spec.Args, "--resume", resume)
		}
	case "gemini":
		settings := map[string]any{"security": map[string]any{"auth": map[string]string{"enforcedType": "oauth-personal"}}, "advanced": map[string]any{"ignoreLocalEnv": true, "excludedEnvVars": []string{"GEMINI_API_KEY", "GOOGLE_API_KEY", "GOOGLE_APPLICATION_CREDENTIALS", "GOOGLE_GENAI_USE_VERTEXAI", "RORI_ALIEN_TOKEN", "OPENAI_API_KEY", "ANTHROPIC_API_KEY"}}, "mcpServers": map[string]any{}, "mcp": map[string]any{"allowed": []string{}}, "hooksConfig": map[string]any{"enabled": false}}
		tools := []string{"read_file", "list_directory", "glob", "grep_search"}
		approval := "plan"
		if mode == "workspace-write" {
			tools = append(tools, "write_file", "replace")
			approval = "auto_edit"
		}
		settings["tools"] = map[string]any{"core": tools}
		path := filepath.Join(c.StateDir, "gemini-managed-settings.json")
		if err := PrivateJSON(path, settings); err != nil {
			return spec, err
		}
		spec.Env = append(spec.Env, "GEMINI_CLI_SYSTEM_SETTINGS_PATH="+path)
		spec.Args = []string{"--output-format", "stream-json", "--approval-mode", approval}
		if c.Model != "" {
			spec.Args = append(spec.Args, "--model", c.Model)
		}
		if resume != "" {
			spec.Args = append(spec.Args, "--resume", resume)
		}
	default:
		return spec, errors.New("unsupported runtime")
	}
	return spec, nil
}
