package store

import (
	"time"

	"github.com/this2api/this2api/internal/model"
	"gorm.io/gorm"
)

func GetAllAccounts() ([]model.Account, error) {
	var accounts []model.Account
	err := DB.Order("id asc").Find(&accounts).Error
	return accounts, err
}

func GetActiveAccounts() ([]model.Account, error) {
	var accounts []model.Account
	err := DB.Where("status = ?", "active").Order("id asc").Find(&accounts).Error
	return accounts, err
}

func GetAccountByID(id uint) (*model.Account, error) {
	var account model.Account
	err := DB.First(&account, id).Error
	if err != nil {
		return nil, err
	}
	return &account, nil
}

func GetAccountByEmail(email string) (*model.Account, error) {
	var account model.Account
	err := DB.Where("email = ?", email).First(&account).Error
	if err != nil {
		return nil, err
	}
	return &account, nil
}

func CreateAccount(account *model.Account) error {
	return DB.Create(account).Error
}

func UpdateAccount(account *model.Account) error {
	return DB.Save(account).Error
}

func DeleteAccount(id uint) error {
	return DB.Delete(&model.Account{}, id).Error
}

func BatchCreateAccounts(accounts []model.Account) (int, error) {
	created := 0
	for i := range accounts {
		// Skip duplicates
		var existing model.Account
		if err := DB.Where("email = ?", accounts[i].Email).First(&existing).Error; err == nil {
			continue // already exists
		}
		if err := DB.Create(&accounts[i]).Error; err != nil {
			continue
		}
		created++
	}
	return created, nil
}

func UpdateAccountTokens(id uint, idToken, accessToken, refreshToken string) error {
	return DB.Model(&model.Account{}).Where("id = ?", id).Updates(map[string]interface{}{
		"id_token":      idToken,
		"access_token":  accessToken,
		"refresh_token": refreshToken,
	}).Error
}

func UpdateAccountStatus(id uint, status string, errMsg string) error {
	updates := map[string]interface{}{
		"status":        status,
		"error_message": errMsg,
	}
	// Clear cooldown when activating or manually disabling
	if status == "active" || status == "disabled" {
		updates["cooldown_until"] = nil
		updates["fail_count"] = 0
	}
	return DB.Model(&model.Account{}).Where("id = ?", id).Updates(updates).Error
}

func UpdateAccountStatusWithCooldown(id uint, status string, errMsg string, cooldownUntil time.Time) error {
	return DB.Model(&model.Account{}).Where("id = ?", id).Updates(map[string]interface{}{
		"status":         status,
		"error_message":  errMsg,
		"cooldown_until": cooldownUntil,
	}).Error
}

// RecoverExpiredCooldowns sets error/disabled accounts back to active if their cooldown has expired.
// Also recovers legacy error accounts that have no cooldown_until set (pre-migration).
func RecoverExpiredCooldowns() (int64, error) {
	result := DB.Model(&model.Account{}).
		Where("(status IN (?, ?) AND cooldown_until IS NOT NULL AND cooldown_until < ?) OR (status = ? AND cooldown_until IS NULL)",
			"error", "disabled", time.Now(), "error").
		Updates(map[string]interface{}{
			"status":         "active",
			"error_message":  "",
			"cooldown_until": nil,
			"fail_count":     0,
		})
	return result.RowsAffected, result.Error
}

func UpdateAccountQuota(id uint, plan string, used, remaining float64) error {
	return DB.Model(&model.Account{}).Where("id = ?", id).Updates(map[string]interface{}{
		"plan":             plan,
		"quota_used":       used,
		"quota_remaining":  remaining,
		"quota_updated_at": gorm.Expr("CURRENT_TIMESTAMP"),
	}).Error
}

// UpdateAccountQuotaUsage updates only quota_used and quota_remaining without touching plan.
func UpdateAccountQuotaUsage(id uint, used, remaining float64) error {
	return DB.Model(&model.Account{}).Where("id = ?", id).Updates(map[string]interface{}{
		"quota_used":       used,
		"quota_remaining":  remaining,
		"quota_updated_at": gorm.Expr("CURRENT_TIMESTAMP"),
	}).Error
}

func IncrementAccountStats(id uint, tokensUsed int) error {
	return DB.Model(&model.Account{}).Where("id = ?", id).Updates(map[string]interface{}{
		"total_requests":    gorm.Expr("total_requests + 1"),
		"total_tokens_used": gorm.Expr("total_tokens_used + ?", tokensUsed),
	}).Error
}

func GetAccountStats() (total, active, disabled, errCount, exhausted int64, err error) {
	if e := DB.Model(&model.Account{}).Count(&total).Error; e != nil {
		return 0, 0, 0, 0, 0, e
	}
	if e := DB.Model(&model.Account{}).Where("status = ?", "active").Count(&active).Error; e != nil {
		return 0, 0, 0, 0, 0, e
	}
	if e := DB.Model(&model.Account{}).Where("status = ?", "disabled").Count(&disabled).Error; e != nil {
		return 0, 0, 0, 0, 0, e
	}
	if e := DB.Model(&model.Account{}).Where("status = ?", "error").Count(&errCount).Error; e != nil {
		return 0, 0, 0, 0, 0, e
	}
	if e := DB.Model(&model.Account{}).Where("status = ? AND error_message LIKE ?", "disabled", "quota exhausted%").Count(&exhausted).Error; e != nil {
		return 0, 0, 0, 0, 0, e
	}
	return
}

type QuotaOverviewResult struct {
	AvgUsed      float64
	AvgRemaining float64
	TotalAccounts int64
}

func GetQuotaOverview() QuotaOverviewResult {
	var result QuotaOverviewResult
	DB.Model(&model.Account{}).
		Select("COALESCE(AVG(quota_used), 0) as avg_used, COALESCE(AVG(quota_remaining), 0) as avg_remaining, COUNT(*) as total_accounts").
		Scan(&result)
	return result
}
