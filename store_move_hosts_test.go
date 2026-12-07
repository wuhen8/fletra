package main

import "testing"

func TestMoveHostsToGroupIsBatchAndIdempotent(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	a := saveHost(t, d.app, HostInput{Name: "a", Address: "10.0.0.1", Port: 22, Group: "from"})
	b := saveHost(t, d.app, HostInput{Name: "b", Address: "10.0.0.2", Port: 22, Group: "from"})
	c := saveHost(t, d.app, HostInput{Name: "c", Address: "10.0.0.3", Port: 22, Group: "keep"})
	if err := d.app.store.AddGroup("to"); err != nil {
		t.Fatal(err)
	}
	moved, err := d.app.store.MoveHostsToGroup([]string{a.ID, b.ID, "missing", c.ID}, "to")
	if err != nil {
		t.Fatal(err)
	}
	if moved != 3 {
		t.Fatalf("moved = %d, want 3", moved)
	}
	for _, h := range d.app.store.Hosts() {
		if h.Group != "to" {
			t.Fatalf("host %s group = %q, want to", h.Name, h.Group)
		}
	}
	if moved, err := d.app.store.MoveHostsToGroup([]string{a.ID, b.ID}, "to"); err != nil || moved != 0 {
		t.Fatalf("second move = %d, %v; want 0, nil", moved, err)
	}
}
