package service

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/mdaltoon10/D-UI/v3/internal/database"
	"github.com/mdaltoon10/D-UI/v3/internal/database/model"
	"github.com/mdaltoon10/D-UI/v3/internal/logger"
	"github.com/mdaltoon10/D-UI/v3/internal/xray"

	"gorm.io/gorm"
)

func (s *InboundService) DisableInvalidResellers(tx *gorm.DB) (bool, int64, error) {
	now := time.Now().Unix() * 1000
	var admins []model.ResellerAdmin
	if err := tx.Where("enable = ?", true).Find(&admins).Error; err != nil {
		return false, 0, err
	}
	var disabledCount int64
	needRestart := false
	for _, admin := range admins {
		trafficUsed := admin.DeletedTrafficBytes
		type trafficRow struct {
			Up   int64
			Down int64
		}
		var trafficRows []trafficRow
		tx.Table("client_traffics").
			Select("client_traffics.up, client_traffics.down").
			Joins("JOIN clients ON clients.email = client_traffics.email").
			Where("LOWER(clients.created_by) = LOWER(?)", admin.Username).
			Scan(&trafficRows)
		for _, r := range trafficRows {
			trafficUsed += r.Up + r.Down
		}
		limitBytes := admin.VolumeGB * 1024 * 1024 * 1024
		isExpired := admin.ExpiryTime > 0 && admin.ExpiryTime <= now
		isDepleted := admin.VolumeGB > 0 && trafficUsed >= limitBytes
		if isExpired || isDepleted {
			if err := tx.Model(&model.ResellerAdmin{}).Where("id = ?", admin.Id).Update("enable", false).Error; err != nil {
				logger.Warning("Failed to disable reseller:", admin.Username, err)
				continue
			}
			disabledCount++
			nr, _, err := s.DisableClientsByCreator(tx, admin.Username)
			if err != nil {
				logger.Warning("Failed to disable clients for reseller:", admin.Username, err)
			}
			if nr {
				needRestart = true
			}
		}
	}
	return needRestart, disabledCount, nil
}

func (s *InboundService) DisableClientsByCreator(tx *gorm.DB, username string) (bool, int64, error) {
	if tx == nil {
		tx = database.GetDB()
	}
	var records []model.ClientRecord
	if err := tx.Where("LOWER(created_by) = LOWER(?) AND enable = ?", username, true).Find(&records).Error; err != nil {
		return false, 0, err
	}
	if len(records) == 0 {
		return false, 0, nil
	}
	emails := make([]string, 0, len(records))
	for i := range records {
		emails = append(emails, records[i].Email)
	}
	return s.DisableClientsByEmails(tx, emails)
}

func (s *InboundService) DisableClientsByEmails(tx *gorm.DB, emails []string) (bool, int64, error) {
	if len(emails) == 0 {
		return false, 0, nil
	}
	if tx == nil {
		tx = database.GetDB()
	}
	type target struct {
		InboundID int  `gorm:"column:inbound_id"`
		NodeID    *int `gorm:"column:node_id"`
		Tag       string
		Email     string
	}
	var targets []target
	if err := tx.Raw(`
		SELECT inbounds.id AS inbound_id, inbounds.node_id AS node_id,
		       inbounds.tag AS tag, clients.email AS email
		FROM clients
		JOIN client_inbounds ON client_inbounds.client_id = clients.id
		JOIN inbounds ON inbounds.id = client_inbounds.inbound_id
		WHERE clients.email IN ?
	`, emails).Scan(&targets).Error; err != nil {
		return false, 0, err
	}
	if err := tx.Model(&model.ClientRecord{}).Where("email IN ?", emails).Update("enable", false).Error; err != nil {
		return false, 0, err
	}
	if err := tx.Model(&xray.ClientTraffic{}).Where("email IN ?", emails).Update("enable", false).Error; err != nil {
		return false, 0, err
	}
	byInbound := make(map[int]map[string]struct{})
	nodeByInbound := make(map[int]*int)
	for _, t := range targets {
		if _, ok := byInbound[t.InboundID]; !ok {
			byInbound[t.InboundID] = make(map[string]struct{})
			nodeByInbound[t.InboundID] = t.NodeID
		}
		byInbound[t.InboundID][t.Email] = struct{}{}
	}
	needRestart := false
	for inboundID, emailSet := range byInbound {
		if _, _, err := s.markClientsDisabledInSettings(tx, inboundID, emailSet); err != nil {
			logger.Warning("DisableClientsByEmails: mark disabled failed for inbound", inboundID, err)
			continue
		}
		if nid := nodeByInbound[inboundID]; nid != nil {
			_ = (&NodeService{}).MarkNodeDirtyTx(tx, *nid)
		} else {
			needRestart = true
		}
	}
	return needRestart, int64(len(emails)), nil
}

