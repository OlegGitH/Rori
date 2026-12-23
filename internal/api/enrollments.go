package api

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/OlegGitH/Rori/internal/device"
	"github.com/OlegGitH/Rori/internal/state"
)

func (s *Server) createDeviceEnrollment(w http.ResponseWriter, r *http.Request) {
	var in state.CreateDeviceEnrollment
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	result, err := s.Store.CreateDeviceEnrollment(r.Context(), in)
	s.respond(w, r, result, err, http.StatusCreated)
}

func (s *Server) consumeDeviceEnrollment(w http.ResponseWriter, r *http.Request) {
	var in state.ConsumeDeviceEnrollment
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	organizationID, err := s.Store.VerifyDeviceEnrollment(r.Context(), in.EnrollmentID, in.Code)
	if err != nil {
		write(w, http.StatusNotFound, map[string]string{"error": "invalid or expired enrollment"})
		return
	}
	r = r.WithContext(state.WithOrganization(r.Context(), organizationID))
	result, err := s.Store.ConsumeDeviceEnrollment(r.Context(), in)
	s.respond(w, r, result, err, http.StatusCreated)
}

func (s *Server) revokeDeviceEnrollment(w http.ResponseWriter, r *http.Request) {
	err := s.Store.RevokeDeviceEnrollment(r.Context(), r.PathValue("id"))
	s.respond(w, r, map[string]string{"id": r.PathValue("id"), "status": "revoked"}, err, http.StatusOK)
}

func (s *Server) deviceBinary(w http.ResponseWriter, r *http.Request) {
	organizationID, err := s.Store.VerifyDeviceEnrollment(r.Context(), r.Header.Get(device.HeaderEnrollment), r.Header.Get(device.HeaderEnrollmentCode))
	if err != nil {
		write(w, http.StatusNotFound, map[string]string{"error": "invalid or expired enrollment"})
		return
	}
	r = r.WithContext(state.WithOrganization(r.Context(), organizationID))
	osName, arch := r.PathValue("os"), r.PathValue("arch")
	fileName, valid := deviceBinaryName(osName, arch)
	if !valid || s.InstallerDir == "" {
		write(w, http.StatusNotFound, map[string]string{"error": "device binary is unavailable for this platform"})
		return
	}
	path := filepath.Join(s.InstallerDir, fileName)
	if _, err := os.Stat(path); err != nil {
		write(w, http.StatusNotFound, map[string]string{"error": "device binary is unavailable for this platform"})
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	downloadName := "rori-device"
	if osName == "windows" {
		downloadName += ".exe"
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+downloadName+`"`)
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeFile(w, r, path)
}

func deviceBinaryName(osName, arch string) (string, bool) {
	valid := (osName == "darwin" || osName == "linux" || osName == "windows") && (arch == "amd64" || arch == "arm64")
	if !valid {
		return "", false
	}
	name := "rori-device-" + osName + "-" + arch
	if osName == "windows" {
		name += ".exe"
	}
	return name, true
}
