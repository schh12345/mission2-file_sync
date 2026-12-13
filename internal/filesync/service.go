package filesync

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/schh12345/mission2-file_sync/internal/config"
)

// Service orchestrates SSH & rsync replication across Server #2 (Main), #3 (Standby), and #4 (Archive).
type Service struct {
	mu         sync.Mutex
	repo       *Repo
	nodes      []config.StorageNodeConfig
	stagingDir string
	sshKeyPath string
	runCmd     func(ctx context.Context, name string, args ...string) (string, error)
}

func NewService(repo *Repo, nodes []config.StorageNodeConfig, stagingDir, sshKeyPath string) *Service {
	_ = os.MkdirAll(stagingDir, 0o755)
	return &Service{
		repo:       repo,
		nodes:      nodes,
		stagingDir: stagingDir,
		sshKeyPath: sshKeyPath,
		runCmd: func(ctx context.Context, name string, args ...string) (string, error) {
			out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
			return strings.TrimSpace(string(out)), err
		},
	}
}

func sanitizePath(p string) (string, error) {
	cleaned := path.Clean(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/"))
	cleaned = strings.TrimPrefix(cleaned, "/")
	if cleaned == "" || cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", errors.New("invalid path")
	}
	return cleaned, nil
}

func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func (s *Service) ssh(ctx context.Context, n config.StorageNodeConfig, cmd string) (string, string, error) {
	args := []string{
		"-i", s.sshKeyPath,
		"-p", strconv.Itoa(n.SSHPort),
		"-o", "StrictHostKeyChecking=no",
		"-o", "UserKnownHostsFile=/dev/null",
		"-o", "ConnectTimeout=5",
		"-o", "BatchMode=yes",
		fmt.Sprintf("%s@%s", n.SSHUser, n.Host),
		cmd,
	}
	out, err := s.runCmd(ctx, "ssh", args...)
	return "ssh " + strings.Join(args, " "), out, err
}

func (s *Service) rsync(ctx context.Context, n config.StorageNodeConfig, extraArgs ...string) (string, string, error) {
	sshOpt := fmt.Sprintf("ssh -i %s -p %d -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o ConnectTimeout=5 -o BatchMode=yes",
		quote(s.sshKeyPath), n.SSHPort)
	args := append([]string{"-avz", "-s", "-e", sshOpt}, extraArgs...)
	out, err := s.runCmd(ctx, "rsync", args...)
	return "rsync " + strings.Join(args, " "), out, err
}

// CreateFolder creates a folder across Server #2, #3, and #4 (Test Case #1).
func (s *Service) CreateFolder(ctx context.Context, folderPath string) ([]SyncStep, error) {
	clean, err := sanitizePath(folderPath)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	var steps []SyncStep
	var firstErr error
	for _, n := range s.nodes {
		cmdStr, out, err := s.ssh(ctx, n, "mkdir -p "+quote(path.Join(n.BasePath, clean)))
		status := statusStr(err)
		if err != nil && firstErr == nil {
			firstErr = err
		}
		steps = append(steps, SyncStep{Server: n.Name, Mode: n.Mode, Status: status, Command: cmdStr, Output: out})
	}
	return steps, firstErr
}

