package store

import (
	"time"

	"github.com/this2api/this2api/internal/model"
)

// startOfToday returns midnight in the local timezone for today.
func startOfToday() time.Time {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
}

func CreateRequestLog(log *model.RequestLog) error {
	return DB.Create(log).Error
}

func GetRequestLogs(page, pageSize int, model_ string, status string) ([]model.RequestLog, int64, error) {
	var logs []model.RequestLog
	var total int64

	query := DB.Model(&model.RequestLog{})
	if model_ != "" {
		query = query.Where("model = ?", model_)
	}
	if status != "" {
		query = query.Where("status = ?", status)
	}

	query.Count(&total)

	offset := (page - 1) * pageSize
	err := query.Order("id desc").Offset(offset).Limit(pageSize).Find(&logs).Error
	return logs, total, err
}

func GetTodayRequestCount() int64 {
	var count int64
	today := startOfToday()
	DB.Model(&model.RequestLog{}).Where("created_at >= ?", today).Count(&count)
	return count
}

func GetTodaySuccessRate() float64 {
	var total, success int64
	today := startOfToday()
	DB.Model(&model.RequestLog{}).Where("created_at >= ?", today).Count(&total)
	DB.Model(&model.RequestLog{}).Where("created_at >= ? AND status = ?", today, "success").Count(&success)
	if total == 0 {
		return 100.0
	}
	return float64(success) / float64(total) * 100
}

func CleanupOldLogs(days int) (int64, error) {
	cutoff := time.Now().AddDate(0, 0, -days)
	result := DB.Where("created_at < ?", cutoff).Delete(&model.RequestLog{})
	return result.RowsAffected, result.Error
}

func GetLogCount() int64 {
	var count int64
	DB.Model(&model.RequestLog{}).Count(&count)
	return count
}

func GetModelDistribution() map[string]int64 {
	type result struct {
		Model string
		Count int64
	}
	var results []result
	today := startOfToday()
	DB.Model(&model.RequestLog{}).
		Select("model, count(*) as count").
		Where("created_at >= ?", today).
		Group("model").
		Scan(&results)

	dist := make(map[string]int64)
	for _, r := range results {
		dist[r.Model] = r.Count
	}
	return dist
}

func GetTodayTotalTokens() int64 {
	var total int64
	today := startOfToday()
	DB.Model(&model.RequestLog{}).
		Where("created_at >= ?", today).
		Select("COALESCE(SUM(prompt_tokens + completion_tokens), 0)").
		Scan(&total)
	return total
}

func GetTodayAvgLatency() float64 {
	var avg float64
	today := startOfToday()
	DB.Model(&model.RequestLog{}).
		Where("created_at >= ? AND status = ?", today, "success").
		Select("COALESCE(AVG(latency_ms), 0)").
		Scan(&avg)
	return avg
}

func GetTodayStatusDistribution() map[string]int64 {
	type result struct {
		Status string
		Count  int64
	}
	var results []result
	today := startOfToday()
	DB.Model(&model.RequestLog{}).
		Select("status, count(*) as count").
		Where("created_at >= ?", today).
		Group("status").
		Scan(&results)

	dist := make(map[string]int64)
	for _, r := range results {
		dist[r.Status] = r.Count
	}
	return dist
}

type RecentUsedAccountRow struct {
	ID              uint
	Email           string
	Status          string
	Plan            string
	QuotaRemaining  float64
	TotalRequests   int64
	TotalTokensUsed int64
	LastUsed        string
	RecentRequests  int64
}

func GetRecentUsedAccounts(limit int) []RecentUsedAccountRow {
	var rows []RecentUsedAccountRow
	DB.Raw(`
		SELECT a.id, a.email, a.status, a.plan, a.quota_remaining, a.total_requests, a.total_tokens_used,
		       MAX(rl.created_at) as last_used, COUNT(rl.id) as recent_requests
		FROM request_logs rl
		JOIN accounts a ON a.id = rl.account_id
		WHERE rl.account_id IS NOT NULL
		GROUP BY rl.account_id
		ORDER BY last_used DESC
		LIMIT ?
	`, limit).Scan(&rows)
	return rows
}
