package menu

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/renggaherlangga/go-order-api/internal/apperror"
	"github.com/renggaherlangga/go-order-api/internal/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Register adds the menu routes. Reading the menu is public; changing it needs auth.
func (h *Handler) Register(r gin.IRouter, auth gin.HandlerFunc) {
	r.GET("/menus", h.list)
	r.GET("/menus/:id", h.get)
	r.POST("/menus", auth, h.create)
	r.PUT("/menus/:id", auth, h.update)
}

func (h *Handler) list(c *gin.Context) {
	page, limit, err := httpx.ParsePage(c)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	f := ListFilter{Category: c.Query("category"), Page: page, Limit: limit}
	if s := c.Query("available"); s != "" {
		b, err := strconv.ParseBool(s)
		if err != nil {
			httpx.Error(c, apperror.Invalid("invalid_query", "available must be true or false"))
			return
		}
		f.AvailableOnly = b
	}

	menus, total, err := h.svc.List(c.Request.Context(), f)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.List(c, menus, httpx.Meta{Page: page, Limit: limit, Total: total})
}

func (h *Handler) get(c *gin.Context) {
	id, err := httpx.ParseID(c, "id")
	if err != nil {
		httpx.Error(c, err)
		return
	}
	m, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.JSON(c, http.StatusOK, m)
}

func (h *Handler) create(c *gin.Context) {
	var in Input
	if err := httpx.DecodeJSON(c, &in); err != nil {
		httpx.Error(c, err)
		return
	}
	m, err := h.svc.Create(c.Request.Context(), in)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	c.Header("Location", fmt.Sprintf("/v1/menus/%d", m.ID))
	httpx.JSON(c, http.StatusCreated, m)
}

func (h *Handler) update(c *gin.Context) {
	id, err := httpx.ParseID(c, "id")
	if err != nil {
		httpx.Error(c, err)
		return
	}
	var in Input
	if err := httpx.DecodeJSON(c, &in); err != nil {
		httpx.Error(c, err)
		return
	}
	m, err := h.svc.Update(c.Request.Context(), id, in)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.JSON(c, http.StatusOK, m)
}
