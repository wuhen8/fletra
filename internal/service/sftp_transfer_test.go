package service

import "testing"

func TestTransferPartNaming(t *testing.T) {
	if got := remoteTransferPart("upload/large.bin", 7, 2); got != "upload/.large.bin.fletra-part-7-2" {
		t.Fatalf("remote part = %q", got)
	}
	if got := remoteTransferPart("large.bin", 7, 2); got != ".large.bin.fletra-part-7-2" {
		t.Fatalf("root remote part = %q", got)
	}
	if got := localTransferPart("/tmp/large.bin", 9, 3); got != "/tmp/large.bin.fletra-part-9-3" {
		t.Fatalf("local part = %q", got)
	}
}
