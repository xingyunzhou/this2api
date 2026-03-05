package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/this2api/this2api/internal/schema"
	"github.com/this2api/this2api/internal/store"
)

func GetDashboard(c *gin.Context) {
	total, active, disabled, errCount, exhausted, err := store.GetAccountStats()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load account stats"})
		return
	}
	todayRequests := store.GetTodayRequestCount()
	successRate := store.GetTodaySuccessRate()
	modelDist := store.GetModelDistribution()
	todayTokens := store.GetTodayTotalTokens()
	avgLatency := store.GetTodayAvgLatency()
	statusDist := store.GetTodayStatusDistribution()
	quotaOverview := store.GetQuotaOverview()
	recentRows := store.GetRecentUsedAccounts(20)

	recentAccounts := make([]schema.RecentAccountData, len(recentRows))
	for i, r := range recentRows {
		recentAccounts[i] = schema.RecentAccountData{
			ID:              r.ID,
			Email:           r.Email,
			Status:          r.Status,
			Plan:            r.Plan,
			QuotaRemaining:  r.QuotaRemaining,
			TotalRequests:   r.TotalRequests,
			TotalTokensUsed: r.TotalTokensUsed,
			LastUsed:        r.LastUsed,
			RecentRequests:  r.RecentRequests,
		}
	}

	c.JSON(http.StatusOK, schema.DashboardResponse{
		TotalAccounts:      total,
		ActiveAccounts:     active,
		DisabledAccounts:   disabled,
		ErrorAccounts:      errCount,
		ExhaustedAccounts:  exhausted,
		TodayRequests:      todayRequests,
		SuccessRate:        successRate,
		ModelDistribution:  modelDist,
		TodayTotalTokens:   todayTokens,
		TodayAvgLatency:    avgLatency,
		StatusDistribution: statusDist,
		QuotaOverview: schema.QuotaOverviewData{
			AvgUsed:       quotaOverview.AvgUsed,
			AvgRemaining:  quotaOverview.AvgRemaining,
			TotalAccounts: quotaOverview.TotalAccounts,
		},
		RecentAccounts: recentAccounts,
	})
}
