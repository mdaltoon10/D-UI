//go:build linux

package job

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/mdaltoon10/D-UI/v3/internal/logger"
)

var (
	blackholeIPs    = make(map[string]int64)  // IP -> Expiration Unix timestamp
	blackholeEmails = make(map[string]string) // IP -> Email of the client
	blackholeMu     sync.Mutex
)

func cleanExpiredBlackholes() {
	var ipsToUnban []string
	blackholeMu.Lock()
	now := time.Now().Unix()
	for ip, expireAt := range blackholeIPs {
		if now >= expireAt {
			ipsToUnban = append(ipsToUnban, ip)
			delete(blackholeIPs, ip)
			delete(blackholeEmails, ip)
		}
	}
	blackholeMu.Unlock()

	for _, ip := range ipsToUnban {
		unbanIpDirectly(ip)
	}
}

func unbanClientIps(email string) {
	var ipsToUnban []string
	blackholeMu.Lock()
	for ip, e := range blackholeEmails {
		if e == email {
			ipsToUnban = append(ipsToUnban, ip)
			delete(blackholeIPs, ip)
			delete(blackholeEmails, ip)
		}
	}
	blackholeMu.Unlock()

	for _, ip := range ipsToUnban {
		unbanIpDirectly(ip)
	}
}

func banIpDirectly(ip string, email string) {
	parsed := net.ParseIP(ip)
	if parsed == nil || parsed.IsLoopback() {
		return
	}
	canonical := parsed.String()

	// Track and manage auto-unbanning in 5 minutes (300 seconds)
	blackholeMu.Lock()
	_, alreadyBanned := blackholeIPs[canonical]
	blackholeIPs[canonical] = time.Now().Unix() + 300
	blackholeEmails[canonical] = email
	blackholeMu.Unlock()

	// Avoid re-executing firewall rules for an already-banned IP.
	if alreadyBanned {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	logger.Infof("[LIMIT_IP] Applying kernel blackhole route and killing connections for IP: %s (Client: %s)", canonical, email)

	if strings.Contains(canonical, ":") {
		runSysCmd(ctx, "ip6tables", "-I", "INPUT", "1", "-s", canonical, "-j", "DROP")
		runSysCmd(ctx, "ip6tables", "-I", "OUTPUT", "1", "-d", canonical, "-j", "DROP")
		runSysCmd(ctx, "ip6tables", "-I", "FORWARD", "1", "-s", canonical, "-j", "DROP")
		if subnet64 := getIPv6Subnet64(canonical); subnet64 != "" {
			runSysCmd(ctx, "ip6tables", "-I", "INPUT", "1", "-s", subnet64, "-j", "DROP")
			runSysCmd(ctx, "ip6tables", "-I", "OUTPUT", "1", "-d", subnet64, "-j", "DROP")
			runSysCmd(ctx, "ip6tables", "-I", "FORWARD", "1", "-s", subnet64, "-j", "DROP")
		}
		runSysCmd(ctx, "ip", "-6", "route", "replace", "blackhole", canonical)
		runSysCmd(ctx, "ss", "-K", "dst", fmt.Sprintf("[%s]", canonical))
		runSysCmd(ctx, "ss", "-K", "src", fmt.Sprintf("[%s]", canonical))
		runSysCmd(ctx, "conntrack", "-D", "-s", canonical)
		runSysCmd(ctx, "conntrack", "-D", "-d", canonical)
	} else {
		runSysCmd(ctx, "iptables", "-I", "INPUT", "1", "-s", canonical, "-j", "DROP")
		runSysCmd(ctx, "iptables", "-I", "OUTPUT", "1", "-d", canonical, "-j", "DROP")
		runSysCmd(ctx, "iptables", "-I", "FORWARD", "1", "-s", canonical, "-j", "DROP")
		runSysCmd(ctx, "ip", "route", "replace", "blackhole", canonical)
		runSysCmd(ctx, "ss", "-K", "dst", canonical)
		runSysCmd(ctx, "ss", "-K", "src", canonical)
		runSysCmd(ctx, "conntrack", "-D", "-s", canonical)
		runSysCmd(ctx, "conntrack", "-D", "-d", canonical)
	}
}

func unbanIpDirectly(ip string) {
	parsed := net.ParseIP(ip)
	if parsed == nil || parsed.IsLoopback() {
		return
	}
	canonical := parsed.String()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	logger.Infof("[LIMIT_IP] Removing kernel blackhole route and firewall rule for IP: %s", canonical)

	if strings.Contains(canonical, ":") {
		deleteIptablesRuleAll(ctx, "ip6tables", "INPUT", "-s", canonical)
		deleteIptablesRuleAll(ctx, "ip6tables", "OUTPUT", "-d", canonical)
		deleteIptablesRuleAll(ctx, "ip6tables", "FORWARD", "-s", canonical)
		if subnet64 := getIPv6Subnet64(canonical); subnet64 != "" {
			deleteIptablesRuleAll(ctx, "ip6tables", "INPUT", "-s", subnet64)
			deleteIptablesRuleAll(ctx, "ip6tables", "OUTPUT", "-d", subnet64)
			deleteIptablesRuleAll(ctx, "ip6tables", "FORWARD", "-s", subnet64)
		}
		runSysCmd(ctx, "ip", "-6", "route", "del", "blackhole", canonical)
		runSysCmd(ctx, "ip", "-6", "route", "del", canonical)
	} else {
		deleteIptablesRuleAll(ctx, "iptables", "INPUT", "-s", canonical)
		deleteIptablesRuleAll(ctx, "iptables", "OUTPUT", "-d", canonical)
		deleteIptablesRuleAll(ctx, "iptables", "FORWARD", "-s", canonical)
		runSysCmd(ctx, "ip", "route", "del", "blackhole", canonical)
		runSysCmd(ctx, "ip", "route", "del", canonical)
	}
}

func deleteIptablesRuleAll(ctx context.Context, cmdName, chain, flag, ip string) {
	binPath, err := exec.LookPath(cmdName)
	if err != nil {
		binPath = "/sbin/" + cmdName
	}
	for range 20 {
		var cmd *exec.Cmd
		if os.Geteuid() == 0 {
			cmd = exec.CommandContext(ctx, binPath, "-D", chain, flag, ip, "-j", "DROP")
		} else {
			cmd = exec.CommandContext(ctx, "sudo", "-n", binPath, "-D", chain, flag, ip, "-j", "DROP")
		}
		if err := cmd.Run(); err != nil {
			break
		}
	}
}

func getIPv6Subnet64(ipStr string) string {
	ip := net.ParseIP(ipStr)
	if ip == nil || ip.To4() != nil {
		return ""
	}
	mask := net.CIDRMask(64, 128)
	return fmt.Sprintf("%s/64", ip.Mask(mask).String())
}

func runSysCmd(ctx context.Context, name string, args ...string) {
	binPath, err := exec.LookPath(name)
	if err != nil {
		for _, p := range []string{"/sbin/" + name, "/usr/sbin/" + name, "/usr/bin/" + name, "/bin/" + name} {
			if _, statErr := os.Stat(p); statErr == nil {
				binPath = p
				break
			}
		}
	}
	if binPath == "" {
		binPath = name
	}
	if os.Geteuid() == 0 {
		_ = exec.CommandContext(ctx, binPath, args...).Run()
		return
	}
	if err := exec.CommandContext(ctx, "sudo", append([]string{"-n", binPath}, args...)...).Run(); err == nil {
		return
	}
	_ = exec.CommandContext(ctx, binPath, args...).Run()
}
