// Package fix applies a small set of explicit, reversible remediations.
// Diagnostics never call this package implicitly.
package fix

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Salarvand-Education/Salarvand-NetDoctor/internal/model"
	"github.com/Salarvand-Education/Salarvand-NetDoctor/internal/runner"
)

type Env struct {
	Runner      runner.Runner
	Lang        string
	Timeout     time.Duration
	AssumeYes   bool
	Input       io.Reader
	Output      io.Writer
	BackupRoot  string
	Now         func() time.Time
	ReadFile    func(string) ([]byte, error)
	Geteuid     func() int
	ProcSysRoot string
	BBRConfig   string
	reader      *bufio.Reader
}

func (e *Env) read(path string) ([]byte, error) {
	if e.ReadFile != nil {
		return e.ReadFile(path)
	}
	return os.ReadFile(path)
}

func (e *Env) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now().UTC()
}

func (e *Env) backupRoot() string {
	if e.BackupRoot != "" {
		return e.BackupRoot
	}
	return "/var/lib/salarvand-netdoctor/backups"
}

type Action struct {
	Type     string `json:"type"`
	Path     string `json:"path,omitempty"`
	Backup   string `json:"backup,omitempty"`
	Key      string `json:"key,omitempty"`
	OldValue string `json:"old_value,omitempty"`
	Port     int    `json:"port,omitempty"`
}

type Manifest struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	Actions   []Action  `json:"actions"`
	Directory string    `json:"-"`
}

type Definition struct {
	ID    string
	Title model.Text
	Run   func(context.Context, *Env, *Manifest) error
}

func Definitions() map[string]Definition {
	return map[string]Definition{
		"bbr": {
			ID:    "bbr",
			Title: model.Text{EN: "Enable TCP BBR with the fq qdisc", FA: "فعال‌سازی TCP BBR با qdisc برابر fq"},
			Run:   applyBBR,
		},
		"time-sync": {
			ID:    "time-sync",
			Title: model.Text{EN: "Enable systemd NTP synchronization", FA: "فعال‌سازی همگام‌سازی NTP در systemd"},
			Run:   applyTimeSync,
		},
		"ssh-firewall": {
			ID:    "ssh-firewall",
			Title: model.Text{EN: "Allow detected SSH ports in UFW", FA: "مجازکردن پورت‌های SSH شناسایی‌شده در UFW"},
			Run:   applySSHFirewall,
		},
	}
}

