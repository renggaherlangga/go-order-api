// Package server wires the HTTP routes and middleware together.
package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/renggaherlangga/go-order-api/internal/httpx"
	"github.com/renggaherlangga/go-order-api/internal/menu"
	"github.com/renggaherlangga/go-order-api/internal/order"
)

// Pinger is satisfied by *sql.DB.
type Pinger interface {
	PingContext(ctx context.Context) error
}

type Deps struct {
	Logger *slog.Logger
	DB     Pinger
	Menus  *menu.Service
	Orders *order.Service
	APIKey string
}

func NewRouter(d Deps) *gin.Engine {
	r := gin.New()
	r.HandleMethodNotAllowed = true
	// The service is not behind a trusted proxy, so ignore X-Forwarded-For.
	_ = r.SetTrustedProxies(nil)

	r.Use(httpx.RequestID(), httpx.Logger(d.Logger), httpx.Recovery(d.Logger))
	r.NoRoute(httpx.RouteNotFound)
	r.NoMethod(httpx.MethodNotAllowed)

	r.GET("/healthz", health(d.DB))

	v1 := r.Group("/v1")
	auth := httpx.APIKey(d.APIKey)
	menu.NewHandler(d.Menus).Register(v1, auth)
	order.NewHandler(d.Orders).Register(v1, auth)
	return r
}

// health reports whether the service can reach its database.
func health(db Pinger) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			_ = c.Error(err)
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	}
}
