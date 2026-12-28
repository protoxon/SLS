package router

import (
	"context"
	"net/http"

	"github.com/apex/log"
	"github.com/gin-gonic/gin"
	"github.com/protoxon/sls/controller/api/router/middleware"
	"github.com/protoxon/sls/controller/auth/scope"
	"github.com/protoxon/sls/controller/config"
	ociregistry "github.com/protoxon/sls/controller/registry"
	"github.com/protoxon/sls/internal/httperror"
)

// maxJSONRequestBodySize caps the request body size for JSON API endpoints.
const maxJSONRequestBodySize int64 = 16 << 20

// limitJSONBody bounds request bodies on API endpoints. Registry uploads on
// /v2 are left unbounded.
func limitJSONBody(limit int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil && !middleware.IsRegistryPath(c.Request.URL.Path) {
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
	router.Use(middleware.RateLimiter(), middleware.Timeout(), limitJSONBody(maxJSONRequestBodySize))

	reg := r.embeddedRegistry()
	v2 := []gin.HandlerFunc{
		middleware.AuthenticateRegistry(r.KeyService),
		middleware.RequireRegistryAccess(),
		gin.WrapH(reg),
	}
	router.Any("/v2", v2...)
	router.Any("/v2/*path", v2...)

	api := router.Group("/api")
	api.Use(middleware.Authenticate(r.KeyService))
	{
		api.GET("/auth", r.getAuth)

		tokens := api.Group("/tokens")
		{
			tokens.GET("", middleware.RequireScope(scope.TokensRead), r.listTokens)
			tokens.POST("", middleware.RequireScope(scope.TokensWrite), r.createToken)
			tokens.GET("/:id", middleware.RequireScope(scope.TokensRead), r.getToken)
			tokens.POST("/:id/revoke", middleware.RequireScope(scope.TokensWrite), r.revokeToken)
			tokens.DELETE("/:id", middleware.RequireScope(scope.TokensWrite), r.deleteToken)
		}

		api.GET("/registry", middleware.RequireScope(scope.RegistryRead), getDefaultRegistry)
		api.GET("/system", middleware.RequireScope(scope.AppAdmin), getSystemInformation)
		api.GET("/servers", middleware.RequireScope(scope.ServersRead), r.getAllServers)
		api.POST("/servers", middleware.RequireScope(scope.ServersWrite), r.postCreateServer)
		api.GET("/snapshots", middleware.RequireScope(scope.ServersRead), r.listSnapshots)
		api.GET("/snapshots/:snapshot", middleware.RequireScope(scope.ServersRead), r.getSnapshot)
		api.DELETE("/snapshots/:snapshot", middleware.RequireScope(scope.ServersWrite), r.deleteSnapshot)
		api.GET("/blueprints", middleware.RequireScope(scope.BlueprintsRead), r.getAllBlueprints)
		api.POST("/blueprints/reload", middleware.RequireScope(scope.BlueprintsWrite), r.postReloadBlueprints)
		api.GET("/mixins", middleware.RequireScope(scope.BlueprintsRead), r.getAllMixins)
		api.GET("/defaults", middleware.RequireScope(scope.BlueprintsRead), r.getAllDefaults)
		api.GET("/software", middleware.RequireScope(scope.BlueprintsRead), r.getAllSoftware)
		api.POST("/software/reload", middleware.RequireScope(scope.BlueprintsWrite), r.postReloadSoftware)
		api.GET("/events", middleware.RequireScope(scope.EventsRead), r.getEventStream)
		api.GET("/events/ws", middleware.RequireScope(scope.EventsRead), r.getServerWebsocket)
		api.GET("/nodes", middleware.RequireScope(scope.NodesRead), r.getAllNodes)
	}

	blueprintGroup := router.Group("/api/blueprints/:blueprint")
	blueprintGroup.Use(
		middleware.Authenticate(r.KeyService),
		middleware.RequireAnyScope(scope.Node, scope.BlueprintsRead),
		middleware.BlueprintExists(r.BlueprintRegistry),
	)
	{
		blueprintGroup.GET("", getBlueprint)
	}

	mixinGroup := router.Group("/api/mixins/:mixin")
	mixinGroup.Use(
		middleware.Authenticate(r.KeyService),
		middleware.RequireAnyScope(scope.Node, scope.BlueprintsRead),
		middleware.MixinExists(r.MixinRegistry),
	)
	{
		mixinGroup.GET("", getMixin)
	}

	defaultsGroup := router.Group("/api/defaults/:defaults")
	defaultsGroup.Use(
		middleware.Authenticate(r.KeyService),
		middleware.RequireAnyScope(scope.Node, scope.BlueprintsRead),
		middleware.DefaultsExists(r.DefaultsRegistry),
	)
	{
		defaultsGroup.GET("", getDefaults)
	}

	softwareGroup := router.Group("/api/software/:software")
	softwareGroup.Use(
		middleware.Authenticate(r.KeyService),
		middleware.RequireAnyScope(scope.Node, scope.BlueprintsRead),
		middleware.SoftwareExists(r.SoftwareRegistry),
	)
	{
		softwareGroup.GET("", getSoftware)
	}

	server := router.Group("/api/servers/:server")
	server.Use(middleware.Authenticate(r.KeyService), middleware.ServerExists(r.ServerManager))
	{
		server.GET("", middleware.RequireScope(scope.ServersRead), getServer)
		server.DELETE("", middleware.RequireScope(scope.ServersWrite), deleteServer)
		server.GET("/logs", middleware.RequireScope(scope.ServersRead), getServerLogs)
		server.POST("/power", middleware.RequireScope(scope.ServersWrite), postServerPower)
		server.GET("/status", middleware.RequireScope(scope.ServersRead), getServerStatus)
		server.GET("/stats", middleware.RequireScope(scope.ServersRead), getServerStats)
		server.POST("/commands", middleware.RequireScope(scope.ServersWrite), postServerCommands)
		server.POST("/reset", middleware.RequireScope(scope.ServersWrite), postServerReset)
		server.GET("/install/logs", middleware.RequireScope(scope.ServersRead), getServerInstallLogs)
		server.GET("/install", middleware.RequireScope(scope.ServersRead), getServerInstallInfo)
		server.POST("/reinstall", middleware.RequireScope(scope.ServersWrite), postServerReinstall)
		server.POST("/snapshots", middleware.RequireScope(scope.ServersWrite), r.postCreateSnapshot)
		server.GET("/websocket", middleware.RequireScope(scope.ServersRead), r.getServerWebsocketTicket)
	}

	// The console socket has no API key check so local tail can dial the
	// loopback URL. The handler verifies the console JWT before it dials the
	// daemon.
	console := router.Group("/api/servers/:server")
	console.Use(middleware.ServerExists(r.ServerManager))
	console.GET("/ws", getServerConsoleProxy)

	registration := router.Group("/api/nodes/:node")
	registration.Use(middleware.Authenticate(r.KeyService), middleware.RequireScope(scope.Node))
	registration.POST("/register", r.postNodeRegister)

	node := router.Group("/api/nodes/:node")
	node.Use(middleware.Authenticate(r.KeyService), middleware.NodeExists(r.NodeManager))
	{
		node.GET("", middleware.RequireScope(scope.NodesRead), getNode)
		node.GET("/system", middleware.RequireScope(scope.NodesRead), getNodeSystemInfo)
		node.PATCH("/drained", middleware.RequireScope(scope.NodesWrite), toggleNodeDrained)
	}

	internal := router.Group("/api/nodes/:node/internal")
	internal.Use(middleware.Authenticate(r.KeyService), middleware.RequireScope(scope.Node), middleware.NodeRegistered(r.NodeManager))
	internal.POST("/heartbeat", r.postNodeHeartbeat)
	internal.POST("/disconnect", r.postNodeDisconnect)
	internal.POST("/snapshots", r.postNodeSnapshots)
	internal.POST("/snapshots/:snapshot", r.postSnapshotProgress)
	internal.GET("/registry", getNodeRegistry)
	internal.GET("/servers", r.getAllServerConfigurations)

	nodeServer := internal.Group("/servers/:server")
	nodeServer.Use(middleware.ServerExists(r.ServerManager))
	nodeServer.GET("", r.getServerConfiguration)
	nodeServer.GET("/install", r.getInstallInfo)

	event := internal.Group("/event/servers/:server")
	event.Use(middleware.ServerExists(r.ServerManager))
	{
		event.POST("/status", postNodeServerStatus)
		event.POST("/install-status", postNodeServerInstallStatus)
		event.POST("/crash", postEventServerCrash)
		event.POST("/deleted", postEventServerDeleted)
	}

	router.NoRoute(func(c *gin.Context) {
		httperror.JSON(c, http.StatusNotFound, "no matching route", "The requested resource does not exist.")
	})
	router.NoMethod(func(c *gin.Context) {
		httperror.JSON(c, http.StatusMethodNotAllowed, "method not allowed for route", "Method not allowed.")
	})

	return router
}

func (r *Router) embeddedRegistry() http.Handler {
	root := ""
	if cfg := config.Get(); cfg != nil {
		root = cfg.Registry.StoragePath()
	}
	reg, err := ociregistry.New(context.Background(), root)
	if err != nil {
		log.WithError(err).Error("failed to start embedded registry")
		panic(err)
	}
	r.registry = reg
	return reg
}
