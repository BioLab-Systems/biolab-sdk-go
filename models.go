package biolabrun

// Records carry the API's own field names in their json tags. Fields the API
// may send as null are pointers. Timestamps stay strings (RFC 3339, as the
// API sends them) so an unexpected format never fails a whole answer.

// Storage areas of a project that the file operations reach.
const (
	AreaDrive  = "drive"
	AreaResult = "result"
	// AreaSample is the upload area for an existing sample's FASTQs.
	AreaSample = "sample"
)

// Event types.
const (
	EventRunStarted          = "run.started"
	EventRunFinished         = "run.finished"
	EventRunFailed           = "run.failed"
	EventSequencingRunLoaded = "sequencing_run.loaded"
	EventSequencingRunFailed = "sequencing_run.failed"
	EventReportReleased      = "report.released"
	EventWebhookTest         = "webhook.test"
)

// Page is one page of a list. Next is nil on the last page; pass it as After
// to get the next one.
type Page[T any] struct {
	Data []T     `json:"data"`
	Next *string `json:"next"`
}

// EventPage is one page of events. Keep Last and pass it as After to catch up
// later.
type EventPage struct {
	Data []Event `json:"data"`
	Next *string `json:"next"`
	Last *string `json:"last"`
}

// Links limits a key or webhook to workspaces and projects; both empty means
// every workspace.
type Links struct {
	WorkspaceIDs []string      `json:"workspaceIds,omitempty"`
	Projects     []ProjectLink `json:"projects,omitempty"`
}

// ProjectLink names one project in Links.
type ProjectLink struct {
	WorkspaceID string `json:"workspaceId"`
	ProjectID   string `json:"projectId"`
}

// Me says which organisation and key a request is made with.
type Me struct {
	Organisation MeOrganisation `json:"organisation"`
	Key          MeKey          `json:"key"`
}

// MeOrganisation is the key's organisation.
type MeOrganisation struct {
	ID   string  `json:"id"`
	Name *string `json:"name"`
	Slug *string `json:"slug"`
}

// MeKey describes the API key itself.
type MeKey struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Scopes    []string `json:"scopes"`
	Links     *Links   `json:"links,omitempty"`
	ExpiresAt *string  `json:"expiresAt"`
	CreatedAt string   `json:"createdAt"`
}

// Workspace is a workspace of the organisation.
type Workspace struct {
	ID          string  `json:"id"`
	Slug        string  `json:"slug"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Cloud       string  `json:"cloud"`
	Location    string  `json:"location"`
	State       string  `json:"state"`
	SampleCount int     `json:"sampleCount"`
	CreatedAt   string  `json:"createdAt"`
}

// Project is a project inside a workspace.
type Project struct {
	ID          string  `json:"id"`
	WorkspaceID string  `json:"workspaceId"`
	Slug        string  `json:"slug"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	SampleCount int     `json:"sampleCount"`
	CreatedAt   string  `json:"createdAt"`
}

// Sample is a sample of a project. Code is the lab's own accession.
type Sample struct {
	ID          string  `json:"id"`
	WorkspaceID string  `json:"workspaceId"`
	ProjectID   string  `json:"projectId"`
	Code        string  `json:"code"`
	Analysis    *string `json:"analysis"`
	Entry       *string `json:"entry"`
	Batch       *string `json:"batch"`
	CreatedAt   string  `json:"createdAt"`
}

// SampleRegistrationInput registers an opaque sample accession. Never send
// patient identifiers.
type SampleRegistrationInput struct {
	Code string `json:"code"`
	// Analysis is Exome, Genome or Re-annotation; empty leaves it unset.
	Analysis string `json:"analysis,omitempty"`
}

// SampleRegistration is the answer to RegisterSample. Created is false when
// the code already existed.
type SampleRegistration struct {
	Sample  Sample `json:"sample"`
	Created bool   `json:"created"`
}

// ProjectFile is one object in a project's drive or result area.
type ProjectFile struct {
	Area       string `json:"area"`
	Path       string `json:"path"`
	Size       int64  `json:"size"`
	Generation string `json:"generation"`
	// CRC32C is the stored bytes' CRC32C in lowercase hexadecimal.
	CRC32C  string `json:"crc32c"`
	Updated string `json:"updated"`
}

// ProjectFileLink is a signed download address. Treat URL as a secret until
// it expires.
type ProjectFileLink struct {
	URL        string `json:"url"`
	ExpiresAt  string `json:"expiresAt"`
	Size       int64  `json:"size"`
	Generation string `json:"generation"`
}

// UploadInput identifies a Drive file (Area AreaDrive with Path) or a sample
// FASTQ (Area AreaSample with Code and Name) for StartUpload, ResumeUpload and
// ConfirmUpload. TransferID is required by resume and confirm.
type UploadInput struct {
	Area string `json:"area"`
	Path string `json:"path,omitempty"`
	Code string `json:"code,omitempty"`
	Name string `json:"name,omitempty"`
	Size int64  `json:"size"`
	// CRC32C of the complete stored bytes, lowercase hexadecimal.
	CRC32C string `json:"crc32c"`
	// SHA256 of the complete local file, lowercase hexadecimal.
	SHA256     string `json:"sha256"`
	TransferID string `json:"transferId,omitempty"`
}

