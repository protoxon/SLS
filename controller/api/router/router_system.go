package router

import (
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/apex/log"
	"github.com/gin-gonic/gin"
	"github.com/protoxon/sls/controller/api/router/middleware"
	"github.com/protoxon/sls/controller/blueprint"
	"github.com/protoxon/sls/controller/config"
	"github.com/protoxon/sls/controller/models"
	"github.com/protoxon/sls/controller/software"
	"github.com/protoxon/sls/controller/system"
	"github.com/protoxon/sls/internal/events"
	"github.com/protoxon/sls/internal/httperror"
)

func listPageParams(c *gin.Context) (page, perPage int) {
	page, _ = strconv.Atoi(c.DefaultQuery("page", "1"))
	perPage, _ = strconv.Atoi(c.DefaultQuery("per_page", "50"))
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 20
	}
	return page, perPage
}

func paginate[T any](items []T, page, perPage int) (paged []T, total, totalPages int) {
	if items == nil {
		items = []T{}
	}
	total = len(items)
	start := (page - 1) * perPage
	end := start + perPage
	if start > total {
		start = total
	}
	if end > total {
		end = total
	}
	paged = items[start:end]
	if perPage > 0 && total > 0 {
		totalPages = (total + perPage - 1) / perPage
	}
	return paged, total, totalPages
}

func writePagedList[T any](c *gin.Context, items []T) {
	page, perPage := listPageParams(c)
	paged, total, totalPages := paginate(items, page, perPage)
	c.JSON(http.StatusOK, gin.H{
		"meta": gin.H{
			"pagination": gin.H{
				"total":        total,
				"per_page":     perPage,
				"current_page": page,
				"total_pages":  totalPages,
			},
		},
		"data": paged,
	})
}

func (r *Router) getAllBlueprints(c *gin.Context) {
	if c.Query("meta") == "true" {
		items := []blueprint.Meta{}
		if r.BlueprintRegistry != nil {
			items = r.BlueprintRegistry.AllMeta()
		}
		writePagedList(c, items)
		return
	}
	items := []*blueprint.Blueprint{}
	if r.BlueprintRegistry != nil {
		items = r.BlueprintRegistry.All()
	}
	writePagedList(c, items)
}

func getBlueprint(c *gin.Context) {
	bp := middleware.ExtractBlueprint(c)
	c.JSON(http.StatusOK, bp)
}

func (r *Router) getAllMixins(c *gin.Context) {
	if c.Query("meta") == "true" {
		items := []blueprint.MixinMeta{}
		if r.MixinRegistry != nil {
			items = r.MixinRegistry.AllMeta()
		}
		writePagedList(c, items)
		return
	}
	items := []*blueprint.Mixin{}
	if r.MixinRegistry != nil {
		items = r.MixinRegistry.All()
	}
	writePagedList(c, items)
}

func getMixin(c *gin.Context) {
	m := middleware.ExtractMixin(c)
	c.JSON(http.StatusOK, m)
}

func (r *Router) getAllDefaults(c *gin.Context) {
	if c.Query("meta") == "true" {
		items := []blueprint.DefaultsMeta{}
		if r.DefaultsRegistry != nil {
			items = r.DefaultsRegistry.AllMeta()
		}
		writePagedList(c, items)
		return
	}
	items := []*blueprint.Defaults{}
	if r.DefaultsRegistry != nil {
		items = r.DefaultsRegistry.All()
	}
	writePagedList(c, items)
}

func getDefaults(c *gin.Context) {
	d := middleware.ExtractDefaults(c)
	c.JSON(http.StatusOK, d)
}

func (r *Router) getAllSoftware(c *gin.Context) {
	items := make([]*software.Software, 0)
	if r.SoftwareRegistry != nil {
		items = r.SoftwareRegistry.All()
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].Id < items[j].Id
	})
	writePagedList(c, items)
}

func getSoftware(c *gin.Context) {
	s := middleware.ExtractSoftware(c)
	c.JSON(http.StatusOK, s)
}

// Returns all servers. node_id limits the list to one node.
func (r *Router) getAllServers(c *gin.Context) {
	servers := r.ServerManager.All()
	if nodeID := strings.TrimSpace(c.Query("node_id")); nodeID != "" {
		if _, ok := r.NodeManager.Get(nodeID); !ok {
			httperror.AbortWithJSON(c, http.StatusNotFound, "resource not found", "The requested resource does not exist on this instance.")
			return
		}
		servers = r.ServerManager.ServersByNode(nodeID)
	}

	// If ids_only query parameter is set, return only the IDs
	if c.Query("ids_only") == "true" {
		ids := make([]string, len(servers))
		for i, v := range servers {
			ids[i] = v.Id()
		}
		c.JSON(http.StatusOK, ids)
		return
	}

	out := make([]models.ServerData, len(servers))
	for i, v := range servers {
		out[i] = v.ServerData()
	}
	c.JSON(http.StatusOK, out)
}

