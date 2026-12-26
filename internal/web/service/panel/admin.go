package panel

import (
	"errors"
	"strings"
	"github.com/google/uuid"
	"github.com/mdaltoon10/D-UI/v3/internal/database"
	"github.com/mdaltoon10/D-UI/v3/internal/database/model"
	"gorm.io/gorm"
)

type AdminService struct{}

func (s *AdminService) GetAllAdmins() ([]model.ResellerAdmin, error) {
	db := database.GetDB()
	var admins []model.ResellerAdmin
	// Sort by CreatedAt ASC so new admins appear at the bottom of the list.
	err := db.Order("created_at ASC").Find(&admins).Error
	
	if err == nil {
		for i := range admins {
			admin := &admins[i]
			if admin.Id == "" {
				admin.Id = uuid.NewString()
				db.Model(&model.ResellerAdmin{}).Where("username = ?", admin.Username).Update("id", admin.Id)
			}
			var clientsCount int64
			db.Model(&model.ClientRecord{}).Where("LOWER(TRIM(created_by)) = LOWER(TRIM(?))", admin.Username).Count(&clientsCount)
			admin.ClientsCount = int(clientsCount)
			
			type trafficRow struct {
				Email string
				Up    int64
				Down  int64
			}
			var trafficRows []trafficRow
			db.Table("client_traffics").
				Select("client_traffics.email, client_traffics.up, client_traffics.down").
				Joins("JOIN clients ON clients.email = client_traffics.email").
				Where("LOWER(TRIM(clients.created_by)) = LOWER(TRIM(?))", admin.Username).
				Scan(&trafficRows)

			if len(trafficRows) > 0 {
				var emails []string
				trafficMap := make(map[string]*trafficRow, len(trafficRows))
				for j := range trafficRows {
					email := strings.ToLower(trafficRows[j].Email)
					emails = append(emails, trafficRows[j].Email)
					trafficMap[email] = &trafficRows[j]
				}

				type globalRow struct {
					Email string
					Up    int64
					Down  int64
				}
				var globalRows []globalRow
				if err := db.Table("client_global_traffics").
					Select("email, up, down").
					Where("email IN ?", emails).
					Scan(&globalRows).Error; err == nil {
					for _, g := range globalRows {
						emailKey := strings.ToLower(g.Email)
						if r, exists := trafficMap[emailKey]; exists {
							if g.Up > r.Up {
								r.Up = g.Up
							}
							if g.Down > r.Down {
								r.Down = g.Down
							}
						}
					}
				}
			}

			admin.TrafficUsedBytes = admin.DeletedTrafficBytes
			for _, r := range trafficRows {
				admin.TrafficUsedBytes += r.Up + r.Down
			}
		}
	}
	
	return admins, err
}

func (s *AdminService) AddAdmin(admin *model.ResellerAdmin) error {
	db := database.GetDB()

	// Reserved paths
	reserved := map[string]bool{
		"panel": true, "assets": true, "api": true, "login": true, "logout": true,
		"portal": true, "csrf-token": true, "getTwoFactorEnable": true,
	}
	if strings.TrimSpace(admin.WebPath) == "" {
		admin.WebPath = "r-" + uuid.NewString()[:8]
	}
	if reserved[strings.ToLower(admin.WebPath)] {
		return errors.New("this web_path is reserved and cannot be used")
	}

	admin.Username = strings.TrimSpace(admin.Username)
	// Check against master admin username
	var masterUser model.User
	if err := db.Where("LOWER(TRIM(username)) = LOWER(TRIM(?))", admin.Username).First(&masterUser).Error; err == nil {
		return errors.New("username is already used by the master admin")
	}

	var count int64
	db.Model(&model.ResellerAdmin{}).Where("LOWER(TRIM(username)) = LOWER(TRIM(?)) OR LOWER(web_path) = LOWER(?) OR (remark != '' AND remark = ?)", admin.Username, admin.WebPath, admin.Remark).Count(&count)
	if count > 0 {
		return errors.New("admin with this username, web_path or remark already exists")
	}
	if admin.Id == "" {
		admin.Id = uuid.NewString()
	}
	return db.Create(admin).Error
}

