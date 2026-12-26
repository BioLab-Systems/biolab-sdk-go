package biolabrun

import (
	"context"
	"iter"
	"net/http"
	"net/url"
	"strconv"
)

// ListOptions pages through a list. Limit is 1 to 100 (the API's default is
// 50); After is the Next of the previous page.
type ListOptions struct {
	Limit int
	After string
}

func (o *ListOptions) query() url.Values {
	if o == nil {
		return url.Values{}
	}
	return listQuery(o.Limit, o.After)
}

func (o *ListOptions) after() string {
	if o == nil {
		return ""
	}
	return o.After
}

func (o *ListOptions) withAfter(after string) *ListOptions {
	n := ListOptions{After: after}
	if o != nil {
		n.Limit = o.Limit
	}
	return &n
}

// ListEventsOptions pages through events, optionally of one Type.
type ListEventsOptions struct {
	Limit int
	After string
	Type  string
}

// ListFilesParams chooses the area (AreaDrive or AreaResult, required), an
// optional flat path prefix and the page.
type ListFilesParams struct {
	Area   string
	Prefix string
	Limit  int
	After  string
}

// FileParams names one file of a project.
type FileParams struct {
	Area string
	Path string
}

// LinkFileParams names one file and how long its link should last
// (ExpiresMinutes, 1 to 10080; 0 leaves the API's default of 60).
type LinkFileParams struct {
	Area           string
	Path           string
	ExpiresMinutes int
}

// GetSampleByCodeParams holds the exact accession to look up.
type GetSampleByCodeParams struct {
	Code string
}

// paginate follows next as after until it is null.
func paginate[T any](ctx context.Context, after string, page func(ctx context.Context, after string) ([]T, *string, error)) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		for {
			items, next, err := page(ctx, after)
			if err != nil {
				var zero T
				yield(zero, err)
				return
			}
			for _, it := range items {
				if !yield(it, nil) {
					return
				}
			}
			if next == nil || *next == "" {
				return
			}
			after = *next
		}
	}
}

func projectPath(wsID, prjID string) string {
	return "/workspaces/" + seg(wsID) + "/projects/" + seg(prjID)
}

