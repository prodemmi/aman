package admin

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// RegisterAdminRoutes registers the server-rendered admin panel. The login
// screen is public and the management routes require a valid admin session.
func RegisterAdminRoutes(router *gin.Engine, handler *AdminHandler) {
	panel := router.Group("/admin", adminRequestProtection())
	panel.GET("/login", handler.LoginPage)
	panel.POST("/login", handler.Login)
	panel.POST("/logout", handler.Logout)

	group := panel.Group("", handler.RequireAdminAuth())
	{
		group.GET("", handler.Dashboard)
		group.GET("/", handler.Dashboard)
		group.GET("/dashboard", handler.Dashboard)

		group.GET("/apps", handler.AppsList)
		group.GET("/apps/new", handler.NewApp)
		group.POST("/apps", handler.CreateApp)
		group.GET("/apps/:id", handler.EditApp)
		group.POST("/apps/:id/update", handler.UpdateApp)
		group.POST("/apps/:id/delete", handler.DeleteApp)

		group.GET("/sessions", handler.SessionsList)
		group.POST("/sessions/:id/delete", handler.DeleteSession)

		group.GET("/guide", handler.Guide)
		group.GET("/developers", handler.Developers)
	}
}

// SwaggerAccess limits the API reference to admins with a custom-auth app.
func (h *AdminHandler) SwaggerAccess() []gin.HandlerFunc {
	return []gin.HandlerFunc{adminRequestProtection(), h.RequireAdminAuth(), func(c *gin.Context) {
		if enabled, err := h.hasCustomAuth(c); err != nil || !enabled {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		c.Next()
	}}
}