func (s *InboundService) EnableClientsByCreator(tx *gorm.DB, username string) (bool, int64, error) {
	if tx == nil {
		tx = database.GetDB()
	}
	var records []model.ClientRecord
	if err := tx.Where("LOWER(created_by) = LOWER(?) AND enable = ?", username, false).Find(&records).Error; err != nil {
		return false, 0, err
	}
	if len(records) == 0 {
		return false, 0, nil
	}
	emails := make([]string, 0, len(records))
	for i := range records {
		emails = append(emails, records[i].Email)
	}
	return s.EnableClientsByEmails(tx, emails)
}

func (s *InboundService) EnableClientsByEmails(tx *gorm.DB, emails []string) (bool, int64, error) {
	if len(emails) == 0 {
		return false, 0, nil
	}
	if tx == nil {
		tx = database.GetDB()
	}
	now := time.Now().Unix() * 1000
	var validEmails []string
	for _, email := range emails {
		var ct xray.ClientTraffic
		if err := tx.Where("email = ?", email).First(&ct).Error; err == nil {
			if ct.ExpiryTime > 0 && ct.ExpiryTime <= now {
				continue
			}
			if ct.Total > 0 && ct.Up+ct.Down >= ct.Total {
				continue
			}
		}
		validEmails = append(validEmails, email)
	}
	if len(validEmails) == 0 {
		return false, 0, nil
	}
	if err := tx.Model(&model.ClientRecord{}).Where("email IN ?", validEmails).Update("enable", true).Error; err != nil {
		return false, 0, err
	}
	if err := tx.Model(&xray.ClientTraffic{}).Where("email IN ?", validEmails).Update("enable", true).Error; err != nil {
		return false, 0, err
	}
	type target struct {
		InboundID int  `gorm:"column:inbound_id"`
		NodeID    *int `gorm:"column:node_id"`
		Email     string
	}
	var targets []target
	if err := tx.Raw(`
		SELECT inbounds.id AS inbound_id, inbounds.node_id AS node_id, clients.email AS email
		FROM clients
		JOIN client_inbounds ON client_inbounds.client_id = clients.id
		JOIN inbounds ON inbounds.id = client_inbounds.inbound_id
		WHERE clients.email IN ?
	`, validEmails).Scan(&targets).Error; err != nil {
		return false, 0, err
	}
	byInbound := make(map[int]map[string]struct{})
	nodeByInbound := make(map[int]*int)
	for _, t := range targets {
		if _, ok := byInbound[t.InboundID]; !ok {
			byInbound[t.InboundID] = make(map[string]struct{})
			nodeByInbound[t.InboundID] = t.NodeID
		}
		byInbound[t.InboundID][t.Email] = struct{}{}
	}
	needRestart := false
	for inboundID, emailSet := range byInbound {
		if _, _, err := s.markClientsEnabledInSettings(tx, inboundID, emailSet); err != nil {
			if !strings.Contains(err.Error(), "not found") {
				logger.Warning("EnableClientsByEmails: mark enabled failed for inbound", inboundID, err)
			}
			continue
		}
		if nid := nodeByInbound[inboundID]; nid != nil {
			_ = (&NodeService{}).MarkNodeDirtyTx(tx, *nid)
		} else {
			needRestart = true
		}
	}
	return needRestart, int64(len(validEmails)), nil
}

func (s *InboundService) markClientsEnabledInSettings(tx *gorm.DB, inboundID int, emails map[string]struct{}) (oldIb, newIb *model.Inbound, err error) {
	var ib model.Inbound
	if err := tx.Model(&model.Inbound{}).Where("id = ?", inboundID).First(&ib).Error; err != nil {
		return nil, nil, err
	}
	snapshot := ib

	settings := map[string]any{}
	if err := json.Unmarshal([]byte(ib.Settings), &settings); err != nil {
		return nil, nil, err
	}
	clients, _ := settings["clients"].([]any)
	now := time.Now().Unix() * 1000
	mutated := false
	for i := range clients {
		entry, ok := clients[i].(map[string]any)
		if !ok {
			continue
		}
		email, _ := entry["email"].(string)
		if _, hit := emails[email]; !hit {
			continue
		}
		if cur, _ := entry["enable"].(bool); cur {
			continue
		}
		entry["enable"] = true
		entry["updated_at"] = now
		clients[i] = entry
		mutated = true
	}
	if !mutated {
		return &snapshot, &ib, nil
	}
	settings["clients"] = clients
	bs, marshalErr := json.MarshalIndent(settings, "", "  ")
	if marshalErr != nil {
		return nil, nil, marshalErr
	}
	ib.Settings = string(bs)
	if err := tx.Model(&model.Inbound{}).Where("id = ?", inboundID).
		Update("settings", ib.Settings).Error; err != nil {
		return nil, nil, err
	}
	return &snapshot, &ib, nil
}