// UploadFile stages an upload and replicates it to #2, #3, and #4 (Test Case #2).
func (s *Service) UploadFile(ctx context.Context, relPath string, body io.Reader) (int64, []SyncStep, error) {
	clean, err := sanitizePath(relPath)
	if err != nil {
		return 0, nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	tmp, err := os.CreateTemp(s.stagingDir, "upload-*")
	if err != nil {
		return 0, nil, err
	}
	defer os.Remove(tmp.Name())
	size, err := io.Copy(tmp, body)
	_ = tmp.Close()
	if err != nil {
		return 0, nil, err
	}

	ts := time.Now().UTC().Format("20060102-150405")
	var steps []SyncStep
	var firstErr error
	for _, n := range s.nodes {
		if parent := path.Dir(clean); parent != "." && parent != "" {
			_, _, _ = s.ssh(ctx, n, "mkdir -p "+quote(path.Join(n.BasePath, parent)))
		}
		remoteDst := fmt.Sprintf("%s@%s:%s", n.SSHUser, n.Host, path.Join(n.BasePath, clean))
		var args []string
		if n.Mode == "archive" && n.ArchivePath != "" {
			args = append(args, "--backup", "--backup-dir="+path.Join(n.ArchivePath, ts))
		}
		args = append(args, tmp.Name(), remoteDst)

		cmdStr, out, err := s.rsync(ctx, n, args...)
		if err != nil && firstErr == nil {
			firstErr = err
		}
		steps = append(steps, SyncStep{Server: n.Name, Mode: n.Mode, Status: statusStr(err), Command: cmdStr, Output: out})
	}
	return size, steps, firstErr
}

// DeleteFile removes the file from #2 and #3 while preserving it on #4 Archive (Test Case #3).
func (s *Service) DeleteFile(ctx context.Context, relPath string) ([]SyncStep, error) {
	clean, err := sanitizePath(relPath)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	var steps []SyncStep
	var firstErr error
	for _, n := range s.nodes {
		if n.Mode == "archive" {
			steps = append(steps, SyncStep{
				Server:  n.Name,
				Mode:    n.Mode,
				Status:  "success",
				Command: "archive-retain",
				Output:  "Preserved on Server #4 (Archive)",
			})
			continue
		}
		cmdStr, out, err := s.ssh(ctx, n, "rm -f "+quote(path.Join(n.BasePath, clean)))
		if err != nil && firstErr == nil {
			firstErr = err
		}
		steps = append(steps, SyncStep{Server: n.Name, Mode: n.Mode, Status: statusStr(err), Command: cmdStr, Output: out})
	}
	return steps, firstErr
}

// SyncAll synchronizes all 3 servers from Main (#2) -> Standby (#3) and Archive (#4) (Test Case #4).
func (s *Service) SyncAll(ctx context.Context) ([]SyncStep, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var mainNode *config.StorageNodeConfig
	for i := range s.nodes {
		if s.nodes[i].Mode == "main" {
			mainNode = &s.nodes[i]
			break
		}
	}
	if mainNode == nil {
		return nil, errors.New("main server (#2) not configured")
	}

	mirrorDir := filepath.Join(s.stagingDir, "mirror")
	_ = os.RemoveAll(mirrorDir)
	_ = os.MkdirAll(mirrorDir, 0o755)

	srcMain := fmt.Sprintf("%s@%s:%s/", mainNode.SSHUser, mainNode.Host, strings.TrimRight(mainNode.BasePath, "/"))
	pullCmd, pullOut, err := s.rsync(ctx, *mainNode, "--delete", srcMain, mirrorDir+"/")
	steps := []SyncStep{{Server: mainNode.Name, Mode: mainNode.Mode, Status: statusStr(err), Command: pullCmd, Output: pullOut}}
	if err != nil {
		return steps, err
	}

	ts := time.Now().UTC().Format("20060102-150405")
	var firstErr error
	for _, n := range s.nodes {
		if n.Mode == "main" {
			continue
		}
		dst := fmt.Sprintf("%s@%s:%s/", n.SSHUser, n.Host, strings.TrimRight(n.BasePath, "/"))
		args := []string{"--delete"}
		if n.Mode == "archive" && n.ArchivePath != "" {
			args = append(args, "--backup", "--backup-dir="+path.Join(n.ArchivePath, "sync_"+ts))
		}
		args = append(args, mirrorDir+"/", dst)

		cmdStr, out, err := s.rsync(ctx, n, args...)
		if err != nil && firstErr == nil {
			firstErr = err
		}
		steps = append(steps, SyncStep{Server: n.Name, Mode: n.Mode, Status: statusStr(err), Command: cmdStr, Output: out})
	}
	return steps, firstErr
}

func (s *Service) FetchFromMain(ctx context.Context, relPath string) (string, error) {
	clean, err := sanitizePath(relPath)
	if err != nil {
		return "", err
	}
	for _, n := range s.nodes {
		if n.Mode == "main" {
			tmp, err := os.CreateTemp(s.stagingDir, "download-*")
			if err != nil {
				return "", err
			}
			_ = tmp.Close()
			src := fmt.Sprintf("%s@%s:%s", n.SSHUser, n.Host, path.Join(n.BasePath, clean))
			_, out, err := s.rsync(ctx, n, src, tmp.Name())
			if err != nil {
				_ = os.Remove(tmp.Name())
				return "", fmt.Errorf("%w: %s", err, out)
			}
			return tmp.Name(), nil
		}
	}
	return "", errors.New("main server not found")
}

func (s *Service) InspectAll(ctx context.Context) []NodeStatus {
	var list []NodeStatus
	for _, n := range s.nodes {
		st := NodeStatus{Name: n.Name, Mode: n.Mode, Region: n.Region}
		files, err := s.listDir(ctx, n, n.BasePath)
		if err != nil {
			st.Online = false
			st.Error = err.Error()
		} else {
			st.Online = true
			st.Files = files
			if n.Mode == "archive" && n.ArchivePath != "" {
				st.Archive, _ = s.listDir(ctx, n, n.ArchivePath)
			}
		}
		list = append(list, st)
	}
	return list
}

func (s *Service) listDir(ctx context.Context, n config.StorageNodeConfig, dir string) ([]NodeFileEntry, error) {
	cmd := fmt.Sprintf("if [ -d %s ]; then cd %s && find . -mindepth 1 -printf '%%y\\t%%s\\t%%P\\n' | sort -k3; fi", quote(dir), quote(dir))
	_, out, err := s.ssh(ctx, n, cmd)
	if err != nil {
		return nil, err
	}
	entries := []NodeFileEntry{}
	for _, line := range strings.Split(out, "\n") {
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) != 3 {
			continue
		}
		size, _ := strconv.ParseInt(parts[1], 10, 64)
		entries = append(entries, NodeFileEntry{IsDir: parts[0] == "d", SizeBytes: size, Path: parts[2]})
	}
	return entries, nil
}

func statusStr(err error) string {
	if err != nil {
		return "failed"
	}
	return "success"
}
