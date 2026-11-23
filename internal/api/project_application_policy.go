package api

import (
	"fmt"
	"net/http"
	"strings"
)

// ParseProjectApplications freezes the optional API surface for a deployment.
// A nil policy preserves development compatibility; production defaults closed.
func ParseProjectApplications(raw string, production bool) (map[string]bool, error) {
	if strings.TrimSpace(raw) == "none" {
		return map[string]bool{}, nil
	}
	if strings.TrimSpace(raw) == "" && !production {
		return nil, nil
	}
	allowed := map[string]bool{}
	for _, value := range strings.Split(raw, ",") {
		name := strings.TrimSpace(value)
		if name == "" {
			continue
		}
		switch name {
		case "radar", "fly-brain", "telegram-inbox", "investment", "income-manager", "scientist-lab", "mobile-studio", "cyberguard":
			allowed[name] = true
		default:
			return nil, fmt.Errorf("unsupported project application %q", name)
		}
	}
	return allowed, nil
}

func (s *Server) projectApplication(name string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.ProjectApplications != nil && !s.ProjectApplications[name] {
			w.Header().Set("Cache-Control", "no-store")
			write(w, http.StatusNotFound, map[string]string{"error": "Project application is disabled in this deployment"})
			return
		}
		next(w, r)
	}
}
