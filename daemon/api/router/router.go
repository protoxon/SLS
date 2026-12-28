package router

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/protoxon/sls/daemon/api/router/middleware"
	"github.com/protoxon/sls/daemon/config"
	"github.com/protoxon/sls/internal/httperror"
)

// maxJSONRequestBodySize caps the request body size for JSON API endpoints.
const maxJSONRequestBodySize int64 = 16 << 20

// limitJSONBody bounds request bodies on JSON endpoints.
func limitJSONBody(limit int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		}
		c.Next()
	}
}

// Configure configures the routing infrastructure.
func (r *Router) Configure() *gin.Engine {
	gin.SetMode("release")

	router := gin.New()
	router.HandleMethodNotAllowed = true
	router.Use(gin.Recovery())
	var proxies []string
	if cfg := config.Get(); cfg != nil {
		proxies = cfg.Api.TrustedProxies
	}
	if err := router.SetTrustedProxies(proxies); err != nil {
		panic(err)
	}

	router.Use(middleware.AttachRequestID(), middleware.CaptureErrors(), middleware.SetAccessControlHeaders())

	router.GET("/", postBanner)

	// The console socket is not behind the node bearer token. The caller sends
	// a short-lived JWT as the first auth frame, and a session slot is taken
	// only after that token is accepted.
	router.GET("/api/servers/:server/ws", middleware.ServerExists(r.ServerManager), getServerWebsocket)

	// All the routes beyond this mount will use an authorization middleware
	// and will not be accessible without the correct Authorization header provided.
	protected := router.Use(middleware.RequireAuthorization(r.VerifyToken), limitJSONBody(maxJSONRequestBodySize))

	protected.GET("/api/system", getSystemInformation)
	protected.POST("/api/sync", r.postSync)
	protected.POST("/api/volumes/retain", r.postVolumeRetain)
	protected.POST("/api/servers", r.postCreateServer)
	protected.DELETE("/api/servers/:server", middleware.ServerForDelete(r.ServerManager), r.deleteServer)

	// These are server specific routes, and require that the request be authorized, and
	// that the server exist on this daemon.
	server := router.Group("/api/servers/:server")
	server.Use(middleware.RequireAuthorization(r.VerifyToken), middleware.ServerExists(r.ServerManager), limitJSONBody(maxJSONRequestBodySize))
	{
		server.GET("/logs", getServerLogs)
		server.POST("/power", postServerPower)
		server.GET("/status", getServerStatus)
		server.GET("/stats", getServerStats)
		server.POST("/commands", postServerCommands)
		server.POST("/reset", postServerReset)
		server.GET("/install/logs", getServerInstallLogs)
		server.GET("/install", getServerInstallInfo)
		server.POST("/reinstall", postServerReinstall)
		server.POST("/snapshots", postServerSnapshot)
	}

	router.NoRoute(func(c *gin.Context) {
		httperror.JSON(c, http.StatusNotFound, "no matching route", "The requested resource does not exist.")
	})
	router.NoMethod(func(c *gin.Context) {
		httperror.JSON(c, http.StatusMethodNotAllowed, "method not allowed for route", "Method not allowed.")
	})

	return router
}
