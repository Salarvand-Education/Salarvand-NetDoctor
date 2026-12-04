package checks

import (
	"context"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"github.com/Salarvand-Education/Salarvand-NetDoctor/internal/model"
)

func parseOSRelease(content string) map[string]string {
	values := map[string]string{}
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || !strings.Contains(line, "=") {
			continue
		}
		key, value, _ := strings.Cut(line, "=")
		values[key] = strings.Trim(strings.TrimSpace(value), `"'`)
	}
	return values
}

func checkOS(ctx context.Context, env *Env) model.Check {
	check := baseCheck("os", "Operating system", "سیستم‌عامل")
	values := map[string]string{}
	if content, err := env.read("/etc/os-release"); err == nil {
		values = parseOSRelease(string(content))
	}
	pretty := values["PRETTY_NAME"]
	if pretty == "" {
		pretty = runtime.GOOS + "/" + runtime.GOARCH
	}
	kernel := "unknown"
	if stdout, _, err := env.run(ctx, "uname", "-r"); err == nil {
		kernel = strings.TrimSpace(stdout)
	}
	check.Details = []string{
		env.detail("OS: %s", pretty),
		env.detail("Kernel: %s", kernel),
		env.detail("Architecture: %s", runtime.GOARCH),
	}
	switch values["ID"] {
	case "ubuntu", "debian":
		check.Status = model.Pass
		check.Summary = text("Supported Debian-family system detected.", "سیستم Debian/Ubuntu پشتیبانی‌شده شناسایی شد.")
	default:
		check.Status = model.Info
		check.Summary = text("Linux detected; Debian/Ubuntu are the primary targets.", "Linux شناسایی شد؛ Debian/Ubuntu پلتفرم‌های اصلی هستند.")
	}
	return check
}

func parseMeminfo(content string) map[string]uint64 {
	result := map[string]uint64{}
	for _, line := range strings.Split(content, "\n") {
		key, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		value, err := strconv.ParseUint(fields[0], 10, 64)
		if err == nil {
			result[key] = value
		}
	}
	return result
}

func percent(part, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return float64(part) * 100 / float64(total)
}

func checkResources(_ context.Context, env *Env) model.Check {
	check := baseCheck("resources", "CPU, memory and disk", "پردازنده، حافظه و دیسک")
	memory := map[string]uint64{}
	if content, err := env.read("/proc/meminfo"); err == nil {
		memory = parseMeminfo(string(content))
	}
	load := "unknown"
	if content, err := env.read("/proc/loadavg"); err == nil {
		if fields := strings.Fields(string(content)); len(fields) >= 3 {
			load = strings.Join(fields[:3], " ")
		}
	}
	var stat syscall.Statfs_t
	diskUsed := 0.0
	diskFree := uint64(0)
	if err := syscall.Statfs("/", &stat); err == nil && stat.Blocks > 0 {
		usedBlocks := stat.Blocks - stat.Bfree
		diskUsed = float64(usedBlocks) * 100 / float64(stat.Blocks)
		diskFree = stat.Bavail * uint64(stat.Bsize)
	}
	memAvailable := memory["MemAvailable"]
	memTotal := memory["MemTotal"]
	memUsedPercent := 0.0
	if memTotal > 0 {
		memUsedPercent = 100 - percent(memAvailable, memTotal)
	}
	check.Details = []string{
		env.detail("Load average (1/5/15 min): %s", load),
		env.detail("Memory used: %.1f%% (%d MiB available)", memUsedPercent, memAvailable/1024),
		env.detail("Root disk used: %.1f%% (%d GiB available)", diskUsed, diskFree/(1024*1024*1024)),
		env.detail("Logical CPUs: %d", runtime.NumCPU()),
	}
	switch {
	case (memTotal > 0 && memUsedPercent >= 95) || (diskUsed >= 95):
		check.Status = model.Fail
		check.Summary = text("Memory or disk space is critically low.", "حافظه یا فضای دیسک در وضعیت بحرانی است.")
	case (memTotal > 0 && memUsedPercent >= 85) || (diskUsed >= 85):
		check.Status = model.Warn
		check.Summary = text("Memory or disk usage is high.", "مصرف حافظه یا دیسک بالا است.")
	default:
		check.Status = model.Pass
		check.Summary = text("Memory and disk capacity look healthy.", "ظرفیت حافظه و دیسک مناسب است.")
	}
	return check
}

func checkTime(ctx context.Context, env *Env) model.Check {
	check := baseCheck("time", "Clock synchronization", "همگام‌سازی ساعت")
	if _, err := env.Runner.LookPath("timedatectl"); err != nil {
		check.Status = model.Skip
		check.Summary = text("timedatectl is not available; clock synchronization was not checked.", "timedatectl در دسترس نیست؛ همگام‌سازی ساعت بررسی نشد.")
		return check
	}
	ctx, cancel := withTimeout(ctx, env)
	defer cancel()
	stdout, stderr, err := env.run(ctx, "timedatectl", "show", "-p", "NTPSynchronized", "--value")
	value := strings.ToLower(strings.TrimSpace(stdout))
	if err != nil {
		check.Status = model.Warn
		check.Summary = text("Could not read clock synchronization state.", "وضعیت همگام‌سازی ساعت خوانده نشد.")
		check.Details = []string{env.detail("%s", strings.TrimSpace(stderr))}
		return check
	}
	check.Details = []string{env.detail("NTP synchronized: %s", value)}
	if value == "yes" {
		check.Status = model.Pass
		check.Summary = text("System clock is synchronized.", "ساعت سیستم همگام است.")
		return check
	}
	check.Status = model.Warn
	check.Summary = text("System clock is not synchronized; TLS and VPN handshakes may fail.", "ساعت سیستم همگام نیست؛ TLS و handshake وی‌پی‌ان ممکن است خطا بدهند.")
	check.FixID = "time-sync"
	return check
}
