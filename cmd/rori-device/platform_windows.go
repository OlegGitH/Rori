//go:build windows

package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const windowsServiceName = "JARVISDevice"
const dpapiMachinePrefix = "dpapi-machine:"

func windowsDataDir() string {
	if root := os.Getenv("ProgramData"); root != "" {
		return filepath.Join(root, "JARVIS")
	}
	return filepath.Join(`C:\ProgramData`, "JARVIS")
}

func installedBinaryPath() (string, error) {
	root := os.Getenv("ProgramFiles")
	if root == "" {
		root = `C:\Program Files`
	}
	return filepath.Join(root, "JARVIS", "jarvis-device.exe"), nil
}

func encodePrivateKey(private []byte) (string, error) {
	protected, err := protectDPAPI(private)
	if err != nil {
		return "", fmt.Errorf("protect device identity with DPAPI: %w", err)
	}
	return dpapiMachinePrefix + base64.RawStdEncoding.EncodeToString(protected), nil
}

func decodePrivateKey(encoded string) ([]byte, error) {
	if len(encoded) < len(dpapiMachinePrefix) || encoded[:len(dpapiMachinePrefix)] != dpapiMachinePrefix {
		return base64.RawStdEncoding.DecodeString(encoded)
	}
	protected, err := base64.RawStdEncoding.DecodeString(encoded[len(dpapiMachinePrefix):])
	if err != nil {
		return nil, err
	}
	private, err := unprotectDPAPI(protected)
	if err != nil {
		return nil, fmt.Errorf("unprotect device identity with DPAPI: %w", err)
	}
	return private, nil
}

func pendingReceiptPath(_ string) string {
	return filepath.Join(windowsDataDir(), "logs", "pending-receipt.json")
}

func protectDPAPI(input []byte) ([]byte, error) {
	in := windows.DataBlob{Size: uint32(len(input)), Data: &input[0]}
	var out windows.DataBlob
	if err := windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_LOCAL_MACHINE, &out); err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}

func unprotectDPAPI(input []byte) ([]byte, error) {
	in := windows.DataBlob{Size: uint32(len(input)), Data: &input[0]}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, nil, 0, nil, 0, &out); err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}

func installWindowsService(ctx context.Context, binary, configPath, workspace string) error {
	if err := hardenWindowsPaths(ctx, binary, configPath, workspace); err != nil {
		return err
	}
	manager, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect to Windows Service Control Manager (run as Administrator): %w", err)
	}
	defer manager.Disconnect()
	if existing, openErr := manager.OpenService(windowsServiceName); openErr == nil {
		existing.Close()
		return errors.New("Rori Device service already exists; revoke/remove the existing agent before provisioning a new identity")
	}
	service, err := manager.CreateService(windowsServiceName, binary, mgr.Config{
		DisplayName:      "Rori Computer Agent",
		Description:      "Executes explicitly authorized Rori device jobs over an outbound signed HTTPS connection.",
		StartType:        mgr.StartAutomatic,
		ServiceStartName: `NT AUTHORITY\LocalService`,
	}, "run", "-config", configPath)
	if err != nil {
		return fmt.Errorf("create Windows service (run as Administrator): %w", err)
	}
	defer service.Close()
	cleanup := true
	defer func() {
		if cleanup {
			_ = service.Delete()
		}
	}()
	_ = service.SetRecoveryActions([]mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 15 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 60 * time.Second},
	}, 86400)
	_ = service.SetRecoveryActionsOnNonCrashFailures(true)
	if err = service.Start(); err != nil {
		return fmt.Errorf("start Windows service: %w", err)
	}
	cleanup = false
	return nil
}

func hardenWindowsPaths(ctx context.Context, binary, configPath, workspace string) error {
	logs := filepath.Join(windowsDataDir(), "logs")
	if err := os.MkdirAll(logs, 0750); err != nil {
		return fmt.Errorf("create Windows service log directory: %w", err)
	}
	commands := [][]string{
		{configPath, "/inheritance:r", "/grant:r", "*S-1-5-18:F", "*S-1-5-19:R", "*S-1-5-32-544:F"},
		{binary, "/inheritance:r", "/grant:r", "*S-1-5-18:F", "*S-1-5-19:RX", "*S-1-5-32-544:F"},
		{logs, "/inheritance:r", "/grant:r", "*S-1-5-18:(OI)(CI)F", "*S-1-5-19:(OI)(CI)M", "*S-1-5-32-544:(OI)(CI)F"},
		{workspace, "/grant", "*S-1-5-19:(OI)(CI)M"},
	}
	for _, args := range commands {
		output, err := exec.CommandContext(ctx, "icacls.exe", args...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("protect %s with Windows ACLs: %w: %s", args[0], err, string(output))
		}
	}
	return nil
}

func runWindowsService(configPath string) (bool, error) {
	isService, err := svc.IsWindowsService()
	if err != nil || !isService {
		return false, err
	}
	return true, svc.Run(windowsServiceName, &windowsDeviceService{configPath: configPath})
}

type windowsDeviceService struct{ configPath string }

func (s *windowsDeviceService) Execute(_ []string, requests <-chan svc.ChangeRequest, statuses chan<- svc.Status) (bool, uint32) {
	statuses <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	logOutput, closeLog := windowsServiceLog()
	defer closeLog()
	finished := make(chan error, 1)
	go func() { finished <- runWorkerLoop(ctx, s.configPath, logOutput) }()
	statuses <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case err := <-finished:
			statuses <- svc.Status{State: svc.StopPending}
			if err != nil {
				_, _ = fmt.Fprintf(logOutput, "{\"level\":\"ERROR\",\"msg\":\"device.service_failed\",\"error\":%q}\n", err.Error())
				return true, 1
			}
			return false, 0
		case request := <-requests:
			switch request.Cmd {
			case svc.Interrogate:
				statuses <- request.CurrentStatus
			case svc.Stop, svc.Shutdown:
				statuses <- svc.Status{State: svc.StopPending}
				cancel()
				select {
				case <-finished:
				case <-time.After(40 * time.Second):
				}
				return false, 0
			}
		}
	}
}

func windowsServiceLog() (io.Writer, func()) {
	directory := filepath.Join(windowsDataDir(), "logs")
	if err := os.MkdirAll(directory, 0750); err != nil {
		return io.Discard, func() {}
	}
	file, err := os.OpenFile(filepath.Join(directory, "device.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0640)
	if err != nil {
		return io.Discard, func() {}
	}
	return file, func() { _ = file.Close() }
}
