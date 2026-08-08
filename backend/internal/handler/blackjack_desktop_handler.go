package handler

import (
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// BlackjackDesktopHandler exposes the device-bound desktop authorization flow.
// It intentionally has no static client secret: the long-lived credential is
// issued once, stored with Windows DPAPI, and verified against its server hash.
type BlackjackDesktopHandler struct {
	licenses *service.PandaLicenseService
	reports  *service.GameRunReportService
}

func NewBlackjackDesktopHandler(
	licenses *service.PandaLicenseService,
	reports *service.GameRunReportService,
) *BlackjackDesktopHandler {
	return &BlackjackDesktopHandler{licenses: licenses, reports: reports}
}

type blackjackDesktopRegisterRequest struct {
	DeviceID string `json:"device_id" binding:"required"`
}

type blackjackDesktopActivateRequest struct {
	DeviceID   string `json:"device_id" binding:"required"`
	LicenseKey string `json:"license_key" binding:"required"`
}

type blackjackDesktopReportRequest struct {
	DeviceID   string                     `json:"device_id" binding:"required"`
	LicenseKey string                     `json:"license_key" binding:"required"`
	Report     service.GameRunReportInput `json:"report" binding:"required"`
}

func (h *BlackjackDesktopHandler) Register(c *gin.Context) {
	var req blackjackDesktopRegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "设备登记参数无效")
		return
	}

	issue, err := h.licenses.ApplyForClient(c.Request.Context(), strings.TrimSpace(req.DeviceID), "", service.PandaClientTypeBlackjack)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{
		"license_id":  issue.Status.LicenseID,
		"license_key": issue.LicenseKey,
		"verified":    issue.Status.Verified,
		"disabled":    issue.Status.Disabled,
	})
}

func (h *BlackjackDesktopHandler) Activate(c *gin.Context) {
	var req blackjackDesktopActivateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "设备授权参数无效")
		return
	}
	status, err := h.licenses.Activate(c.Request.Context(), strings.TrimSpace(req.LicenseKey), strings.TrimSpace(req.DeviceID))
	if response.ErrorFrom(c, err) {
		return
	}
	if !status.Verified {
		response.Forbidden(c, "设备已登记，等待管理员授权")
		return
	}
	response.Success(c, status)
}

func (h *BlackjackDesktopHandler) Report(c *gin.Context) {
	var req blackjackDesktopReportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "运行记录参数无效")
		return
	}
	status, err := h.licenses.Activate(c.Request.Context(), strings.TrimSpace(req.LicenseKey), strings.TrimSpace(req.DeviceID))
	if response.ErrorFrom(c, err) {
		return
	}
	if !status.Verified {
		response.Forbidden(c, "设备未获授权")
		return
	}
	accepted, err := h.reports.Record(c.Request.Context(), req.Report)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"accepted": accepted})
}
