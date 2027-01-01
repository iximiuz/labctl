package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// ContentCheckRun is one check of a content item with one CI account.
type ContentCheckRun struct {
	ID             string             `json:"id" yaml:"id"`
	BatchID        string             `json:"batchId" yaml:"batchId"`
	Scheduled      bool               `json:"scheduled" yaml:"scheduled"`
	Kind           string             `json:"kind" yaml:"kind"`
	Name           string             `json:"name" yaml:"name"`
	Title          string             `json:"title" yaml:"title"`
	PageURL        string             `json:"pageUrl" yaml:"pageUrl"`
	Official       bool               `json:"official" yaml:"official"`
	Published      bool               `json:"published" yaml:"published"`
	Unlisted       bool               `json:"unlisted" yaml:"unlisted"` // not in the catalog, but opens by a direct link
	Flags          []string           `json:"flags,omitempty" yaml:"flags,omitempty"`
	ContentVersion int64              `json:"contentVersion" yaml:"contentVersion"`
	Tier           string             `json:"tier" yaml:"tier"`
	AsFreeTierUser bool               `json:"asFreeTierUser" yaml:"asFreeTierUser"`
	Region         string             `json:"region,omitempty" yaml:"region,omitempty"`
	Status         string             `json:"status" yaml:"status"`
	Reason         string             `json:"reason,omitempty" yaml:"reason,omitempty"`
	Warnings       []string           `json:"warnings,omitempty" yaml:"warnings,omitempty"`
	Smoke          bool               `json:"smoke" yaml:"smoke"`
	Flaky          bool               `json:"flaky" yaml:"flaky"`
	NotStarted     bool               `json:"notStarted" yaml:"notStarted"`
	NewlyFailing   bool               `json:"newlyFailing" yaml:"newlyFailing"`
	Attempt        int                `json:"attempt" yaml:"attempt"`
	Commit         string             `json:"commit,omitempty" yaml:"commit,omitempty"`
	ArtifactsSize  int64              `json:"artifactsSize" yaml:"artifactsSize"`
	QueuedAt       time.Time          `json:"queuedAt" yaml:"queuedAt"`
	StartedAt      time.Time          `json:"startedAt,omitzero" yaml:"startedAt,omitempty"`
	FinishedAt     time.Time          `json:"finishedAt,omitzero" yaml:"finishedAt,omitempty"`
	Cases          []ContentCheckCase `json:"cases,omitempty" yaml:"cases,omitempty"`
}

func (r *ContentCheckRun) Finished() bool {
	return !r.FinishedAt.IsZero()
}

type ContentCheckCase struct {
	Name       string `json:"name" yaml:"name"`
	Status     string `json:"status" yaml:"status"`
	Reason     string `json:"reason,omitempty" yaml:"reason,omitempty"`
	DurationMs int64  `json:"durationMs" yaml:"durationMs"`
}

// ContentCheckBatch is one firing of a schedule, or one ad-hoc check.
type ContentCheckBatch struct {
	ID         string    `json:"id" yaml:"id"`
	ScheduleID string    `json:"scheduleId,omitempty" yaml:"scheduleId,omitempty"`
	Title      string    `json:"title" yaml:"title"`
	Note       string    `json:"note,omitempty" yaml:"note,omitempty"`
	CreatedAt  time.Time `json:"createdAt" yaml:"createdAt"`
	FinishedAt time.Time `json:"finishedAt,omitzero" yaml:"finishedAt,omitempty"`
	Counts     struct {
		Total    int `json:"total" yaml:"total"`
		Queued   int `json:"queued" yaml:"queued"`
		Running  int `json:"running" yaml:"running"`
		Passed   int `json:"passed" yaml:"passed"`
		Failed   int `json:"failed" yaml:"failed"`
		Skipped  int `json:"skipped" yaml:"skipped"`
		Canceled int `json:"canceled" yaml:"canceled"`
		Flaky    int `json:"flaky" yaml:"flaky"`
	} `json:"counts" yaml:"counts"`

	Runs []ContentCheckRun `json:"runs,omitempty" yaml:"runs,omitempty"`
}

// StartContentCheck checks the content in the given region. Without one, the platform chooses it.
func (c *Client) StartContentCheck(ctx context.Context, kind, name, region string) (*ContentCheckBatch, error) {
	body, err := toJSONBody(map[string]any{"kind": kind, "name": name, "region": region})
	if err != nil {
		return nil, err
	}
	var batch ContentCheckBatch
	return &batch, c.PostInto(ctx, "/content-checks/runs", nil, nil, body, &batch)
}

type ListContentCheckRunsOptions struct {
	Kind   string
	Name   string
	Status []string
	Limit  int
}

