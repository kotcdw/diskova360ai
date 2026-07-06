// Package permission provides tool-level access control with
// allow, deny, and ask modes per agent and tool type.
package permission

import (
	"github.com/diskovaai/diskovaai/pkg/types"
)

type Checker struct {
	agents map[types.AgentType]types.PermissionConfig
}

func NewChecker(agents []types.AgentConfig) *Checker {
	c := &Checker{
		agents: make(map[types.AgentType]types.PermissionConfig),
	}
	for _, a := range agents {
		c.agents[a.ID] = a.Permissions
	}
	return c
}

func (c *Checker) CanExecute(sessionID, agentID, toolName string) bool {
	at := types.AgentType(agentID)
	perm, ok := c.agents[at]
	if !ok {
		return false
	}
	switch toolName {
	case "bash":
		return perm.AllowBash
	case "write", "edit":
		return perm.AllowWrite || perm.AllowEdit
	case "delete":
		return perm.AllowDelete
	default:
		return true
	}
}

func (c *Checker) RequiresConfirm(agentID, toolName string) bool {
	at := types.AgentType(agentID)
	perm, ok := c.agents[at]
	if !ok {
		return true
	}
	switch toolName {
	case "bash":
		return perm.ConfirmBash
	case "write", "edit":
		return perm.ConfirmWrite
	default:
		return false
	}
}

func (c *Checker) GetPermissions(agentID string) *types.PermissionConfig {
	at := types.AgentType(agentID)
	perm, ok := c.agents[at]
	if !ok {
		return nil
	}
	return &perm
}
