package manager

import (
	"strings"
	"testing"
	"time"

	"github.com/derface/Gameserver-controlPanel/internal/store"
)

// tests run as "at home" unless they say otherwise
func init() {
	lookPublicIP = func() string { return "" }
	lookFirewall = func() string { return "" }
}

func setHost(t *testing.T, ip, fw string) {
	t.Helper()
	lookPublicIP = func() string { return ip }
	lookFirewall = func() string { return fw }
	hostDetect.at = time.Time{}
	t.Cleanup(func() {
		lookPublicIP = func() string { return "" }
		lookFirewall = func() string { return "" }
		hostDetect.at = time.Time{}
	})
}

func TestHostingDetect(t *testing.T) {
	m, st := settingsMgr(t)
	setHost(t, "", "")
	if h := m.Hosting(); h.Rented || h.Detected != "home" {
		t.Fatalf("%+v", h)
	}
	setHost(t, "203.0.113.7", "ufw")
	if h := m.Hosting(); !h.Rented || h.PublicIP != "203.0.113.7" || h.Firewall != "ufw" {
		t.Fatalf("%+v", h)
	}
	_ = st.Update(func(d *store.Data) error { d.Settings.Hosting = "home"; return nil })
	if m.Rented() {
		t.Fatal("setting home must win")
	}
}

func TestAdminPortsLocalWhenRented(t *testing.T) {
	m, _ := settingsMgr(t)
	tpl, _ := m.tpls.Get("factorio")
	sv := store.Server{ID: "mc", Template: "factorio"}
	for _, p := range tpl.Ports {
		sv.Ports = append(sv.Ports, store.PortMap{Name: p.Name, Host: p.Port, Container: p.Port, Proto: p.Proto})
	}
	bound := func() (local, public []string) {
		cfg := m.containerConfig(sv, tpl)
		for k, bs := range cfg.HostConfig.PortBindings {
			for _, b := range bs {
				if b.HostIP == "127.0.0.1" {
					local = append(local, k)
				} else {
					public = append(public, k)
				}
			}
		}
		return
	}
	setHost(t, "", "")
	if l, _ := bound(); len(l) != 0 {
		t.Fatalf("home: nothing local, got %v", l)
	}
	setHost(t, "203.0.113.7", "")
	l, p := bound()
	if len(l) != 1 || !strings.HasPrefix(l[0], "27015/") || len(p) == 0 {
		t.Fatalf("rented: RCON local only, got local=%v public=%v", l, p)
	}
	sv.AdminPublic = true
	if l, _ := bound(); len(l) != 0 {
		t.Fatal("admin_public keeps RCON open")
	}
}

func TestFirewallCommands(t *testing.T) {
	ps := []store.PortMap{{Host: 2015, Proto: "udp"}, {Host: 2016, Proto: "udp"}, {Host: 2017, Proto: "udp"}, {Host: 27015, Proto: "TCP"}}
	if got := FirewallCommands("ufw", ps); got != "ufw allow 2015:2017/udp && ufw allow 27015/tcp" {
		t.Fatal(got)
	}
	if got := FirewallCommands("firewalld", ps); got != "firewall-cmd --permanent --add-port=2015-2017/udp && firewall-cmd --permanent --add-port=27015/tcp && firewall-cmd --reload" {
		t.Fatal(got)
	}
}
