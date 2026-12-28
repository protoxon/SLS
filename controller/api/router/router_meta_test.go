package router

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/protoxon/sls/controller/blueprint"
)

func TestGetAllBlueprintsMetaAndFull(t *testing.T) {
	gin.SetMode(gin.TestMode)
	reg := blueprint.NewBlueprintRegistry()
	reg.Register(&blueprint.Blueprint{
		Meta:   blueprint.Meta{ID: "lobby", Name: "Lobby", Type: "game"},
		Server: &blueprint.Server{Software: "paper"},
	})
	rt := &Router{Resources: &Resources{BlueprintRegistry: reg}}

	full := getList(t, rt.getAllBlueprints, "/api/blueprints")
	if full.Pagination.Total != 1 || len(full.Data) != 1 {
		t.Fatalf("full list: %+v", full)
	}
	if _, ok := full.Data[0]["metadata"]; !ok {
		t.Fatalf("full blueprint missing metadata: %+v", full.Data[0])
	}
	if _, ok := full.Data[0]["server"]; !ok {
		t.Fatalf("full blueprint missing server: %+v", full.Data[0])
	}

	meta := getList(t, rt.getAllBlueprints, "/api/blueprints?meta=true")
	if meta.Pagination.Total != 1 || len(meta.Data) != 1 {
		t.Fatalf("meta list: %+v", meta)
	}
	if meta.Data[0]["id"] != "lobby" || meta.Data[0]["name"] != "Lobby" {
		t.Fatalf("meta blueprint: %+v", meta.Data[0])
	}
	if _, ok := meta.Data[0]["server"]; ok {
		t.Fatalf("meta blueprint included full document: %+v", meta.Data[0])
	}
}

func TestGetAllMixinsMetaAndFull(t *testing.T) {
	gin.SetMode(gin.TestMode)
	reg := blueprint.NewMixinRegistry()
	reg.Register(&blueprint.Mixin{
		Meta:   blueprint.MixinMeta{ID: "paper", Description: "Paper mixin"},
		Server: &blueprint.Server{Software: "paper"},
	})
	rt := &Router{Resources: &Resources{MixinRegistry: reg}}

	full := getList(t, rt.getAllMixins, "/api/mixins")
	if full.Pagination.Total != 1 || len(full.Data) != 1 {
		t.Fatalf("full list: %+v", full)
	}
	if _, ok := full.Data[0]["mixin"]; !ok {
		t.Fatalf("full mixin missing mixin field: %+v", full.Data[0])
	}

	meta := getList(t, rt.getAllMixins, "/api/mixins?meta=true")
	if meta.Pagination.Total != 1 || len(meta.Data) != 1 {
		t.Fatalf("meta list: %+v", meta)
	}
	if meta.Data[0]["id"] != "paper" {
		t.Fatalf("meta mixin: %+v", meta.Data[0])
	}
	if _, ok := meta.Data[0]["mixin"]; ok {
		t.Fatalf("meta mixin included full document: %+v", meta.Data[0])
	}
}

func TestGetAllDefaultsMetaAndFull(t *testing.T) {
	gin.SetMode(gin.TestMode)
	reg := blueprint.NewDefaultsRegistry()
	reg.Register(&blueprint.Defaults{
		Meta:   blueprint.DefaultsMeta{ID: "base", Description: "Base defaults"},
		Server: &blueprint.Server{Software: "paper"},
	})
	rt := &Router{Resources: &Resources{DefaultsRegistry: reg}}

	full := getList(t, rt.getAllDefaults, "/api/defaults")
	if full.Pagination.Total != 1 || len(full.Data) != 1 {
		t.Fatalf("full list: %+v", full)
	}
	if _, ok := full.Data[0]["defaults"]; !ok {
		t.Fatalf("full defaults missing defaults field: %+v", full.Data[0])
	}

	meta := getList(t, rt.getAllDefaults, "/api/defaults?meta=true")
	if meta.Pagination.Total != 1 || len(meta.Data) != 1 {
		t.Fatalf("meta list: %+v", meta)
	}
	if meta.Data[0]["id"] != "base" {
		t.Fatalf("meta defaults: %+v", meta.Data[0])
	}
	if _, ok := meta.Data[0]["defaults"]; ok {
		t.Fatalf("meta defaults included full document: %+v", meta.Data[0])
	}
}

type listResponse struct {
	Pagination struct {
		Total int `json:"total"`
	} `json:"-"`
	Data []map[string]any `json:"data"`
	Meta struct {
		Pagination struct {
			Total int `json:"total"`
		} `json:"pagination"`
	} `json:"meta"`
}

func getList(t *testing.T, handler gin.HandlerFunc, path string) listResponse {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, path, nil)
	handler(c)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d body %s", w.Code, w.Body.String())
	}
	var listed listResponse
	if err := json.Unmarshal(w.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	listed.Pagination.Total = listed.Meta.Pagination.Total
	return listed
}