func (r *Router) getAllNodes(c *gin.Context) {
	nodes := r.NodeManager.GetNodes()

	// If ids_only query parameter is set, return only the IDs
	if c.Query("ids_only") == "true" {
		ids := make([]string, len(nodes))
		for i, v := range nodes {
			ids[i] = v.Id()
		}
		c.JSON(http.StatusOK, ids)
		return
	}

	out := make([]models.NodeData, len(nodes))
	for i, n := range nodes {
		out[i] = models.NodeData{
			ID:       n.Id(),
			Name:     n.Name(),
			Location: n.Location(),
			URL:      n.Url(),
			Drained:  n.Drained(),
		}
	}
	c.JSON(http.StatusOK, out)
}

// getDefaultRegistry returns the configured default registry host or host/namespace
// and whether clients should use HTTP for it. It does not include pull credentials.
func getDefaultRegistry(c *gin.Context) {
	def := ""
	insecure := false
	if cfg := config.Get(); cfg != nil {
		def = cfg.Registry.Default
		insecure = cfg.Registry.Insecure
	}
	c.JSON(http.StatusOK, gin.H{"default": def, "insecure": insecure})
}

// Returns information about the system that controller is running on.
func getSystemInformation(c *gin.Context) {
	i, err := system.GetSystemInformation()
	if err != nil {
		middleware.CaptureAndAbort(c, err)
		return
	}
	c.JSON(http.StatusOK, i)
}

type blueprintReloadResponse struct {
	Blueprints int                   `json:"blueprints"`
	Mixins     int                   `json:"mixins"`
	Defaults   int                   `json:"defaults"`
	Errors     []blueprint.LoadError `json:"errors"`
}

type softwareReloadResponse struct {
	Software int                  `json:"software"`
	Errors   []software.LoadError `json:"errors"`
}

// reloadErrors returns errs, or an empty slice when errs is nil, so the JSON
// body always contains "errors": [] rather than null.
func reloadErrors[T any](errs []T) []T {
	if errs == nil {
		return []T{}
	}
	return errs
}

func (r *Router) postReloadSoftware(c *gin.Context) {
	loaded, err := software.LoadSoftware(config.Get().System.Software)
	if err != nil {
		log.WithError(err).Error("failed to load software configurations")
		httperror.AbortWithJSON(c, http.StatusInternalServerError, err.Error(), "Failed to reload software.")
		return
	}
	r.SoftwareRegistry.ReplaceAll(loaded.Software)
	log.WithField("root", config.Get().System.Software).Infof("Loaded %d software configurations.", len(loaded.Software))
	r.pushVolumeRetain(c.Request.Context())
	c.JSON(http.StatusOK, softwareReloadResponse{
		Software: len(loaded.Software),
		Errors:   reloadErrors(loaded.Errors),
	})
}

func (r *Router) postReloadBlueprints(c *gin.Context) {
	loaded, err := blueprint.SyncAndLoadConfigured(true, r.SoftwareRegistry)
	if err != nil {
		log.WithError(err).Error("failed to reload blueprints")
		httperror.AbortWithJSON(c, http.StatusInternalServerError, err.Error(), "Failed to reload blueprints.")
		return
	}
	if r.MixinRegistry != nil {
		r.MixinRegistry.ReplaceAll(loaded.Mixins)
	}
	if r.DefaultsRegistry != nil {
		r.DefaultsRegistry.ReplaceAll(loaded.Defaults)
	}
	r.BlueprintRegistry.ReplaceAll(loaded.Blueprints)
	log.WithField("root", config.Get().System.Blueprints).
		Infof("Reloaded registries. Loaded %d blueprints, %d mixins, and %d defaults", len(loaded.Blueprints), len(loaded.Mixins), len(loaded.Defaults))
	r.pushVolumeRetain(c.Request.Context())
	c.JSON(http.StatusOK, blueprintReloadResponse{
		Blueprints: len(loaded.Blueprints),
		Mixins:     len(loaded.Mixins),
		Defaults:   len(loaded.Defaults),
		Errors:     reloadErrors(loaded.Errors),
	})
}

// The event stream streams global events for all server events
func (r *Router) getEventStream(c *gin.Context) {
	log.Info("opened event stream")
	// SSE headers
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		c.String(http.StatusInternalServerError, "Streaming unsupported")
		return
	}

	// Create a sink channel for this client
	// Allow 32 buffered events
	// If the buffer is full the sink pool
	// will drop the oldest message
	ch := make(chan []byte, 32)

	// Subscribe to the global event bus
	r.ServerManager.Events().On(ch)

	// Unsubscribe when client disconnects
	defer r.ServerManager.Events().Off(ch)

	// Stream events until client closes connection
	for {
		select {
		case <-c.Request.Context().Done():
			log.Info("stream closed")
			return

		case data := <-ch:
			// Decode event
			ev := events.MustDecode(data)

			// Write SSE payload
			_, _ = c.Writer.Write([]byte("event: " + ev.Topic + "\n"))
			_, _ = c.Writer.Write([]byte("data: " + string(data) + "\n\n"))

			flusher.Flush()
		}
	}
}
