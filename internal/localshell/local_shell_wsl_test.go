package localshell

import "testing"

func TestParseWSLLists(t *testing.T) {
	quiet := "\ufeffUbuntu\r\nDebian\r\nUbuntu\r\n"
	names := parseWSLQuietList(quiet)
	if len(names) != 2 || names[0] != "Ubuntu" || names[1] != "Debian" {
		t.Fatalf("quiet names = %#v", names)
	}
	verbose := "  NAME      STATE           VERSION\n* Ubuntu    Running         2\n  Debian    Stopped         2\n"
	if got := parseWSLDefaultDistro(verbose); got != "Ubuntu" {
		t.Fatalf("default distro = %q", got)
	}
	if got := parseWSLDefaultDistro("  NAME STATE VERSION\n  Debian Stopped 2\n"); got != "" {
		t.Fatalf("default distro without star = %q", got)
	}
}