func (s *AdminService) UpdateAdmin(admin *model.ResellerAdmin) error {
	db := database.GetDB()
	var existing model.ResellerAdmin
	if strings.TrimSpace(admin.Id) != "" {
		if err := db.Where("id = ?", strings.TrimSpace(admin.Id)).First(&existing).Error; err != nil {
			return err
		}
	} else {
		if err := db.Where("LOWER(username) = LOWER(?)", admin.Username).First(&existing).Error; err != nil {
			return err
		}
	}
	// Preserve existing internal web_path when omitted by the unified portal UI.
	if strings.TrimSpace(admin.WebPath) == "" {
		admin.WebPath = existing.WebPath
		if strings.TrimSpace(admin.WebPath) == "" {
			admin.WebPath = "r-" + uuid.NewString()[:8]
		}
	}
	// Check unique constraints except for self
	reserved := map[string]bool{
		"panel": true, "assets": true, "api": true, "login": true, "logout": true,
		"portal": true, "csrf-token": true, "getTwoFactorEnable": true,
	}
	if reserved[strings.ToLower(admin.WebPath)] {
		return errors.New("this web_path is reserved and cannot be used")
	}

	admin.Username = strings.TrimSpace(admin.Username)
	var masterUser model.User
	if err := db.Where("LOWER(TRIM(username)) = LOWER(TRIM(?))", admin.Username).First(&masterUser).Error; err == nil {
		return errors.New("username is already used by the master admin")
	}

	var count int64
	db.Model(&model.ResellerAdmin{}).Where("(LOWER(TRIM(username)) = LOWER(TRIM(?)) OR LOWER(web_path) = LOWER(?) OR (remark != '' AND remark = ?)) AND id != ?", admin.Username, admin.WebPath, admin.Remark, existing.Id).Count(&count)
	if count > 0 {
		return errors.New("admin with this username, web_path or remark already exists")
	}

	oldUsername := existing.Username
	existing.Username = admin.Username
	existing.Remark = admin.Remark
	if admin.Password != "" {
		existing.Password = admin.Password
		existing.RawPassword = admin.RawPassword
	}
	existing.VolumeGB = admin.VolumeGB
	existing.Days = admin.Days
	existing.WebPath = admin.WebPath
	existing.Inbounds = admin.Inbounds
	existing.Enable = admin.Enable
	existing.ExpiryTime = admin.ExpiryTime
	existing.ClientLimit = admin.ClientLimit

	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&existing).Error; err != nil {
			return err
		}
		if oldUsername != admin.Username {
			if err := tx.Model(&model.ClientRecord{}).Where("LOWER(TRIM(created_by)) = LOWER(TRIM(?))", oldUsername).Update("created_by", admin.Username).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *AdminService) DeleteAdmin(id string) error {
	db := database.GetDB()
	if strings.TrimSpace(id) == "" {
		return errors.New("id cannot be empty")
	}
	return db.Where("id = ? OR username = ?", id, id).Delete(&model.ResellerAdmin{}).Error
}

func (s *AdminService) GetAdminByWebPath(webPath string) (*model.ResellerAdmin, error) {
	db := database.GetDB()
	var admin model.ResellerAdmin
	err := db.Where("web_path = ?", webPath).First(&admin).Error
	if err != nil {
		return nil, err
	}
	return &admin, nil
}

func (s *AdminService) GetAdminByUsername(username string) (*model.ResellerAdmin, error) {
	db := database.GetDB()
	var admin model.ResellerAdmin
	err := db.Where("LOWER(username) = LOWER(?)", username).First(&admin).Error
	if err != nil {
		return nil, err
	}
	return &admin, nil
}
