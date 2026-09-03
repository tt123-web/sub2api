package handler

import (
	"net/url"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// AppCallLogHandler records and proxies legacy mqpk app business endpoints.
type AppCallLogHandler struct {
	service *service.AppCallLogService
}

func NewAppCallLogHandler(service *service.AppCallLogService) *AppCallLogHandler {
	return &AppCallLogHandler{service: service}
}

func (h *AppCallLogHandler) Inject(c *gin.Context) {
	h.handle(c, service.AppCallActionInject, true, true)
}

func (h *AppCallLogHandler) InjectOff(c *gin.Context) {
	h.handle(c, service.AppCallActionInjectOff, false, false)
}

func (h *AppCallLogHandler) Peek(c *gin.Context) {
	h.handle(c, service.AppCallActionPeek, false, true)
}

func (h *AppCallLogHandler) handle(
	c *gin.Context,
	action string,
	withUser, withRoom bool,
) {
	userID := ""
	room := ""
	if withUser {
		value, err := service.ValidateAppCallUserID(c.Query("user"))
		if err != nil {
			response.BadRequest(c, "user is required")
			return
		}
		userID = value
	}
	if withRoom {
		value, err := service.ValidateAppCallRoom(c.Query("room"))
		if err != nil {
			response.BadRequest(c, "room is required")
			return
		}
		room = value
	}

	query := url.Values{}
	if withUser {
		query.Set("user", userID)
	}
	if withRoom {
		query.Set("room", room)
	}

	status, body, err := h.service.RecordAndForward(c.Request.Context(), action, userID, room, query)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	c.Data(status, "application/json; charset=utf-8", body)
}
