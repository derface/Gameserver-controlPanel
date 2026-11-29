package manager

import (
	"context"
	"net"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/derface/Gameserver-controlPanel/internal/reach"
	"github.com/derface/Gameserver-controlPanel/internal/store"
	"github.com/derface/Gameserver-controlPanel/internal/templates"
)

// Hosting: the panel runs either at home behind a router (ports via UPnP,
// the router keeps the rest closed) or on a rented server with a public IP
// on its own network card. There nothing stands in front of the machine but
// the provider's firewall, so admin ports (RCON, web admin) are bound to
// 127.0.0.1 and the texts talk about firewalls instead of the Fritzbox.

type HostingInfo struct {
	Mode     string `json:"mode"`     // setting: "" (detect) | home | rented
	Rented   bool   `json:"rented"`   // what is in effect
	Detected string `json:"detected"` // home | rented
	PublicIP string `json:"public_ip,omitempty"`
	Firewall string `json:"firewall,omitempty"` // ufw | firewalld | "" (none active)
}

var hostDetect struct {
	sync.Mutex
	at       time.Time
	publicIP string
	firewall string
}

// lookPublicIP returns a public IPv4 on one of this machine's own network
// cards (not Docker's), or "".
var lookPublicIP = func() string {
	ifs, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		n := i.Name
		if strings.HasPrefix(n, "docker") || strings.HasPrefix(n, "br-") || strings.HasPrefix(n, "veth") || strings.HasPrefix(n, "virbr") {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.To4() == nil {
				continue
			}
			if ip := ipn.IP.String(); !reach.Private(ip) {
				return ip
			}
		}
	}
	return ""
}

// lookFirewall reports which host firewall is active.
var lookFirewall = func() string {
	run := func(name string, args ...string) string {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		out, _ := exec.CommandContext(ctx, name, args...).CombinedOutput()
		return strings.ToLower(string(out))
	}
	if _, err := exec.LookPath("ufw"); err == nil {
		if o := run("ufw", "status"); strings.Contains(o, "status: active") || strings.Contains(o, "status: aktiv") {
			return "ufw"
		}
	}
	if _, err := exec.LookPath("firewall-cmd"); err == nil {
		if strings.TrimSpace(run("firewall-cmd", "--state")) == "running" {
			return "firewalld"
		}
	}
	return ""
}

func detectHost() (string, string) {
	hostDetect.Lock()
	defer hostDetect.Unlock()
	if time.Since(hostDetect.at) > 5*time.Minute {
		hostDetect.publicIP, hostDetect.firewall = lookPublicIP(), lookFirewall()
		hostDetect.at = time.Now()
	}
	return hostDetect.publicIP, hostDetect.firewall
}

// Hosting reports where the panel runs.
func (m *Manager) Hosting() HostingInfo {
	var mode string
	m.st.Read(func(d *store.Data) { mode = d.Settings.Hosting })
	ip, fw := detectHost()
	h := HostingInfo{Mode: mode, PublicIP: ip, Firewall: fw, Detected: "home"}
	if ip != "" {
		h.Detected = "rented"
	}
	switch mode {
	case "rented":
		h.Rented = true
	case "home":
	default:
		h.Rented = h.Detected == "rented"
	}
	return h
}

// Rented: the machine has a public IP of its own (or the admin said so).
func (m *Manager) Rented() bool { return m.Hosting().Rented }

// localPorts lists the admin ports that are bound to 127.0.0.1 only.
func (m *Manager) localPorts(sv store.Server, rented bool) []string {
	if !rented || sv.AdminPublic {
		return nil
	}
	var out []string
	for _, p := range sv.Ports {
		if privatePort(p.Name) {
			out = append(out, portLabel(p.Host, p.Proto))
		}
	}
	sort.Strings(out)
	return out
}

func portLabel(port int, proto string) string {
	return strconv.Itoa(port) + "/" + strings.ToLower(proto)
}

// FirewallCommands returns the commands that open ports in ufw or firewalld,
// with consecutive ports joined to ranges.
func FirewallCommands(fw string, ports []store.PortMap) string {
	var tp []templates.Port
	for _, p := range ports {
		tp = append(tp, templates.Port{Port: p.Host, Proto: strings.ToLower(p.Proto)})
	}
	var cmds []string
	for _, r := range strings.Split(templates.FormatPorts(tp), ", ") {
		if r == "" {
			continue
		}
		if fw == "firewalld" {
			cmds = append(cmds, "firewall-cmd --permanent --add-port="+r)
		} else {
			cmds = append(cmds, "ufw allow "+strings.Replace(r, "-", ":", 1))
		}
	}
	if fw == "firewalld" && len(cmds) > 0 {
		cmds = append(cmds, "firewall-cmd --reload")
	}
	return strings.Join(cmds, " && ")
}
