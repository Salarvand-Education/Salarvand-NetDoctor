package fix

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeRunner struct {
	calls  []string
	stdout map[string]string
	errs   map[string]error
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) (string, string, error) {
	key := strings.TrimSpace(name + " " + strings.Join(args, " "))
	f.calls = append(f.calls, key)
	return f.stdout[key], "", f.errs[key]
}

func (f *fakeRunner) LookPath(file string) (string, error) {
	return "/usr/bin/" + file, nil
}

func TestBackupFileRollback(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.conf")
	if err := os.WriteFile(target, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := &Manifest{Directory: filepath.Join(dir, "backup")}
	if err := os.MkdirAll(manifest.Directory, 0o700); err != nil {
		t.Fatal(err)
	}
	env := &Env{}
	if err := backupFile(env, manifest, target); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RollbackManifest(context.Background(), env, manifest); err != nil {
		t.Fatal(err)
	}
	content, _ := os.ReadFile(target)
	if string(content) != "original" {
		t.Fatalf("content = %q", content)
	}
}

func TestRollbackActions(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "app.conf")
	backup := filepath.Join(dir, "app.conf.bak")
	created := filepath.Join(dir, "created.conf")
	_ = os.WriteFile(target, []byte("new"), 0o644)
	_ = os.WriteFile(backup, []byte("old"), 0o644)
	_ = os.WriteFile(created, []byte("temporary"), 0o644)

	fake := &fakeRunner{stdout: map[string]string{}, errs: map[string]error{}}
	env := &Env{Runner: fake, Timeout: time.Second}
	manifest := &Manifest{Actions: []Action{
		{Type: "file", Path: target, Backup: backup},
		{Type: "file-create", Path: created},
		{Type: "sysctl", Key: "net.ipv4.tcp_congestion_control", OldValue: "cubic"},
		{Type: "ufw-allow", Port: 2222},
		{Type: "ntp", OldValue: "yes"},
	}}
	if err := RollbackManifest(context.Background(), env, manifest); err != nil {
		t.Fatal(err)
	}
	content, _ := os.ReadFile(target)
	if string(content) != "old" {
		t.Fatalf("restored content = %q", content)
	}
	if _, err := os.Stat(created); !os.IsNotExist(err) {
		t.Fatal("file-create action was not removed")
	}
	joined := strings.Join(fake.calls, "\n")
	for _, expected := range []string{
		"sysctl -w net.ipv4.tcp_congestion_control=cubic",
		"ufw delete allow 2222/tcp",
		"timedatectl set-ntp yes",
	} {
		if !strings.Contains(joined, expected) {
			t.Fatalf("missing command %q in:\n%s", expected, joined)
		}
	}
}

