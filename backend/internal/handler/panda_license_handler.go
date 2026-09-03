package handler

import (
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type PandaLicenseHandler struct {
	service *service.PandaLicenseService
}

func NewPandaLicenseHandler(service *service.PandaLicenseService) *PandaLicenseHandler {
	return &PandaLicenseHandler{service: service}
}

type pandaLicenseApplyRequest struct {
	DeviceID   string `json:"device_id" binding:"required"`
	CurrentKey string `json:"current_key"`
	ClientType string `json:"client_type"`
}

type pandaLicenseActivateRequest struct {
	DeviceID   string `json:"device_id" binding:"required"`
	LicenseKey string `json:"license_key" binding:"required"`
	ClientType string `json:"client_type"`
}

type pandaLicenseStatusRequest struct {
	LicenseID string `json:"license_id" binding:"required"`
}

type pandaLicenseConsumeRequest struct {
	LicenseID  string  `json:"license_id" binding:"required"`
	KeyVersion int     `json:"key_version" binding:"required,min=1"`
	Seconds    float64 `json:"seconds" binding:"min=0"`
}

type pandaLicenseImportRecordRequest struct {
	LicenseID    string  `json:"license_id"`
	TenantID     string  `json:"tenant_id"`
	ClientType   string  `json:"client_type"`
	DeviceID     string  `json:"device_id"`
	KeyHash      string  `json:"key_hash"`
	KeyVersion   int     `json:"key_version"`
	Verified     bool    `json:"verified"`
	Disabled     bool    `json:"disabled"`
	UsageDate    string  `json:"usage_date"`
	UsedSeconds  float64 `json:"used_seconds"`
	CreatedAt    int64   `json:"created_at"`
	VerifiedAt   int64   `json:"verified_at"`
	KeyRotatedAt int64   `json:"key_rotated_at"`
	UpdatedAt    int64   `json:"updated_at"`
}

type pandaLicenseImportRequest struct {
	Source  string                            `json:"source"`
	Records []pandaLicenseImportRecordRequest `json:"records" binding:"required"`
}

func (h *PandaLicenseHandler) Apply(c *gin.Context) {
	var req pandaLicenseApplyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效")
		return
	}
	result, err := h.service.ApplyForClient(c.Request.Context(), req.DeviceID, req.CurrentKey, req.ClientType)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}

func (h *PandaLicenseHandler) Activate(c *gin.Context) {
	var req pandaLicenseActivateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效")
		return
	}
	result, err := h.service.ActivateForClient(c.Request.Context(), req.LicenseKey, req.DeviceID, req.ClientType)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}

func (h *PandaLicenseHandler) Status(c *gin.Context) {
	var req pandaLicenseStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效")
		return
	}
	result, err := h.service.Status(c.Request.Context(), req.LicenseID)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}

func (h *PandaLicenseHandler) Consume(c *gin.Context) {
	var req pandaLicenseConsumeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数无效")
		return
	}
	result, err := h.service.Consume(c.Request.Context(), req.LicenseID, req.KeyVersion, req.Seconds)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}

func (h *PandaLicenseHandler) List(c *gin.Context) {
	result, err := h.service.ListAll(c.Request.Context())
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}

func (h *PandaLicenseHandler) Import(c *gin.Context) {
	var req pandaLicenseImportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "导入数据无效")
		return
	}
	records := make([]service.PandaLicenseImportRecord, 0, len(req.Records))
	for i := range req.Records {
		record, err := pandaImportRecordFromRequest(req.Records[i])
		if err != nil {
			response.BadRequest(c, "导入数据无效")
			return
		}
		records = append(records, record)
	}
	result, err := h.service.Import(c.Request.Context(), records, strings.TrimSpace(req.Source))
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}

func pandaImportRecordFromRequest(req pandaLicenseImportRecordRequest) (service.PandaLicenseImportRecord, error) {
	usageDate, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(req.UsageDate), timezone.Location())
	if err != nil {
		return service.PandaLicenseImportRecord{}, err
	}
	createdAt := unixTimeOrZero(req.CreatedAt)
	keyRotatedAt := unixTimeOrZero(req.KeyRotatedAt)
	updatedAt := unixTimeOrZero(req.UpdatedAt)
	var verifiedAt *time.Time
	if req.VerifiedAt > 0 {
		value := time.Unix(req.VerifiedAt, 0)
		verifiedAt = &value
	}
	return service.PandaLicenseImportRecord{
		LicenseID:    req.LicenseID,
		TenantID:     req.TenantID,
		ClientType:   req.ClientType,
		DeviceID:     req.DeviceID,
		KeyHash:      req.KeyHash,
		KeyVersion:   req.KeyVersion,
		Verified:     req.Verified,
		Disabled:     req.Disabled,
		UsageDate:    usageDate,
		UsedSeconds:  req.UsedSeconds,
		CreatedAt:    createdAt,
		VerifiedAt:   verifiedAt,
		KeyRotatedAt: keyRotatedAt,
		UpdatedAt:    updatedAt,
	}, nil
}

func unixTimeOrZero(value int64) time.Time {
	if value <= 0 {
		return time.Time{}
	}
	return time.Unix(value, 0)
}