// UploadState is the answer to StartUpload and ResumeUpload: either still in
// progress (SessionURL and Offset set) or already complete (Size, CRC32C and
// Generation set).
type UploadState struct {
	State      string `json:"state"`
	TransferID string `json:"transferId"`
	// SessionURL is the secret storage session. Never log it or send the API
	// key to it.
	SessionURL string `json:"sessionUrl,omitempty"`
	// Offset is the number of bytes storage has accepted; resume there.
	Offset     int64  `json:"offset"`
	Size       int64  `json:"size,omitempty"`
	CRC32C     string `json:"crc32c,omitempty"`
	Generation string `json:"generation,omitempty"`
	Ready      *bool  `json:"ready,omitempty"`
}

// Complete reports whether the upload has finished.
func (u *UploadState) Complete() bool { return u.State == "complete" }

// UploadComplete is the answer to ConfirmUpload.
type UploadComplete struct {
	State      string `json:"state"`
	TransferID string `json:"transferId"`
	Size       int64  `json:"size"`
	CRC32C     string `json:"crc32c"`
	Generation string `json:"generation"`
	// Ready says whether both FASTQ reads of the sample are recorded; only
	// sample uploads carry it.
	Ready *bool `json:"ready,omitempty"`
}

// Run is a pipeline run.
type Run struct {
	ID             string          `json:"id"`
	Ref            string          `json:"ref"`
	WorkspaceID    string          `json:"workspaceId"`
	ProjectID      string          `json:"projectId"`
	PipelineID     string          `json:"pipelineId"`
	Revision       string          `json:"revision"`
	State          string          `json:"state"`
	Provisioning   string          `json:"provisioning"`
	SampleCount    int             `json:"sampleCount"`
	Samples        RunSampleCounts `json:"samples"`
	StepsDone      int             `json:"stepsDone"`
	Steps          int             `json:"steps"`
	CreditsHeld    int             `json:"creditsHeld"`
	CreditsCharged *int            `json:"creditsCharged"`
	StartedVia     string          `json:"startedVia"`
	StartedAt      string          `json:"startedAt"`
	EndedAt        *string         `json:"endedAt"`
	RepeatOf       *string         `json:"repeatOf"`
}

// RunSampleCounts counts a run's samples by state.
type RunSampleCounts struct {
	Queued    int `json:"queued"`
	Running   int `json:"running"`
	Succeeded int `json:"succeeded"`
	Failed    int `json:"failed"`
	Cancelled int `json:"cancelled"`
	Skipped   int `json:"skipped"`
}

// Event is something that happened in the organisation. Data holds ids,
// numbers and states only.
type Event struct {
	ID          string         `json:"id"`
	Type        string         `json:"type"`
	CreatedAt   string         `json:"createdAt"`
	WorkspaceID *string        `json:"workspaceId"`
	ProjectID   *string        `json:"projectId"`
	Data        map[string]any `json:"data,omitempty"`
}

// WebhookEvent is an event as delivered to a webhook endpoint.
type WebhookEvent struct {
	Event
	OrganisationID string `json:"organisationId,omitempty"`
}

// WebhookInput adds a webhook endpoint.
type WebhookInput struct {
	Name string `json:"name"`
	// URL must be https on port 443 with a public name.
	URL    string   `json:"url"`
	Events []string `json:"events"`
	Links  *Links   `json:"links,omitempty"`
}

// WebhookChange changes a webhook endpoint; nil fields are left as they are.
// Ptr helps fill them.
type WebhookChange struct {
	Name    *string  `json:"name,omitempty"`
	URL     *string  `json:"url,omitempty"`
	Events  []string `json:"events,omitempty"`
	Enabled *bool    `json:"enabled,omitempty"`
	Links   *Links   `json:"links,omitempty"`
}

// Webhook is a webhook endpoint.
type Webhook struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	URL       string          `json:"url"`
	Events    []string        `json:"events"`
	Enabled   bool            `json:"enabled"`
	Links     *Links          `json:"links,omitempty"`
	CreatedAt string          `json:"createdAt"`
	UpdatedAt string          `json:"updatedAt"`
	Health    WebhookHealth   `json:"health"`
	Signing   *WebhookSigning `json:"signing"`
}

// WebhookHealth summarises recent deliveries to an endpoint.
type WebhookHealth struct {
	LastDeliveryAt     *string `json:"lastDeliveryAt"`
	LastSuccessAt      *string `json:"lastSuccessAt"`
	FailingSince       *string `json:"failingSince"`
	SwitchedOffBecause *string `json:"switchedOffBecause"`
}

// WebhookSigning says since when the current signing secret is in use.
type WebhookSigning struct {
	Since string `json:"since"`
}

// WebhookWithSecret is a webhook endpoint with its signing secret, which the
// API shows only once.
type WebhookWithSecret struct {
	Webhook
	Secret *string `json:"secret"`
}

// Delivery is one event's delivery to a webhook endpoint.
type Delivery struct {
	ID            string        `json:"id"`
	EventID       string        `json:"eventId"`
	Type          string        `json:"type"`
	State         string        `json:"state"`
	Attempts      int           `json:"attempts"`
	LastStatus    *int          `json:"lastStatus"`
	LastError     *string       `json:"lastError"`
	LastAttemptAt *string       `json:"lastAttemptAt"`
	NextAttemptAt *string       `json:"nextAttemptAt"`
	CreatedAt     string        `json:"createdAt"`
	Tries         []DeliveryTry `json:"tries"`
}

// DeliveryTry is one attempt of a delivery.
type DeliveryTry struct {
	At     string  `json:"at"`
	Status *int    `json:"status"`
	Ms     int     `json:"ms"`
	Error  *string `json:"error"`
}

// Ptr returns a pointer to v, for the optional fields of WebhookChange.
func Ptr[T any](v T) *T { return &v }