func (c *Client) ListContentCheckRuns(ctx context.Context, opts ListContentCheckRunsOptions) ([]ContentCheckRun, error) {
	query := url.Values{"limit": {strconv.Itoa(opts.Limit)}, "status": opts.Status}
	if opts.Kind != "" {
		query.Set("kind", opts.Kind)
	}
	if opts.Name != "" {
		query.Set("name", opts.Name)
	}
	var runs []ContentCheckRun
	return runs, c.GetInto(ctx, "/content-checks/runs", query, nil, &runs)
}

func (c *Client) GetContentCheckRun(ctx context.Context, id string) (*ContentCheckRun, error) {
	var run ContentCheckRun
	return &run, c.GetInto(ctx, "/content-checks/runs/"+pathSegment(id), nil, nil, &run)
}

func (c *Client) ListContentCheckBatches(ctx context.Context, limit int) ([]ContentCheckBatch, error) {
	var batches []ContentCheckBatch
	return batches, c.GetInto(ctx, "/content-checks/batches", url.Values{"limit": {strconv.Itoa(limit)}}, nil, &batches)
}

func (c *Client) GetContentCheckBatch(ctx context.Context, id string) (*ContentCheckBatch, error) {
	var batch ContentCheckBatch
	return &batch, c.GetInto(ctx, "/content-checks/batches/"+pathSegment(id), nil, nil, &batch)
}

// GetContentCheckLog returns the log from the given offset in bytes on. Attempt 0 is the last one.
func (c *Client) GetContentCheckLog(ctx context.Context, id string, attempt int, offset int) ([]byte, error) {
	resp, err := c.Get(ctx, "/content-checks/runs/"+pathSegment(id)+"/log", url.Values{
		"attempt": {strconv.Itoa(attempt)},
		"offset":  {strconv.Itoa(offset)},
	}, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

// GetContentCheckArchive returns a .tar.gz with the logs and the artifacts of the run. The caller closes it.
func (c *Client) GetContentCheckArchive(ctx context.Context, id string) (io.ReadCloser, error) {
	resp, err := c.Get(ctx, "/content-checks/runs/"+pathSegment(id)+"/archive", nil, http.Header{})
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

// ContentChange is a published community item compared with its last approved version.
type ContentChange struct {
	Kind             string                    `json:"kind" yaml:"kind"`
	Name             string                    `json:"name" yaml:"name"`
	Title            string                    `json:"title" yaml:"title"`
	PageURL          string                    `json:"pageUrl" yaml:"pageUrl"`
	Status           string                    `json:"status" yaml:"status"`
	Playground       string                    `json:"playground,omitempty" yaml:"playground,omitempty"`
	PlaygroundStatus string                    `json:"playgroundStatus,omitempty" yaml:"playgroundStatus,omitempty"`
	LiveVersion      int64                     `json:"liveVersion" yaml:"liveVersion"`
	ChangedAt        time.Time                 `json:"changedAt" yaml:"changedAt"`
	ApprovedVersion  int64                     `json:"approvedVersion,omitempty" yaml:"approvedVersion,omitempty"`
	ApprovedAt       time.Time                 `json:"approvedAt,omitzero" yaml:"approvedAt,omitempty"`
	UsedBy           []ContentChangeDependent  `json:"usedBy,omitempty" yaml:"usedBy,omitempty"`
	Files            []ContentChangeFileChange `json:"files,omitempty" yaml:"files,omitempty"`
}

type ContentChangeDependent struct {
	Kind string `json:"kind" yaml:"kind"`
	Name string `json:"name" yaml:"name"`
}

type ContentChangeFileChange struct {
	Path   string `json:"path" yaml:"path"`
	Status string `json:"status" yaml:"status"`
	Part   string `json:"part" yaml:"part"`
	Diff   string `json:"diff,omitempty" yaml:"diff,omitempty"`
}

func (c *Client) ListContentChanges(ctx context.Context) ([]ContentChange, error) {
	var changes []ContentChange
	return changes, c.GetInto(ctx, "/content-checks/changes", nil, nil, &changes)
}

func (c *Client) GetContentChange(ctx context.Context, kind, name string) (*ContentChange, error) {
	var change ContentChange
	return &change, c.GetInto(ctx, contentChangePath(kind, name), nil, nil, &change)
}

// ApproveContentChange fails if the given version isn't the live one anymore.
func (c *Client) ApproveContentChange(ctx context.Context, kind, name string, version int64) error {
	body, err := toJSONBody(map[string]any{"version": version})
	if err != nil {
		return err
	}
	var change ContentChange
	return c.PostInto(ctx, contentChangePath(kind, name)+"/approve", nil, nil, body, &change)
}

func contentChangePath(kind, name string) string {
	return fmt.Sprintf("/content-checks/changes/%s/%s", pathSegment(kind), pathSegment(name))
}
