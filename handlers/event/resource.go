package event

import (
	"context"
	"encoding/json"

	log "github.com/sirupsen/logrus"
	vaultModels "github.com/webtor-io/web-ui/models/vault"
)

type resourceVaultedMsg struct {
	ResourceID string `json:"resource_id"`
}

func (h *Handler) resourceVaulted(msg []byte) error {
	var m resourceVaultedMsg
	if err := json.Unmarshal(msg, &m); err != nil {
		return err
	}
	if m.ResourceID == "" {
		return nil
	}

	ctx := context.Background()
	db := h.pg.Get()
	if err := vaultModels.UpdateResourceVaulted(ctx, db, m.ResourceID); err != nil {
		return err
	}
	log.WithField("resource_id", m.ResourceID).Info("resource vaulted successfully")
	return nil
}
