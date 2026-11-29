package templates

import "testing"

func TestParsePortsRanges(t *testing.T) {
	ps, err := ParsePorts("27015/udp, 27015/tcp, 2015-2200/udp, 2016/udp")
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 2+186 { // 2016/udp is already in the range
		t.Fatalf("got %d ports", len(ps))
	}
	if got := FormatPorts(ps); got != "27015/udp, 27015/tcp, 2015-2200/udp" {
		t.Fatalf("format: %q", got)
	}
	for _, bad := range []string{"2200-2015/udp", "1-2000/udp", "70000/udp", "27015/xyz", "a-b/udp", ""} {
		if _, err := ParsePorts(bad); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
	if ps, _ := ParsePorts("7777"); ps[0].Proto != "udp" {
		t.Fatal("default proto")
	}
}

func TestRenderPortLast(t *testing.T) {
	var tp Template
	if got := tp.Render("{{port}}-{{port_last}} {{port_2}}", nil, []int{2015, 2016, 2200}); got != "2015-2200 2016" {
		t.Fatal(got)
	}
}
