package manager

import (
	"strings"
	"testing"

	"github.com/derface/Gameserver-controlPanel/internal/store"
	"github.com/derface/Gameserver-controlPanel/internal/templates"
)

func TestSetPorts(t *testing.T) {
	m, st := settingsMgr(t)
	_ = st.Update(func(d *store.Data) error {
		d.Servers = append(d.Servers,
			store.Server{ID: "c1", Name: "Eigenes", Template: "steam-custom", Ports: []store.PortMap{{Host: 47015, Container: 47015, Proto: "udp"}}},
			store.Server{ID: "v1", Name: "Valheim", Template: "valheim", Ports: []store.PortMap{{Host: 47100, Container: 47100, Proto: "udp"}}})
		return nil
	})
	ps, spec, err := m.SetPorts("c1", "47015/udp, 42015-42200/udp, 42015/tcp")
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 188 || spec != "47015/udp, 42015-42200/udp, 42015/tcp" || ps[1].Host != 42015 || ps[1].Container != 42015 {
		t.Fatalf("%d %q %+v", len(ps), spec, ps[1])
	}
	if _, _, err := m.SetPorts("c1", "47090-47110/udp"); err == nil || !strings.Contains(err.Error(), "Valheim") {
		t.Fatalf("conflict not found: %v", err)
	}
	if _, _, err := m.SetPorts("v1", "47100/udp"); err == nil {
		t.Fatal("template server must not change ports")
	}
	sv := store.Server{Ports: ps}
	tpl, _ := m.tpls.Get("steam-custom")
	if !hostNetwork(sv, tpl) {
		t.Fatal("188 ports should use the host network")
	}
	cfg := m.containerConfig(sv, tpl)
	if cfg.HostConfig.NetworkMode != "host" || len(cfg.HostConfig.PortBindings) != 0 {
		t.Fatal("host network config")
	}
	if hostNetwork(store.Server{Ports: ps[:3]}, tpl) {
		t.Fatal("few ports: normal bindings")
	}
	_ = templates.MaxPorts
}
