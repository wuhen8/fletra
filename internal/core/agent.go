package core

import "github.com/wuhen8/fletra/internal/agent"

// Compatibility aliases for the agent package. UI code keeps its existing
// names while the MQTT hub and terminal adapters live in internal/agent.

type AgentHub = agent.AgentHub

type AgentShell = agent.AgentShell

type AgentCommandShell = agent.AgentCommandShell

const agentCommandPrompt = agent.CommandPrompt

func NewAgentHub(store *Store) *AgentHub { return agent.NewAgentHub(store) }

func normalizeBrokerURL(raw string) string { return agent.NormalizeBrokerURL(raw) }
