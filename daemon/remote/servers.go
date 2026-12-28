package remote

import (
	"context"
	"fmt"
	"strconv"
	"sync"

	"github.com/protoxon/sls/daemon/models"
	"github.com/protoxon/sls/internal/api"
	"golang.org/x/sync/errgroup"
)

const (
	ProcessStopCommand = "command"
	ProcessStopSignal  = "signal"
)

func (c *client) StatusUpdate(ctx context.Context, status string, id string) error {
	_, err := Post[d](c, ctx, "/internal/event/servers/"+id+"/status", status)
	return err
}

func (c *client) CrashReport(ctx context.Context, data CrashData, id string) error {
	_, err := Post[d](c, ctx, "/internal/event/servers/"+id+"/crash", data)
	return err
}

func (c *client) ServerDeleted(ctx context.Context, id, reason string) error {
	_, err := Post[d](c, ctx, "/internal/event/servers/"+id+"/deleted", api.ServerDeleted{Reason: reason})
	return err
}

func (c *client) ReportSnapshot(ctx context.Context, ev api.SnapshotProgress) error {
	_, err := Post[d](c, ctx, "/internal/snapshots/"+ev.ID, ev)
	return err
}

func (c *client) ReportSnapshotIDs(ctx context.Context, ids []string) error {
	if ids == nil {
		ids = []string{}
	}
	_, err := Post[d](c, ctx, "/internal/snapshots", api.SnapshotIDs{IDs: ids})
	return err
}

// GetServers returns all the servers that are present on the Controller that are part of this node making
// parallel API calls to the endpoint if more than one page of servers is
// returned.
func (c *client) GetServers(ctx context.Context, limit int) ([]models.ServerConfiguration, error) {
	servers, meta, err := c.getServersPaged(ctx, 0, limit)
	if err != nil {
		return nil, err
	}

	var mu sync.Mutex
	if meta.LastPage > 1 {
		g, ctx := errgroup.WithContext(ctx)
		g.SetLimit(8)
		for page := meta.CurrentPage + 1; page <= meta.LastPage; page++ {
			page := page
			g.Go(func() error {
				ps, _, err := c.getServersPaged(ctx, int(page), limit)
				if err != nil {
					return err
				}
				mu.Lock()
				servers = append(servers, ps...)
				mu.Unlock()
				return nil
			})
		}
		if err := g.Wait(); err != nil {
			return nil, err
		}
	}

	return servers, nil
}

// getServersPaged returns a subset of servers from the Controller API using the
// pagination query parameters.
func (c *client) getServersPaged(ctx context.Context, page, limit int) ([]models.ServerConfiguration, Pagination, error) {
	type r struct {
		Data []models.ServerConfiguration `json:"data"`
		Meta Pagination                   `json:"meta"`
	}
	res, err := Get[r](c, ctx, "/internal/servers", q{
		"page":     strconv.Itoa(page),
		"per_page": strconv.Itoa(limit),
	})
	if err != nil {
		return nil, Pagination{}, err
	}
	return res.Data, res.Meta, nil
}

func (c *client) GetServerConfiguration(ctx context.Context, uuid string) (models.ServerConfiguration, error) {
	var config models.ServerConfiguration
	res, err := Get[models.ServerConfiguration](c, ctx, fmt.Sprintf("/internal/servers/%s", uuid), nil)
	if err != nil {
		return config, err
	}
	return res, nil
}