// Me says which organisation and key this is.
//
// operationId: me
func (c *Client) Me(ctx context.Context) (*Me, error) {
	var out Me
	if err := c.call(ctx, &request{method: http.MethodGet, path: "/me"}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListWorkspaces returns one page of the organisation's workspaces. Needs the
// read scope.
//
// operationId: listWorkspaces
func (c *Client) ListWorkspaces(ctx context.Context, opts *ListOptions) (*Page[Workspace], error) {
	var out Page[Workspace]
	if err := c.call(ctx, &request{method: http.MethodGet, path: "/workspaces", query: opts.query()}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListWorkspacesAll iterates over every workspace, page by page (see
// ListWorkspaces). It stops at the first error, which it yields.
func (c *Client) ListWorkspacesAll(ctx context.Context, opts *ListOptions) iter.Seq2[Workspace, error] {
	return paginate(ctx, opts.after(), func(ctx context.Context, after string) ([]Workspace, *string, error) {
		p, err := c.ListWorkspaces(ctx, opts.withAfter(after))
		if err != nil {
			return nil, nil, err
		}
		return p.Data, p.Next, nil
	})
}

// GetWorkspace returns one workspace. Needs the read scope.
//
// operationId: getWorkspace
func (c *Client) GetWorkspace(ctx context.Context, wsID string) (*Workspace, error) {
	var out Workspace
	if err := c.call(ctx, &request{method: http.MethodGet, path: "/workspaces/" + seg(wsID)}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListProjects returns one page of a workspace's projects. Needs the read
// scope.
//
// operationId: listProjects
func (c *Client) ListProjects(ctx context.Context, wsID string, opts *ListOptions) (*Page[Project], error) {
	var out Page[Project]
	if err := c.call(ctx, &request{method: http.MethodGet, path: "/workspaces/" + seg(wsID) + "/projects", query: opts.query()}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListProjectsAll iterates over every project of a workspace (see
// ListProjects).
func (c *Client) ListProjectsAll(ctx context.Context, wsID string, opts *ListOptions) iter.Seq2[Project, error] {
	return paginate(ctx, opts.after(), func(ctx context.Context, after string) ([]Project, *string, error) {
		p, err := c.ListProjects(ctx, wsID, opts.withAfter(after))
		if err != nil {
			return nil, nil, err
		}
		return p.Data, p.Next, nil
	})
}

// GetProject returns one project. Needs the read scope.
//
// operationId: getProject
func (c *Client) GetProject(ctx context.Context, wsID, prjID string) (*Project, error) {
	var out Project
	if err := c.call(ctx, &request{method: http.MethodGet, path: projectPath(wsID, prjID)}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListSamples returns one page of a project's samples. Needs the read scope.
//
// operationId: listSamples
func (c *Client) ListSamples(ctx context.Context, wsID, prjID string, opts *ListOptions) (*Page[Sample], error) {
	var out Page[Sample]
	if err := c.call(ctx, &request{method: http.MethodGet, path: projectPath(wsID, prjID) + "/samples", query: opts.query()}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListSamplesAll iterates over every sample of a project (see ListSamples).
func (c *Client) ListSamplesAll(ctx context.Context, wsID, prjID string, opts *ListOptions) iter.Seq2[Sample, error] {
	return paginate(ctx, opts.after(), func(ctx context.Context, after string) ([]Sample, *string, error) {
		p, err := c.ListSamples(ctx, wsID, prjID, opts.withAfter(after))
		if err != nil {
			return nil, nil, err
		}
		return p.Data, p.Next, nil
	})
}

// RegisterSample registers an opaque sample accession; repeating the same
// code returns the existing sample with Created false. Needs the samples
// scope. Patient information is prohibited. Retried like a GET, since the API
// documents a repeat as safe.
//
// operationId: registerSample
func (c *Client) RegisterSample(ctx context.Context, wsID, prjID string, in SampleRegistrationInput) (*SampleRegistration, error) {
	var out SampleRegistration
	r := &request{method: http.MethodPost, path: projectPath(wsID, prjID) + "/samples", body: in, safeToRepeat: true}
	if err := c.call(ctx, r, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetSampleByCode finds a sample by its exact accession. Needs the read scope.
//
// operationId: getSampleByCode
func (c *Client) GetSampleByCode(ctx context.Context, wsID, prjID string, params GetSampleByCodeParams) (*Sample, error) {
	var out Sample
	q := url.Values{"code": {params.Code}}
	if err := c.call(ctx, &request{method: http.MethodGet, path: projectPath(wsID, prjID) + "/samples/by-code", query: q}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListFiles returns one page of a project's result or drive objects. Needs
// the read and files:list scopes. Follow Next with the same area and prefix.
//
// operationId: listFiles
func (c *Client) ListFiles(ctx context.Context, wsID, prjID string, params ListFilesParams) (*Page[ProjectFile], error) {
	q := listQuery(params.Limit, params.After)
	q.Set("area", params.Area)
	if params.Prefix != "" {
		q.Set("prefix", params.Prefix)
	}
	var out Page[ProjectFile]
	if err := c.call(ctx, &request{method: http.MethodGet, path: projectPath(wsID, prjID) + "/files", query: q}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListFilesAll iterates over every file in the area and prefix (see
// ListFiles).
func (c *Client) ListFilesAll(ctx context.Context, wsID, prjID string, params ListFilesParams) iter.Seq2[ProjectFile, error] {
	return paginate(ctx, params.After, func(ctx context.Context, after string) ([]ProjectFile, *string, error) {
		p := params
		p.After = after
		page, err := c.ListFiles(ctx, wsID, prjID, p)
		if err != nil {
			return nil, nil, err
		}
		return page.Data, page.Next, nil
	})
}

// StatFile returns one file's size, generation and CRC32C, which resume and
// verify a download. Needs the read and files:list scopes.
//
// operationId: statFile
func (c *Client) StatFile(ctx context.Context, wsID, prjID string, params FileParams) (*ProjectFile, error) {
	q := url.Values{"area": {params.Area}, "path": {params.Path}}
	var out ProjectFile
	if err := c.call(ctx, &request{method: http.MethodGet, path: projectPath(wsID, prjID) + "/files/stat", query: q}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// LinkFile returns a signed address that downloads one file with no sign-in
// until it expires. Anyone holding it can use it and it cannot be withdrawn,
// so handle it as a secret. Needs the read, files:list and files:download
// scopes.
//
// operationId: linkFile
func (c *Client) LinkFile(ctx context.Context, wsID, prjID string, params LinkFileParams) (*ProjectFileLink, error) {
	q := url.Values{"area": {params.Area}, "path": {params.Path}}
	if params.ExpiresMinutes > 0 {
		q.Set("expiresMinutes", strconv.Itoa(params.ExpiresMinutes))
	}
	var out ProjectFileLink
	if err := c.call(ctx, &request{method: http.MethodGet, path: projectPath(wsID, prjID) + "/files/link", query: q}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// StartUpload starts or recovers a resumable upload of a Drive file or a
// sample FASTQ. PUT the bytes to the returned SessionURL from Offset (that
// storage-side PUT is not part of this SDK version), then call ConfirmUpload.
// Repeating the same request recovers the same upload, so it is retried like
// a GET.
//
// operationId: startUpload
func (c *Client) StartUpload(ctx context.Context, wsID, prjID string, in UploadInput) (*UploadState, error) {
	var out UploadState
	r := &request{method: http.MethodPost, path: projectPath(wsID, prjID) + "/uploads/start", body: in, safeToRepeat: true}
	if err := c.call(ctx, r, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ResumeUpload reauthorises a transfer and recovers its progress from the
// original file identity and TransferID.
//
// operationId: resumeUpload
func (c *Client) ResumeUpload(ctx context.Context, wsID, prjID string, in UploadInput) (*UploadState, error) {
	var out UploadState
	r := &request{method: http.MethodPost, path: projectPath(wsID, prjID) + "/uploads/resume", body: in, safeToRepeat: true}
	if err := c.call(ctx, r, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ConfirmUpload checks the stored object's size and CRC32C against the
// original request and records the sample file where there is one. Safe to
// repeat after a lost answer.
//
// operationId: confirmUpload
func (c *Client) ConfirmUpload(ctx context.Context, wsID, prjID string, in UploadInput) (*UploadComplete, error) {
	var out UploadComplete
	r := &request{method: http.MethodPost, path: projectPath(wsID, prjID) + "/uploads/confirm", body: in, safeToRepeat: true}
	if err := c.call(ctx, r, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListRuns returns one page of a project's pipeline runs, newest first. Needs
// the read scope.
//
// operationId: listRuns
func (c *Client) ListRuns(ctx context.Context, wsID, prjID string, opts *ListOptions) (*Page[Run], error) {
	var out Page[Run]
	if err := c.call(ctx, &request{method: http.MethodGet, path: projectPath(wsID, prjID) + "/runs", query: opts.query()}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListRunsAll iterates over every run of a project, newest first (see
// ListRuns).
func (c *Client) ListRunsAll(ctx context.Context, wsID, prjID string, opts *ListOptions) iter.Seq2[Run, error] {
	return paginate(ctx, opts.after(), func(ctx context.Context, after string) ([]Run, *string, error) {
		p, err := c.ListRuns(ctx, wsID, prjID, opts.withAfter(after))
		if err != nil {
			return nil, nil, err
		}
		return p.Data, p.Next, nil
	})
}

// GetRun returns a pipeline run by its number, such as R-0005 or R-0005-R1.
// Needs the read scope.
//
// operationId: getRun
func (c *Client) GetRun(ctx context.Context, ref string) (*Run, error) {
	var out Run
	if err := c.call(ctx, &request{method: http.MethodGet, path: "/runs/" + seg(ref)}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (o *ListEventsOptions) query() url.Values {
	if o == nil {
		return url.Values{}
	}
	q := listQuery(o.Limit, o.After)
	if o.Type != "" {
		q.Set("type", o.Type)
	}
	return q
}

// ListEvents returns one page of events, oldest first. Keep the Last id you
// handled and pass it as After to catch up, for example after your webhook
// receiver was down. Needs the read scope.
//
// operationId: listEvents
func (c *Client) ListEvents(ctx context.Context, opts *ListEventsOptions) (*EventPage, error) {
	var out EventPage
	if err := c.call(ctx, &request{method: http.MethodGet, path: "/events", query: opts.query()}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListEventsAll iterates over every event from After on, oldest first (see
// ListEvents).
func (c *Client) ListEventsAll(ctx context.Context, opts *ListEventsOptions) iter.Seq2[Event, error] {
	var base ListEventsOptions
	if opts != nil {
		base = *opts
	}
	return paginate(ctx, base.After, func(ctx context.Context, after string) ([]Event, *string, error) {
		o := base
		o.After = after
		p, err := c.ListEvents(ctx, &o)
		if err != nil {
			return nil, nil, err
		}
		return p.Data, p.Next, nil
	})
}

// ListWebhooks returns one page of webhook endpoints. Needs the webhooks
// scope.
//
// operationId: listWebhooks
func (c *Client) ListWebhooks(ctx context.Context, opts *ListOptions) (*Page[Webhook], error) {
	var out Page[Webhook]
	if err := c.call(ctx, &request{method: http.MethodGet, path: "/webhooks", query: opts.query()}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListWebhooksAll iterates over every webhook endpoint (see ListWebhooks).
func (c *Client) ListWebhooksAll(ctx context.Context, opts *ListOptions) iter.Seq2[Webhook, error] {
	return paginate(ctx, opts.after(), func(ctx context.Context, after string) ([]Webhook, *string, error) {
		p, err := c.ListWebhooks(ctx, opts.withAfter(after))
		if err != nil {
			return nil, nil, err
		}
		return p.Data, p.Next, nil
	})
}

// CreateWebhook adds a webhook endpoint. The answer's Secret is shown this
// once. Needs the webhooks scope. Retried only with WithIdempotencyKey.
//
// operationId: createWebhook
func (c *Client) CreateWebhook(ctx context.Context, in WebhookInput) (*WebhookWithSecret, error) {
	var out WebhookWithSecret
	if err := c.call(ctx, &request{method: http.MethodPost, path: "/webhooks", body: in}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetWebhook returns one webhook endpoint. Needs the webhooks scope.
//
// operationId: getWebhook
func (c *Client) GetWebhook(ctx context.Context, whkID string) (*Webhook, error) {
	var out Webhook
	if err := c.call(ctx, &request{method: http.MethodGet, path: "/webhooks/" + seg(whkID)}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateWebhook changes a webhook endpoint; nil fields of the change are left
// as they are. Needs the webhooks scope. Retried only with
// WithIdempotencyKey.
//
// operationId: updateWebhook
func (c *Client) UpdateWebhook(ctx context.Context, whkID string, change WebhookChange) (*Webhook, error) {
	var out Webhook
	if err := c.call(ctx, &request{method: http.MethodPatch, path: "/webhooks/" + seg(whkID), body: change}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteWebhook deletes a webhook endpoint. Needs the webhooks scope.
//
// operationId: deleteWebhook
func (c *Client) DeleteWebhook(ctx context.Context, whkID string) error {
	return c.call(ctx, &request{method: http.MethodDelete, path: "/webhooks/" + seg(whkID)}, nil)
}

// SendTestEvent sends a webhook.test event to the endpoint now. Needs the
// webhooks scope.
//
// operationId: sendTestEvent
func (c *Client) SendTestEvent(ctx context.Context, whkID string) (*Delivery, error) {
	var out Delivery
	if err := c.call(ctx, &request{method: http.MethodPost, path: "/webhooks/" + seg(whkID) + "/test"}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RotateWebhookSecret makes a new signing secret, returned this once. Needs
// the webhooks scope.
//
// operationId: rotateWebhookSecret
func (c *Client) RotateWebhookSecret(ctx context.Context, whkID string) (*WebhookWithSecret, error) {
	var out WebhookWithSecret
	if err := c.call(ctx, &request{method: http.MethodPost, path: "/webhooks/" + seg(whkID) + "/rotate-secret"}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListDeliveries returns one page of an endpoint's deliveries, newest first.
// Needs the webhooks scope.
//
// operationId: listDeliveries
func (c *Client) ListDeliveries(ctx context.Context, whkID string, opts *ListOptions) (*Page[Delivery], error) {
	var out Page[Delivery]
	if err := c.call(ctx, &request{method: http.MethodGet, path: "/webhooks/" + seg(whkID) + "/deliveries", query: opts.query()}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListDeliveriesAll iterates over every delivery of an endpoint (see
// ListDeliveries).
func (c *Client) ListDeliveriesAll(ctx context.Context, whkID string, opts *ListOptions) iter.Seq2[Delivery, error] {
	return paginate(ctx, opts.after(), func(ctx context.Context, after string) ([]Delivery, *string, error) {
		p, err := c.ListDeliveries(ctx, whkID, opts.withAfter(after))
		if err != nil {
			return nil, nil, err
		}
		return p.Data, p.Next, nil
	})
}

// Redeliver delivers an event to the endpoint again. Needs the webhooks
// scope.
//
// operationId: redeliver
func (c *Client) Redeliver(ctx context.Context, whkID, evtID string) (*Delivery, error) {
	var out Delivery
	path := "/webhooks/" + seg(whkID) + "/deliveries/" + seg(evtID) + "/redeliver"
	if err := c.call(ctx, &request{method: http.MethodPost, path: path}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
