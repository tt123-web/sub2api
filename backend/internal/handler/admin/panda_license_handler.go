package admin

import (
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type PandaLicenseHandler struct {
	service *service.PandaLicenseService
}

func NewPandaLicenseHandler(service *service.PandaLicenseService) *PandaLicenseHandler {
	return &PandaLicenseHandler{service: service}
}

func (h *PandaLicenseHandler) List(c *gin.Context) {
	page, pageSize := response.ParsePagination(c)
	search := strings.TrimSpace(c.Query("search"))
	if len(search) > 100 {
		search = search[:100]
	}
	items, result, err := h.service.List(c.Request.Context(), pagination.PaginationParams{
		Page:      page,
		PageSize:  pageSize,
		SortBy:    c.DefaultQuery("sort_by", "created_at"),
		SortOrder: c.DefaultQuery("sort_order", "desc"),
	}, service.PandaLicenseListFilter{
		Search:        search,
		Authorization: c.Query("authorization"),
		State:         c.Query("state"),
		Presence:      c.Query("presence"),
		ClientType:    c.Query("client_type"),
	})
	if response.ErrorFrom(c, err) {
		return
	}
	response.Paginated(c, items, result.Total, result.Page, result.PageSize)
}

func (h *PandaLicenseHandler) Approve(c *gin.Context) {
	h.setVerified(c, true)
}

func (h *PandaLicenseHandler) Unapprove(c *gin.Context) {
	h.setVerified(c, false)
}

func (h *PandaLicenseHandler) Delete(c *gin.Context) {
	if err := h.service.Delete(c.Request.Context(), c.Param("id"), pandaAdminActorID(c)); response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"deleted": true})
}

func (h *PandaLicenseHandler) Disable(c *gin.Context) {
	h.setDisabled(c, true)
}

func (h *PandaLicenseHandler) Enable(c *gin.Context) {
	h.setDisabled(c, false)
}

type pandaLicenseNoteRequest struct {
	Note string `json:"note"`
}

func (h *PandaLicenseHandler) SetNote(c *gin.Context) {
	var req pandaLicenseNoteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "备注无效")
		return
	}
	result, err := h.service.SetNote(c.Request.Context(), c.Param("id"), req.Note, pandaAdminActorID(c))
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}

func (h *PandaLicenseHandler) ResetUsage(c *gin.Context) {
	result, err := h.service.ResetUsage(c.Request.Context(), c.Param("id"), pandaAdminActorID(c))
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}

func (h *PandaLicenseHandler) Reissue(c *gin.Context) {
	result, err := h.service.Reissue(c.Request.Context(), c.Param("id"), pandaAdminActorID(c))
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}

func (h *PandaLicenseHandler) Audits(c *gin.Context) {
	page, pageSize := response.ParsePagination(c)
	items, result, err := h.service.ListAudits(c.Request.Context(), c.Param("id"), pagination.PaginationParams{
		Page: page, PageSize: pageSize,
	})
	if response.ErrorFrom(c, err) {
		return
	}
	response.Paginated(c, items, result.Total, result.Page, result.PageSize)
}

func (h *PandaLicenseHandler) setVerified(c *gin.Context, verified bool) {
	result, err := h.service.SetVerified(c.Request.Context(), c.Param("id"), verified, pandaAdminActorID(c))
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}

func (h *PandaLicenseHandler) setDisabled(c *gin.Context, disabled bool) {
	result, err := h.service.SetDisabled(c.Request.Context(), c.Param("id"), disabled, pandaAdminActorID(c))
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}

func pandaAdminActorID(c *gin.Context) int64 {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		return 0
	}
	return subject.UserID
}
