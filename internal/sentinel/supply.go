package sentinel

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
)

// Component is one piece of software the control plane is built from.
type Component struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Ecosystem string `json:"ecosystem"`
	Kind      string `json:"kind"`
	Direct    bool   `json:"direct"`
}

// Inventory lists the Go toolchain and every module compiled into this
// binary, from the build information the linker embedded.
func Inventory(direct map[string]bool) []Component {
	components := []Component{{Name: "go", Version: strings.TrimPrefix(runtime.Version(), "go"), Ecosystem: "Go", Kind: "toolchain", Direct: true}}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return components
	}
	for _, dep := range info.Deps {
		module := dep
		if dep.Replace != nil {
			module = dep.Replace
		}
		components = append(components, Component{Name: module.Path, Version: module.Version, Ecosystem: "Go", Kind: "module", Direct: direct[dep.Path]})
	}
	sort.Slice(components[1:], func(i, j int) bool { return components[i+1].Name < components[j+1].Name })
	return components
}

// Vulnerability is one advisory affecting a component.
type Vulnerability struct {
	ID        string `json:"id"`
	Component string `json:"component"`
	Version   string `json:"version"`
	Summary   string `json:"summary"`
	Severity  string `json:"severity"`
}

// QueryOSV asks the OSV.dev database which advisories affect the
// components. Only names and versions leave the process.
func QueryOSV(ctx context.Context, client *http.Client, endpoint string, components []Component) ([]Vulnerability, error) {
	type query struct {
		Package struct {
			Name      string `json:"name"`
			Ecosystem string `json:"ecosystem"`
		} `json:"package"`
		Version string `json:"version"`
	}
	var queries []query
	var targets []Component
	for _, c := range components {
		if c.Version == "" || c.Version == "(devel)" {
			continue
		}
		var q query
		q.Package.Name, q.Package.Ecosystem, q.Version = c.Name, c.Ecosystem, c.Version
		if c.Kind == "toolchain" {
			q.Package.Name, q.Package.Ecosystem = "stdlib", "Go"
		}
		queries = append(queries, q)
		targets = append(targets, c)
	}
	body, _ := json.Marshal(map[string]any{"queries": queries})
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"/v1/querybatch", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("OSV query: %w", err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("OSV query: HTTP %d", response.StatusCode)
	}
	var batch struct {
		Results []struct {
			Vulns []struct {
				ID string `json:"id"`
			} `json:"vulns"`
		} `json:"results"`
	}
	if err = json.Unmarshal(data, &batch); err != nil {
		return nil, fmt.Errorf("OSV response: %w", err)
	}
	var vulnerabilities []Vulnerability
	for i, result := range batch.Results {
		if i >= len(targets) {
			break
		}
		for _, v := range result.Vulns {
			vulnerabilities = append(vulnerabilities, Vulnerability{ID: v.ID, Component: targets[i].Name, Version: targets[i].Version})
		}
	}
	return vulnerabilities, nil
}

// Advisory fetches an advisory's summary and severity for display.
func Advisory(ctx context.Context, client *http.Client, endpoint, id string) (string, string) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/v1/vulns/"+id, nil)
	if err != nil {
		return "", "medium"
	}
	response, err := client.Do(request)
	if err != nil {
		return "", "medium"
	}
	defer response.Body.Close()
	var advisory struct {
		Summary          string `json:"summary"`
		DatabaseSpecific struct {
			Severity string `json:"severity"`
		} `json:"database_specific"`
	}
	if json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&advisory) != nil {
		return "", "medium"
	}
	severity := strings.ToLower(advisory.DatabaseSpecific.Severity)
	switch severity {
	case "critical", "high", "low":
	case "moderate":
		severity = "medium"
	default:
		severity = "medium"
	}
	return advisory.Summary, severity
}
