package ui

import (
	"crypto/ed25519"
	"encoding/hex"

	"github.com/wuhen8/fletra/internal/agentproto"
)

func verifyAgentCommand(pub ed25519.PublicKey, req agentproto.AgentCommandRequest) bool {
	sig, err := hex.DecodeString(req.Sign)
	if err != nil {
		return false
	}
	return ed25519.Verify(pub, []byte(agentproto.SigningData(req.Cmd, req.Ts, req.Nonce)), sig)
}