func AvailableIDs() []string {
	definitions := Definitions()
	ids := make([]string, 0, len(definitions))
	for id := range definitions {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func (e *Env) confirm(prompt string) bool {
	if e.AssumeYes {
		return true
	}
	if e.Input == nil {
		return false
	}
	if e.reader == nil {
		e.reader = bufio.NewReader(e.Input)
	}
	fmt.Fprintf(e.Output, "%s [y/N]: ", prompt)
	line, _ := e.reader.ReadString('\n')
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == "y" || answer == "yes"
}

func (e *Env) command(ctx context.Context, name string, args ...string) (string, string, error) {
	if e.Timeout <= 0 {
		e.Timeout = 10 * time.Second
	}
	ctx, cancel := runner.Timeout(ctx, e.Timeout)
	defer cancel()
	return e.Runner.Run(ctx, name, args...)
}

func copyFile(source, destination string) error {
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	content, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	return os.WriteFile(destination, content, info.Mode().Perm())
}

func backupFile(env *Env, manifest *Manifest, path string) error {
	backupDir := filepath.Join(manifest.Directory, "files")
	if _, err := os.Stat(path); err == nil {
		name := strings.ReplaceAll(strings.TrimPrefix(path, "/"), "/", "_")
		backup := filepath.Join(backupDir, name)
		if err := copyFile(path, backup); err != nil {
			return err
		}
		manifest.Actions = append(manifest.Actions, Action{Type: "file", Path: path, Backup: backup})
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	manifest.Actions = append(manifest.Actions, Action{Type: "file-create", Path: path})
	return nil
}

func writeManifest(manifest *Manifest) error {
	path := filepath.Join(manifest.Directory, "manifest.json")
	content, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, content, 0o600)
}

func Apply(ctx context.Context, env *Env, ids []string) (*Manifest, error) {
	if env.Output == nil {
		env.Output = io.Discard
	}
	euid := os.Geteuid()
	if env.Geteuid != nil {
		euid = env.Geteuid()
	}
	if euid != 0 {
		return nil, fmt.Errorf("fixes require root; run with sudo")
	}
	definitions := Definitions()
	unique := []string{}
	seen := map[string]bool{}
	for _, id := range ids {
		if _, ok := definitions[id]; !ok {
			return nil, fmt.Errorf("unknown fix %q (available: %s)", id, strings.Join(AvailableIDs(), ", "))
		}
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	if len(unique) == 0 {
		return nil, nil
	}
	manifest := &Manifest{
		ID:        env.now().Format("20060102-150405"),
		CreatedAt: env.now(),
	}
	manifest.Directory = filepath.Join(env.backupRoot(), manifest.ID)
	for _, id := range unique {
		definition := definitions[id]
		prompt := "Apply fix: " + definition.Title.EN
		if env.Lang == "fa" {
			prompt = "اعمال اصلاح: " + definition.Title.FA
		}
		if !env.confirm(prompt) {
			continue
		}
		if err := os.MkdirAll(manifest.Directory, 0o700); err != nil {
			return nil, err
		}
		if err := definition.Run(ctx, env, manifest); err != nil {
			if rollbackErr := RollbackManifest(context.Background(), env, manifest); rollbackErr != nil {
				return nil, fmt.Errorf("%s: %w (rollback also failed: %v)", id, err, rollbackErr)
			}
			return nil, fmt.Errorf("%s: %w", id, err)
		}
	}
	if len(manifest.Actions) == 0 {
		_ = os.Remove(manifest.Directory)
		return nil, nil
	}
	if err := writeManifest(manifest); err != nil {
		_ = RollbackManifest(context.Background(), env, manifest)
		return nil, err
	}
	return manifest, nil
}

func loadManifest(env *Env, id string) (*Manifest, error) {
	root := env.backupRoot()
	if id == "" {
		manifests, err := ListBackups(env)
		if err != nil {
			return nil, err
		}
		if len(manifests) == 0 {
			return nil, fmt.Errorf("no backups found")
		}
		return &manifests[0], nil
	}
	if filepath.Base(id) != id {
		return nil, fmt.Errorf("invalid backup id")
	}
	path := filepath.Join(root, id, "manifest.json")
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	manifest := &Manifest{}
	if err := json.Unmarshal(content, manifest); err != nil {
		return nil, err
	}
	manifest.Directory = filepath.Join(root, id)
	return manifest, nil
}

func ListBackups(env *Env) ([]Manifest, error) {
	root := env.backupRoot()
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	manifests := []Manifest{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		content, err := os.ReadFile(filepath.Join(root, entry.Name(), "manifest.json"))
		if err != nil {
			continue
		}
		manifest := Manifest{}
		if json.Unmarshal(content, &manifest) == nil {
			manifest.Directory = filepath.Join(root, entry.Name())
			manifests = append(manifests, manifest)
		}
	}
	sort.Slice(manifests, func(i, j int) bool {
		return manifests[i].CreatedAt.After(manifests[j].CreatedAt)
	})
	return manifests, nil
}

func Rollback(ctx context.Context, env *Env, id string) (*Manifest, error) {
	manifest, err := loadManifest(env, id)
	if err != nil {
		return nil, err
	}
	if err := RollbackManifest(ctx, env, manifest); err != nil {
		return nil, err
	}
	marker := filepath.Join(manifest.Directory, "rolled-back")
	_ = os.WriteFile(marker, []byte(env.now().Format(time.RFC3339)+"\n"), 0o600)
	return manifest, nil
}

func RollbackManifest(ctx context.Context, env *Env, manifest *Manifest) error {
	var firstError error
	for i := len(manifest.Actions) - 1; i >= 0; i-- {
		action := manifest.Actions[i]
		var err error
		switch action.Type {
		case "file":
			err = copyFile(action.Backup, action.Path)
		case "file-create":
			err = os.Remove(action.Path)
			if os.IsNotExist(err) {
				err = nil
			}
		case "sysctl":
			_, _, err = env.command(ctx, "sysctl", "-w", action.Key+"="+action.OldValue)
		case "ufw-allow":
			_, _, err = env.command(ctx, "ufw", "delete", "allow", fmt.Sprintf("%d/tcp", action.Port))
		case "ntp":
			value := action.OldValue
			if value != "yes" && value != "no" {
				value = "no"
			}
			_, _, err = env.command(ctx, "timedatectl", "set-ntp", value)
		}
		if err != nil && firstError == nil {
			firstError = err
		}
	}
	return firstError
}
