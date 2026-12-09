package httpadapter

import (
	"io/fs"
	"net/http"
	"strings"
	"time"

	"aman/docs"
	"aman/internal/adapters/inbound/http/handlers"
	"aman/internal/adapters/inbound/http/middleware"
	"aman/internal/adapters/inbound/http/pages"

	"github.com/gin-gonic/gin"
	swaggerfiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

// RegisterRoutes wires the primary HTTP adapters onto the gin engine.
func RegisterRoutes(
	engine *gin.Engine,
	authHandler *handlers.AuthHandler,
	authPageHandler *handlers.AuthPageHandler,
	sessionHandler *handlers.SessionHandler,
	appMiddleware middleware.AppMiddleware,
	jwtMiddleware middleware.JWTMiddleware,
) {
	engine.Use(middleware.Sentry(), middleware.Metrics())

	engine.GET("/ping", func(c *gin.Context) {
		c.JSON(http.StatusOK, "ok")
	})

	engine.GET("/version", func(c *gin.Context) {
		c.JSON(http.StatusOK, "0.8.0")
	})

	// Static CSS files for branded auth pages and admin panel. They are
	// embedded in the binary so the admin panel is styled regardless of the
	// process working directory.
	css, err := fs.Sub(pages.CSS, "css")
	if err == nil {
		engine.StaticFS("/static/css", http.FS(css))
	}
	fonts, err := fs.Sub(pages.Fonts, "fonts")
	if err == nil {
		engine.StaticFS("/static/fonts", http.FS(fonts))
	}

	// Unknown routes redirect to nginx's 404 page, except the /auth namespace,
	// which returns an actual 404 (including when custom auth is enabled).
	engine.NoRoute(func(c *gin.Context) {
		if c.Request.URL.Path == handlers.NotFoundPath || isAuthRoutePath(c.Request.URL.Path) {
			c.Status(http.StatusNotFound)
			return
		}
		c.Redirect(http.StatusFound, handlers.NotFoundPath)
	})
	engine.NoMethod(func(c *gin.Context) {
		if c.Request.URL.Path == handlers.NotFoundPath || isAuthRoutePath(c.Request.URL.Path) {
			c.Status(http.StatusNotFound)
			return
		}
		c.Redirect(http.StatusFound, handlers.NotFoundPath)
	})

	// Rate limits blunt OTP and credential brute-force attempts. They are
	// in-memory per instance; a multi-instance deployment should back the
	// limiter with Redis. Admin login has its own limiter in the admin package.
	sendLimiter := middleware.NewRateLimiter(10, 10*time.Minute)
	verifyLimiter := middleware.NewRateLimiter(20, 10*time.Minute)
	ticketLimiter := middleware.NewRateLimiter(30, time.Minute)
	readLimiter := middleware.NewRateLimiter(120, time.Minute)

	// Browser auth flow (CAS branded pages). This is what apps redirect to.
	authPages := engine.Group("/auth")
	managedAuth := authPageHandler.RequireManagedAuth()
	{
		authPages.GET("/login", readLimiter.Middleware(), managedAuth, authPageHandler.Login)
		authPages.GET("/verify-otp", readLimiter.Middleware(), managedAuth, authPageHandler.VerifyOTPPage)
		authPages.POST("/send-otp", sendLimiter.Middleware(), managedAuth, authPageHandler.SendOTP)
		authPages.POST("/verify-otp", verifyLimiter.Middleware(), managedAuth, authPageHandler.VerifyOTP)
		authPages.GET("/check", readLimiter.Middleware(), managedAuth, authPageHandler.Check)
		authPages.GET("/logout", readLimiter.Middleware(), managedAuth, authPageHandler.Logout)
		authPages.POST("/logout", readLimiter.Middleware(), managedAuth, authPageHandler.Logout)
	}

	v1 := engine.Group("/v1")

	auth := v1.Group("/auth")
	resolveApp := gin.HandlerFunc(appMiddleware)
	{
		auth.POST("/send-otp", sendLimiter.Middleware(), resolveApp, authHandler.SendOTP)
		auth.POST("/verify-otp", verifyLimiter.Middleware(), resolveApp, authHandler.VerifyOTP)
		auth.POST("/verify-ott", ticketLimiter.Middleware(), resolveApp, authHandler.VerifyOTT)
		auth.GET("/check", readLimiter.Middleware(), resolveApp, authHandler.Check)
		auth.GET("/check-login", readLimiter.Middleware(), resolveApp, authHandler.CheckLogin)
		auth.GET("/me", readLimiter.Middleware(), resolveApp, gin.HandlerFunc(jwtMiddleware), authHandler.Me)
		auth.POST("/logout", readLimiter.Middleware(), resolveApp, authHandler.Logout)
		auth.DELETE("/logout", readLimiter.Middleware(), resolveApp, authHandler.Logout)
	}

	// A user can list and terminate their own sessions. CAS does not manage
	// users: ownership is proven by the app + identifier of the session token.
	user := v1.Group("/user").Use(readLimiter.Middleware(), resolveApp, gin.HandlerFunc(jwtMiddleware))
	{
		user.GET("/sessions", sessionHandler.Index)
		user.DELETE("/sessions", sessionHandler.DeleteBatch)
		user.DELETE("/sessions/:id", sessionHandler.Delete)
	}
}

func isAuthRoutePath(path string) bool {
	return path == "/auth" || strings.HasPrefix(path, "/auth/")
}

// RegisterSwaggerRoutes exposes the generated OpenAPI docs behind admin access.
func RegisterSwaggerRoutes(engine *gin.Engine, access []gin.HandlerFunc) {
	docs.SwaggerInfo.BasePath = "/"
	engine.GET("/swagger/*any", append(access, ginSwagger.WrapHandler(swaggerfiles.Handler))...)
}
