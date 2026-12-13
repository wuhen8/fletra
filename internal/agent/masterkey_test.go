package agent

import (
	"crypto/ed25519"
	"encoding/hex"
	"testing"
	"time"

	"github.com/wuhen8/fletra/internal/agentproto"
	"github.com/wuhen8/fletra/internal/store"
)

func TestAgentMasterKeyManualImport(t *testing.T) {
	hub := newAgentTestHub(t)

	seed := []byte("0123456789abcdef0123456789abcdef")
	priv := ed25519.NewKeyFromSeed(seed)
	wantPub := hex.EncodeToString(priv.Public().(ed25519.PublicKey))

	// 32-byte seed with whitespace and an 0x prefix.
	input := "0x" + hex.EncodeToString(seed[:16]) + " " + hex.EncodeToString(seed[16:])
	pub, err := hub.SetMasterKey(input)
	if err != nil {
		t.Fatal(err)
	}
	if pub != wantPub {
		t.Fatalf("imported seed public key = %q, want %q", pub, wantPub)
	}
	gotPub, err := hub.EnsureMasterKey()
	if err != nil {
		t.Fatal(err)
	}
	if gotPub != wantPub {
		t.Fatalf("stored key public = %q, want %q", gotPub, wantPub)
	}
	stored, err := hub.ensureMasterKey()
	if err != nil {
		t.Fatal(err)
	}
	req := agentproto.AgentCommandRequest{Cmd: "uname -a", Ts: time.Now().Unix(), Nonce: "test-nonce"}
	req.Sign = agentproto.SignCommand(stored, req)
	if !agentproto.VerifyCommand(priv.Public().(ed25519.PublicKey), req) {
		t.Fatal("a command signed with the imported key is not accepted by the old public key")
	}

	// A full 64-byte private key is accepted too.
	priv2 := ed25519.NewKeyFromSeed([]byte("fedcba9876543210fedcba9876543210"))
	if pub, err := hub.SetMasterKey(hex.EncodeToString(priv2)); err != nil {
		t.Fatal(err)
	} else if pub != hex.EncodeToString(priv2.Public().(ed25519.PublicKey)) {
		t.Fatalf("full private key public = %q", pub)
	}

	if _, err := hub.SetMasterKey("not-a-key"); err == nil {
		t.Fatal("invalid key was accepted")
	}
	broken := append([]byte(nil), priv...)
	broken[len(broken)-1] ^= 0xff
	if _, err := hub.SetMasterKey(hex.EncodeToString(broken)); err == nil {
		t.Fatal("private key with a mismatched public half was accepted")
	}
}

func TestCorruptStoredMasterKeyIsNotRotatedSilently(t *testing.T) {
	hub := newAgentTestHub(t)
	const broken = "not-a-valid-private-key"
	if err := hub.store.Vault().Set(store.MQTTMasterKeyKey(), broken); err != nil {
		t.Fatal(err)
	}
	if _, err := hub.EnsureMasterKey(); err == nil {
		t.Fatal("corrupt stored key was replaced instead of reported")
	}
	if got := hub.store.Vault().Get(store.MQTTMasterKeyKey()); got != broken {
		t.Fatalf("corrupt key was overwritten: %q", got)
	}
}
