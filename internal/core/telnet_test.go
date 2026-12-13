package core

import "testing"

func TestTelnetParserBoundsSubnegotiation(t *testing.T) {
	s := &TelnetShell{
		SID:     "tn_test",
		willing: map[byte]bool{},
		doing:   map[byte]bool{},
	}
	p := telnetParser{}
	p.feed([]byte{telnetIAC, telnetSB, telnetOptTTYPE}, s)
	for i := 0; i < maxTelnetSubnegotiation*2; i++ {
		p.feed([]byte{'A'}, s)
	}
	if len(p.sub) != maxTelnetSubnegotiation {
		t.Fatalf("subnegotiation buffer = %d, want %d", len(p.sub), maxTelnetSubnegotiation)
	}
	if !p.subOverflow {
		t.Fatal("overflow flag was not set")
	}
	p.feed([]byte{telnetIAC, telnetSE}, s)
	if p.subOverflow || len(p.sub) != 0 {
		t.Fatalf("subnegotiation state was not reset: overflow=%v len=%d", p.subOverflow, len(p.sub))
	}
	if p.state != telnetStateData {
		t.Fatalf("state = %d, want data", p.state)
	}
}
