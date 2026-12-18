package order

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/renggaherlangga/go-order-api/internal/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Register adds the order routes. All of them need auth, because orders hold
// customer names.
func (h *Handler) Register(r gin.IRouter, auth gin.HandlerFunc) {
	g := r.Group("/orders", auth)
	g.POST("", h.create)
	g.GET("/:id", h.get)
	g.PATCH("/:id/status", h.updateStatus)
}

func (h *Handler) create(c *gin.Context) {
	var in CreateInput
	if err := httpx.DecodeJSON(c, &in); err != nil {
		httpx.Error(c, err)
		return
	}
	o, err := h.svc.Create(c.Request.Context(), in)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	c.Header("Location", fmt.Sprintf("/v1/orders/%d", o.ID))
	httpx.JSON(c, http.StatusCreated, o)
}

func (h *Handler) get(c *gin.Context) {
	id, err := httpx.ParseID(c, "id")
	if err != nil {
		httpx.Error(c, err)
		return
	}
	o, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.JSON(c, http.StatusOK, o)
}

func (h *Handler) updateStatus(c *gin.Context) {
	id, err := httpx.ParseID(c, "id")
	if err != nil {
		httpx.Error(c, err)
		return
	}
	var body struct {
		Status Status `json:"status"`
	}
	if err := httpx.DecodeJSON(c, &body); err != nil {
		httpx.Error(c, err)
		return
	}
	o, err := h.svc.UpdateStatus(c.Request.Context(), id, body.Status)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.JSON(c, http.StatusOK, o)
}