func TestListBackupsAndRollback(t *testing.T) {
	root := t.TempDir()
	id := "20260102-030405"
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := &Manifest{ID: id, CreatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
	content, _ := json.Marshal(manifest)
	_ = os.WriteFile(filepath.Join(dir, "manifest.json"), content, 0o600)
	env := &Env{BackupRoot: root, Runner: &fakeRunner{stdout: map[string]string{}, errs: map[string]error{}}}
	backups, err := ListBackups(env)
	if err != nil || len(backups) != 1 || backups[0].ID != id {
		t.Fatalf("backups = %#v, err = %v", backups, err)
	}
	loaded, err := Rollback(context.Background(), env, id)
	if err != nil || loaded.ID != id {
		t.Fatalf("rollback = %#v, err = %v", loaded, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "rolled-back")); err != nil {
		t.Fatal("rollback marker was not written")
	}
}

func writeSysctl(t *testing.T, root, key, value string) {
	t.Helper()
	path := filepath.Join(root, strings.ReplaceAll(key, ".", "/"))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(value+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBBRPartialFailureRestoresFileAndRuntime(t *testing.T) {
	root := t.TempDir()
	procRoot := filepath.Join(root, "proc")
	writeSysctl(t, procRoot, "net.ipv4.tcp_available_congestion_control", "reno cubic bbr")
	writeSysctl(t, procRoot, "net.ipv4.tcp_congestion_control", "cubic")
	writeSysctl(t, procRoot, "net.core.default_qdisc", "pfifo_fast")

	configPath := filepath.Join(root, "etc", "sysctl.d", "99-salarvand-netdoctor.conf")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := &Manifest{Directory: filepath.Join(root, "backup")}
	if err := os.MkdirAll(manifest.Directory, 0o700); err != nil {
		t.Fatal(err)
	}
	fake := &fakeRunner{
		stdout: map[string]string{},
		errs:   map[string]error{"sysctl -p " + configPath: errors.New("simulated partial failure")},
	}
	env := &Env{
		Runner:      fake,
		ProcSysRoot: procRoot,
		BBRConfig:   configPath,
		Timeout:     time.Second,
	}
	if err := applyBBR(context.Background(), env, manifest); err == nil {
		t.Fatal("expected sysctl failure")
	}
	if len(manifest.Actions) != 3 {
		t.Fatalf("actions = %#v", manifest.Actions)
	}
	if err := RollbackManifest(context.Background(), env, manifest); err != nil {
		t.Fatal(err)
	}
	content, _ := os.ReadFile(configPath)
	if string(content) != "original" {
		t.Fatalf("config was not restored: %q", content)
	}
	calls := strings.Join(fake.calls, "\n")
	for _, expected := range []string{
		"sysctl -w net.ipv4.tcp_congestion_control=cubic",
		"sysctl -w net.core.default_qdisc=pfifo_fast",
	} {
		if !strings.Contains(calls, expected) {
			t.Fatalf("missing rollback command %q in:\n%s", expected, calls)
		}
	}
}

func TestTimeSyncRecordsAndRestoresPreviousState(t *testing.T) {
	fake := &fakeRunner{
		stdout: map[string]string{"timedatectl show -p NTP --value": "yes\n"},
		errs:   map[string]error{},
	}
	env := &Env{Runner: fake, Timeout: time.Second}
	manifest := &Manifest{}
	if err := applyTimeSync(context.Background(), env, manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Actions) != 1 || manifest.Actions[0].OldValue != "yes" {
		t.Fatalf("actions = %#v", manifest.Actions)
	}
	if err := RollbackManifest(context.Background(), env, manifest); err != nil {
		t.Fatal(err)
	}
	calls := strings.Join(fake.calls, "\n")
	if !strings.Contains(calls, "timedatectl set-ntp true") || !strings.Contains(calls, "timedatectl set-ntp yes") {
		t.Fatalf("unexpected calls:\n%s", calls)
	}
}

func TestApplyRequiresRoot(t *testing.T) {
	env := &Env{
		Runner:  &fakeRunner{stdout: map[string]string{}, errs: map[string]error{}},
		Geteuid: func() int { return 1000 },
	}
	if _, err := Apply(context.Background(), env, []string{"bbr"}); err == nil || !strings.Contains(err.Error(), "root") {
		t.Fatalf("expected root error, got %v", err)
	}
}

func TestApplyRejectsUnknownFix(t *testing.T) {
	env := &Env{
		Runner:  &fakeRunner{stdout: map[string]string{}, errs: map[string]error{}},
		Geteuid: func() int { return 0 },
	}
	if _, err := Apply(context.Background(), env, []string{"not-a-fix"}); err == nil || !strings.Contains(err.Error(), "unknown fix") {
		t.Fatalf("expected unknown-fix error, got %v", err)
	}
}

func TestApplyDeclinedMakesNoChanges(t *testing.T) {
	root := t.TempDir()
	env := &Env{
		Runner:     &fakeRunner{stdout: map[string]string{}, errs: map[string]error{}},
		Geteuid:    func() int { return 0 },
		Input:      strings.NewReader("n\n"),
		Output:     &strings.Builder{},
		BackupRoot: root,
	}
	manifest, err := Apply(context.Background(), env, []string{"bbr"})
	if err != nil || manifest != nil {
		t.Fatalf("manifest=%#v err=%v", manifest, err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("declined fix created files: %#v", entries)
	}
}

func TestAvailableFixes(t *testing.T) {
	ids := AvailableIDs()
	joined := strings.Join(ids, ",")
	for _, expected := range []string{"bbr", "ssh-firewall", "time-sync"} {
		if !strings.Contains(joined, expected) {
			t.Fatalf("missing fix %q in %v", expected, ids)
		}
	}
}
