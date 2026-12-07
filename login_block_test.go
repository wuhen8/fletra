package main

import (
	"testing"
	"time"
)

type loginBlockWriter struct {
	writes chan string
}

func (w *loginBlockWriter) Write(p []byte) error {
	w.writes <- string(p)
	return nil
}

func (w *loginBlockWriter) Resize(cols, rows int) error { return nil }

func TestLoginBlockWritesOnlyToNewTerminal(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()

	settings := d.app.store.Settings()
	settings.CommandBlocks = []CommandBlock{{ID: "login-greet", Name: "登录问候", Command: "echo login\n\n"}}
	if err := d.app.store.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	host := saveHost(t, d.app, HostInput{
		Name:         "login-block-host",
		Address:      "127.0.0.1",
		Port:         22,
		LoginBlockID: "login-greet",
	})
	d.reloadHosts()

	writer := &loginBlockWriter{writes: make(chan string, 2)}
	ts := &termState{}
	d.runLoginBlock(host.ID, ts, writer)
	select {
	case got := <-writer.writes:
		if got != "echo login\r" {
			t.Fatalf("login block wrote %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("login block did not write to the terminal")
	}
	select {
	case got := <-writer.writes:
		t.Fatalf("trailing blank line sent extra input: %q", got)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestLoginBlockRunsActionsOnNewTerminal(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()

	settings := d.app.store.Settings()
	settings.CommandBlocks = []CommandBlock{{ID: "login-actions", Name: "登录动作", Command: "echo login\n{{@enter}}"}}
	if err := d.app.store.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	host := saveHost(t, d.app, HostInput{
		Name:         "login-actions-host",
		Address:      "127.0.0.1",
		Port:         22,
		LoginBlockID: "login-actions",
	})
	d.reloadHosts()

	writer := &loginBlockWriter{writes: make(chan string, 4)}
	ts := &termState{}
	d.runLoginBlock(host.ID, ts, writer)
	var got []string
	for len(got) < 2 {
		select {
		case chunk := <-writer.writes:
			got = append(got, chunk)
		case <-time.After(2 * time.Second):
			t.Fatalf("login block wrote %q, want text then Enter", got)
		}
	}
	if got[0] != "echo login" || got[1] != "\r" {
		t.Fatalf("login block wrote %q, want text then Enter", got)
	}
}
