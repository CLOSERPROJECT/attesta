package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"html/template"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/sse"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"gopkg.in/yaml.v3"
)

const (
	processStatusActive     = "active"
	processStatusDone       = "done"
	processStatusTerminated = "terminated"
)

type WorkflowDef struct {
	ID              primitive.ObjectID `bson:"_id,omitempty" yaml:"-"`
	Name            string             `bson:"name" yaml:"name"`
	Description     string             `bson:"description,omitempty" yaml:"description,omitempty"`
	CategorySlug    string             `bson:"categorySlug,omitempty" yaml:"categorySlug,omitempty"`
	SubCategorySlug string             `bson:"subCategorySlug,omitempty" yaml:"subCategorySlug,omitempty"`
	Steps           []WorkflowStep     `bson:"steps" yaml:"steps"`
}

type WorkflowStep struct {
	StepID           string        `bson:"stepId" yaml:"id"`
	Title            string        `bson:"title" yaml:"title"`
	Order            int           `bson:"order" yaml:"order"`
	OrganizationSlug string        `bson:"organization,omitempty" yaml:"organization"`
	Substep          []WorkflowSub `bson:"substeps" yaml:"substeps"`
}

type WorkflowSub struct {
	SubstepID string                 `bson:"substepId" yaml:"id"`
	Title     string                 `bson:"title" yaml:"title"`
	Order     int                    `bson:"order" yaml:"order"`
	Role      string                 `bson:"role,omitempty" yaml:"role,omitempty"`
	Roles     []string               `bson:"roles,omitempty" yaml:"roles,omitempty"`
	InputKey  string                 `bson:"inputKey" yaml:"inputKey"`
	InputType string                 `bson:"inputType" yaml:"inputType"`
	Schema    map[string]interface{} `bson:"schema,omitempty" yaml:"schema,omitempty"`
	UISchema  map[string]interface{} `bson:"uiSchema,omitempty" yaml:"uiSchema,omitempty"`
}

type Process struct {
	ID            primitive.ObjectID         `bson:"_id,omitempty"`
	WorkflowDefID primitive.ObjectID         `bson:"workflowDefId"`
	WorkflowKey   string                     `bson:"workflowKey,omitempty"`
	Name          string                     `bson:"name,omitempty"`
	CreatedAt     time.Time                  `bson:"createdAt"`
	CreatedBy     string                     `bson:"createdBy"`
	Status        string                     `bson:"status"`
	Progress      map[string]ProcessStep     `bson:"progress"`
	Overrides     map[string]SubstepOverride `bson:"substepOverrides,omitempty"`
	DPP           *ProcessDPP                `bson:"dpp,omitempty"`
	Termination   *ProcessTermination        `bson:"termination,omitempty"`
}

type SubstepOverride struct {
	SubstepID      string                 `bson:"substepId" json:"substepId"`
	Schema         map[string]interface{} `bson:"schema" json:"schema"`
	UISchema       map[string]interface{} `bson:"uiSchema,omitempty" json:"uiSchema,omitempty"`
	Reason         string                 `bson:"reason" json:"reason"`
	ModifiedBy     string                 `bson:"modifiedBy" json:"modifiedBy"`
	ModifiedByOrg  string                 `bson:"modifiedByOrg,omitempty" json:"modifiedByOrg,omitempty"`
	ModifiedByRole string                 `bson:"modifiedByRole,omitempty" json:"modifiedByRole,omitempty"`
	CreatedAt      time.Time              `bson:"createdAt" json:"createdAt"`
	UpdatedAt      time.Time              `bson:"updatedAt" json:"updatedAt"`
}

type ProcessDPP struct {
	GTIN        string    `bson:"gtin"`
	Lot         string    `bson:"lot"`
	Serial      string    `bson:"serial"`
	GeneratedAt time.Time `bson:"generatedAt"`
}

type ProcessTermination struct {
	Reason    string    `bson:"reason"`
	EndedAt   time.Time `bson:"endedAt"`
	Actor     *Actor    `bson:"actor,omitempty"`
	SubstepID string    `bson:"substepId,omitempty"`
}

type ProcessStep struct {
	State       string                 `bson:"state"`
	Description *string                `bson:"description,omitempty"`
	DoneAt      *time.Time             `bson:"doneAt,omitempty"`
	DoneBy      *Actor                 `bson:"doneBy,omitempty"`
	Data        map[string]interface{} `bson:"data,omitempty"`
}

type Actor struct {
	ID          string   `bson:"id"`
	Role        string   `bson:"role"`
	OrgSlug     string   `bson:"orgSlug,omitempty"`
	RoleSlugs   []string `bson:"roleSlugs,omitempty"`
	WorkflowKey string   `bson:"workflowKey,omitempty"`
}

type Notarization struct {
	ID         primitive.ObjectID     `bson:"_id,omitempty"`
	ProcessID  primitive.ObjectID     `bson:"processId"`
	SubstepID  string                 `bson:"substepId"`
	Payload    map[string]interface{} `bson:"payload"`
	Actor      Actor                  `bson:"actor"`
	CreatedAt  time.Time              `bson:"createdAt"`
	FakeNotary FakeNotary             `bson:"fakeNotary"`
}

type FakeNotary struct {
	Method string `bson:"method"`
	Digest string `bson:"digest"`
}

type Server struct {
	store              Store
	process            *ProcessService
	identity           IdentityStore
	mailer             Mailer
	affiliation        *Affiliation
	emailVerification  *EmailVerification
	tmpl               *template.Template
	authorizer         Authorizer
	sse                *SSEHub
	now                func() time.Time
	configProvider     func() (RuntimeConfig, error)
	workflowDefID      primitive.ObjectID
	configDir          string
	configMu           sync.Mutex
	catalogModTime     map[string]time.Time
	catalogTaxonomyRev int64
	catalog            map[string]RuntimeConfig
	viteDevServer      string
	appDevServer       string
	enforceAuth        bool
	buildVersion       string
	turnstileSiteKey   string
	turnstileSecretKey string
	turnstileClient    *http.Client
	turnstileVerifyURL string
	orgDomains         org.DomainStore
	orgConfigs         org.ConfigStore
	orgLinks           org.LinkStore
	orgDPPs            org.DPPStore
	orgChanges         *org.DomainChangeHub
	orgAuthorizer      org.Authorizer
	orgHttpPort        org.HttpPort
}

type SSEHub struct {
	mu     sync.Mutex
	stream map[string]map[chan string]struct{}
}

type NotarizedAttachment struct {
	AttachmentID string `json:"attachment_id"`
	Filename     string `json:"filename"`
	ContentType  string `json:"content_type"`
	SizeBytes    int64  `json:"size_bytes"`
	SHA256       string `json:"sha256"`
}

type NotarizedSubstep struct {
	SubstepID             string                 `json:"substep_id"`
	Title                 string                 `json:"title"`
	Description           *string                `json:"description,omitempty"`
	Role                  string                 `json:"role"`
	Status                string                 `json:"status"`
	DoneAt                string                 `json:"done_at,omitempty"`
	DoneBy                string                 `json:"done_by,omitempty"`
	DoneRole              string                 `json:"done_role,omitempty"`
	Payload               map[string]interface{} `json:"payload,omitempty"`
	Digest                string                 `json:"digest,omitempty"`
	Attachment            *NotarizedAttachment   `json:"attachment,omitempty"`
	LocalAdaptationReason string                 `json:"local_adaptation_reason,omitempty"`
}

type NotarizedStep struct {
	StepID   string             `json:"step_id"`
	Title    string             `json:"title"`
	Substeps []NotarizedSubstep `json:"substeps"`
}

type MerkleLeaf struct {
	SubstepID string `json:"substep_id"`
	Hash      string `json:"hash"`
}

type MerkleTree struct {
	Leaves []MerkleLeaf `json:"leaves"`
	Levels [][]string   `json:"levels"`
	Root   string       `json:"root"`
}

type NotarizedProcessExport struct {
	ProcessID   string                       `json:"process_id"`
	CreatedAt   string                       `json:"created_at"`
	Status      string                       `json:"status"`
	Termination *NotarizedProcessTermination `json:"termination,omitempty"`
	Steps       []NotarizedStep              `json:"steps"`
	Merkle      MerkleTree                   `json:"merkle"`
}

type NotarizedProcessTermination struct {
	Reason    string `json:"reason"`
	EndedAt   string `json:"ended_at"`
	EndedBy   string `json:"ended_by,omitempty"`
	EndedRole string `json:"ended_role,omitempty"`
	SubstepID string `json:"substep_id,omitempty"`
}

type Department struct {
	ID   string `yaml:"id"`
	Name string `yaml:"name"`
}

type User struct {
	ID           string `yaml:"id"`
	Name         string `yaml:"name"`
	DepartmentID string `yaml:"departmentId"`
}

type RuntimeConfig struct {
	// Kind distinguishes Formata blueprints from Org-backed streams (org).
	// Handlers branch on Kind, never on plant names.
	Kind         string `yaml:"-"`
	OrgStreamKey string `yaml:"-"`
	Workflow      WorkflowDef            `yaml:"workflow"`
	Organizations []WorkflowOrganization `yaml:"organizations"`
	Roles         []WorkflowRole         `yaml:"roles"`
	Departments   []Department           `yaml:"departments"`
	Users         []User                 `yaml:"users"`
	DPP           DPPConfig              `yaml:"dpp"`
}

type WorkflowOrganization struct {
	Slug string `yaml:"slug"`
	Name string `yaml:"name"`
}

type WorkflowRole struct {
	OrgSlug string `yaml:"orgSlug"`
	Slug    string `yaml:"slug"`
	Name    string `yaml:"name"`
}

type DPPConfig struct {
	Enabled            bool   `yaml:"enabled"`
	GTIN               string `yaml:"gtin"`
	LotInputKey        string `yaml:"lotInputKey"`
	LotDefault         string `yaml:"lotDefault"`
	SerialInputKey     string `yaml:"serialInputKey"`
	SerialStrategy     string `yaml:"serialStrategy"`
	ProductName        string `yaml:"productName"`
	ProductDescription string `yaml:"productDescription"`
	OwnerName          string `yaml:"ownerName"`
}

type RoleMeta struct {
	ID      string
	Label   string
	Palette string
}

type PageBase struct {
	Body                    string
	BuildVersion            string
	ViteDevServer           string
	TurnstileSiteKey        string
	WorkflowKey             string
	WorkflowName            string
	WorkflowPath            string
	UserEmail               string
	IsPlatformAdmin         bool
	ShowAdminLink           bool
	ShowMyOrgLink           bool
	ShowAccountSettings     bool
	AccountOrgName          string
	LeavePath               string
	CanLeave                bool
	LeaveReason             string
	ShowLogout              bool
	HasAttention            bool
	HasJoinRequestAttention bool
	HasOrgCreationAttention bool
	ToastError              string
}

type PublicCatalogResponse struct {
	Organizations []PublicCatalogOrganization `json:"organizations"`
	Roles         []PublicCatalogRole         `json:"roles"`
	Categories    []TaxonomyCategoryNode      `json:"categories"`
}

type PublicCatalogOrganization struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type PublicCatalogRole struct {
	OrgSlug string `json:"orgSlug"`
	Name    string `json:"name"`
	Slug    string `json:"slug"`
	Palette string `json:"palette"`
}

type HomeWorkflowPickerView struct {
	PageBase
	Groups                     []MyHomeStreamGroupView
	Sidebar                    CategorySidebarView
	DiscoveryStreams           []ManagedPublicStreamCardView
	DiscoveryCatalog           *StreamTaxonomyCatalogView
	ShowCreateStream           bool
	Unaffiliated               bool
	PendingJoinRequests        []OrgAdminJoinRequestRow
	PendingStreamActions       []StreamAttentionItem
	UpcomingStreams            []StreamUpcomingItem
	YourTurnBand               MyHomeYourTurnBandView
	UpcomingBand               MyHomeUpcomingBandView
	JoinRequestsBand           MyHomeJoinRequestsBandView
	OrgCreationBand            MyHomeOrgCreationBandView
	PendingOrgCreationRequests []PlatformAdminOrgCreationRequestRow
	Error                      string
	Confirmation               string
}

type QueryInput struct {
	Name  string
	Value string
}

type ProcessStatusGroup struct {
	Status       string
	Label        string
	NavAriaLabel string
	NavTitle     string
	Heading      string
	EmptyMessage string
	PanelID      string
	Sort         string
	SortFields   []QueryInput
	TotalCount   int
	CurrentPage  int
	TotalPages   int
	Pagination   PaginationView
	Processes    []StreamInstanceCard
}

type HomeView struct {
	PageBase
	Breadcrumbs         BreadcrumbsView
	WorkflowDescription string
	Error               string
	Start               *StartStreamInstanceView
	Sort                string
	StatusFilter        string
	FilterOptions       []ProcessStatusGroup
	ProcessGroups       []ProcessStatusGroup
	Preview             StreamInstanceDetailView
	ShowPreview         bool
	LiveUpdates         bool   // stream-list SSE (Formata list channel or Org domain-revision)
	OrgEventsStream     string // Org Config stream key for /api/org/events; empty → Formata list SSE
}

type LoginView struct {
	PageBase
	Next         string
	Email        string
	Error        string
	Confirmation string
	ShowSignup   bool
}

type SignupView struct {
	PageBase
	Email string
	Name  string
	Error string
}

type InviteView struct {
	PageBase
	Token string
	Email string
	Org   string
	Roles []string
	Error string
}

type ResetRequestView struct {
	PageBase
	Email        string
	ResetLink    string
	Confirmation string
	Error        string
}

type ResetSetView struct {
	PageBase
	Token       string
	Error       string
	ActionPath  string
	Title       string
	SubmitLabel string
}

type VerifyEmailView struct {
	PageBase
	Email                  string
	Error                  string
	Confirmation           string
	ResendDisabled         bool
	ResendAvailableAt      int64
	ResendRemainingSeconds int
}

type AboutView struct {
	PageBase
}

type PlatformAdminView struct {
	PageBase
	ActivePanel                string
	Categories                 []TaxonomyCategoryNode
	CategoriesEditor           CategoriesEditorView
	Groups                     []MyHomeStreamGroupView
	Sidebar                    CategorySidebarView
	StreamCatalog              StreamTaxonomyCatalogView
	ShowCreateStream           bool
	Breadcrumbs                BreadcrumbsView
	Console                    AdminConsoleView
	SearchQuery                string
	CurrentPage                int
	TotalPages                 int
	Pagination                 PaginationView
	MatchedOrganizations       int
	Organizations              []PlatformAdminOrganizationRow
	PendingOrgCreationRequests []PlatformAdminOrgCreationRequestRow
	InviteLink                 string
	Confirmation               string
	OrganizationError          string
	OrganizationDialogAction   string
	OrganizationDialogSlug     string
	OrganizationDialogName     string
	InviteError                string
	InviteDialogEmail          string
	Error                      string
}

type PlatformAdminOrgCreationRequestRow struct {
	ID             string
	RequesterEmail string
	ProposedName   string
	ProposedSlug   string
	CreatedAt      string
	CreatedAtISO   string
}

type PlatformAdminOrganizationRow struct {
	Name                    string
	Slug                    string
	LogoAttachmentID        string
	OrgAdminEmails          []string
	PendingOrgAdminEmails   []string
	OrgAdminStatus          string
	OrgAdminStatusClassName string
}

type PlatformAdminErrors struct {
	Organization string
	Invite       string
	DialogAction string
	OrgSlug      string
	OrgName      string
	InviteEmail  string
	SearchQuery  string
	Page         int
}

type OrgAdminView struct {
	PageBase
	Breadcrumbs         BreadcrumbsView
	ActivePanel         string
	Organization        Organization
	OrganizationLogoURL string
	OrganizationError   string
	RoleError           string
	RoleDialogAction    string
	RoleDialogSlug      string
	RoleDialogName      string
	RoleDialogPalette   string
	InviteError         string
	UsersError          string
	Roles               []Role
	RolePills           []OrgAdminRoleOption
	RoleRows            []OrgAdminRoleRow
	Users               []OrgAdminUserRow
	Invites             []OrgAdminInviteRow
	PendingJoinRequests []OrgAdminJoinRequestRow
	InviteLink          string
	Error               string
}

type OrgAdminJoinRequestRow struct {
	ID             string
	RequesterEmail string
	Roles          []OrgAdminRoleOption
	CreatedAt      string
}

type OrgAdminErrors struct {
	Organization string
	Role         string
	RoleAction   string
	RoleSlug     string
	RoleName     string
	RolePalette  string
	Invite       string
	Users        string
}

type OrgAdminRoleOption struct {
	Slug     string
	Name     string
	Palette  string
	Selected bool
}

type OrgAdminRoleRow struct {
	Slug         string
	Name         string
	Palette      string
	InUse        bool
	CanDelete    bool
	DeleteReason string
}

type OrgAdminUserRow struct {
	UserID                 string
	Email                  string
	Status                 string
	Activated              bool
	IsOrgAdmin             bool
	IsSelf                 bool
	OrgAdminStandingLocked bool
	CanDelete              bool
	DeleteReason           string
	RoleOptions            []OrgAdminRoleOption
}

type OrgAdminInviteRow struct {
	MembershipID   string
	Email          string
	RoleSlugs      []string
	Roles          []OrgAdminRoleOption
	InviteLink     string
	CreatedAt      time.Time
	CreatedAtLabel string
	ExpiresAt      time.Time
	UsedAt         *time.Time
	Status         string
}

type organizationLogoUpload struct {
	Filename    string
	ContentType string
	Data        []byte
}

func roleSlugsKey(roleSlugs []string) string {
	canon := canonifyRoleSlugs(roleSlugs)
	sorted := append([]string(nil), canon...)
	sort.Strings(sorted)
	return strings.Join(sorted, ",")
}

type WorkflowRefValidationError struct {
	Messages []string
}

func (e *WorkflowRefValidationError) Error() string {
	if e == nil || len(e.Messages) == 0 {
		return "workflow references are invalid"
	}
	return "workflow references are invalid:\n- " + strings.Join(e.Messages, "\n- ")
}

type ProcessPageView struct {
	PageBase
	Breadcrumbs  BreadcrumbsView
	ProcessID    string
	InstanceName string
	Status       string
	StatusLabel  string
	Detail       StreamInstanceDetailView
	DPPURL       string
	DPPGS1       string
	Attachments  []ProcessDownloadAttachment
	LiveUpdates  bool // Formata SSE; Org leaves false so EventSource stays off
}

type ProcessDownloadAttachment struct {
	SubstepID string
	Filename  string
	URL       string
}

type DPPPageView struct {
	PageBase
	ProcessID    string
	DigitalLink  string
	GTIN         string
	Lot          string
	Serial       string
	IssuedAt     string
	Workflow     WorkflowDef
	Traceability []TimelineStep
	Integrity    DPPIntegrityView
	Export       NotarizedProcessExport
	Termination  *StreamTerminationDetailsView
}

type ProcessTerminationView struct {
	Reason       string
	EndedAt      string
	EndedAtHuman string
	EndedBy      string
	EndedRole    string
	SubstepID    string
}

type DPPIntegrityView struct {
	Root   DPPIntegrityHashView
	Leaves []DPPIntegrityLeafView
}

type DPPIntegrityHashView struct {
	Full  string
	Short string
}

type DPPIntegrityLeafView struct {
	SubstepID string
	Hash      DPPIntegrityHashView
}

type SubstepOverrideEditorView struct {
	ProcessID      string
	WorkflowKey    string
	SubstepID      string
	Title          string
	Schema         string
	UISchema       string
	Reason         string
	FormataArchURL string
	SaveURL        string
	Error          string
}

type rolePaletteStyle struct {
	Color string
}

var rolePaletteStyles = map[string]rolePaletteStyle{
	"red":      {Color: "var(--role-red-bg)"},
	"orange":   {Color: "var(--role-orange-bg)"},
	"amber":    {Color: "var(--role-amber-bg)"},
	"yellow":   {Color: "var(--role-yellow-bg)"},
	"lime":     {Color: "var(--role-lime-bg)"},
	"green":    {Color: "var(--role-green-bg)"},
	"emerald":  {Color: "var(--role-emerald-bg)"},
	"teal":     {Color: "var(--role-teal-bg)"},
	"cyan":     {Color: "var(--role-cyan-bg)"},
	"sky":      {Color: "var(--role-sky-bg)"},
	"blue":     {Color: "var(--role-blue-bg)"},
	"indigo":   {Color: "var(--role-indigo-bg)"},
	"violet":   {Color: "var(--role-violet-bg)"},
	"purple":   {Color: "var(--role-purple-bg)"},
	"fuchsia":  {Color: "var(--role-fuchsia-bg)"},
	"pink":     {Color: "var(--role-pink-bg)"},
	"rose":     {Color: "var(--role-rose-bg)"},
	"fallback": {Color: "var(--muted-foreground)"},
}

// rolePaletteKeys are auto-assignable hues only. "fallback" is in rolePaletteStyles /
// role-palette.css for unresolved roles but is not hashed into for create-role preview.
var rolePaletteKeys = []string{
	"red", "orange", "amber", "yellow", "lime", "green", "emerald", "teal", "cyan",
	"sky", "blue", "indigo", "violet", "purple", "fuchsia", "pink", "rose",
}

func defaultRolePaletteFromInput(raw string) string {
	normalized := strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(raw)), " "))
	if normalized == "" || len(rolePaletteKeys) == 0 {
		return "red"
	}
	hasher := fnv.New32a()
	_, _ = hasher.Write([]byte(normalized))
	return rolePaletteKeys[int(hasher.Sum32()%uint32(len(rolePaletteKeys)))]
}

func rolePaletteKeyFromStyle(color, fallbackName string) string {
	trimmedColor := strings.TrimSpace(color)
	for key, style := range rolePaletteStyles {
		if style.Color == trimmedColor {
			return key
		}
	}
	return defaultRolePaletteFromInput(fallbackName)
}

func resolveRolePalette(role IdentityRole) string {
	if key := canonifySlug(role.Palette); key != "" {
		if _, ok := rolePaletteStyles[key]; ok {
			return key
		}
	}
	if color := strings.TrimSpace(role.Color); color != "" {
		return rolePaletteKeyFromStyle(color, role.Name)
	}
	return "fallback"
}

type workflowContextKey struct{}

type workflowContextValue struct {
	Key string
	Cfg RuntimeConfig
}

func main() {
	ctx := context.Background()
	if len(os.Args) > 1 && strings.TrimSpace(os.Args[1]) == "prepare" {
		if err := runPrepareCommand(ctx, os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) > 1 && strings.TrimSpace(os.Args[1]) == "seed" {
		if err := runSeedCommand(ctx, os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}

	store, configDir, _, err := openMongoStore(ctx)
	if err != nil {
		log.Fatal(err)
	}

	tmpl, err := parseTemplates()
	if err != nil {
		log.Fatal(err)
	}

	// Prepare writes APPWRITE_* under ATTESTA_ROOT_DIR; file wins over stale injected keys.
	if err := applyAppwriteRuntimeEnvFile(resolveAppwriteRuntimeEnvFile()); err != nil {
		log.Fatal(err)
	}

	identity, err := appwriteIdentityFromEnv(appwriteIdentityFromEnvOptions{HTTPClient: http.DefaultClient})
	if err != nil {
		log.Fatal(err)
	}

	server := &Server{
		store:              store,
		identity:           identity,
		tmpl:               tmpl,
		authorizer:         NewCerbosAuthorizer(envOr("CERBOS_URL", "http://localhost:3592"), http.DefaultClient, time.Now),
		sse:                newSSEHub(),
		now:                time.Now,
		workflowDefID:      primitive.NewObjectID(),
		configDir:          configDir,
		viteDevServer:      strings.TrimRight(strings.TrimSpace(os.Getenv("VITE_DEV_SERVER")), "/"),
		appDevServer:       strings.TrimRight(strings.TrimSpace(os.Getenv("APP_DEV_SERVER")), "/"),
		enforceAuth:        true,
		buildVersion:       applicationVersion(),
		mailer:             newMailerFromEnv(),
		turnstileSiteKey:   strings.TrimSpace(os.Getenv("TURNSTILE_SITE_KEY")),
		turnstileSecretKey: strings.TrimSpace(os.Getenv("TURNSTILE_SECRET_KEY")),
		turnstileClient:    http.DefaultClient,
	}
	server.process = &ProcessService{store: server.store, now: server.now}
	if err := ensureEmptyConfigFoundation(ctx, server.store, configDir, server.now); err != nil {
		log.Fatal(err)
	}
	if err := server.bootstrapPlatformAdminIdentity(ctx); err != nil {
		log.Fatal(err)
	}

	mux := server.newMux()

	addr := listenAddrFromEnv()
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("server listening on %s", addr)
	if err := http.Serve(listener, logRequests(mux)); err != nil {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func listenAddrFromEnv() string {
	addr := strings.TrimSpace(os.Getenv("ADDR"))
	if addr != "" {
		return addr
	}
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "3000"
	}
	if strings.HasPrefix(port, ":") {
		return port
	}
	return ":" + port
}

func boolEnvOr(key string, fallback bool) bool {
	raw := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if raw == "" {
		return fallback
	}
	switch raw {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

func intEnvOr(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return value
}

func sessionTTLDays() int {
	days := intEnvOr("SESSION_TTL_DAYS", 30)
	if days <= 0 {
		return 30
	}
	return days
}

func safeNextPath(r *http.Request, fallback string) string {
	next := strings.TrimSpace(r.URL.Query().Get("next"))
	if r.Method == http.MethodPost {
		_ = r.ParseForm()
		if formNext := strings.TrimSpace(r.FormValue("next")); formNext != "" {
			next = formNext
		}
	}
	if next == "" || !strings.HasPrefix(next, "/") {
		return fallback
	}
	return next
}

func shouldSecureCookie(r *http.Request) bool {
	if boolEnvOr("COOKIE_SECURE", false) {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
		return true
	}
	return r.TLS != nil
}

const (
	noticePasswordResetSuccess      = "password_reset_success"
	noticeResetRequestSent          = "reset_request_sent"
	noticeVerificationFailed        = "verification_failed"
	noticeVerificationSent          = "verification_sent"
	noticeVerificationResendWait    = "verification_resend_wait"
	noticeVerificationSendFailed    = "verification_send_failed"
	noticeEmailVerified             = "email_verified"
	emailVerificationResendCookie   = "attesta_verify_resend"
	emailVerificationResendCooldown = 60 * time.Second
)

func clearCookie(w http.ResponseWriter, r *http.Request, name string) {
	http.SetCookie(w, &http.Cookie{
		Name:     strings.TrimSpace(name),
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   shouldSecureCookie(r),
	})
}

func requestNotice(r *http.Request) string {
	if r == nil || r.URL == nil {
		return ""
	}
	return strings.TrimSpace(r.URL.Query().Get("notice"))
}

func loginNoticeMessage(code string) string {
	switch strings.TrimSpace(code) {
	case noticePasswordResetSuccess:
		return "Password reset successfully. Now you can enter with your new credentials."
	case noticeVerificationFailed:
		return "That verification link is invalid or expired. Log in and request a new one."
	default:
		return ""
	}
}

func emailVerificationNoticeMessage(code string) string {
	switch strings.TrimSpace(code) {
	case noticeVerificationSent:
		return "Verification email sent. Check your inbox."
	case noticeVerificationResendWait:
		return "Please wait a minute before requesting another verification email."
	case noticeVerificationSendFailed:
		return "Unable to send verification email right now. Please try again."
	case noticeVerificationFailed:
		return "That verification link is invalid or expired. Request a new one."
	default:
		return ""
	}
}

func emailVerifiedSuccessMessage(code string) string {
	if strings.TrimSpace(code) == noticeEmailVerified {
		return "Your email is verified."
	}
	return ""
}

func pathWithNotice(path, notice string) string {
	path = strings.TrimSpace(path)
	notice = strings.TrimSpace(notice)
	if path == "" || notice == "" {
		return path
	}
	return path + "?notice=" + url.QueryEscape(notice)
}

func resetRequestNoticeMessage(code string) string {
	switch strings.TrimSpace(code) {
	case noticeResetRequestSent:
		return "If the account exists, a reset link has been sent."
	default:
		return ""
	}
}

func anyoneCanCreateAccount() bool {
	return boolEnvOr("ANYONE_CAN_CREATE_ACCOUNT", true)
}

func newSessionID() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

const platformAdminSessionPrefix = "platform-admin:"

func platformAdminCredentials() (string, string, bool) {
	email := strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL")))
	password := strings.TrimSpace(os.Getenv("ADMIN_PASSWORD"))
	if email == "" || password == "" {
		return "", "", false
	}
	return email, password, true
}

func isPlatformAdminEmail(email string) bool {
	adminEmail, _, ok := platformAdminCredentials()
	if !ok {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(email), adminEmail)
}

func isPlatformAdminIdentityUser(user IdentityUser) bool {
	return isPlatformAdminEmail(user.Email)
}

func isPlatformAdminMembership(membership IdentityMembership) bool {
	return isPlatformAdminEmail(membership.Email)
}

func platformAdminSessionValue() string {
	email, password, ok := platformAdminCredentials()
	if !ok {
		return ""
	}
	sum := sha256.Sum256([]byte(email + "\n" + password))
	return platformAdminSessionPrefix + hex.EncodeToString(sum[:])
}

func isPlatformAdminSessionValue(value string) bool {
	expected := platformAdminSessionValue()
	actual := strings.TrimSpace(value)
	if expected == "" || actual == "" || len(expected) != len(actual) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(expected), []byte(actual)) == 1
}

func platformAdminAccountUser() *AccountUser {
	email, _, ok := platformAdminCredentials()
	if !ok {
		return nil
	}
	return &AccountUser{
		ID:              stableObjectID("platform-admin:" + email),
		Email:           email,
		IsPlatformAdmin: true,
		Status:          "active",
	}
}

func platformAdminStreamUserID() string {
	if user := platformAdminAccountUser(); user != nil {
		email := strings.TrimSpace(user.Email)
		if email != "" {
			return "platform-admin:" + email
		}
	}
	return "platform-admin"
}

func formataStreamUserID(user *AccountUser) string {
	if user == nil {
		return ""
	}
	if trimmed := strings.TrimSpace(user.IdentityUserID); trimmed != "" {
		return trimmed
	}
	if user.IsPlatformAdmin {
		return platformAdminStreamUserID()
	}
	return ""
}

func (s *Server) platformAdminSession() (*IdentitySession, *AccountUser, bool) {
	user := platformAdminAccountUser()
	if user == nil {
		return nil, nil, false
	}
	session := &IdentitySession{
		Secret:    platformAdminSessionValue(),
		UserID:    platformAdminStreamUserID(),
		ExpiresAt: s.nowUTC().Add(time.Duration(sessionTTLDays()) * 24 * time.Hour),
	}
	return session, user, true
}

func (s *Server) platformAdminIdentitySession(ctx context.Context) (*IdentitySession, error) {
	if s.identity == nil {
		return nil, ErrIdentityUnauthorized
	}
	email, password, ok := platformAdminCredentials()
	if !ok {
		return nil, ErrIdentityUnauthorized
	}
	session, err := s.identity.CreateEmailPasswordSession(ctx, email, password)
	if err != nil {
		return nil, err
	}
	return &session, nil
}

// Overridable in tests so deadline / cancel paths do not sleep for a minute.
var (
	platformAdminIdentityBootstrapTimeout = 60 * time.Second
	platformAdminIdentityBootstrapRetry   = 500 * time.Millisecond
)

func (s *Server) bootstrapPlatformAdminIdentity(ctx context.Context) error {
	if s.identity == nil {
		return nil
	}
	email, password, ok := platformAdminCredentials()
	if !ok {
		return nil
	}
	deadline := time.Now().Add(platformAdminIdentityBootstrapTimeout)
	var err error
	for {
		err = s.identity.EnsurePlatformAdminAccount(ctx, email, password)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// EnsurePlatformAdminAccount only surfaces ErrIdentityNotFound when
		// Appwrite answered 404 on create/update (user-missing is handled
		// inside Ensure). During early Appwrite boot the Users API can still
		// return 404/5xx even though the container is reachable.
		if !errors.Is(err, ErrIdentityNotFound) && !isRetriableIdentityBootstrapError(err) {
			return err
		}
		if !time.Now().Before(deadline) {
			return err
		}
		log.Printf("platform admin identity bootstrap: retrying after %v", err)
		timer := time.NewTimer(platformAdminIdentityBootstrapRetry)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func isRetriableIdentityBootstrapError(err error) bool {
	if err == nil {
		return false
	}
	type statusCoder interface {
		GetStatusCode() int
	}
	var sc statusCoder
	if errors.As(err, &sc) {
		switch sc.GetStatusCode() {
		case http.StatusInternalServerError, http.StatusBadGateway,
			http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			return true
		default:
			return false
		}
	}
	// *url.Error implements net.Error; unwrap so malformed endpoints fail fast.
	for {
		var urlErr *url.Error
		if !errors.As(err, &urlErr) || urlErr.Err == nil || urlErr.Err == err {
			break
		}
		err = urlErr.Err
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return true
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "i/o timeout") ||
		strings.Contains(msg, "no such host") ||
		strings.Contains(msg, "temporary failure")
}

func (s *Server) ensurePlatformAdminOwnsOrganization(ctx context.Context, orgSlug, redirectURL string) (*IdentitySession, error) {
	session, err := s.platformAdminIdentitySession(ctx)
	if err != nil {
		return nil, err
	}
	currentUser, err := s.identity.GetCurrentUser(ctx, session.Secret)
	if err != nil {
		_ = s.identity.DeleteSession(ctx, session.Secret)
		return nil, err
	}
	memberships, err := s.identity.ListOrganizationMemberships(ctx, orgSlug)
	if err != nil {
		_ = s.identity.DeleteSession(ctx, session.Secret)
		return nil, err
	}
	for _, membership := range memberships {
		if currentUser.ID != "" && strings.TrimSpace(membership.UserID) == strings.TrimSpace(currentUser.ID) {
			if membership.IsOrgAdmin {
				return session, nil
			}
			if _, err := s.identity.UpdateOrganizationMembershipAsAdmin(ctx, orgSlug, membership.ID, membership.RoleSlugs, true); err != nil {
				_ = s.identity.DeleteSession(ctx, session.Secret)
				return nil, err
			}
			return session, nil
		}
		if strings.EqualFold(strings.TrimSpace(membership.Email), strings.TrimSpace(currentUser.Email)) {
			if membership.IsOrgAdmin {
				return session, nil
			}
			if _, err := s.identity.UpdateOrganizationMembershipAsAdmin(ctx, orgSlug, membership.ID, membership.RoleSlugs, true); err != nil {
				_ = s.identity.DeleteSession(ctx, session.Secret)
				return nil, err
			}
			return session, nil
		}
	}
	switch {
	case strings.TrimSpace(currentUser.ID) != "":
		if _, err := s.identity.AddOrganizationUserByIDAsAdmin(ctx, orgSlug, currentUser.ID, nil, true); err != nil {
			_ = s.identity.DeleteSession(ctx, session.Secret)
			return nil, err
		}
	case strings.TrimSpace(currentUser.Email) != "":
		if _, err := s.identity.InviteOrganizationUserAsAdmin(ctx, orgSlug, currentUser.Email, redirectURL, nil, true); err != nil {
			_ = s.identity.DeleteSession(ctx, session.Secret)
			return nil, err
		}
	default:
		_ = s.identity.DeleteSession(ctx, session.Secret)
		return nil, ErrIdentityUnauthorized
	}
	return session, nil
}

func (s *Server) readSession(r *http.Request) (*IdentitySession, error) {
	cookie, err := r.Cookie("attesta_session")
	if err != nil {
		return nil, err
	}
	sessionID := strings.TrimSpace(cookie.Value)
	if sessionID == "" {
		return nil, ErrIdentityUnauthorized
	}
	if isPlatformAdminSessionValue(sessionID) {
		session, _, ok := s.platformAdminSession()
		if ok {
			return session, nil
		}
		return nil, ErrIdentityUnauthorized
	}
	if s.identity == nil {
		return nil, ErrIdentityUnauthorized
	}
	session, err := s.identity.GetSession(r.Context(), sessionID)
	if err != nil {
		return nil, err
	}
	if session.ExpiresAt.Before(s.nowUTC()) {
		_ = s.identity.DeleteSession(r.Context(), sessionID)
		return nil, ErrIdentityUnauthorized
	}
	return &session, nil
}

func sessionSecretFromRequest(r *http.Request) (string, error) {
	cookie, err := r.Cookie("attesta_session")
	if err != nil {
		return "", err
	}
	secret := strings.TrimSpace(cookie.Value)
	if secret == "" {
		return "", ErrIdentityUnauthorized
	}
	return secret, nil
}

func (s *Server) currentUser(r *http.Request) (*AccountUser, *IdentitySession, error) {
	session, err := s.readSession(r)
	if err != nil {
		return nil, nil, err
	}
	if isPlatformAdminSessionValue(session.Secret) {
		if _, user, ok := s.platformAdminSession(); ok {
			return user, session, nil
		}
		return nil, nil, ErrIdentityUnauthorized
	}
	if s.identity == nil {
		return nil, nil, ErrIdentityUnauthorized
	}
	identityUser, err := s.identity.GetCurrentUser(r.Context(), session.Secret)
	if err != nil {
		return nil, nil, err
	}
	return s.accountUserFromIdentity(r.Context(), identityUser), session, nil
}

func (s *Server) requireAuthenticatedPage(w http.ResponseWriter, r *http.Request) (*AccountUser, *IdentitySession, bool) {
	if !s.enforceAuth {
		return &AccountUser{}, nil, true
	}
	user, session, err := s.currentUser(r)
	if err == nil {
		return user, session, true
	}
	target := "/login?next=" + url.QueryEscape(r.URL.RequestURI())
	http.Redirect(w, r, target, http.StatusSeeOther)
	return nil, nil, false
}

// redirectIfUnverifiedPage redirects authenticated users who may not leave the
// verification waiting path. Returns true if a response was written.
func (s *Server) redirectIfUnverifiedPage(w http.ResponseWriter, r *http.Request, user AccountUser) bool {
	if s.emailVerificationService().AllowsAppAccess(user) {
		return false
	}
	http.Redirect(w, r, emailVerificationPath(), http.StatusSeeOther)
	return true
}

func (s *Server) requireVerifiedPage(w http.ResponseWriter, r *http.Request) (*AccountUser, *IdentitySession, bool) {
	user, session, ok := s.requireAuthenticatedPage(w, r)
	if !ok {
		return nil, nil, false
	}
	if !s.enforceAuth {
		return user, session, true
	}
	if s.redirectIfUnverifiedPage(w, r, *user) {
		return nil, nil, false
	}
	return user, session, true
}

func (s *Server) requireAuthenticatedPost(w http.ResponseWriter, r *http.Request) (*AccountUser, *IdentitySession, bool) {
	if !s.enforceAuth {
		return &AccountUser{}, nil, true
	}
	user, session, err := s.currentUser(r)
	if err == nil {
		return user, session, true
	}
	http.Error(w, "unauthorized", http.StatusUnauthorized)
	return nil, nil, false
}

// denyIfUnverifiedPost rejects authenticated users who may not leave the
// verification waiting path. Returns true if a response was written.
func (s *Server) denyIfUnverifiedPost(w http.ResponseWriter, user AccountUser) bool {
	if s.emailVerificationService().AllowsAppAccess(user) {
		return false
	}
	http.Error(w, "email verification required", http.StatusForbidden)
	return true
}

func (s *Server) requireVerifiedPost(w http.ResponseWriter, r *http.Request) (*AccountUser, *IdentitySession, bool) {
	user, session, ok := s.requireAuthenticatedPost(w, r)
	if !ok {
		return nil, nil, false
	}
	if !s.enforceAuth {
		return user, session, true
	}
	if s.denyIfUnverifiedPost(w, *user) {
		return nil, nil, false
	}
	return user, session, true
}

func (s *Server) accountUserFromIdentity(ctx context.Context, identityUser IdentityUser) *AccountUser {
	_ = ctx
	roleSlugs := decodeIdentityRoleLabels(identityUser.Labels)
	if identityUser.IsOrgAdmin {
		roleSlugs = canonifyRoleSlugs(append(roleSlugs, "org-admin"))
	}
	user := &AccountUser{
		IdentityUserID: strings.TrimSpace(identityUser.ID),
		Email:          strings.TrimSpace(identityUser.Email),
		OrgSlug:        strings.TrimSpace(identityUser.OrgSlug),
		RoleSlugs:      roleSlugs,
		Status:         strings.TrimSpace(identityUser.Status),
		EmailVerified:  identityUser.EmailVerified,
	}
	if user.OrgSlug != "" {
		orgID := stableOrgObjectID(user.OrgSlug)
		user.OrgID = &orgID
	}
	if user.Status == "" {
		user.Status = "active"
	}
	return user
}

func attachmentMaxBytes() int64 {
	const defaultMaxBytes = int64(25 * 1024 * 1024)
	raw := strings.TrimSpace(os.Getenv("ATTACHMENT_MAX_BYTES"))
	if raw == "" {
		return defaultMaxBytes
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return defaultMaxBytes
	}
	return value
}

func completionFormMaxBytes() int64 {
	const overhead = int64(1 << 20)
	maxAttachmentBytes := attachmentMaxBytes()
	if maxAttachmentBytes > 1<<62 {
		return maxAttachmentBytes
	}
	return maxAttachmentBytes*4 + overhead
}

func organizationLogoMaxBytes() int64 {
	const defaultMaxBytes = int64(5 * 1024 * 1024)
	raw := strings.TrimSpace(os.Getenv("ORG_LOGO_MAX_BYTES"))
	if raw == "" {
		return defaultMaxBytes
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return defaultMaxBytes
	}
	return value
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}

func logRequestError(r *http.Request, err error, message string, args ...interface{}) {
	if err == nil {
		return
	}
	summary := fmt.Sprintf(message, args...)
	if r == nil {
		log.Printf("%s: %v", summary, err)
		return
	}
	path := ""
	if r.URL != nil {
		path = r.URL.Path
	}
	log.Printf("%s %s: %s: %v", r.Method, path, summary, err)
}

func logAndHTTPError(w http.ResponseWriter, r *http.Request, status int, userMessage string, err error, message string, args ...interface{}) {
	logRequestError(r, err, message, args...)
	http.Error(w, userMessage, status)
}

func (s *Server) logAndRenderPlatformAdminError(w http.ResponseWriter, r *http.Request, user *AccountUser, confirmation string, errs PlatformAdminErrors, err error, message string, args ...interface{}) {
	logRequestError(r, err, message, args...)
	s.renderPlatformAdmin(w, r, user, confirmation, errs)
}

func (s *Server) logAndRenderOrgAdminError(w http.ResponseWriter, r *http.Request, user *AccountUser, orgSlug, inviteLink string, errs OrgAdminErrors, err error, message string, args ...interface{}) {
	logRequestError(r, err, message, args...)
	s.renderOrgAdminWithErrors(w, r, user, orgSlug, inviteLink, errs)
}

func (s *Server) pageBase(body, workflowKey, workflowName string) PageBase {
	base := PageBase{
		Body:             body,
		BuildVersion:     s.buildVersion,
		ViteDevServer:    s.viteDevServer,
		TurnstileSiteKey: s.configuredTurnstileSiteKey(),
		WorkflowKey:      strings.TrimSpace(workflowKey),
		WorkflowName:     strings.TrimSpace(workflowName),
	}
	if base.WorkflowKey != "" {
		base.WorkflowPath = streamPath(base.WorkflowKey)
	}
	return base
}

func userIsOrgAdmin(user *AccountUser) bool {
	if user == nil {
		return false
	}
	if !containsRole(user.RoleSlugs, "org-admin") && !containsRole(user.RoleSlugs, "org_admin") {
		return false
	}
	return true
}

func userHasOrganizationContext(user *AccountUser) bool {
	if user == nil {
		return false
	}
	if user.OrgID == nil {
		return false
	}
	return strings.TrimSpace(user.OrgSlug) != ""
}

const (
	cerbosResourceCatalog              = "catalog"
	cerbosResourceFormataBuilder       = "formata_builder"
	cerbosResourceOrgAdminConsole      = "org_admin_console"
	cerbosResourcePlatformAdminConsole = "platform_admin_console"

	cerbosActionAccess = "access"
	cerbosActionEdit   = "edit"
	cerbosActionPurge  = "purge_history"
	cerbosActionSave   = "save"
	cerbosActionView   = "view"
)

func (s *Server) authorizeUserAction(ctx context.Context, user *AccountUser, resourceKind, resourceID string, resourceAttr map[string]interface{}, action string) (bool, error) {
	if user == nil {
		return false, nil
	}
	if s == nil || s.authorizer == nil {
		return false, errors.New("authorizer unavailable")
	}
	return s.authorizer.CanAccess(ctx, user, resourceKind, resourceID, resourceAttr, action)
}

func (s *Server) canAccessPlatformAdminConsole(ctx context.Context, user *AccountUser) (bool, error) {
	return s.authorizeUserAction(ctx, user, cerbosResourcePlatformAdminConsole, "platform-admin-console", nil, cerbosActionAccess)
}

func (s *Server) canAccessOrgAdminConsole(ctx context.Context, user *AccountUser) (bool, error) {
	return s.authorizeUserAction(ctx, user, cerbosResourceOrgAdminConsole, "org-admin-console", map[string]interface{}{
		"orgSlug": strings.TrimSpace(user.OrgSlug),
	}, cerbosActionAccess)
}

func (s *Server) canViewCatalog(ctx context.Context, user *AccountUser) (bool, error) {
	return s.authorizeUserAction(ctx, user, cerbosResourceCatalog, "public-catalog", nil, cerbosActionView)
}

func (s *Server) canViewFormataBuilder(ctx context.Context, user *AccountUser) (bool, error) {
	return s.canAccessFormataBuilder(ctx, user, cerbosActionView)
}

func (s *Server) canSaveFormataBuilder(ctx context.Context, user *AccountUser) (bool, error) {
	return s.canAccessFormataBuilder(ctx, user, cerbosActionSave)
}

// canAccessFormataBuilder gates Formata view/save: unaffiliated users are denied
// before Cerbos; platform admins skip the affiliation check (empty OrgSlug is OK).
func (s *Server) canAccessFormataBuilder(ctx context.Context, user *AccountUser, action string) (bool, error) {
	if user == nil {
		return false, nil
	}
	if !user.IsPlatformAdmin && !s.affiliationService().IsAffiliated(identityUserForAffiliation(user)) {
		return false, nil
	}
	return s.authorizeUserAction(ctx, user, cerbosResourceFormataBuilder, "formata-builder", nil, action)
}

func (s *Server) canEditStream(ctx context.Context, user *AccountUser, workflowKey string, createdByUserID string, hasProcesses bool) (bool, error) {
	return s.authorizeUserAction(ctx, user, "stream", strings.TrimSpace(workflowKey), map[string]interface{}{
		"workflowKey":     strings.TrimSpace(workflowKey),
		"createdByUserId": strings.TrimSpace(createdByUserID),
		"hasProcesses":    hasProcesses,
	}, cerbosActionEdit)
}

func (s *Server) canPurgeWorkflowData(ctx context.Context, user *AccountUser, workflowKey string) (bool, error) {
	return s.authorizeUserAction(ctx, user, "stream", strings.TrimSpace(workflowKey), map[string]interface{}{
		"workflowKey": strings.TrimSpace(workflowKey),
	}, cerbosActionPurge)
}

func logCapabilityCheckError(err error, message string, args ...interface{}) {
	if err == nil {
		return
	}
	log.Printf(message+": %v", append(args, err)...)
}

func (s *Server) pageBaseForUser(user *AccountUser, body, workflowKey, workflowName string) PageBase {
	base := s.pageBase(body, workflowKey, workflowName)
	if user == nil {
		return base
	}
	base.UserEmail = strings.TrimSpace(user.Email)
	base.IsPlatformAdmin = user.IsPlatformAdmin
	base.ShowLogout = s.enforceAuth
	showAdminLink, err := s.canAccessPlatformAdminConsole(context.Background(), user)
	if err != nil {
		logCapabilityCheckError(err, "cerbos check failed for platform admin navigation")
	}
	base.ShowAdminLink = showAdminLink
	showMyOrg, orgErr := s.canAccessOrgAdminConsole(context.Background(), user)
	if orgErr != nil {
		logCapabilityCheckError(orgErr, "cerbos check failed for organization navigation")
	}
	base.ShowMyOrgLink = showMyOrg
	s.populateAccountSettings(&base, user)
	s.populateAttention(&base, user)
	return base
}

func deriveProcessStatus(def WorkflowDef, process *Process) string {
	if process == nil {
		return processStatusActive
	}
	if process.Termination != nil {
		return processStatusTerminated
	}
	status := strings.TrimSpace(process.Status)
	if status == "" {
		status = processStatusActive
	}
	if status == processStatusTerminated {
		return processStatusTerminated
	}
	if status != processStatusDone && isProcessDone(def, process) {
		status = processStatusDone
	}
	return status
}

func isProcessClosed(def WorkflowDef, process *Process) bool {
	if process == nil {
		return false
	}
	status := strings.TrimSpace(process.Status)
	return status == processStatusDone || status == processStatusTerminated || process.Termination != nil || isProcessDone(def, process)
}

func processStatusLabel(status string) string {
	switch strings.TrimSpace(status) {
	case "all":
		return "All"
	case processStatusTerminated:
		return "TERMINATED"
	default:
		return strings.TrimSpace(status)
	}
}

func formataStreamCreatorID(stream FormataBuilderStream) string {
	if trimmed := strings.TrimSpace(stream.CreatedByUserID); trimmed != "" {
		return trimmed
	}
	return strings.TrimSpace(stream.UpdatedByUserID)
}

func homePickerMessage(r *http.Request, key string) string {
	if r == nil || r.URL == nil {
		return ""
	}
	return strings.TrimSpace(r.URL.Query().Get(key))
}

func (s *Server) selectedWorkflowUnvalidated(r *http.Request) (string, RuntimeConfig, error) {
	if value := r.Context().Value(workflowContextKey{}); value != nil {
		if selected, ok := value.(workflowContextValue); ok {
			return selected.Key, selected.Cfg, nil
		}
	}
	cfg, err := s.runtimeConfig()
	if err != nil {
		return "", RuntimeConfig{}, err
	}
	return s.defaultWorkflowKey(), cfg, nil
}

func (s *Server) selectedWorkflow(r *http.Request) (string, RuntimeConfig, error) {
	key, cfg, err := s.selectedWorkflowUnvalidated(r)
	if err != nil {
		return "", RuntimeConfig{}, err
	}
	if err := s.validateWorkflowRefs(r.Context(), cfg); err != nil {
		return "", RuntimeConfig{}, err
	}
	return key, cfg, nil
}

func (s *Server) selectedWorkflowOrRedirectHome(w http.ResponseWriter, r *http.Request) (string, RuntimeConfig, bool) {
	workflowKey, cfg, err := s.selectedWorkflow(r)
	if err == nil {
		return workflowKey, cfg, true
	}

	var validationErr *WorkflowRefValidationError
	if errors.As(err, &validationErr) {
		if fallbackKey, _, fallbackErr := s.selectedWorkflowUnvalidated(r); fallbackErr == nil && strings.TrimSpace(fallbackKey) != "" {
			redirectWorkflowHomeWithMessage(w, r, fallbackKey, validationErr.Error())
			return "", RuntimeConfig{}, false
		}
	}

	http.Error(w, err.Error(), http.StatusInternalServerError)
	return "", RuntimeConfig{}, false
}

func (s *Server) validateWorkflowRefs(ctx context.Context, cfg RuntimeConfig) error {
	if cfg.isOrgKind() {
		return nil
	}
	if s == nil || s.identity == nil {
		return nil
	}
	if !s.enforceAuth {
		return nil
	}
	if len(cfg.Organizations) == 0 && len(cfg.Roles) == 0 {
		return nil
	}

	messages := []string{}
	orgs, err := s.identity.ListOrganizations(ctx)
	if err != nil {
		return err
	}
	orgsBySlug := make(map[string]IdentityOrg, len(orgs))
	for _, org := range orgs {
		orgsBySlug[strings.TrimSpace(org.Slug)] = org
	}
	yamlOrgs := map[string]struct{}{}
	for _, org := range cfg.Organizations {
		slug := strings.TrimSpace(org.Slug)
		if slug == "" {
			continue
		}
		yamlOrgs[slug] = struct{}{}
		if _, ok := orgsBySlug[slug]; !ok {
			messages = append(messages, "missing organization slug "+slug)
		}
	}

	yamlRolesByOrg := map[string]map[string]struct{}{}
	yamlRoleOrgs := map[string][]string{}
	for _, role := range cfg.Roles {
		orgSlug := strings.TrimSpace(role.OrgSlug)
		roleSlug := strings.TrimSpace(role.Slug)
		if orgSlug == "" || roleSlug == "" {
			continue
		}
		if _, ok := yamlRolesByOrg[orgSlug]; !ok {
			yamlRolesByOrg[orgSlug] = map[string]struct{}{}
		}
		yamlRolesByOrg[orgSlug][roleSlug] = struct{}{}
		orgs := yamlRoleOrgs[roleSlug]
		foundOrg := false
		for _, existingOrg := range orgs {
			if existingOrg == orgSlug {
				foundOrg = true
				break
			}
		}
		if !foundOrg {
			yamlRoleOrgs[roleSlug] = append(orgs, orgSlug)
		}
		org, ok := orgsBySlug[orgSlug]
		if !ok || !identityOrgHasRole(org, roleSlug) {
			messages = append(messages, "missing role slug "+orgSlug+"/"+roleSlug)
		}
	}

	for _, step := range cfg.Workflow.Steps {
		stepOrg := strings.TrimSpace(step.OrganizationSlug)
		if stepOrg != "" {
			if _, ok := yamlOrgs[stepOrg]; !ok {
				messages = append(messages, "step "+step.StepID+" references organization not in yaml: "+stepOrg)
			}
		}
		for _, sub := range step.Substep {
			roles := sub.Roles
			if len(roles) == 0 && strings.TrimSpace(sub.Role) != "" {
				roles = []string{strings.TrimSpace(sub.Role)}
			}
			if len(roles) == 0 {
				messages = append(messages, "substep "+sub.SubstepID+" has no roles")
				continue
			}
			for _, roleSlug := range roles {
				trimmedRole := strings.TrimSpace(roleSlug)
				if stepOrg != "" {
					if _, ok := yamlRolesByOrg[stepOrg][trimmedRole]; !ok {
						if len(yamlRoleOrgs[trimmedRole]) == 0 {
							messages = append(messages, "substep "+sub.SubstepID+" references role not in yaml: "+trimmedRole)
						} else {
							messages = append(messages, "substep "+sub.SubstepID+" role "+trimmedRole+" not in step organization "+stepOrg)
						}
						continue
					}
					if !identityOrgHasRole(orgsBySlug[stepOrg], trimmedRole) {
						messages = append(messages, "missing role slug "+stepOrg+"/"+trimmedRole)
					}
					continue
				}

				roleOrgs := yamlRoleOrgs[trimmedRole]
				if len(roleOrgs) == 0 {
					messages = append(messages, "substep "+sub.SubstepID+" references role not in yaml: "+trimmedRole)
					continue
				}
				foundRole := false
				for _, orgSlug := range roleOrgs {
					if identityOrgHasRole(orgsBySlug[orgSlug], trimmedRole) {
						foundRole = true
						break
					}
				}
				if !foundRole {
					messages = append(messages, "missing role slug "+roleOrgs[0]+"/"+trimmedRole)
				}
			}
		}
	}

	if len(messages) == 0 {
		return nil
	}
	return &WorkflowRefValidationError{Messages: dedupeStrings(messages)}
}

func dedupeStrings(items []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}

func normalizeHomeSortKey(value string) string {
	switch value {
	case "time_asc", "time_desc", "progress_asc", "progress_desc", "status":
		return value
	default:
		return "time_desc"
	}
}

func normalizeHomeStatusFilter(value string) string {
	switch strings.TrimSpace(strings.ToLower(value)) {
	case "all", "available", processStatusActive, processStatusDone, processStatusTerminated:
		return strings.TrimSpace(strings.ToLower(value))
	default:
		return "all"
	}
}

func homeProcessStatuses() []string {
	return []string{"all", "available", processStatusActive, processStatusDone, processStatusTerminated}
}

func homeProcessStatusCopy(status string) (navAriaLabel, navTitle, heading, emptyMessage, paginationAriaLabel string) {
	switch strings.TrimSpace(status) {
	case "all":
		return "All streams", "All stream instances", "All stream instances", "No instances", "All stream instances pagination"
	case "available":
		return "Available streams", "Streams waiting for your input", "Available stream instances", "No available instances", "Available stream instances pagination"
	case processStatusActive:
		return "Active streams", "Streams waiting for someone else input", "Active stream instances", "No active instances", "Active stream instances pagination"
	case processStatusDone:
		return "Completed streams", "Streams completed successfully", "Done stream instances", "No completed instances", "Done stream instances pagination"
	case processStatusTerminated:
		return "Terminated streams", "Streams terminated before completion", "Terminated stream instances", "No terminated instances", "Terminated stream instances pagination"
	default:
		label := processStatusLabel(status)
		return label, label, label, "No " + label + " instances", label + " stream instances pagination"
	}
}

func homePaginationURL(workflowPath, filter, sort string, page int) string {
	values := url.Values{}
	filter = normalizeHomeStatusFilter(filter)
	if filter != "all" {
		values.Set("filter", filter)
	}
	sort = normalizeHomeSortKey(sort)
	if sort != "time_desc" {
		values.Set("sort", sort)
	}
	if page > 1 {
		values.Set("page", strconv.Itoa(page))
	}
	target := strings.TrimRight(workflowPath, "/") + "/"
	if encoded := values.Encode(); encoded != "" {
		target += "?" + encoded
	}
	return target
}

func homeProcessesByStatus(processes []StreamInstanceCard) map[string][]StreamInstanceCard {
	byStatus := make(map[string][]StreamInstanceCard, len(homeProcessStatuses()))
	for _, process := range processes {
		byStatus[process.Status] = append(byStatus[process.Status], process)
	}
	return byStatus
}

func homeProcessItemsForStatus(processes []StreamInstanceCard, byStatus map[string][]StreamInstanceCard, status string) []StreamInstanceCard {
	if status == "all" {
		return append([]StreamInstanceCard(nil), processes...)
	}
	items := byStatus[status]
	if len(items) == 0 {
		return nil
	}
	return append([]StreamInstanceCard(nil), items...)
}

func buildHomeProcessGroupForStatus(workflowPath string, processes []StreamInstanceCard, byStatus map[string][]StreamInstanceCard, status, sortKey string, page int) ProcessStatusGroup {
	sortKey = normalizeHomeSortKey(sortKey)
	items := homeProcessItemsForStatus(processes, byStatus, status)
	sortHomeProcessList(items, sortKey)
	currentPage := normalizeHomePage(page, len(items))
	totalPages := 1
	if len(items) > 0 {
		totalPages = (len(items) + homeProcessesPerPage - 1) / homeProcessesPerPage
	}
	start := (currentPage - 1) * homeProcessesPerPage
	end := min(start+homeProcessesPerPage, len(items))
	pagedItems := items
	if start < len(items) {
		pagedItems = items[start:end]
	} else if len(items) > 0 {
		pagedItems = items[:0]
	}
	pageLinks := make([]PaginationLink, 0, totalPages)
	panelID := "stream-section-" + status
	for pageNum := 1; pageNum <= totalPages; pageNum++ {
		pageLinks = append(pageLinks, PaginationLink{
			Page:      pageNum,
			URL:       homePaginationURL(workflowPath, status, sortKey, pageNum),
			IsCurrent: pageNum == currentPage,
		})
	}
	previousPage := max(currentPage-1, 1)
	nextPage := min(currentPage+1, totalPages)
	var sortFields []QueryInput
	if status != "all" {
		sortFields = []QueryInput{{Name: "filter", Value: status}}
	}
	navAriaLabel, navTitle, heading, emptyMessage, paginationAriaLabel := homeProcessStatusCopy(status)
	previousURL := homePaginationURL(workflowPath, status, sortKey, previousPage)
	nextURL := homePaginationURL(workflowPath, status, sortKey, nextPage)
	hasPreviousPage := currentPage > 1
	hasNextPage := currentPage < totalPages
	return ProcessStatusGroup{
		Status:       status,
		Label:        processStatusLabel(status),
		NavAriaLabel: navAriaLabel,
		NavTitle:     navTitle,
		Heading:      heading,
		EmptyMessage: emptyMessage,
		PanelID:      panelID,
		Sort:         sortKey,
		SortFields:   sortFields,
		TotalCount:   len(items),
		CurrentPage:  currentPage,
		TotalPages:   totalPages,
		Pagination: PaginationView{
			AriaLabel:       paginationAriaLabel,
			Inline:          true,
			Links:           pageLinks,
			HasPreviousPage: hasPreviousPage,
			HasNextPage:     hasNextPage,
			PreviousURL:     previousURL,
			NextURL:         nextURL,
			HxTarget:        "#stream-dashboard-results",
			HxSelect:        "#stream-dashboard-results",
			PushURL:         true,
		},
		Processes: pagedItems,
	}
}

func buildHomeFilterOptions(processes []StreamInstanceCard) []ProcessStatusGroup {
	byStatus := homeProcessesByStatus(processes)
	groups := make([]ProcessStatusGroup, 0, len(homeProcessStatuses()))
	for _, status := range homeProcessStatuses() {
		navAriaLabel, navTitle, _, _, _ := homeProcessStatusCopy(status)
		groups = append(groups, ProcessStatusGroup{
			Status:       status,
			Label:        processStatusLabel(status),
			NavAriaLabel: navAriaLabel,
			NavTitle:     navTitle,
			PanelID:      "stream-section-" + status,
			TotalCount:   len(homeProcessItemsForStatus(processes, byStatus, status)),
		})
	}
	return groups
}

func buildHomeActiveProcessGroup(workflowPath string, processes []StreamInstanceCard, statusFilter, sortKey string, page int) ProcessStatusGroup {
	byStatus := homeProcessesByStatus(processes)
	return buildHomeProcessGroupForStatus(workflowPath, processes, byStatus, normalizeHomeStatusFilter(statusFilter), sortKey, page)
}

func buildHomeProcessGroups(workflowPath string, processes []StreamInstanceCard, sortKey string, page int) []ProcessStatusGroup {
	byStatus := homeProcessesByStatus(processes)
	groups := make([]ProcessStatusGroup, 0, len(homeProcessStatuses()))
	for _, status := range homeProcessStatuses() {
		groups = append(groups, buildHomeProcessGroupForStatus(workflowPath, processes, byStatus, status, sortKey, page))
	}
	return groups
}

func countWorkflowSubsteps(def WorkflowDef) int {
	count := 0
	for _, step := range sortedSteps(def) {
		count += len(step.Substep)
	}
	return count
}

func processProgressStats(def WorkflowDef, process *Process) (doneCount int, lastDoneAt time.Time, lastDigestShort string) {
	if process == nil {
		return 0, time.Time{}, ""
	}
	var latest time.Time
	first := true
	for _, sub := range orderedSubsteps(def) {
		progress, ok := process.Progress[sub.SubstepID]
		if !ok || progress.State != "done" {
			continue
		}
		doneCount++
		if progress.DoneAt == nil {
			continue
		}
		if first || progress.DoneAt.After(latest) {
			latest = *progress.DoneAt
			first = false
			digest := ""
			if progress.Data != nil {
				digest = digestPayload(progress.Data)
			}
			if len(digest) > 12 {
				digest = digest[:12]
			}
			lastDigestShort = digest
		}
	}
	if !first {
		lastDoneAt = latest
	}
	return doneCount, lastDoneAt, lastDigestShort
}

func sortHomeProcessList(items []StreamInstanceCard, sortKey string) {
	switch sortKey {
	case "time_asc":
		sort.Slice(items, func(i, j int) bool { return items[i].CreatedAtTime.Before(items[j].CreatedAtTime) })
	case "progress_asc":
		sort.Slice(items, func(i, j int) bool {
			if items[i].Percent == items[j].Percent {
				return items[i].CreatedAtTime.After(items[j].CreatedAtTime)
			}
			return items[i].Percent < items[j].Percent
		})
	case "progress_desc":
		sort.Slice(items, func(i, j int) bool {
			if items[i].Percent == items[j].Percent {
				return items[i].CreatedAtTime.After(items[j].CreatedAtTime)
			}
			return items[i].Percent > items[j].Percent
		})
	case "status":
		sort.Slice(items, func(i, j int) bool {
			if items[i].Status == items[j].Status {
				if items[i].Percent == items[j].Percent {
					return items[i].CreatedAtTime.After(items[j].CreatedAtTime)
				}
				return items[i].Percent > items[j].Percent
			}
			leftRank := homeProcessStatusRank(items[i].Status)
			rightRank := homeProcessStatusRank(items[j].Status)
			if leftRank != rightRank {
				return leftRank < rightRank
			}
			return items[i].Status < items[j].Status
		})
	default:
		sort.Slice(items, func(i, j int) bool { return items[i].CreatedAtTime.After(items[j].CreatedAtTime) })
	}
}

func homeProcessStatusRank(status string) int {
	switch strings.TrimSpace(status) {
	case "available":
		return 0
	case "active":
		return 1
	default:
		return 2
	}
}

func redirectHomeWithMessage(w http.ResponseWriter, r *http.Request, key, message string) {
	target := appHomePath
	trimmedKey := strings.TrimSpace(key)
	trimmedMessage := strings.TrimSpace(message)
	if trimmedKey != "" && trimmedMessage != "" {
		target += "?" + url.Values{trimmedKey: []string{trimmedMessage}}.Encode()
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func redirectWorkflowHomeWithMessage(w http.ResponseWriter, r *http.Request, workflowKey, message string) {
	target := streamPath(workflowKey) + "/"
	trimmedMessage := strings.TrimSpace(message)
	if trimmedMessage != "" {
		target += "?" + url.Values{"error": []string{trimmedMessage}}.Encode()
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

const (
	toastErrorQueryKey      = "toast_error"
	errInstanceNameRequired = "Instance name is required"
)

func toastErrorMessage(r *http.Request) string {
	return homePickerMessage(r, toastErrorQueryKey)
}

// safeReturnPath accepts same-origin absolute paths only (rejects protocol-relative //…).
func safeReturnPath(raw, fallback string) string {
	next := strings.TrimSpace(raw)
	if next == "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") {
		return fallback
	}
	if strings.ContainsAny(next, " \t\r\n") {
		return fallback
	}
	return next
}

func redirectWithToastError(w http.ResponseWriter, r *http.Request, returnPath, message string) {
	trimmedMessage := strings.TrimSpace(message)
	fallback := appHomePath
	target := safeReturnPath(returnPath, fallback)
	u, err := url.Parse(target)
	if err != nil || strings.TrimSpace(u.Path) == "" {
		u = &url.URL{Path: fallback}
	}
	if trimmedMessage != "" {
		q := u.Query()
		q.Set(toastErrorQueryKey, trimmedMessage)
		u.RawQuery = q.Encode()
	}
	http.Redirect(w, r, u.String(), http.StatusSeeOther)
}

func (s *Server) handlePublicHome(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	base := s.pageBase("public_home_body", "", "")
	var user *AccountUser
	signedIn := false
	if u, _, err := s.currentUser(r); err == nil {
		user = u
		base = s.pageBaseForUser(user, "public_home_body", "", "")
		signedIn = true
	}
	base.ToastError = toastErrorMessage(r)
	categories, err := loadTaxonomyTree(r.Context(), s.store)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	cat, sub := resolvePublicHomeSelection(categories, r.URL.Query().Get("category"), r.URL.Query().Get("subCategory"))
	streams, err := s.publicStreamCardsForPath(r.Context(), cat, sub, user)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	view := struct {
		PageBase
		Sidebar       CategorySidebarView
		StreamResults PublicHomeStreamResultsView
	}{
		PageBase:      base,
		Sidebar:       buildPublicHomeCategories(categories, cat, sub),
		StreamResults: buildPublicHomeStreamResultsView(categories, cat, sub, streams, publicHomeCreateStreamHref(signedIn)),
	}
	if err := s.tmpl.ExecuteTemplate(w, "public_home.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func organizationInitials(name string) string {
	runes := []rune(strings.TrimSpace(name))
	if len(runes) == 0 {
		return ""
	}
	if len(runes) == 1 {
		return strings.ToUpper(string(runes))
	}
	return strings.ToUpper(string(runes[:2]))
}

func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSpace(r.URL.Path)
	if path != appHomePath && path != appHomePath+"/" {
		http.NotFound(w, r)
		return
	}
	user, _, ok := s.requireVerifiedPage(w, r)
	if !ok {
		return
	}
	if s.enforceAuth && !user.IsPlatformAdmin {
		if landing := s.verifiedLandingPath(user, ""); landing != appHomePath {
			http.Redirect(w, r, pathWithNotice(landing, requestNotice(r)), http.StatusSeeOther)
			return
		}
	}
	showCreateStream, authErr := s.canViewFormataBuilder(r.Context(), user)
	if authErr != nil {
		logRequestError(r, authErr, "cerbos check failed for formata builder card")
	}
	var discoveryStreams []ManagedPublicStreamCardView
	var discoveryCatalog *StreamTaxonomyCatalogView
	if !user.IsPlatformAdmin {
		items, err := s.listDiscoveryStreams(r.Context(), user)
		if err != nil {
			logRequestError(r, err, "list discovery streams")
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		discoveryStreams, err = s.buildDiscoveryManagedCards(r.Context(), user, items, appHomePath)
		if err != nil {
			logRequestError(r, err, "build discovery stream cards")
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if candidates, ok := prepareDiscoveryTaxonomyCandidates(items, discoveryStreams); ok {
			var categories []TaxonomyCategoryNode
			if s.store != nil {
				categories, err = loadTaxonomyTree(r.Context(), s.store)
				if err != nil {
					logRequestError(r, err, "load discovery taxonomy")
					http.Error(w, "internal error", http.StatusInternalServerError)
					return
				}
			}
			catalog, wrotePartial := s.buildAndWriteStreamTaxonomyCatalog(w, r, streamTaxonomyCatalogSpec{
				ID:              homeDiscoveryCatalogTargetID,
				FormID:          "home-stream-discovery-filter",
				Action:          appHomePath,
				ResultsID:       homeDiscoveryResultsTargetID,
				CatalogTemplate: "home_stream_discovery_catalog",
				EmptyHint:       "No streams in your organization's discovery set match these filters.",
			}, categories, candidates)
			if wrotePartial {
				return
			}
			discoveryCatalog = &catalog
		}
	}
	pendingJoins, joinErr := s.joinAttentionRows(r.Context(), user)
	if joinErr != nil {
		logRequestError(r, joinErr, "load join attention for home")
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	pendingStreams, streamErr := s.streamAttentionRows(r.Context(), user)
	if streamErr != nil {
		logRequestError(r, streamErr, "load stream attention for home")
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	upcomingStreams, upcomingErr := s.upcomingStreamRows(r.Context(), user)
	if upcomingErr != nil {
		logRequestError(r, upcomingErr, "load upcoming streams for home")
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	var pendingOrgCreation []PlatformAdminOrgCreationRequestRow
	if user.IsPlatformAdmin {
		pendingOrgCreation = platformAdminOrgCreationRequestRows(r.Context(), s)
	}
	yourTurnBand := buildMyHomeYourTurnBand(pendingStreams, 1)
	upcomingBand := buildMyHomeUpcomingBand(upcomingStreams, 1)
	joinRequestsBand := buildMyHomeJoinRequestsBand(pendingJoins, 1)
	orgCreationBand := buildMyHomeOrgCreationBand(pendingOrgCreation, 1)
	base := s.pageBaseForUser(user, "home_picker_body", "", "")
	base.ToastError = toastErrorMessage(r)
	view := HomeWorkflowPickerView{
		PageBase:                   base,
		DiscoveryStreams:           discoveryStreams,
		DiscoveryCatalog:           discoveryCatalog,
		ShowCreateStream:           showCreateStream && authErr == nil,
		PendingJoinRequests:        joinRequestsBand.PendingJoinRequests,
		PendingStreamActions:       yourTurnBand.PendingStreamActions,
		UpcomingStreams:            upcomingBand.UpcomingStreams,
		YourTurnBand:               yourTurnBand,
		UpcomingBand:               upcomingBand,
		JoinRequestsBand:           joinRequestsBand,
		OrgCreationBand:            orgCreationBand,
		PendingOrgCreationRequests: orgCreationBand.PendingOrgCreationRequests,
		Error:                      homePickerMessage(r, "error"),
		Confirmation:               homePickerMessage(r, "confirmation"),
	}
	if msg := emailVerifiedSuccessMessage(requestNotice(r)); msg != "" {
		view.Confirmation = msg
	}
	if err := s.tmpl.ExecuteTemplate(w, "home.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handleMyRoutes(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.requireVerifiedPage(w, r); !ok {
		return
	}
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/my"), "/")
	switch {
	case rest == "":
		s.handleHome(w, cloneRequestWithPath(r, appHomePath))
		return
	case rest == "streams" || strings.HasPrefix(rest, "streams/"):
		s.handleStreamRoutes(w, cloneRequestWithPath(r, "/"+rest))
		return
	case rest == "organization" || strings.HasPrefix(rest, "organization/"):
		s.handleOrganizationRoutes(w, cloneRequestWithPath(r, "/"+rest))
		return
	case rest == "onboarding" || strings.HasPrefix(rest, "onboarding/"):
		s.handleOnboardingRoutes(w, cloneRequestWithPath(r, "/"+rest))
		return
	case rest == "leave-organization":
		s.handleLeaveOrganization(w, r)
		return
	default:
		if band, ok := myHomeBandRest(rest); ok {
			switch band {
			case "your-turn":
				s.handleMyHomeYourTurn(w, r)
			case "upcoming":
				s.handleMyHomeUpcoming(w, r)
			case "join-requests":
				s.handleMyHomeJoinRequests(w, r)
			case "org-creation":
				s.handleMyHomeOrgCreation(w, r)
			}
			return
		}
		http.NotFound(w, r)
	}
}

func (s *Server) handleOrganizationRoutes(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/organization")
	switch {
	case path == "" || path == "/":
		s.handleOrganizationRoot(w, r)
	case path == "/profile" || path == "/profile/":
		s.handleOrgAdminPage(w, r)
	case path == "/roles" || path == "/roles/":
		s.handleOrgAdminRoles(w, r)
	case path == "/members" || path == "/members/":
		s.handleOrgAdminPage(w, r)
	case path == "/users" || path == "/users/":
		s.handleOrgAdminUsers(w, r)
	case strings.HasPrefix(path, "/logo/"):
		s.handleOrgAdminLogo(w, cloneRequestWithPath(r, path))
	case path == "/formata-builder" || strings.HasPrefix(path, "/formata-builder/"):
		suffix := strings.TrimPrefix(path, "/formata-builder")
		s.handleOrgAdminFormataBuilder(w, cloneRequestWithPath(r, organizationPath("formata-builder"+suffix)))
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handleAbout(w http.ResponseWriter, r *http.Request) {
	http.NotFound(w, r)
}

const swaggerUIPage = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Attesta API Docs</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css">
  <style>
    html, body { margin: 0; padding: 0; }
    #swagger-ui { min-height: 100vh; }
  </style>
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    window.ui = SwaggerUIBundle({
      url: '/docs/openapi3.json',
      dom_id: '#swagger-ui',
      deepLinking: true
    });
  </script>
</body>
</html>`

func (s *Server) handleDocs(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/docs":
		http.Redirect(w, r, "/docs/", http.StatusMovedPermanently)
		return
	case "/docs/":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, swaggerUIPage)
		return
	case "/docs/openapi3.json":
		s.serveOpenAPIFile(w, r, "openapi3.json", "application/json; charset=utf-8")
		return
	case "/docs/openapi3.yaml":
		s.serveOpenAPIFile(w, r, "openapi3.yaml", "application/yaml; charset=utf-8")
		return
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handlePublicCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if _, ok := s.requireCatalogAccessAPI(w, r); !ok {
		return
	}
	if s == nil || s.identity == nil {
		http.Error(w, "catalog not configured", http.StatusInternalServerError)
		return
	}

	organizations, err := s.identity.ListOrganizations(r.Context())
	if err != nil {
		http.Error(w, "failed to list organizations", http.StatusInternalServerError)
		return
	}

	response := PublicCatalogResponse{
		Organizations: make([]PublicCatalogOrganization, 0, len(organizations)),
		Roles:         []PublicCatalogRole{},
	}
	for _, org := range organizations {
		orgSlug := strings.TrimSpace(org.Slug)
		if orgSlug == "" {
			continue
		}
		response.Organizations = append(response.Organizations, PublicCatalogOrganization{
			Name: strings.TrimSpace(org.Name),
			Slug: orgSlug,
		})

		for _, role := range org.Roles {
			if canonifySlug(role.Slug) == "org-admin" {
				continue
			}
			response.Roles = append(response.Roles, PublicCatalogRole{
				OrgSlug: orgSlug,
				Name:    strings.TrimSpace(role.Name),
				Slug:    strings.TrimSpace(role.Slug),
				Palette: resolveRolePalette(role),
			})
		}
	}
	sort.Slice(response.Organizations, func(i, j int) bool {
		if response.Organizations[i].Name == response.Organizations[j].Name {
			return response.Organizations[i].Slug < response.Organizations[j].Slug
		}
		return response.Organizations[i].Name < response.Organizations[j].Name
	})
	sort.Slice(response.Roles, func(i, j int) bool {
		if response.Roles[i].OrgSlug != response.Roles[j].OrgSlug {
			return response.Roles[i].OrgSlug < response.Roles[j].OrgSlug
		}
		if response.Roles[i].Name != response.Roles[j].Name {
			return response.Roles[i].Name < response.Roles[j].Name
		}
		return response.Roles[i].Slug < response.Roles[j].Slug
	})

	categories, err := loadTaxonomyTree(r.Context(), s.store)
	if err != nil {
		http.Error(w, "failed to load taxonomy", http.StatusInternalServerError)
		return
	}
	response.Categories = categories

	writeJSON(w, response)
}

func (s *Server) requireCatalogAccessAPI(w http.ResponseWriter, r *http.Request) (*AccountUser, bool) {
	user, _, ok := s.requireVerifiedPost(w, r)
	if !ok {
		return nil, false
	}
	allowed, err := s.canViewCatalog(r.Context(), user)
	if err != nil {
		logAndHTTPError(w, r, http.StatusBadGateway, "cerbos check failed", err, "cerbos check failed for public catalog")
		return nil, false
	}
	if !allowed {
		http.Error(w, "forbidden", http.StatusForbidden)
		return nil, false
	}
	return user, true
}

func (s *Server) newMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("../web/dist"))))
	mux.HandleFunc("/docs", s.handleDocs)
	mux.HandleFunc("/docs/", s.handleDocs)
	mux.HandleFunc("/about", s.handleAbout)
	mux.HandleFunc("/api/catalog", s.handlePublicCatalog)
	orgHTTP := s.orgAPI()
	mux.Handle("/api/org/domain", orgHTTP)
	mux.Handle("/api/org/task-form", orgHTTP)
	mux.Handle("/api/org/task-recap", orgHTTP)
	mux.Handle("/api/org/commit", orgHTTP)
	mux.Handle("/api/org/qr-resolve", orgHTTP)
	mux.Handle("/api/org/streams", orgHTTP)
	mux.Handle("/api/org/timeline", orgHTTP)
	mux.Handle("/api/org/passports", orgHTTP)
	mux.Handle("/api/org/events", orgHTTP)
	mux.Handle("/api/org/artifacts/", orgHTTP)
	mux.HandleFunc("/01/", s.handleDigitalLinkDPP)
	mux.HandleFunc("/login", s.handleLogin)
	mux.HandleFunc("/signup", s.handleSignup)
	mux.HandleFunc("/logout", s.handleLogout)
	mux.HandleFunc("/verify", s.handleEmailVerificationWaiting)
	mux.HandleFunc("/verify/confirm", s.handleEmailVerificationConfirm)
	mux.HandleFunc("/admin", s.handleAdminRoot)
	mux.HandleFunc("/admin/{$}", s.handleAdminRoot)
	mux.HandleFunc("/admin/organizations", s.handleAdminOrgs)
	mux.HandleFunc("/admin/organizations/", s.handleAdminOrgs)
	mux.HandleFunc("/admin/streams", s.handleAdminStreams)
	mux.HandleFunc("/admin/categories", s.handleAdminCategories)
	mux.HandleFunc("/admin/categories/", s.handleAdminCategoriesPath)
	mux.HandleFunc("/invite/", s.handleInvite)
	mux.HandleFunc("/reset", s.handleResetRequest)
	mux.HandleFunc("/reset/", s.handleResetSet)
	mux.HandleFunc("/formata-arch", s.handleEmbeddedFormataArch)
	mux.HandleFunc("/formata-arch/", s.handleEmbeddedFormataArch)
	mux.HandleFunc("/app", s.handleAppSPA)
	mux.HandleFunc("/app/", s.handleAppSPA)
	mux.HandleFunc("/organization/logo/", s.handleOrganizationLogo)
	mux.HandleFunc("/streams/public", s.handlePublicStreamsPartial)
	mux.HandleFunc("/streams/", s.handlePublicStream)
	mux.HandleFunc("/my", s.handleHome)
	mux.HandleFunc("/my/", s.handleMyRoutes)
	mux.HandleFunc("/", s.handlePublicHome)
	mux.HandleFunc("/events", s.handleEvents)
	return mux
}

func openAPIDocCandidates(filename string) []string {
	return []string{
		filepath.Join("gen", "http", filename),
		filepath.Join("..", "gen", "http", filename),
		filepath.Join("..", "..", "gen", "http", filename),
	}
}

func openAPIRequestOrigin(r *http.Request) string {
	if r == nil {
		return ""
	}
	proto := firstForwardedHeaderValue(r.Header.Get("X-Forwarded-Proto"))
	if proto == "" {
		proto = forwardedHeaderParam(r.Header.Get("Forwarded"), "proto")
	}
	if proto == "" {
		if r.TLS != nil {
			proto = "https"
		} else {
			proto = "http"
		}
	}
	host := firstForwardedHeaderValue(r.Header.Get("X-Forwarded-Host"))
	if host == "" {
		host = forwardedHeaderParam(r.Header.Get("Forwarded"), "host")
	}
	if host == "" {
		host = r.Host
	}
	proto = strings.ToLower(strings.TrimSpace(proto))
	host = strings.TrimSpace(host)
	if proto == "" || host == "" {
		return ""
	}
	if proto != "http" && proto != "https" {
		proto = "https"
	}
	return proto + "://" + host
}

func firstForwardedHeaderValue(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if idx := strings.Index(value, ","); idx >= 0 {
		value = value[:idx]
	}
	return strings.TrimSpace(value)
}

func forwardedHeaderParam(value, key string) string {
	value = firstForwardedHeaderValue(value)
	if value == "" || key == "" {
		return ""
	}
	for _, part := range strings.Split(value, ";") {
		name, raw, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(name), key) {
			continue
		}
		return strings.Trim(strings.TrimSpace(raw), `"`)
	}
	return ""
}

func rewriteOpenAPIServers(data []byte, filename, origin string) ([]byte, error) {
	origin = strings.TrimRight(strings.TrimSpace(origin), "/")
	if origin == "" {
		return data, nil
	}
	server := []map[string]string{{"url": origin}}
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".json":
		var doc map[string]interface{}
		if err := json.Unmarshal(data, &doc); err != nil {
			return nil, err
		}
		doc["servers"] = server
		return json.MarshalIndent(doc, "", "  ")
	case ".yaml", ".yml":
		var doc map[string]interface{}
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return nil, err
		}
		doc["servers"] = server
		return yaml.Marshal(doc)
	default:
		return data, nil
	}
}

func enhanceOpenAPIDocs(data []byte, filename string) ([]byte, error) {
	if !isOpenAPIDoc(filename) {
		return data, nil
	}
	var doc map[string]interface{}
	if err := unmarshalOpenAPIDoc(data, filename, &doc); err != nil {
		return nil, err
	}
	doc["security"] = []interface{}{}
	addSessionSecurityScheme(doc)
	paths, _ := doc["paths"].(map[string]interface{})
	for path, rawPath := range paths {
		pathItem, _ := rawPath.(map[string]interface{})
		for method, rawOperation := range pathItem {
			operation, ok := rawOperation.(map[string]interface{})
			if !ok || !isOpenAPIOperation(method) {
				continue
			}
			setDomainExamples(operation)
			setPostRequestBody(operation)
			if openAPIOperationRequiresSession(path) {
				operation["security"] = []interface{}{map[string]interface{}{"attesta_session": []interface{}{}}}
				responses, _ := operation["responses"].(map[string]interface{})
				if responses == nil {
					responses = map[string]interface{}{}
					operation["responses"] = responses
				}
				if _, ok := responses["401"]; !ok {
					responses["401"] = map[string]interface{}{"description": "Unauthorized response. Login through /login to receive the attesta_session cookie."}
				}
			}
		}
	}
	setComponentExamples(doc)
	return marshalOpenAPIDoc(doc, filename)
}

func isOpenAPIDoc(filename string) bool {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".json", ".yaml", ".yml":
		return true
	default:
		return false
	}
}

func unmarshalOpenAPIDoc(data []byte, filename string, out interface{}) error {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".json":
		return json.Unmarshal(data, out)
	case ".yaml", ".yml":
		return yaml.Unmarshal(data, out)
	default:
		return nil
	}
}

func marshalOpenAPIDoc(doc map[string]interface{}, filename string) ([]byte, error) {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".json":
		return json.MarshalIndent(doc, "", "  ")
	case ".yaml", ".yml":
		return yaml.Marshal(doc)
	default:
		return nil, nil
	}
}

func addSessionSecurityScheme(doc map[string]interface{}) {
	components, _ := doc["components"].(map[string]interface{})
	if components == nil {
		components = map[string]interface{}{}
		doc["components"] = components
	}
	schemes, _ := components["securitySchemes"].(map[string]interface{})
	if schemes == nil {
		schemes = map[string]interface{}{}
		components["securitySchemes"] = schemes
	}
	schemes["attesta_session"] = map[string]interface{}{
		"type":        "apiKey",
		"in":          "cookie",
		"name":        "attesta_session",
		"description": "Authenticated Appwrite session cookie. Login through /login to receive it.",
	}
}

func isOpenAPIOperation(method string) bool {
	switch strings.ToLower(method) {
	case "get", "post", "put", "patch", "delete", "head", "options", "trace":
		return true
	default:
		return false
	}
}

func openAPIOperationRequiresSession(path string) bool {
	if strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/admin/") || strings.HasPrefix(path, "/org-admin/") || strings.HasPrefix(path, "/organization/") || strings.HasPrefix(path, "/w/") {
		return true
	}
	switch path {
	case "/dashboard", "/events", "/process/start":
		return true
	default:
		return strings.HasPrefix(path, "/process/")
	}
}

func setPostRequestBody(operation map[string]interface{}) {
	methodBody, ok := openAPIRequestBodyForOperation(operation)
	if !ok {
		return
	}
	operation["requestBody"] = methodBody
}

func openAPIRequestBodyForOperation(operation map[string]interface{}) (map[string]interface{}, bool) {
	operationID, _ := operation["operationId"].(string)
	switch operationID {
	case "auth#login":
		return formURLEncodedRequestBody(true, "Login credentials. A successful login sets the attesta_session cookie.", []openAPIFormField{
			{Name: "email", Type: "string", Required: true, Format: "email", Example: "user@example.com", Description: "Account email address."},
			{Name: "password", Type: "string", Required: true, Format: "password", Example: "correct horse battery staple", Description: "Account password."},
			{Name: "next", Type: "string", Example: "/dashboard", Description: "Optional local redirect path after login."},
		}), true
	case "auth#signup":
		return formURLEncodedRequestBody(true, "Create an account and start a session. Enabled only when account creation is allowed.", []openAPIFormField{
			{Name: "email", Type: "string", Required: true, Format: "email", Example: "new.user@example.com", Description: "New account email address."},
			{Name: "password", Type: "string", Required: true, Format: "password", Example: "correct horse battery staple", Description: "Password. Must be at least 12 characters."},
		}), true
	case "auth#setInvitePassword":
		return formURLEncodedRequestBody(true, "Set the password for an accepted invite. Requires the invite session cookie.", []openAPIFormField{
			{Name: "password", Type: "string", Required: true, Format: "password", Example: "correct horse battery staple", Description: "New password. Must be at least 12 characters."},
			{Name: "confirm_password", Type: "string", Required: true, Format: "password", Example: "correct horse battery staple", Description: "Must match password."},
		}), true
	case "auth#requestReset":
		return formURLEncodedRequestBody(true, "Request a password recovery email.", []openAPIFormField{
			{Name: "email", Type: "string", Required: true, Format: "email", Example: "user@example.com", Description: "Account email address."},
		}), true
	case "auth#confirmReset":
		return formURLEncodedRequestBody(true, "Set a new password using the recovery userId and secret query parameters.", []openAPIFormField{
			{Name: "password", Type: "string", Required: true, Format: "password", Example: "correct horse battery staple", Description: "New password. Must be at least 12 characters."},
			{Name: "confirm_password", Type: "string", Required: true, Format: "password", Example: "correct horse battery staple", Description: "Must match password."},
		}), true
	case "admin#platformOrgAction":
		return multipartRequestBody(false, "Platform-admin organization action. The required fields depend on intent.", []openAPIFormField{
			{Name: "intent", Type: "string", Required: true, Enum: []string{"create_org", "invite_org_admin", "set_org", "delete_org"}, Example: "create_org", Description: "Action to perform. Defaults to create_org when omitted."},
			{Name: "name", Type: "string", Example: "Acme Manufacturing", Description: "Organization name for create_org and set_org."},
			{Name: "invite_email", Type: "string", Format: "email", Example: "owner@example.com", Description: "Optional first org-admin email when creating an organization."},
			{Name: "org_slug", Type: "string", Example: "acme", Description: "Target organization slug for invite_org_admin, set_org, and delete_org."},
			{Name: "email", Type: "string", Format: "email", Example: "owner@example.com", Description: "Org-admin invite email for invite_org_admin."},
			{Name: "logo", Type: "string", Format: "binary", Description: "Optional organization logo file for create_org and set_org."},
			{Name: "q", Type: "string", Example: "acme", Description: "Optional search state preserved when re-rendering."},
			{Name: "page", Type: "integer", Example: 1, Description: "Optional page state preserved when re-rendering."},
		}), true
	case "admin#orgAdminRoleAction":
		return formURLEncodedRequestBody(false, "Organization role action. The required fields depend on intent.", []openAPIFormField{
			{Name: "intent", Type: "string", Required: true, Enum: []string{"create_role", "set_role", "delete_role"}, Example: "create_role", Description: "Action to perform. Defaults to create_role when omitted."},
			{Name: "name", Type: "string", Example: "Quality Manager", Description: "Role display name for create_role and set_role."},
			{Name: "palette", Type: "string", Example: "blue", Description: "Optional palette key. Defaults from the role name when omitted."},
			{Name: "role_slug", Type: "string", Example: "quality-manager", Description: "Existing role slug for set_role and delete_role."},
		}), true
	case "admin#orgAdminUserAction":
		return multipartRequestBody(false, "Organization user, invite, or organization profile action. The required fields depend on intent.", []openAPIFormField{
			{Name: "intent", Type: "string", Required: true, Enum: []string{"create_org", "invite", "update_org", "set_roles", "delete_user"}, Example: "invite", Description: "Action to perform. Defaults to invite when omitted."},
			{Name: "name", Type: "string", Example: "Acme Manufacturing", Description: "Organization name for create_org and update_org."},
			{Name: "email", Type: "string", Format: "email", Example: "member@example.com", Description: "Invite email for intent=invite."},
			{Name: "roles", Type: "array", ItemsType: "string", Example: []interface{}{"quality-manager"}, Description: "Zero or more role slugs for invite and set_roles. Use org-admin to grant org admin."},
			{Name: "role", Type: "string", Example: "quality-manager", Description: "Legacy single-role field accepted when roles is absent."},
			{Name: "userId", Type: "string", Example: "user-123", Description: "Target user or membership id for set_roles and delete_user."},
			{Name: "logo", Type: "string", Format: "binary", Description: "Optional organization logo file for create_org and update_org."},
		}), true
	case "formata_builder#saveStream":
		return rawJSONRequestBody(true, "Raw Formata stream JSON generated by the builder. The server stores the raw body string; use ?stream=<id> to update or ?new=true to force a new stream.", map[string]interface{}{
			"id":    "default",
			"title": "Default workflow",
			"steps": []interface{}{},
		}), true
	case "workflow#startProcess":
		return formURLEncodedRequestBody(false, "Start a process instance for the selected workflow.", []openAPIFormField{
			{Name: "name", Type: "string", Example: "Batch LOT-2026-001", Description: "Optional process display name. A default name is generated when omitted."},
		}), true
	case "workflow#completeSubstep":
		return formURLEncodedRequestBody(true, "Complete a Formata substep. The value field must be a JSON object string; it is stored under the workflow substep inputKey. The backend currently validates JSON object shape only, not the Formata schema.", []openAPIFormField{
			{Name: "activeRole", Type: "string", Example: "quality-manager", Description: "Role slug used for this completion. Required when the user has multiple matching roles."},
			{Name: "value", Type: "string", Required: true, Example: `{"status":"accepted","notes":"Ready for review"}`, Description: "JSON object string produced by the Formata form. Data URL strings are persisted as attachments."},
		}), true
	default:
		return nil, false
	}
}

type openAPIFormField struct {
	Name        string
	Type        string
	Format      string
	ItemsType   string
	Description string
	Required    bool
	Enum        []string
	Example     interface{}
}

func formURLEncodedRequestBody(required bool, description string, fields []openAPIFormField) map[string]interface{} {
	return formRequestBody("application/x-www-form-urlencoded", required, description, fields)
}

func multipartRequestBody(required bool, description string, fields []openAPIFormField) map[string]interface{} {
	return formRequestBody("multipart/form-data", required, description, fields)
}

func formRequestBody(contentType string, required bool, description string, fields []openAPIFormField) map[string]interface{} {
	schema := map[string]interface{}{
		"type":       "object",
		"properties": map[string]interface{}{},
	}
	requiredFields := make([]interface{}, 0)
	properties := schema["properties"].(map[string]interface{})
	example := map[string]interface{}{}
	for _, field := range fields {
		prop := map[string]interface{}{"type": firstNonEmpty(field.Type, "string")}
		if field.Format != "" {
			prop["format"] = field.Format
		}
		if field.ItemsType != "" {
			prop["items"] = map[string]interface{}{"type": field.ItemsType}
		}
		if field.Description != "" {
			prop["description"] = field.Description
		}
		if len(field.Enum) > 0 {
			enum := make([]interface{}, 0, len(field.Enum))
			for _, item := range field.Enum {
				enum = append(enum, item)
			}
			prop["enum"] = enum
		}
		if field.Example != nil {
			prop["example"] = field.Example
			example[field.Name] = field.Example
		}
		properties[field.Name] = prop
		if field.Required {
			requiredFields = append(requiredFields, field.Name)
		}
	}
	if len(requiredFields) > 0 {
		schema["required"] = requiredFields
	}
	body := map[string]interface{}{
		"required":    required,
		"description": description,
		"content": map[string]interface{}{
			contentType: map[string]interface{}{
				"schema":  schema,
				"example": example,
			},
		},
	}
	return body
}

func rawJSONRequestBody(required bool, description string, example interface{}) map[string]interface{} {
	return map[string]interface{}{
		"required":    required,
		"description": description,
		"content": map[string]interface{}{
			"application/json": map[string]interface{}{
				"schema": map[string]interface{}{
					"type":                 "object",
					"additionalProperties": true,
				},
				"example": example,
			},
		},
	}
}

func setDomainExamples(operation map[string]interface{}) {
	params, _ := operation["parameters"].([]interface{})
	for _, raw := range params {
		param, _ := raw.(map[string]interface{})
		name, _ := param["name"].(string)
		if example, ok := openAPIExampleForName(name); ok {
			param["example"] = example
			if schema, _ := param["schema"].(map[string]interface{}); schema != nil {
				schema["example"] = example
			}
		}
	}
	if body, _ := operation["requestBody"].(map[string]interface{}); body != nil {
		setRequestBodyExample(body)
	}
}

func setRequestBodyExample(node map[string]interface{}) {
	content, _ := node["content"].(map[string]interface{})
	for _, rawMedia := range content {
		media, _ := rawMedia.(map[string]interface{})
		schema, _ := media["schema"].(map[string]interface{})
		example := interface{}(map[string]interface{}{"name": "Release 2026", "slug": "release-2026"})
		if schema != nil && schema["type"] == "string" {
			example = `{"id":"default","title":"Default workflow"}`
		}
		media["example"] = example
		if schema != nil {
			schema["example"] = example
		}
	}
}

func setComponentExamples(doc map[string]interface{}) {
	components, _ := doc["components"].(map[string]interface{})
	schemas, _ := components["schemas"].(map[string]interface{})
	if org, _ := schemas["CatalogOrganization"].(map[string]interface{}); org != nil {
		org["example"] = map[string]interface{}{"name": "Acme Manufacturing", "slug": "acme"}
		setSchemaPropertyExample(org, "name", "Acme Manufacturing")
		setSchemaPropertyExample(org, "slug", "acme")
	}
	if role, _ := schemas["CatalogRole"].(map[string]interface{}); role != nil {
		role["example"] = map[string]interface{}{"orgSlug": "acme", "name": "Quality Manager", "slug": "quality-manager", "color": "#2563eb", "border": "#1d4ed8"}
		setSchemaPropertyExample(role, "orgSlug", "acme")
		setSchemaPropertyExample(role, "name", "Quality Manager")
		setSchemaPropertyExample(role, "slug", "quality-manager")
		setSchemaPropertyExample(role, "color", "#2563eb")
		setSchemaPropertyExample(role, "border", "#1d4ed8")
	}
}

func setSchemaPropertyExample(schema map[string]interface{}, property string, example interface{}) {
	properties, _ := schema["properties"].(map[string]interface{})
	prop, _ := properties[property].(map[string]interface{})
	if prop != nil {
		prop["example"] = example
	}
}

func openAPIExampleForName(name string) (interface{}, bool) {
	switch name {
	case "workflow_key", "stream":
		return "default", true
	case "process_id":
		return "65f1c8f0e4b0a8a1f2d3c4b5", true
	case "substep_id", "substep":
		return "1.1", true
	case "attachment_id", "logo_id", "stream_id":
		return "65f1c8f0e4b0a8a1f2d3c4b6", true
	case "org_slug":
		return "acme", true
	case "asset_path":
		return "assets/index.js", true
	case "gtin":
		return "09506000134352", true
	case "lot":
		return "LOT-2026-001", true
	case "serial":
		return "SN-000001", true
	case "format":
		return "json", true
	case "inline":
		return "true", true
	case "teamId", "membershipId", "userId":
		return "appwrite-id", true
	case "secret":
		return "appwrite-secret", true
	case "q":
		return "acme", true
	case "page":
		return 1, true
	default:
		return nil, false
	}
}

func (s *Server) serveOpenAPIFile(w http.ResponseWriter, r *http.Request, filename, contentType string) {
	var foundPath string
	for _, candidate := range openAPIDocCandidates(filename) {
		if _, err := os.Stat(candidate); err == nil {
			foundPath = candidate
			break
		}
	}
	if foundPath == "" {
		http.Error(w, "OpenAPI spec not found. Run `task goa:generate`.", http.StatusNotFound)
		return
	}
	data, err := os.ReadFile(foundPath)
	if err != nil {
		http.Error(w, "failed to read OpenAPI spec", http.StatusInternalServerError)
		return
	}
	data, err = rewriteOpenAPIServers(data, filename, openAPIRequestOrigin(r))
	if err != nil {
		http.Error(w, "failed to render OpenAPI spec", http.StatusInternalServerError)
		return
	}
	data, err = enhanceOpenAPIDocs(data, filename)
	if err != nil {
		http.Error(w, "failed to render OpenAPI spec", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", contentType)
	_, _ = w.Write(data)
}

func (s *Server) writeSessionCookie(w http.ResponseWriter, r *http.Request, session IdentitySession) error {
	if strings.TrimSpace(session.Secret) == "" {
		return errors.New("session secret required")
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "attesta_session",
		Value:    session.Secret,
		Path:     "/",
		Expires:  session.ExpiresAt,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   shouldSecureCookie(r),
	})
	return nil
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if s.enforceAuth {
			if user, _, err := s.currentUser(r); err == nil {
				if s.redirectIfUnverifiedPage(w, r, *user) {
					return
				}
				http.Redirect(w, r, appHomePath, http.StatusSeeOther)
				return
			}
		}
		view := LoginView{
			PageBase:     s.pageBase("login_body", "", ""),
			Next:         safeNextPath(r, appHomePath),
			Confirmation: loginNoticeMessage(requestNotice(r)),
			ShowSignup:   anyoneCanCreateAccount(),
		}
		if err := s.tmpl.ExecuteTemplate(w, "login.html", view); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			logAndHTTPError(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse login form")
			return
		}
		email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
		password := strings.TrimSpace(r.FormValue("password"))
		next := safeNextPath(r, appHomePath)
		if err := s.verifyTurnstile(r); err != nil {
			logRequestError(r, err, "failed to verify login turnstile response")
			view := LoginView{
				PageBase:   s.pageBase("login_body", "", ""),
				Email:      email,
				Next:       next,
				Error:      "Verification failed. Please try again.",
				ShowSignup: anyoneCanCreateAccount(),
			}
			w.WriteHeader(http.StatusBadRequest)
			_ = s.tmpl.ExecuteTemplate(w, "login.html", view)
			return
		}

		if adminEmail, adminPassword, ok := platformAdminCredentials(); ok && strings.EqualFold(email, adminEmail) {
			if subtle.ConstantTimeCompare([]byte(password), []byte(adminPassword)) != 1 {
				view := LoginView{
					PageBase:   s.pageBase("login_body", "", ""),
					Email:      email,
					Next:       next,
					Error:      "Invalid email or password.",
					ShowSignup: anyoneCanCreateAccount(),
				}
				w.WriteHeader(http.StatusUnauthorized)
				_ = s.tmpl.ExecuteTemplate(w, "login.html", view)
				return
			}
			session, _, ok := s.platformAdminSession()
			if !ok {
				http.Error(w, "login failed", http.StatusInternalServerError)
				return
			}
			if err := s.writeSessionCookie(w, r, *session); err != nil {
				logAndHTTPError(w, r, http.StatusInternalServerError, "login failed", err, "failed to write platform admin session cookie")
				return
			}
			http.Redirect(w, r, next, http.StatusSeeOther)
			return
		}

		if s.identity == nil {
			http.Error(w, "login unavailable", http.StatusServiceUnavailable)
			return
		}
		session, err := s.identity.CreateEmailPasswordSession(r.Context(), email, password)
		if isLoginCredentialError(err) {
			view := LoginView{
				PageBase:   s.pageBase("login_body", "", ""),
				Email:      email,
				Next:       next,
				Error:      "Invalid email or password.",
				ShowSignup: anyoneCanCreateAccount(),
			}
			w.WriteHeader(http.StatusUnauthorized)
			_ = s.tmpl.ExecuteTemplate(w, "login.html", view)
			return
		}
		if err != nil {
			logAndHTTPError(w, r, http.StatusInternalServerError, "login failed", err, "failed to create email/password session for %s", email)
			return
		}
		if err := s.writeSessionCookie(w, r, session); err != nil {
			logAndHTTPError(w, r, http.StatusInternalServerError, "login failed", err, "failed to write session cookie for %s", email)
			return
		}
		redirectTarget := next
		if identityUser, userErr := s.identity.GetCurrentUser(r.Context(), session.Secret); userErr == nil {
			redirectTarget = s.verifiedLandingPath(s.accountUserFromIdentity(r.Context(), identityUser), next)
		}
		http.Redirect(w, r, redirectTarget, http.StatusSeeOther)
		return
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleSignup(w http.ResponseWriter, r *http.Request) {
	if !anyoneCanCreateAccount() {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		if s.enforceAuth {
			if user, _, err := s.currentUser(r); err == nil {
				if s.redirectIfUnverifiedPage(w, r, *user) {
					return
				}
				http.Redirect(w, r, appHomePath, http.StatusSeeOther)
				return
			}
		}
		view := SignupView{PageBase: s.pageBase("signup_body", "", "")}
		if err := s.tmpl.ExecuteTemplate(w, "signup.html", view); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			logAndHTTPError(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse signup form")
			return
		}
		if s.identity == nil {
			http.Error(w, "signup unavailable", http.StatusServiceUnavailable)
			return
		}
		email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
		name := strings.TrimSpace(r.FormValue("name"))
		password := strings.TrimSpace(r.FormValue("password"))
		confirmPassword := strings.TrimSpace(r.FormValue("confirm_password"))
		if name == "" {
			w.WriteHeader(http.StatusBadRequest)
			_ = s.tmpl.ExecuteTemplate(w, "signup.html", SignupView{
				PageBase: s.pageBase("signup_body", "", ""),
				Email:    email,
				Name:     name,
				Error:    "name is required",
			})
			return
		}
		if len(name) > 128 {
			w.WriteHeader(http.StatusBadRequest)
			_ = s.tmpl.ExecuteTemplate(w, "signup.html", SignupView{
				PageBase: s.pageBase("signup_body", "", ""),
				Email:    email,
				Name:     name,
				Error:    "name must be 128 characters or fewer",
			})
			return
		}
		if password != confirmPassword {
			w.WriteHeader(http.StatusBadRequest)
			_ = s.tmpl.ExecuteTemplate(w, "signup.html", SignupView{
				PageBase: s.pageBase("signup_body", "", ""),
				Email:    email,
				Name:     name,
				Error:    "passwords do not match",
			})
			return
		}
		if err := validatePassword(password); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = s.tmpl.ExecuteTemplate(w, "signup.html", SignupView{
				PageBase: s.pageBase("signup_body", "", ""),
				Email:    email,
				Name:     name,
				Error:    err.Error(),
			})
			return
		}
		if err := s.verifyTurnstile(r); err != nil {
			logRequestError(r, err, "failed to verify signup turnstile response")
			w.WriteHeader(http.StatusBadRequest)
			_ = s.tmpl.ExecuteTemplate(w, "signup.html", SignupView{
				PageBase: s.pageBase("signup_body", "", ""),
				Email:    email,
				Name:     name,
				Error:    "Verification failed. Please try again.",
			})
			return
		}
		if _, err := s.identity.CreateAccount(r.Context(), email, password, name); err != nil && !errors.Is(err, ErrIdentityUnauthorized) {
			logAndHTTPError(w, r, http.StatusInternalServerError, "signup failed", err, "failed to create account for %s", email)
			return
		}
		session, err := s.identity.CreateEmailPasswordSession(r.Context(), email, password)
		if err != nil {
			logAndHTTPError(w, r, http.StatusInternalServerError, "signup failed", err, "failed to create session after signup for %s", email)
			return
		}
		if err := s.writeSessionCookie(w, r, session); err != nil {
			logAndHTTPError(w, r, http.StatusInternalServerError, "signup failed", err, "failed to write signup session cookie for %s", email)
			return
		}
		if _, err := s.identity.GetCurrentUser(r.Context(), session.Secret); err != nil {
			logAndHTTPError(w, r, http.StatusInternalServerError, "signup failed", err, "failed to load signed up user %s", email)
			return
		}
		redirectTarget := emailVerificationPath()
		if err := s.emailVerificationService().Start(r.Context(), session.Secret, verifyRedirectURL(r)); err != nil {
			logRequestError(r, err, "failed to start email verification after signup for %s", email)
			redirectTarget = emailVerificationPath() + "?notice=" + url.QueryEscape(noticeVerificationSendFailed)
		} else {
			s.setEmailVerificationResendCookie(w, r)
		}
		http.Redirect(w, r, redirectTarget, http.StatusSeeOther)
		return
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if cookie, err := r.Cookie("attesta_session"); err == nil && strings.TrimSpace(cookie.Value) != "" {
		if s.identity != nil && !isPlatformAdminSessionValue(cookie.Value) {
			if deleteErr := s.identity.DeleteSession(r.Context(), strings.TrimSpace(cookie.Value)); deleteErr != nil {
				logRequestError(r, deleteErr, "failed to delete session during logout")
			}
		}
	}
	clearCookie(w, r, "attesta_session")
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func validatePassword(value string) error {
	password := strings.TrimSpace(value)
	if len(password) < 12 {
		return errors.New("password must be at least 12 characters")
	}
	return nil
}

func (s *Server) handleInvite(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/invite/accept") {
		s.handleInviteAccept(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/invite/password") {
		s.handleInvitePassword(w, r)
		return
	}
	http.NotFound(w, r)
}

func inviteAcceptParams(r *http.Request) (string, string, string, string) {
	query := r.URL.Query()
	return strings.TrimSpace(query.Get("teamId")),
		strings.TrimSpace(query.Get("membershipId")),
		strings.TrimSpace(query.Get("userId")),
		strings.TrimSpace(query.Get("secret"))
}

func (s *Server) handleInviteAccept(w http.ResponseWriter, r *http.Request) {
	if s.identity == nil {
		http.NotFound(w, r)
		return
	}
	teamID, membershipID, userID, secret := inviteAcceptParams(r)
	if teamID == "" || membershipID == "" || userID == "" || secret == "" {
		http.Error(w, "invalid invite link", http.StatusBadRequest)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	result, err := s.affiliationService().AcceptInvitation(r.Context(), InvitationAccept{
		TeamID:       teamID,
		MembershipID: membershipID,
		UserID:       userID,
		Secret:       secret,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrAffiliationAlreadyAffiliated):
			http.Error(w, "already belongs to another organization", http.StatusBadRequest)
		case errors.Is(err, ErrAffiliationInviteAcceptFailed):
			logAndHTTPError(w, r, http.StatusBadRequest, "failed to accept invite", err, "failed to accept invite team=%s membership=%s user=%s", teamID, membershipID, userID)
		default:
			logAndHTTPError(w, r, http.StatusInternalServerError, "failed to accept invite", err, "failed invite affiliation gate team=%s user=%s", teamID, userID)
		}
		return
	}
	if !result.HasSession {
		logAndHTTPError(w, r, http.StatusInternalServerError, "failed to accept invite", errors.New("missing invite session"), "invite accept missing session team=%s user=%s", teamID, userID)
		return
	}
	established := s.establishMailboxProof(w, r, userID, mailboxProofInviteAccept, result.NeedsPassword)
	if !established.OK {
		return
	}
	if err := s.writeSessionCookie(w, r, result.Session); err != nil {
		logAndHTTPError(w, r, http.StatusInternalServerError, "failed to login", err, "failed to write invite session cookie for user %s", userID)
		return
	}
	http.Redirect(w, r, established.RedirectPath, http.StatusSeeOther)
}

func (s *Server) handleInvitePassword(w http.ResponseWriter, r *http.Request) {
	if s.identity == nil {
		http.NotFound(w, r)
		return
	}
	user, session, ok := s.requireAuthenticatedPage(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		view := InviteView{
			PageBase: s.pageBaseForUser(user, "invite_body", "", ""),
			Token:    "password",
			Email:    strings.TrimSpace(user.Email),
			Org:      strings.TrimSpace(user.OrgSlug),
			Roles:    append([]string(nil), user.RoleSlugs...),
		}
		if err := s.tmpl.ExecuteTemplate(w, "invite.html", view); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			logAndHTTPError(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse invite password form")
			return
		}
		password := strings.TrimSpace(r.FormValue("password"))
		confirmPassword := strings.TrimSpace(r.FormValue("confirm_password"))
		if password != confirmPassword {
			w.WriteHeader(http.StatusBadRequest)
			_ = s.tmpl.ExecuteTemplate(w, "invite.html", InviteView{
				PageBase: s.pageBaseForUser(user, "invite_body", "", ""),
				Token:    "password",
				Email:    strings.TrimSpace(user.Email),
				Org:      strings.TrimSpace(user.OrgSlug),
				Roles:    append([]string(nil), user.RoleSlugs...),
				Error:    "passwords do not match",
			})
			return
		}
		if err := validatePassword(password); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = s.tmpl.ExecuteTemplate(w, "invite.html", InviteView{
				PageBase: s.pageBaseForUser(user, "invite_body", "", ""),
				Token:    "password",
				Email:    strings.TrimSpace(user.Email),
				Org:      strings.TrimSpace(user.OrgSlug),
				Roles:    append([]string(nil), user.RoleSlugs...),
				Error:    err.Error(),
			})
			return
		}
		if err := s.identity.UpdateCurrentPassword(r.Context(), session.Secret, password); err != nil {
			logAndHTTPError(w, r, http.StatusInternalServerError, "failed to update password", err, "failed to update invited user password for %s", user.Email)
			return
		}
		http.Redirect(w, r, appHomePath, http.StatusSeeOther)
		return
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func resetTTLHrs() int {
	hours := intEnvOr("RESET_TTL_HOURS", 24)
	if hours <= 0 {
		return 24
	}
	return hours
}

func requestBaseURL(r *http.Request) string {
	scheme := "http"
	if shouldSecureCookie(r) {
		scheme = "https"
	}
	host := strings.TrimSpace(r.Host)
	if host == "" {
		host = "localhost:3000"
	}
	return scheme + "://" + host
}

func redirectBaseURL(r *http.Request) string {
	if base := strings.TrimSpace(os.Getenv("PUBLIC_BASE_URL")); base != "" {
		return strings.TrimRight(base, "/")
	}
	return requestBaseURL(r)
}

func resetRedirectURL(r *http.Request) string {
	return redirectBaseURL(r) + "/reset/confirm"
}

func verifyRedirectURL(r *http.Request) string {
	return redirectBaseURL(r) + emailVerificationConfirmPath()
}

func inviteRedirectURL(r *http.Request) string {
	return redirectBaseURL(r) + "/invite/accept"
}

func resetConfirmParams(r *http.Request) (string, string) {
	query := r.URL.Query()
	return strings.TrimSpace(query.Get("userId")), strings.TrimSpace(query.Get("secret"))
}

func (s *Server) handleResetRequest(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		view := ResetRequestView{
			PageBase:     s.pageBase("reset_request_body", "", ""),
			Confirmation: resetRequestNoticeMessage(requestNotice(r)),
		}
		if err := s.tmpl.ExecuteTemplate(w, "reset_request.html", view); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			logAndHTTPError(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse reset request form")
			return
		}
		email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))

		if s.identity != nil {
			if err := s.identity.CreateRecovery(r.Context(), email, resetRedirectURL(r)); err != nil {
				if errors.Is(err, ErrIdentityNotFound) {
					http.Redirect(w, r, "/reset?notice="+url.QueryEscape(noticeResetRequestSent), http.StatusSeeOther)
					return
				}
				logRequestError(r, err, "failed to create password recovery for %s", email)
				w.WriteHeader(http.StatusBadGateway)
				_ = s.tmpl.ExecuteTemplate(w, "reset_request.html", ResetRequestView{
					PageBase: s.pageBase("reset_request_body", "", ""),
					Email:    email,
					Error:    "Unable to send reset email right now. Please try again.",
				})
				return
			}
		}
		http.Redirect(w, r, "/reset?notice="+url.QueryEscape(noticeResetRequestSent), http.StatusSeeOther)
		return
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleResetSet(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/reset/confirm" {
		s.handleResetConfirm(w, r)
		return
	}
	http.NotFound(w, r)
}

func (s *Server) handleResetConfirm(w http.ResponseWriter, r *http.Request) {
	if s.identity == nil {
		http.NotFound(w, r)
		return
	}
	userID, secret := resetConfirmParams(r)
	if userID == "" || secret == "" {
		http.Error(w, "invalid or expired reset link", http.StatusBadRequest)
		return
	}
	switch r.Method {
	case http.MethodGet:
		view := ResetSetView{
			PageBase:    s.pageBase("reset_set_body", "", ""),
			Token:       "confirm?userId=" + url.QueryEscape(userID) + "&secret=" + url.QueryEscape(secret),
			Title:       "Set New Password",
			SubmitLabel: "Update password",
		}
		if err := s.tmpl.ExecuteTemplate(w, "reset_set.html", view); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			logAndHTTPError(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse reset confirmation form")
			return
		}
		password := strings.TrimSpace(r.FormValue("password"))
		confirmPassword := strings.TrimSpace(r.FormValue("confirm_password"))
		if password != confirmPassword {
			w.WriteHeader(http.StatusBadRequest)
			_ = s.tmpl.ExecuteTemplate(w, "reset_set.html", ResetSetView{
				PageBase:    s.pageBase("reset_set_body", "", ""),
				Token:       "confirm?userId=" + url.QueryEscape(userID) + "&secret=" + url.QueryEscape(secret),
				Error:       "passwords do not match",
				Title:       "Set New Password",
				SubmitLabel: "Update password",
			})
			return
		}
		if err := validatePassword(password); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = s.tmpl.ExecuteTemplate(w, "reset_set.html", ResetSetView{
				PageBase:    s.pageBase("reset_set_body", "", ""),
				Token:       "confirm?userId=" + url.QueryEscape(userID) + "&secret=" + url.QueryEscape(secret),
				Error:       err.Error(),
				Title:       "Set New Password",
				SubmitLabel: "Update password",
			})
			return
		}
		if err := s.identity.CompleteRecovery(r.Context(), userID, secret, password); err != nil {
			logAndHTTPError(w, r, http.StatusInternalServerError, "failed to reset password", err, "failed to complete password recovery for user %s", userID)
			return
		}
		established := s.establishMailboxProof(w, r, userID, mailboxProofPasswordRecovery, false)
		if !established.OK {
			return
		}
		http.Redirect(w, r, established.RedirectPath, http.StatusSeeOther)
		return
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func isDuplicateSlugError(err error) bool {
	if err == nil {
		return false
	}
	if mongo.IsDuplicateKeyError(err) {
		return true
	}
	message := strings.ToLower(strings.TrimSpace(err.Error()))
	return strings.Contains(message, "slug already exists") ||
		strings.Contains(message, "role already exists") ||
		strings.Contains(message, "duplicate key")
}

func isLoginCredentialError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrIdentityUnauthorized) || errors.Is(err, ErrIdentityNotFound) {
		return true
	}
	type statusCoder interface {
		GetStatusCode() int
	}
	var appErr statusCoder
	if errors.As(err, &appErr) {
		switch appErr.GetStatusCode() {
		case http.StatusBadRequest, http.StatusUnauthorized, http.StatusNotFound:
			return true
		}
	}
	return false
}

func requestedRoleSlugs(form url.Values) []string {
	roles := canonifyRoleSlugs(form["roles"])
	if len(roles) > 0 {
		return roles
	}
	legacyRole := strings.TrimSpace(form.Get("role"))
	if legacyRole == "" {
		return []string{}
	}
	return canonifyRoleSlugs([]string{legacyRole})
}

// formRequestsOrgAdmin reports whether the form grants Org admin standing
// (separate from Organization roles in "roles").
func formRequestsOrgAdmin(form url.Values) bool {
	if form == nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(form.Get("is_org_admin"))) {
	case "1", "true", "on", "yes":
		return true
	default:
		return false
	}
}

func isOrgAdminRoleSlug(slug string) bool {
	return containsRole([]string{slug}, "org-admin") || containsRole([]string{slug}, "org_admin")
}

// organizationCatalogRoles returns Organization roles only (never Org admin standing).
func organizationCatalogRoles(roles []Role) []Role {
	out := make([]Role, 0, len(roles))
	for _, role := range roles {
		if isOrgAdminRoleSlug(role.Slug) {
			continue
		}
		out = append(out, role)
	}
	return out
}

func accountMatchesOrg(user *AccountUser, orgID primitive.ObjectID, orgSlug string) bool {
	if user == nil || user.OrgID == nil {
		return false
	}
	if *user.OrgID != orgID {
		return false
	}
	return strings.TrimSpace(user.OrgSlug) == strings.TrimSpace(orgSlug)
}

func isSameAccount(a, b *AccountUser) bool {
	if a == nil || b == nil {
		return false
	}
	if strings.TrimSpace(a.IdentityUserID) != "" && strings.TrimSpace(b.IdentityUserID) != "" {
		return strings.TrimSpace(a.IdentityUserID) == strings.TrimSpace(b.IdentityUserID)
	}
	return !a.ID.IsZero() && !b.ID.IsZero() && a.ID == b.ID
}

func accountActorID(user *AccountUser) string {
	if user == nil {
		return "legacy-user"
	}
	if actorID := appwriteActorID(user.IdentityUserID); actorID != "" {
		return actorID
	}
	if user.ID.IsZero() {
		return "legacy-user"
	}
	return user.ID.Hex()
}

func stableObjectID(seed string) primitive.ObjectID {
	sum := sha1.Sum([]byte(strings.TrimSpace(seed)))
	var id primitive.ObjectID
	copy(id[:], sum[:len(id)])
	return id
}

func stableOrgObjectID(slug string) primitive.ObjectID {
	return stableObjectID("org:" + canonifySlug(slug))
}

const appwriteActorPrefix = "appwrite:"

func appwriteActorID(userID string) string {
	trimmed := strings.TrimSpace(userID)
	if trimmed == "" {
		return ""
	}
	return appwriteActorPrefix + trimmed
}

func parseAppwriteActorID(actorID string) (string, bool) {
	trimmed := strings.TrimSpace(actorID)
	if !strings.HasPrefix(trimmed, appwriteActorPrefix) {
		return "", false
	}
	userID := strings.TrimSpace(strings.TrimPrefix(trimmed, appwriteActorPrefix))
	if userID == "" {
		return "", false
	}
	return userID, true
}

func organizationFromIdentityOrg(org IdentityOrg) Organization {
	return Organization{
		ID:               stableOrgObjectID(org.Slug),
		Slug:             strings.TrimSpace(org.Slug),
		Name:             strings.TrimSpace(org.Name),
		LogoAttachmentID: strings.TrimSpace(org.LogoFileID),
	}
}

func rolesFromIdentityOrg(org IdentityOrg) []Role {
	orgID := stableOrgObjectID(org.Slug)
	roles := make([]Role, 0, len(org.Roles))
	for _, role := range org.Roles {
		roles = append(roles, Role{
			OrgID:   orgID,
			OrgSlug: strings.TrimSpace(org.Slug),
			Slug:    strings.TrimSpace(role.Slug),
			Name:    strings.TrimSpace(role.Name),
			Palette: resolveRolePalette(role),
		})
	}
	return roles
}

func identityOrgHasRole(org IdentityOrg, roleSlug string) bool {
	canonRole := canonifySlug(roleSlug)
	for _, role := range org.Roles {
		if canonifySlug(role.Slug) == canonRole {
			return true
		}
	}
	return false
}

// ensureOrgAdminRoleOption reserves the Org admin slug when checking role-name
// collisions. Org admin is membership standing, not a Role catalog entry — do not
// use this to populate role pickers.
func ensureOrgAdminRoleOption(roles []Role) []Role {
	for _, role := range roles {
		if isOrgAdminRoleSlug(role.Slug) {
			return roles
		}
	}
	withAdmin := make([]Role, 0, len(roles)+1)
	withAdmin = append(withAdmin, Role{Slug: "org-admin", Name: "Org Admin"})
	withAdmin = append(withAdmin, roles...)
	return withAdmin
}

func (s *Server) requireOrgAdmin(w http.ResponseWriter, r *http.Request) (*AccountUser, bool) {
	user, _, ok := s.requireVerifiedPage(w, r)
	if !ok {
		return nil, false
	}
	allowed, err := s.canAccessOrgAdminConsole(r.Context(), user)
	if err != nil {
		logAndHTTPError(w, r, http.StatusBadGateway, "cerbos check failed", err, "cerbos check failed for org admin console")
		return nil, false
	}
	if !allowed {
		http.Error(w, "forbidden", http.StatusForbidden)
		return nil, false
	}
	if !userHasOrganizationContext(user) {
		http.Redirect(w, r, onboardingPath(), http.StatusSeeOther)
		return nil, false
	}
	return user, true
}

func (s *Server) requirePlatformAdmin(w http.ResponseWriter, r *http.Request) (*AccountUser, bool) {
	user, _, ok := s.requireVerifiedPage(w, r)
	if !ok {
		return nil, false
	}
	allowed, err := s.canAccessPlatformAdminConsole(r.Context(), user)
	if err != nil {
		logAndHTTPError(w, r, http.StatusBadGateway, "cerbos check failed", err, "cerbos check failed for platform admin console")
		return nil, false
	}
	if !allowed {
		http.Error(w, "forbidden", http.StatusForbidden)
		return nil, false
	}
	return user, true
}

func (s *Server) readOrganizationLogoUpload(r *http.Request) (*organizationLogoUpload, string) {
	if r.MultipartForm == nil {
		return nil, ""
	}
	files := r.MultipartForm.File["logo"]
	if len(files) == 0 {
		return nil, ""
	}
	if len(files) != 1 {
		return nil, "upload a single logo file"
	}
	part := files[0]
	if part.Size <= 0 {
		return nil, "logo file is empty"
	}
	file, err := part.Open()
	if err != nil {
		return nil, "invalid logo upload"
	}
	defer file.Close()

	contentType := strings.TrimSpace(part.Header.Get("Content-Type"))
	header := make([]byte, 512)
	count, readErr := io.ReadFull(file, header)
	switch {
	case readErr == nil:
	case errors.Is(readErr, io.EOF), errors.Is(readErr, io.ErrUnexpectedEOF):
	default:
		return nil, "invalid logo upload"
	}
	sniffed := bytes.TrimSpace(header[:count])
	if len(sniffed) > 0 {
		detected := strings.TrimSpace(http.DetectContentType(sniffed))
		if detected != "" && detected != "application/octet-stream" {
			contentType = detected
		}
	}
	if contentType == "" || contentType == "application/octet-stream" {
		contentType = detectAttachmentContentType(part.Filename)
	}
	if !isAllowedOrganizationLogo(contentType, part.Filename) {
		return nil, "logo must be a PNG, JPG, WEBP, or SVG image"
	}
	data, err := io.ReadAll(io.MultiReader(bytes.NewReader(header[:count]), file))
	if err != nil {
		return nil, "invalid logo upload"
	}
	return &organizationLogoUpload{
		Filename:    strings.TrimSpace(part.Filename),
		ContentType: contentType,
		Data:        data,
	}, ""
}

func (s *Server) parseOrganizationLogoUpload(ctx context.Context, r *http.Request, orgSlug string) (string, string) {
	upload, errMsg := s.readOrganizationLogoUpload(r)
	if errMsg != "" || upload == nil {
		return "", errMsg
	}
	attachment, saveErr := s.store.SaveAttachment(ctx, AttachmentUpload{
		ProcessID:   primitive.NilObjectID,
		SubstepID:   "organization-logo:" + canonifySlug(orgSlug),
		Filename:    upload.Filename,
		ContentType: upload.ContentType,
		MaxBytes:    organizationLogoMaxBytes(),
		UploadedAt:  s.nowUTC(),
	}, bytes.NewReader(upload.Data))
	if saveErr != nil {
		switch {
		case errors.Is(saveErr, ErrAttachmentTooLarge):
			return "", "logo file too large"
		default:
			return "", "failed to upload logo"
		}
	}
	return attachment.ID.Hex(), ""
}

func isAllowedOrganizationLogo(contentType, filename string) bool {
	normalizedContentType := strings.ToLower(strings.TrimSpace(contentType))
	if idx := strings.Index(normalizedContentType, ";"); idx >= 0 {
		normalizedContentType = strings.TrimSpace(normalizedContentType[:idx])
	}
	switch normalizedContentType {
	case "image/png", "image/jpeg", "image/webp", "image/svg+xml":
		return true
	}
	switch strings.ToLower(strings.TrimSpace(filepath.Ext(filename))) {
	case ".png", ".jpg", ".jpeg", ".webp", ".svg":
		return true
	}
	return false
}

func (s *Server) platformOrganizations(ctx context.Context) []Organization {
	if s.identity == nil {
		return nil
	}
	orgs, err := s.identity.ListOrganizations(ctx)
	if err != nil {
		log.Printf("failed to list platform organizations: %v", err)
		return nil
	}
	organizations := make([]Organization, 0, len(orgs))
	for _, org := range orgs {
		organizations = append(organizations, organizationFromIdentityOrg(org))
	}
	sort.Slice(organizations, func(i, j int) bool {
		if organizations[i].Name != organizations[j].Name {
			return organizations[i].Name < organizations[j].Name
		}
		return organizations[i].Slug < organizations[j].Slug
	})
	return organizations
}

const platformAdminOrganizationsPerPage = 12
const homeProcessesPerPage = 10

func filterPlatformOrganizations(organizations []Organization, query string) []Organization {
	trimmedQuery := strings.ToLower(strings.TrimSpace(query))
	if trimmedQuery == "" {
		return append([]Organization(nil), organizations...)
	}
	filtered := make([]Organization, 0, len(organizations))
	for _, organization := range organizations {
		name := strings.ToLower(strings.TrimSpace(organization.Name))
		if strings.Contains(name, trimmedQuery) {
			filtered = append(filtered, organization)
		}
	}
	return filtered
}

func normalizePlatformAdminPage(raw int, totalItems int) int {
	totalPages := 1
	if totalItems > 0 {
		totalPages = (totalItems + platformAdminOrganizationsPerPage - 1) / platformAdminOrganizationsPerPage
	}
	if raw < 1 {
		return 1
	}
	if raw > totalPages {
		return totalPages
	}
	return raw
}

func normalizeHomePage(raw int, totalItems int) int {
	totalPages := 1
	if totalItems > 0 {
		totalPages = (totalItems + homeProcessesPerPage - 1) / homeProcessesPerPage
	}
	if raw < 1 {
		return 1
	}
	if raw > totalPages {
		return totalPages
	}
	return raw
}

func parsePositiveInt(raw string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || value < 1 {
		return fallback
	}
	return value
}

func platformAdminListStateFromRequest(r *http.Request) (string, int) {
	if r == nil {
		return "", 1
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	page := parsePositiveInt(r.URL.Query().Get("page"), 1)
	if r.Method == http.MethodPost {
		if value := strings.TrimSpace(r.FormValue("q")); value != "" || query == "" {
			query = value
		}
		page = parsePositiveInt(firstNonEmpty(strings.TrimSpace(r.FormValue("page")), strconv.Itoa(page)), page)
	}
	return query, page
}

func platformAdminPath(query string, page int) string {
	values := url.Values{}
	if trimmedQuery := strings.TrimSpace(query); trimmedQuery != "" {
		values.Set("q", trimmedQuery)
	}
	if page > 1 {
		values.Set("page", strconv.Itoa(page))
	}
	base := adminPath("organizations")
	if encoded := values.Encode(); encoded != "" {
		return base + "?" + encoded
	}
	return base
}

func redirectPlatformAdminWithMessage(w http.ResponseWriter, r *http.Request, query string, page int, confirmation string) {
	target := platformAdminPath(query, page)
	trimmed := strings.TrimSpace(confirmation)
	if trimmed == "" {
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}
	values := url.Values{}
	if parsed, err := url.Parse(target); err == nil {
		values = parsed.Query()
		target = parsed.Path
	}
	values.Set("confirmation", trimmed)
	http.Redirect(w, r, target+"?"+values.Encode(), http.StatusSeeOther)
}

var errPlatformAdminInviteCrossOrg = errors.New("platform admin invite email belongs to another organization")

func platformAdminOrganizationRows(ctx context.Context, organizations []IdentityOrg, identity IdentityStore) []PlatformAdminOrganizationRow {
	rows := make([]PlatformAdminOrganizationRow, len(organizations))
	var wg sync.WaitGroup
	for i, organization := range organizations {
		wg.Add(1)
		go func(i int, organization IdentityOrg) {
			defer wg.Done()
			row := PlatformAdminOrganizationRow{
				Name:             organization.Name,
				Slug:             organization.Slug,
				LogoAttachmentID: strings.TrimSpace(organization.LogoFileID),
			}
			if identity != nil && (strings.TrimSpace(organization.ID) != "" || strings.TrimSpace(organization.Slug) != "") {
				memberships, err := identity.ListOrganizationMembershipsLite(ctx, organization)
				if err != nil {
					log.Printf("failed to list organization memberships for %s: %v", organization.Slug, err)
				} else {
					row.OrgAdminEmails, row.PendingOrgAdminEmails = summarizePlatformOrgAdminMemberships(
						filterPlatformOrgAdminMemberships(memberships),
					)
				}
			}
			row.OrgAdminStatus, row.OrgAdminStatusClassName = platformOrgAdminStatus(row.OrgAdminEmails, row.PendingOrgAdminEmails)
			rows[i] = row
		}(i, organization)
	}
	wg.Wait()
	return rows
}

func filterPlatformOrgAdminMemberships(memberships []IdentityMembership) []IdentityMembership {
	out := make([]IdentityMembership, 0, len(memberships))
	for _, membership := range memberships {
		if !membership.IsOrgAdmin {
			continue
		}
		out = append(out, membership)
	}
	return out
}

func summarizePlatformOrgAdminMemberships(memberships []IdentityMembership) ([]string, []string) {
	accepted := map[string]struct{}{}
	pending := map[string]struct{}{}
	for _, membership := range memberships {
		if !membership.IsOrgAdmin || isPlatformAdminMembership(membership) {
			continue
		}
		email := strings.TrimSpace(membership.Email)
		if email == "" {
			continue
		}
		if membership.Confirmed {
			accepted[email] = struct{}{}
			continue
		}
		pending[email] = struct{}{}
	}
	return sortedStringKeys(accepted), sortedStringKeys(pending)
}

func sortedStringKeys(items map[string]struct{}) []string {
	if len(items) == 0 {
		return nil
	}
	out := make([]string, 0, len(items))
	for item := range items {
		out = append(out, item)
	}
	sort.Strings(out)
	return out
}

func platformOrgAdminStatus(accepted []string, pending []string) (string, string) {
	switch {
	case len(accepted) > 0:
		return "At least one org admin accepted", "accepted"
	case len(pending) > 0:
		return "All org admin invites pending", "pending"
	default:
		return "No org admin", "missing"
	}
}

func (s *Server) inviteOrganizationAdminWithSession(ctx context.Context, sessionSecret string, org IdentityOrg, email, redirectURL string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return "", nil
	}
	memberships, err := s.identity.ListOrganizationMemberships(ctx, org.Slug)
	if err != nil {
		return "", err
	}
	for _, membership := range memberships {
		if !strings.EqualFold(strings.TrimSpace(membership.Email), email) {
			continue
		}
		if membership.IsOrgAdmin {
			return "org admin access already assigned", nil
		}
		if _, err := s.identity.UpdateOrganizationMembershipAsAdmin(ctx, org.Slug, membership.ID, nil, true); err != nil {
			return "", err
		}
		return "org admin access updated", nil
	}
	if _, err := s.affiliationService().InviteUser(ctx, InviteUserCommand{
		OrgSlug:       org.Slug,
		Email:         email,
		RedirectURL:   redirectURL,
		RoleSlugs:     nil,
		IsOrgAdmin:    true,
		SessionSecret: sessionSecret,
	}); err != nil {
		if errors.Is(err, ErrAffiliationAlreadyAffiliated) {
			return "", errPlatformAdminInviteCrossOrg
		}
		return "", err
	}
	return "invite sent", nil
}

func (s *Server) platformAdminView(user *AccountUser, confirmation string, errs PlatformAdminErrors) PlatformAdminView {
	errs.Organization = strings.TrimSpace(errs.Organization)
	errs.Invite = strings.TrimSpace(errs.Invite)
	errs.DialogAction = strings.TrimSpace(errs.DialogAction)
	errs.OrgSlug = strings.TrimSpace(errs.OrgSlug)
	errs.OrgName = strings.TrimSpace(errs.OrgName)
	errs.InviteEmail = strings.TrimSpace(errs.InviteEmail)
	errs.SearchQuery = strings.TrimSpace(errs.SearchQuery)

	limit := platformAdminOrganizationsPerPage
	requestedPage := errs.Page
	if requestedPage < 1 {
		requestedPage = 1
	}
	offset := (requestedPage - 1) * limit

	orgPage := IdentityOrgPage{}
	if s.identity != nil {
		var err error
		orgPage, err = s.identity.ListOrganizationsPage(context.Background(), IdentityOrgListOptions{
			Search: errs.SearchQuery,
			Limit:  limit,
			Offset: offset,
		})
		if err != nil {
			log.Printf("failed to list platform organizations page: %v", err)
			orgPage = IdentityOrgPage{}
		}
	}

	currentPage := normalizePlatformAdminPage(requestedPage, orgPage.Total)
	if currentPage != requestedPage && s.identity != nil {
		offset = (currentPage - 1) * limit
		var err error
		orgPage, err = s.identity.ListOrganizationsPage(context.Background(), IdentityOrgListOptions{
			Search: errs.SearchQuery,
			Limit:  limit,
			Offset: offset,
		})
		if err != nil {
			log.Printf("failed to list platform organizations page: %v", err)
			orgPage = IdentityOrgPage{}
		}
	}

	totalPages := 1
	if orgPage.Total > 0 {
		totalPages = (orgPage.Total + limit - 1) / limit
	}
	pageLinks := make([]PaginationLink, 0, totalPages)
	for page := 1; page <= totalPages; page++ {
		pageLinks = append(pageLinks, PaginationLink{
			Page:      page,
			URL:       platformAdminPath(errs.SearchQuery, page),
			IsCurrent: page == currentPage,
		})
	}
	hasPreviousPage := currentPage > 1
	hasNextPage := currentPage < totalPages
	previousPage := max(currentPage-1, 1)
	nextPage := min(currentPage+1, totalPages)
	rows := platformAdminOrganizationRows(context.Background(), orgPage.Organizations, s.identity)
	pendingRows := platformAdminOrgCreationRequestRows(context.Background(), s)
	view := PlatformAdminView{
		PageBase:     s.pageBaseForUser(user, "platform_admin_body", "", ""),
		ActivePanel:  "organizations",
		Breadcrumbs:  buildPlatformAdminBreadcrumbs("organizations"),
		SearchQuery:  errs.SearchQuery,
		CurrentPage:  currentPage,
		TotalPages:   totalPages,
		Pagination: PaginationView{
			AriaLabel:       "Organizations pagination",
			Links:           pageLinks,
			HasPreviousPage: hasPreviousPage,
			HasNextPage:     hasNextPage,
			PreviousURL:     platformAdminPath(errs.SearchQuery, previousPage),
			NextURL:         platformAdminPath(errs.SearchQuery, nextPage),
			HxTarget:        "#platform-admin-results",
			HxSelect:        "#platform-admin-results",
			PushURL:         true,
		},
		MatchedOrganizations:       orgPage.Total,
		Organizations:              rows,
		PendingOrgCreationRequests: pendingRows,
		Confirmation:               strings.TrimSpace(confirmation),
		OrganizationError:          errs.Organization,
		OrganizationDialogAction:   errs.DialogAction,
		OrganizationDialogSlug:     errs.OrgSlug,
		OrganizationDialogName:     errs.OrgName,
		InviteError:                errs.Invite,
		InviteDialogEmail:          errs.InviteEmail,
		Error:                      firstNonEmpty(errs.Organization, errs.Invite),
	}
	view.Console = platformAdminConsole(view)
	return view
}

func platformAdminOrgCreationRequestRows(ctx context.Context, s *Server) []PlatformAdminOrgCreationRequestRow {
	if s == nil || s.store == nil {
		return nil
	}
	pending, err := s.affiliationService().ListPendingOrganizationCreationRequests(ctx)
	if err != nil {
		log.Printf("failed to list pending organization creation requests: %v", err)
		return nil
	}
	rows := make([]PlatformAdminOrgCreationRequestRow, 0, len(pending))
	for _, req := range pending {
		rows = append(rows, PlatformAdminOrgCreationRequestRow{
			ID:             req.ID.Hex(),
			RequesterEmail: strings.TrimSpace(req.RequesterEmail),
			ProposedName:   strings.TrimSpace(req.ProposedName),
			ProposedSlug:   strings.TrimSpace(req.ProposedSlug),
			CreatedAt:      humanReadableTraceabilityTime(req.CreatedAt),
			CreatedAtISO:   req.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return rows
}

func (s *Server) renderPlatformAdmin(w http.ResponseWriter, r *http.Request, user *AccountUser, confirmation string, errs PlatformAdminErrors) {
	view := s.platformAdminView(user, confirmation, errs)
	if wantsAdminConsolePartial(r) {
		if err := s.tmpl.ExecuteTemplate(w, "admin_console", view.Console); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}
	if err := s.tmpl.ExecuteTemplate(w, "platform_admin.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) renderPlatformAdminResults(w http.ResponseWriter, user *AccountUser, confirmation string, errs PlatformAdminErrors) {
	view := s.platformAdminView(user, confirmation, errs)
	if err := s.tmpl.ExecuteTemplate(w, "platform_admin_results", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handleAdminOrgs(w http.ResponseWriter, r *http.Request) {
	admin, ok := s.requirePlatformAdmin(w, r)
	if !ok {
		return
	}
	if s.identity == nil {
		http.Error(w, "identity unavailable", http.StatusServiceUnavailable)
		return
	}
	path := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/admin/organizations"))
	if strings.HasPrefix(path, "/logo/") {
		s.handlePlatformAdminLogo(w, r)
		return
	}
	if path != "" && path != "/" {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		searchQuery, page := platformAdminListStateFromRequest(r)
		confirmation := homePickerMessage(r, "confirmation")
		if isHTMXRequest(r) && htmxTargetID(r) == "platform-admin-results" {
			s.renderPlatformAdminResults(w, admin, confirmation, PlatformAdminErrors{SearchQuery: searchQuery, Page: page})
			return
		}
		s.renderPlatformAdmin(w, r, admin, confirmation, PlatformAdminErrors{SearchQuery: searchQuery, Page: page})
		return
	case http.MethodPost:
		contentType := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
		if strings.HasPrefix(contentType, "multipart/form-data") {
			r.Body = http.MaxBytesReader(w, r.Body, organizationLogoMaxBytes())
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				if isRequestTooLarge(err) {
					s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: "logo file too large"})
					return
				}
				logAndHTTPError(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse platform admin multipart form")
				return
			}
			if r.MultipartForm != nil {
				defer r.MultipartForm.RemoveAll()
			}
		} else if err := r.ParseForm(); err != nil {
			logAndHTTPError(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse platform admin form")
			return
		}
		searchQuery, page := platformAdminListStateFromRequest(r)
		intent := strings.TrimSpace(r.FormValue("intent"))
		if intent == "" {
			intent = "create_org"
		}
		if intent == "invite_org_admin" {
			orgSlug := strings.TrimSpace(r.FormValue("org_slug"))
			email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
			if email == "" {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Invite: "email is required", DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email, SearchQuery: searchQuery, Page: page})
				return
			}
			if orgSlug == "" {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Invite: "organization is required", DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email, SearchQuery: searchQuery, Page: page})
				return
			}
			redirectURL := inviteRedirectURL(r)
			org, err := s.identity.GetOrganizationBySlug(r.Context(), orgSlug)
			if err != nil || org == nil {
				if err != nil {
					logRequestError(r, err, "failed to load organization %s for platform admin invite", orgSlug)
				}
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Invite: "organization not found", DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email, SearchQuery: searchQuery, Page: page})
				return
			}
			platformSession, err := s.ensurePlatformAdminOwnsOrganization(r.Context(), org.Slug, redirectURL)
			if err != nil {
				s.logAndRenderPlatformAdminError(w, r, admin, "", PlatformAdminErrors{Invite: "failed to create invite", DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email, SearchQuery: searchQuery, Page: page}, err, "failed to ensure platform admin owns organization %s for invite %s", org.Slug, email)
				return
			}
			defer func() {
				_ = s.identity.DeleteSession(r.Context(), platformSession.Secret)
			}()
			message, err := s.inviteOrganizationAdminWithSession(r.Context(), platformSession.Secret, *org, email, redirectURL)
			if errors.Is(err, errPlatformAdminInviteCrossOrg) {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Invite: "email already belongs to another organization", DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email, SearchQuery: searchQuery, Page: page})
				return
			}
			if err != nil {
				s.logAndRenderPlatformAdminError(w, r, admin, "", PlatformAdminErrors{Invite: "failed to create invite", DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email, SearchQuery: searchQuery, Page: page}, err, "failed to create org admin invite for %s in %s", email, org.Slug)
				return
			}
			s.renderPlatformAdmin(w, r, admin, message, PlatformAdminErrors{SearchQuery: searchQuery, Page: page})
			return
		}
		switch intent {
		case "approve_org_creation":
			requestIDHex := strings.TrimSpace(r.FormValue("request_id"))
			requestID, err := primitive.ObjectIDFromHex(requestIDHex)
			if err != nil {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: "organization creation request not found", SearchQuery: searchQuery, Page: page})
				return
			}
			_, _, err = s.affiliationService().ApproveOrganizationCreationRequest(r.Context(), requestID, identityUserForAffiliation(admin))
			if err != nil {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: affiliationOrganizationCreationFormError(err), SearchQuery: searchQuery, Page: page})
				return
			}
			if next := orgAdminPostRedirect(r, ""); next != "" {
				http.Redirect(w, r, next, http.StatusSeeOther)
				return
			}
			redirectPlatformAdminWithMessage(w, r, searchQuery, page, "organization creation request approved")
			return
		case "reject_org_creation":
			requestIDHex := strings.TrimSpace(r.FormValue("request_id"))
			requestID, err := primitive.ObjectIDFromHex(requestIDHex)
			if err != nil {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: "organization creation request not found", SearchQuery: searchQuery, Page: page})
				return
			}
			reason := strings.TrimSpace(r.FormValue("reason"))
			_, err = s.affiliationService().RejectOrganizationCreationRequest(r.Context(), requestID, identityUserForAffiliation(admin), reason)
			if err != nil {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: affiliationOrganizationCreationFormError(err), SearchQuery: searchQuery, Page: page})
				return
			}
			if next := orgAdminPostRedirect(r, ""); next != "" {
				http.Redirect(w, r, next, http.StatusSeeOther)
				return
			}
			redirectPlatformAdminWithMessage(w, r, searchQuery, page, "organization creation request rejected")
			return
		case "create_org":
			name := strings.TrimSpace(r.FormValue("name"))
			inviteEmail := strings.ToLower(strings.TrimSpace(r.FormValue("invite_email")))
			if name == "" {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: "organization name is required", DialogAction: "create", OrgName: name, InviteEmail: inviteEmail, SearchQuery: searchQuery, Page: page})
				return
			}
			orgSlug := canonifySlug(name)
			if existing, err := s.identity.GetOrganizationBySlug(r.Context(), orgSlug); err == nil && existing != nil {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: "organization slug already exists", DialogAction: "create", OrgName: name, InviteEmail: inviteEmail, SearchQuery: searchQuery, Page: page})
				return
			}
			logoUpload, logoErrMsg := s.readOrganizationLogoUpload(r)
			if logoErrMsg != "" {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: logoErrMsg, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail, SearchQuery: searchQuery, Page: page})
				return
			}
			platformSession, err := s.platformAdminIdentitySession(r.Context())
			if err != nil {
				s.logAndRenderPlatformAdminError(w, r, admin, "", PlatformAdminErrors{Organization: "failed to create organization", DialogAction: "create", OrgName: name, InviteEmail: inviteEmail, SearchQuery: searchQuery, Page: page}, err, "failed to create platform admin session for organization creation")
				return
			}
			defer func() {
				_ = s.identity.DeleteSession(r.Context(), platformSession.Secret)
			}()
			createdOrg, err := s.identity.CreateOrganization(r.Context(), platformSession.Secret, name)
			if err != nil {
				if isDuplicateSlugError(err) {
					s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: "organization slug already exists", DialogAction: "create", OrgName: name, InviteEmail: inviteEmail, SearchQuery: searchQuery, Page: page})
					return
				}
				s.logAndRenderPlatformAdminError(w, r, admin, "", PlatformAdminErrors{Organization: "failed to create organization", DialogAction: "create", OrgName: name, InviteEmail: inviteEmail, SearchQuery: searchQuery, Page: page}, err, "failed to create organization %s", name)
				return
			}
			if logoUpload != nil {
				logoFile, err := s.identity.UploadOrganizationLogo(r.Context(), createdOrg.Slug, IdentityFile{
					Filename:    logoUpload.Filename,
					ContentType: logoUpload.ContentType,
					Data:        logoUpload.Data,
				})
				if err != nil {
					s.logAndRenderPlatformAdminError(w, r, admin, "", PlatformAdminErrors{Organization: "failed to upload logo", DialogAction: "create", OrgName: name, InviteEmail: inviteEmail, SearchQuery: searchQuery, Page: page}, err, "failed to upload logo for organization %s", createdOrg.Slug)
					return
				}
				if _, err := s.identity.UpdateOrganizationAsAdmin(r.Context(), createdOrg.Slug, createdOrg.Name, logoFile.ID, createdOrg.Roles); err != nil {
					s.logAndRenderPlatformAdminError(w, r, admin, "", PlatformAdminErrors{Organization: "failed to update organization", DialogAction: "create", OrgName: name, InviteEmail: inviteEmail, SearchQuery: searchQuery, Page: page}, err, "failed to attach logo to organization %s", createdOrg.Slug)
					return
				}
			}
			if inviteEmail != "" {
				message, err := s.inviteOrganizationAdminWithSession(r.Context(), platformSession.Secret, createdOrg, inviteEmail, inviteRedirectURL(r))
				if errors.Is(err, errPlatformAdminInviteCrossOrg) {
					s.renderPlatformAdmin(w, r, admin, "organization created", PlatformAdminErrors{Invite: "email already belongs to another organization", DialogAction: "invite", OrgSlug: createdOrg.Slug, InviteEmail: inviteEmail, SearchQuery: searchQuery, Page: page})
					return
				}
				if err != nil {
					s.logAndRenderPlatformAdminError(w, r, admin, "organization created", PlatformAdminErrors{Invite: "failed to create invite", DialogAction: "invite", OrgSlug: createdOrg.Slug, InviteEmail: inviteEmail, SearchQuery: searchQuery, Page: page}, err, "failed to create org admin invite for new organization %s", createdOrg.Slug)
					return
				}
				redirectPlatformAdminWithMessage(w, r, searchQuery, page, "organization created and "+message)
				return
			}
			redirectPlatformAdminWithMessage(w, r, searchQuery, page, "organization created")
			return
		case "set_org":
			currentSlug := strings.TrimSpace(r.FormValue("org_slug"))
			name := strings.TrimSpace(r.FormValue("name"))
			if currentSlug == "" {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: "organization not found", DialogAction: "edit", SearchQuery: searchQuery, Page: page})
				return
			}
			if name == "" {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: "organization name is required", DialogAction: "edit", OrgSlug: currentSlug, OrgName: name, SearchQuery: searchQuery, Page: page})
				return
			}
			org, err := s.identity.GetOrganizationBySlug(r.Context(), currentSlug)
			if err != nil || org == nil {
				if err != nil {
					logRequestError(r, err, "failed to load organization %s for platform admin update", currentSlug)
				}
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: "organization not found", DialogAction: "edit", OrgSlug: currentSlug, OrgName: name, SearchQuery: searchQuery, Page: page})
				return
			}
			targetOrgSlug := canonifySlug(name)
			if targetOrgSlug != strings.TrimSpace(org.Slug) {
				if existing, err := s.identity.GetOrganizationBySlug(r.Context(), targetOrgSlug); err == nil && existing != nil && strings.TrimSpace(existing.ID) != strings.TrimSpace(org.ID) {
					s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: "organization slug already exists", DialogAction: "edit", OrgSlug: currentSlug, OrgName: name, SearchQuery: searchQuery, Page: page})
					return
				}
			}
			logoUpload, logoErrMsg := s.readOrganizationLogoUpload(r)
			if logoErrMsg != "" {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: logoErrMsg, DialogAction: "edit", OrgSlug: currentSlug, OrgName: name, SearchQuery: searchQuery, Page: page})
				return
			}
			previousLogoFileID := strings.TrimSpace(org.LogoFileID)
			logoFileID := previousLogoFileID
			if logoUpload != nil {
				logoFile, err := s.identity.UploadOrganizationLogo(r.Context(), targetOrgSlug, IdentityFile{
					Filename:    logoUpload.Filename,
					ContentType: logoUpload.ContentType,
					Data:        logoUpload.Data,
				})
				if err != nil {
					s.logAndRenderPlatformAdminError(w, r, admin, "", PlatformAdminErrors{Organization: "failed to upload logo", DialogAction: "edit", OrgSlug: currentSlug, OrgName: name, SearchQuery: searchQuery, Page: page}, err, "failed to upload updated logo for organization %s", targetOrgSlug)
					return
				}
				logoFileID = logoFile.ID
			}
			updatedOrg, err := s.identity.UpdateOrganizationAsAdmin(r.Context(), currentSlug, name, logoFileID, append([]IdentityRole(nil), org.Roles...))
			if err != nil {
				if isDuplicateSlugError(err) {
					s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: "organization slug already exists", DialogAction: "edit", OrgSlug: currentSlug, OrgName: name, SearchQuery: searchQuery, Page: page})
					return
				}
				s.logAndRenderPlatformAdminError(w, r, admin, "", PlatformAdminErrors{Organization: "failed to update organization", DialogAction: "edit", OrgSlug: currentSlug, OrgName: name, SearchQuery: searchQuery, Page: page}, err, "failed to update organization %s", currentSlug)
				return
			}
			if logoUpload != nil && previousLogoFileID != "" && previousLogoFileID != strings.TrimSpace(updatedOrg.LogoFileID) {
				if err := s.identity.DeleteOrganizationLogo(r.Context(), previousLogoFileID); err != nil && !errors.Is(err, ErrIdentityNotFound) {
					log.Printf("failed to delete previous organization logo %q: %v", previousLogoFileID, err)
				}
			}
			s.renderPlatformAdmin(w, r, admin, "organization updated", PlatformAdminErrors{SearchQuery: searchQuery, Page: page})
			return
		case "delete_org":
			currentSlug := strings.TrimSpace(r.FormValue("org_slug"))
			if currentSlug == "" {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: "organization not found", DialogAction: "delete", SearchQuery: searchQuery, Page: page})
				return
			}
			org, err := s.identity.GetOrganizationBySlug(r.Context(), currentSlug)
			if err != nil || org == nil {
				if err != nil {
					logRequestError(r, err, "failed to load organization %s for platform admin deletion", currentSlug)
				}
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: "organization not found", DialogAction: "delete", OrgSlug: currentSlug, SearchQuery: searchQuery, Page: page})
				return
			}
			previousLogoFileID := strings.TrimSpace(org.LogoFileID)
			if err := s.affiliationService().DeleteOrganization(r.Context(), currentSlug); err != nil {
				s.logAndRenderPlatformAdminError(w, r, admin, "", PlatformAdminErrors{Organization: "failed to delete organization", DialogAction: "delete", OrgSlug: currentSlug, OrgName: org.Name, SearchQuery: searchQuery, Page: page}, err, "failed to delete organization %s", currentSlug)
				return
			}
			if previousLogoFileID != "" {
				if err := s.identity.DeleteOrganizationLogo(r.Context(), previousLogoFileID); err != nil && !errors.Is(err, ErrIdentityNotFound) {
					log.Printf("failed to delete organization logo %q after deleting org %s: %v", previousLogoFileID, currentSlug, err)
				}
			}
			s.renderPlatformAdmin(w, r, admin, "organization deleted", PlatformAdminErrors{SearchQuery: searchQuery, Page: page})
			return
		default:
			s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: "unsupported action", SearchQuery: searchQuery, Page: page})
			return
		}
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func resolveOrgAdminActivePanel(r *http.Request, errs OrgAdminErrors, inviteLink string) string {
	if strings.TrimSpace(errs.Role) != "" {
		return "roles"
	}
	if strings.TrimSpace(errs.Users) != "" || strings.TrimSpace(errs.Invite) != "" || strings.TrimSpace(inviteLink) != "" {
		return "members"
	}
	if strings.TrimSpace(errs.Organization) != "" {
		return "profile"
	}
	if r != nil {
		// handleMyRoutes rewrites /my/organization/... to /organization/... before handlers run.
		// Match both forms (and trailing slash) via shared suffixes.
		path := strings.TrimSuffix(r.URL.Path, "/")
		switch {
		case strings.HasSuffix(path, "/organization/roles"):
			return "roles"
		case strings.HasSuffix(path, "/organization/members"):
			return "members"
		case strings.HasSuffix(path, "/organization/profile"):
			return "profile"
		}
	}
	return "profile"
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func buildOrgAdminRolePills(roles []Role) []OrgAdminRoleOption {
	rolePills := make([]OrgAdminRoleOption, 0, len(roles))
	for _, role := range roles {
		rolePills = append(rolePills, OrgAdminRoleOption{
			Slug:    role.Slug,
			Name:    role.Name,
			Palette: role.Palette,
		})
	}
	return rolePills
}

// roleOptionsForSlugs resolves requested role slugs against the org catalog for pill display.
func roleOptionsForSlugs(catalog []Role, slugs []string) []OrgAdminRoleOption {
	bySlug := make(map[string]Role, len(catalog))
	for _, role := range catalog {
		key := canonifySlug(role.Slug)
		if key == "" {
			continue
		}
		bySlug[key] = role
	}
	out := make([]OrgAdminRoleOption, 0, len(slugs))
	seen := make(map[string]struct{}, len(slugs))
	for _, slug := range canonifyRoleSlugs(slugs) {
		key := canonifySlug(slug)
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		if role, ok := bySlug[key]; ok {
			name := strings.TrimSpace(role.Name)
			if name == "" {
				name = role.Slug
			}
			out = append(out, OrgAdminRoleOption{
				Slug:    role.Slug,
				Name:    name,
				Palette: role.Palette,
			})
			continue
		}
		name := slug
		if isOrgAdminRoleSlug(slug) {
			name = "Org Admin"
		}
		out = append(out, OrgAdminRoleOption{
			Slug: slug,
			Name: name,
		})
	}
	return out
}

func organizationRoleInUse(roleSlug string, users []OrgAdminUserRow, invites []OrgAdminInviteRow) bool {
	trimmedRoleSlug := strings.TrimSpace(roleSlug)
	if trimmedRoleSlug == "" {
		return false
	}
	for _, user := range users {
		for _, role := range user.RoleOptions {
			if role.Selected && containsRole([]string{role.Slug}, trimmedRoleSlug) {
				return true
			}
		}
	}
	for _, invite := range invites {
		if containsRole(invite.RoleSlugs, trimmedRoleSlug) {
			return true
		}
	}
	return false
}

func buildOrgAdminRoleRows(roles []Role, users []OrgAdminUserRow, invites []OrgAdminInviteRow) []OrgAdminRoleRow {
	catalog := organizationCatalogRoles(roles)
	rows := make([]OrgAdminRoleRow, 0, len(catalog))
	for _, role := range catalog {
		inUse := organizationRoleInUse(role.Slug, users, invites)
		decision := CanDeleteCatalogRole(len(catalog), inUse)
		rows = append(rows, OrgAdminRoleRow{
			Slug:         strings.TrimSpace(role.Slug),
			Name:         strings.TrimSpace(role.Name),
			Palette:      role.Palette,
			InUse:        inUse,
			CanDelete:    decision.Allowed,
			DeleteReason: decision.Reason,
		})
	}
	return rows
}

func buildOrgAdminUserRowsFromIdentity(rolePills []OrgAdminRoleOption, users []IdentityUser) []OrgAdminUserRow {
	eligible := make([]IdentityUser, 0, len(users))
	for _, orgUser := range users {
		if isPlatformAdminIdentityUser(orgUser) {
			continue
		}
		eligible = append(eligible, orgUser)
	}
	adminCount := CountOrgAdmins(users)

	orgUsers := make([]OrgAdminUserRow, 0, len(eligible))
	for _, orgUser := range eligible {
		roleSlugs := decodeIdentityRoleLabels(orgUser.Labels)
		roleOptions := make([]OrgAdminRoleOption, 0, len(rolePills))
		for _, role := range rolePills {
			if isOrgAdminRoleSlug(role.Slug) {
				continue
			}
			roleOptions = append(roleOptions, OrgAdminRoleOption{
				Slug:     role.Slug,
				Name:     role.Name,
				Palette:  role.Palette,
				Selected: containsRole(roleSlugs, role.Slug),
			})
		}
		userID := strings.TrimSpace(orgUser.ID)
		if userID == "" {
			userID = strings.TrimSpace(orgUser.Email)
		}
		orgUsers = append(orgUsers, OrgAdminUserRow{
			UserID:                 userID,
			Email:                  orgUser.Email,
			Status:                 orgUser.Status,
			Activated:              !strings.EqualFold(strings.TrimSpace(orgUser.Status), "pending") && !strings.EqualFold(strings.TrimSpace(orgUser.Status), "invited"),
			IsOrgAdmin:             orgUser.IsOrgAdmin,
			OrgAdminStandingLocked: orgUser.IsOrgAdmin && adminCount < 2,
			CanDelete:              true,
			RoleOptions:            roleOptions,
		})
	}
	return orgUsers
}

// annotateOrgAdminUserRows marks the current admin's row and disables self-delete.
func annotateOrgAdminUserRows(rows []OrgAdminUserRow, current *AccountUser) {
	if current == nil {
		return
	}
	selfKey := firstNonEmpty(strings.TrimSpace(current.IdentityUserID), strings.TrimSpace(current.Email))
	if selfKey == "" {
		return
	}
	for i := range rows {
		if strings.TrimSpace(rows[i].UserID) != selfKey {
			continue
		}
		rows[i].IsSelf = true
		decision := CanDeleteMember(selfKey, strings.TrimSpace(rows[i].UserID))
		rows[i].CanDelete = decision.Allowed
		rows[i].DeleteReason = decision.Reason
	}
}

func buildOrgAdminInviteRowsFromMemberships(memberships []IdentityMembership, roles []Role, now time.Time) []OrgAdminInviteRow {
	orgInvites := make([]OrgAdminInviteRow, 0, len(memberships))
	for _, membership := range memberships {
		status := "accepted"
		if !membership.Confirmed {
			status = "pending"
			if !membership.InvitedAt.IsZero() && membership.InvitedAt.Add(7*24*time.Hour).Before(now) {
				status = "expired"
			}
		}
		roleSlugs := append([]string(nil), membership.RoleSlugs...)
		if membership.IsOrgAdmin {
			roleSlugs = canonifyRoleSlugs(append(roleSlugs, "org-admin"))
		}
		expiresAt := time.Time{}
		if !membership.InvitedAt.IsZero() {
			expiresAt = membership.InvitedAt.Add(7 * 24 * time.Hour)
		}
		var usedAt *time.Time
		if !membership.JoinedAt.IsZero() {
			joinedAt := membership.JoinedAt
			usedAt = &joinedAt
		}
		orgInvites = append(orgInvites, OrgAdminInviteRow{
			MembershipID:   strings.TrimSpace(membership.ID),
			Email:          membership.Email,
			RoleSlugs:      roleSlugs,
			Roles:          roleOptionsForSlugs(roles, roleSlugs),
			CreatedAt:      membership.InvitedAt,
			CreatedAtLabel: humanReadableTraceabilityTime(membership.InvitedAt),
			ExpiresAt:      expiresAt,
			UsedAt:         usedAt,
			Status:         status,
		})
	}
	return orgInvites
}

func pendingOrgAdminInviteRows(invites []OrgAdminInviteRow) []OrgAdminInviteRow {
	pending := make([]OrgAdminInviteRow, 0, len(invites))
	for _, invite := range invites {
		if !strings.EqualFold(strings.TrimSpace(invite.Status), "pending") {
			continue
		}
		pending = append(pending, invite)
	}
	return pending
}

func orgAdminPendingJoinRequestRows(ctx context.Context, s *Server, orgSlug string, roles []Role) ([]OrgAdminJoinRequestRow, error) {
	if s == nil || s.store == nil {
		return nil, nil
	}
	pending, err := s.affiliationService().ListPendingJoinRequests(ctx, orgSlug)
	if err != nil {
		return nil, err
	}
	rows := make([]OrgAdminJoinRequestRow, 0, len(pending))
	for _, req := range pending {
		rows = append(rows, OrgAdminJoinRequestRow{
			ID:             req.ID.Hex(),
			RequesterEmail: strings.TrimSpace(req.RequesterEmail),
			Roles:          roleOptionsForSlugs(roles, req.RoleSlugs),
			CreatedAt:      humanReadableTraceabilityTime(req.CreatedAt),
		})
	}
	return rows, nil
}

func (s *Server) joinAttentionRows(ctx context.Context, user *AccountUser) ([]OrgAdminJoinRequestRow, error) {
	if s == nil || user == nil {
		return nil, nil
	}
	identity := identityUserForAffiliation(user)
	pending, err := s.attentionService().PendingJoinRequests(ctx, identity)
	if err != nil {
		return nil, err
	}
	if len(pending) == 0 {
		return nil, nil
	}
	var roles []Role
	if s.identity != nil {
		if org, orgErr := s.identity.GetOrganizationBySlug(ctx, identity.OrgSlug); orgErr == nil && org != nil {
			roles = organizationCatalogRoles(rolesFromIdentityOrg(*org))
		}
	}
	rows := make([]OrgAdminJoinRequestRow, 0, len(pending))
	for _, req := range pending {
		rows = append(rows, OrgAdminJoinRequestRow{
			ID:             req.ID.Hex(),
			RequesterEmail: strings.TrimSpace(req.RequesterEmail),
			Roles:          roleOptionsForSlugs(roles, req.RoleSlugs),
			CreatedAt:      humanReadableTraceabilityTime(req.CreatedAt),
		})
	}
	return rows, nil
}

func (s *Server) streamAttentionRows(ctx context.Context, user *AccountUser) ([]StreamAttentionItem, error) {
	if s == nil || user == nil || user.IsPlatformAdmin {
		return nil, nil
	}
	return s.attentionService().PendingStreamActions(ctx, identityUserForAffiliation(user))
}

func (s *Server) upcomingStreamRows(ctx context.Context, user *AccountUser) ([]StreamUpcomingItem, error) {
	if s == nil || user == nil || user.IsPlatformAdmin {
		return nil, nil
	}
	return s.listUpcomingStreamInstances(ctx, user)
}

func orgAdminPostRedirect(r *http.Request, fallback string) string {
	next := strings.TrimSpace(r.FormValue("next"))
	if next == appHomePath || next == appHomePath+"/" {
		return appHomePath
	}
	return fallback
}

func (s *Server) loadOrgAdminState(ctx context.Context, user *AccountUser, orgSlug string) (Organization, []Role, []OrgAdminUserRow, []OrgAdminInviteRow, error) {
	if s.identity == nil {
		return Organization{}, nil, nil, nil, ErrIdentityNotFound
	}
	orgIdentity, err := s.identity.GetOrganizationBySlug(ctx, orgSlug)
	if err != nil || orgIdentity == nil {
		return Organization{}, nil, nil, nil, ErrIdentityNotFound
	}
	org := organizationFromIdentityOrg(*orgIdentity)
	roles := organizationCatalogRoles(rolesFromIdentityOrg(*orgIdentity))
	rolePills := buildOrgAdminRolePills(roles)

	identityUsers, identityUsersErr := s.identity.ListOrganizationUsers(ctx, org.Slug)
	if identityUsersErr != nil {
		return Organization{}, nil, nil, nil, identityUsersErr
	}
	orgUsers := buildOrgAdminUserRowsFromIdentity(rolePills, identityUsers)
	annotateOrgAdminUserRows(orgUsers, user)

	if memberships, membershipsErr := s.identity.ListOrganizationMemberships(ctx, org.Slug); membershipsErr == nil {
		return org, roles, orgUsers, buildOrgAdminInviteRowsFromMemberships(memberships, roles, s.nowUTC()), nil
	}
	return org, roles, orgUsers, nil, nil
}

func (s *Server) renderOrgAdminWithErrors(w http.ResponseWriter, r *http.Request, user *AccountUser, orgSlug, inviteLink string, errs OrgAdminErrors) {
	errs.Organization = strings.TrimSpace(errs.Organization)
	errs.Role = strings.TrimSpace(errs.Role)
	errs.Invite = strings.TrimSpace(errs.Invite)
	errs.Users = strings.TrimSpace(errs.Users)
	activePanel := resolveOrgAdminActivePanel(r, errs, inviteLink)

	org, roles, orgUsers, orgInvites, err := s.loadOrgAdminState(context.Background(), user, orgSlug)
	if err != nil {
		if !errors.Is(err, ErrIdentityNotFound) {
			log.Printf("failed to load org-admin state for org %s: %v", orgSlug, err)
		}
		http.Error(w, "organization not found", http.StatusNotFound)
		return
	}
	rolePills := buildOrgAdminRolePills(roles)
	roleRows := buildOrgAdminRoleRows(roles, orgUsers, orgInvites)
	pendingInvites := pendingOrgAdminInviteRows(orgInvites)

	pendingJoinRows, pendingJoinErr := orgAdminPendingJoinRequestRows(context.Background(), s, org.Slug, roles)
	if pendingJoinErr != nil {
		log.Printf("failed to load pending join requests for org %s: %v", org.Slug, pendingJoinErr)
		http.Error(w, "failed to load pending join requests", http.StatusInternalServerError)
		return
	}

	view := OrgAdminView{
		PageBase:            s.pageBaseForUser(user, "org_admin_body", "", ""),
		Breadcrumbs:         buildOrgAdminBreadcrumbs(activePanel),
		ActivePanel:         activePanel,
		Organization:        org,
		OrganizationLogoURL: organizationPath("logo/" + strings.TrimSpace(org.LogoAttachmentID)),
		OrganizationError:   errs.Organization,
		RoleError:           errs.Role,
		RoleDialogAction:    strings.TrimSpace(errs.RoleAction),
		RoleDialogSlug:      strings.TrimSpace(errs.RoleSlug),
		RoleDialogName:      strings.TrimSpace(errs.RoleName),
		RoleDialogPalette:   strings.TrimSpace(errs.RolePalette),
		InviteError:         errs.Invite,
		UsersError:          errs.Users,
		Roles:               roles,
		RolePills:           rolePills,
		RoleRows:            roleRows,
		Users:               orgUsers,
		Invites:             pendingInvites,
		PendingJoinRequests: pendingJoinRows,
		InviteLink:          strings.TrimSpace(inviteLink),
		Error:               firstNonEmpty(errs.Organization, errs.Role, errs.Invite, errs.Users),
	}
	if strings.TrimSpace(org.LogoAttachmentID) == "" {
		view.OrganizationLogoURL = ""
	}
	if wantsAdminConsolePartial(r) {
		if err := s.tmpl.ExecuteTemplate(w, "admin_console", orgAdminConsole(view)); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}
	if err := s.tmpl.ExecuteTemplate(w, "org_admin.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handleOrgAdminLogo(w http.ResponseWriter, r *http.Request) {
	admin, ok := s.requireOrgAdmin(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	logoID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/logo/"), "/")
	if logoID == "" {
		http.NotFound(w, r)
		return
	}
	if s.identity == nil {
		http.NotFound(w, r)
		return
	}
	org, err := s.identity.GetOrganizationBySlug(r.Context(), admin.OrgSlug)
	if err != nil || org == nil {
		if err != nil {
			logRequestError(r, err, "failed to load organization %s logo metadata", admin.OrgSlug)
		}
		http.NotFound(w, r)
		return
	}
	if strings.TrimSpace(org.LogoFileID) == "" || strings.TrimSpace(org.LogoFileID) != logoID {
		http.NotFound(w, r)
		return
	}
	logo, err := s.identity.GetOrganizationLogo(r.Context(), logoID)
	if err != nil {
		if !errors.Is(err, ErrIdentityNotFound) {
			logRequestError(r, err, "failed to load organization logo %s", logoID)
		}
		http.NotFound(w, r)
		return
	}
	contentType := strings.TrimSpace(logo.ContentType)
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	filename := sanitizeAttachmentFilename(logo.Filename)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", filename))
	_, _ = w.Write(logo.Data)
}

func (s *Server) handleOrganizationLogo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	orgSlug := strings.Trim(strings.TrimPrefix(r.URL.Path, "/organization/logo/"), "/")
	if orgSlug == "" || s.identity == nil {
		http.NotFound(w, r)
		return
	}
	org, err := s.identity.GetOrganizationBySlug(r.Context(), orgSlug)
	if err != nil || org == nil || strings.TrimSpace(org.LogoFileID) == "" {
		if err != nil && !errors.Is(err, ErrIdentityNotFound) {
			logRequestError(r, err, "failed to load organization %s logo metadata", orgSlug)
		}
		http.NotFound(w, r)
		return
	}
	logo, err := s.identity.GetOrganizationLogo(r.Context(), strings.TrimSpace(org.LogoFileID))
	if err != nil {
		if !errors.Is(err, ErrIdentityNotFound) {
			logRequestError(r, err, "failed to load organization %s logo", orgSlug)
		}
		http.NotFound(w, r)
		return
	}
	contentType := strings.TrimSpace(logo.ContentType)
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	filename := sanitizeAttachmentFilename(logo.Filename)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", filename))
	_, _ = w.Write(logo.Data)
}

func (s *Server) handlePlatformAdminLogo(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requirePlatformAdmin(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	logoID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/admin/organizations/logo/"), "/")
	if logoID == "" || s.identity == nil {
		http.NotFound(w, r)
		return
	}
	logo, err := s.identity.GetOrganizationLogo(r.Context(), logoID)
	if err != nil {
		if !errors.Is(err, ErrIdentityNotFound) {
			logRequestError(r, err, "failed to load organization logo %s for platform admin", logoID)
		}
		http.NotFound(w, r)
		return
	}
	contentType := strings.TrimSpace(logo.ContentType)
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	filename := sanitizeAttachmentFilename(logo.Filename)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", filename))
	_, _ = w.Write(logo.Data)
}

func (s *Server) handleOrgAdminPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	admin, ok := s.requireOrgAdmin(w, r)
	if !ok {
		return
	}
	s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{})
}

func (s *Server) handleOrgAdminRoles(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireOrgAdmin(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{})
		return
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			logAndHTTPError(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse org-admin roles form")
			return
		}
		intent := strings.TrimSpace(r.FormValue("intent"))
		if intent == "" {
			intent = "create_role"
		}
		if s.identity == nil {
			http.Error(w, "identity unavailable", http.StatusServiceUnavailable)
			return
		}
		org, err := s.identity.GetOrganizationBySlug(r.Context(), user.OrgSlug)
		if err != nil || org == nil {
			if err != nil {
				logRequestError(r, err, "failed to load organization %s for role creation", user.OrgSlug)
			}
			http.NotFound(w, r)
			return
		}
		orgUsers, listUsersErr := s.identity.ListOrganizationUsers(r.Context(), user.OrgSlug)
		if listUsersErr != nil {
			s.logAndRenderOrgAdminError(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: "failed to load organization users"}, listUsersErr, "failed to list organization users for role action in %s", user.OrgSlug)
			return
		}
		memberships, membershipsErr := s.identity.ListOrganizationMemberships(r.Context(), user.OrgSlug)
		if membershipsErr != nil {
			s.logAndRenderOrgAdminError(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: "failed to load organization users"}, membershipsErr, "failed to list organization memberships for role action in %s", user.OrgSlug)
			return
		}
		roleRows := buildOrgAdminRoleRows(rolesFromIdentityOrg(*org), buildOrgAdminUserRowsFromIdentity(buildOrgAdminRolePills(rolesFromIdentityOrg(*org)), orgUsers), buildOrgAdminInviteRowsFromMemberships(memberships, rolesFromIdentityOrg(*org), s.nowUTC()))

		findRoleRow := func(roleSlug string) *OrgAdminRoleRow {
			for idx := range roleRows {
				if containsRole([]string{roleRows[idx].Slug}, roleSlug) {
					return &roleRows[idx]
				}
			}
			return nil
		}

		sessionSecret, err := sessionSecretFromRequest(r)
		if err != nil {
			logAndHTTPError(w, r, http.StatusUnauthorized, "unauthorized", err, "failed to read session secret for org-admin role action")
			return
		}

		switch intent {
		case "create_role":
			name := strings.TrimSpace(r.FormValue("name"))
			palette := strings.TrimSpace(r.FormValue("palette"))
			if name == "" {
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: "role name is required", RoleAction: "create", RolePalette: palette})
				return
			}
			roleSlug := canonifyIdentityRoleSlug(name)
			if roleSlug == "" {
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: invalidRoleNameMessage, RoleAction: "create", RoleName: name, RolePalette: palette})
				return
			}
			if palette == "" {
				palette = defaultRolePaletteFromInput(name)
			}
			for _, existingRole := range ensureOrgAdminRoleOption(rolesFromIdentityOrg(*org)) {
				if strings.EqualFold(canonifyIdentityRoleSlug(existingRole.Slug), roleSlug) {
					s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: "role slug already exists", RoleAction: "create", RoleName: name, RolePalette: palette})
					return
				}
			}
			updatedRoles := append(append([]IdentityRole(nil), org.Roles...), IdentityRole{
				Slug:    roleSlug,
				Name:    name,
				Palette: canonifySlug(palette),
			})
			if _, err := s.identity.UpdateOrganization(r.Context(), sessionSecret, user.OrgSlug, org.Name, org.LogoFileID, updatedRoles); err != nil {
				if isDuplicateSlugError(err) {
					s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: "role slug already exists", RoleAction: "create", RoleName: name, RolePalette: palette})
					return
				}
				s.logAndRenderOrgAdminError(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: "failed to create role", RoleAction: "create", RoleName: name, RolePalette: palette}, err, "failed to update organization %s with new role %s", user.OrgSlug, roleSlug)
				return
			}
		case "set_role":
			currentSlug := strings.TrimSpace(r.FormValue("role_slug"))
			name := strings.TrimSpace(r.FormValue("name"))
			palette := strings.TrimSpace(r.FormValue("palette"))
			if currentSlug == "" {
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: "role not found", RoleAction: "edit"})
				return
			}
			if name == "" {
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: "role name is required", RoleAction: "edit", RoleSlug: currentSlug, RolePalette: palette})
				return
			}
			targetRow := findRoleRow(currentSlug)
			if targetRow == nil {
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: "role not found", RoleAction: "edit", RoleSlug: currentSlug, RoleName: name, RolePalette: palette})
				return
			}
			if targetRow.InUse {
				decision := CanEditCatalogRole(true)
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: decision.Reason, RoleAction: "edit", RoleSlug: currentSlug, RoleName: targetRow.Name, RolePalette: targetRow.Palette})
				return
			}
			roleSlug := canonifyIdentityRoleSlug(name)
			if roleSlug == "" {
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: invalidRoleNameMessage, RoleAction: "edit", RoleSlug: currentSlug, RoleName: name, RolePalette: palette})
				return
			}
			if palette == "" {
				palette = defaultRolePaletteFromInput(name)
			}
			updatedRoles := append([]IdentityRole(nil), org.Roles...)
			found := false
			for idx := range updatedRoles {
				if !containsRole([]string{updatedRoles[idx].Slug}, currentSlug) {
					if strings.EqualFold(canonifyIdentityRoleSlug(updatedRoles[idx].Slug), roleSlug) {
						s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: "role slug already exists", RoleAction: "edit", RoleSlug: currentSlug, RoleName: name, RolePalette: palette})
						return
					}
					continue
				}
				found = true
				updatedRoles[idx].Slug = roleSlug
				updatedRoles[idx].Name = name
				updatedRoles[idx].Palette = canonifySlug(palette)
				updatedRoles[idx].Color = ""
				updatedRoles[idx].Border = ""
			}
			if !found {
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: "role not found", RoleAction: "edit", RoleSlug: currentSlug, RoleName: name, RolePalette: palette})
				return
			}
			if _, err := s.identity.UpdateOrganization(r.Context(), sessionSecret, user.OrgSlug, org.Name, org.LogoFileID, updatedRoles); err != nil {
				if isDuplicateSlugError(err) {
					s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: "role slug already exists", RoleAction: "edit", RoleSlug: currentSlug, RoleName: name, RolePalette: palette})
					return
				}
				s.logAndRenderOrgAdminError(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: "failed to update role", RoleAction: "edit", RoleSlug: currentSlug, RoleName: name, RolePalette: palette}, err, "failed to update role %s in organization %s", currentSlug, user.OrgSlug)
				return
			}
		case "delete_role":
			currentSlug := strings.TrimSpace(r.FormValue("role_slug"))
			if currentSlug == "" {
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: "role not found", RoleAction: "delete"})
				return
			}
			targetRow := findRoleRow(currentSlug)
			if targetRow == nil {
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: "role not found", RoleAction: "delete", RoleSlug: currentSlug})
				return
			}
			if decision := CanDeleteCatalogRole(len(org.Roles), targetRow.InUse); !decision.Allowed {
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: decision.Reason, RoleAction: "delete", RoleSlug: currentSlug, RoleName: targetRow.Name})
				return
			}
			updatedRoles := make([]IdentityRole, 0, len(org.Roles))
			found := false
			for _, role := range org.Roles {
				if containsRole([]string{role.Slug}, currentSlug) {
					found = true
					continue
				}
				updatedRoles = append(updatedRoles, role)
			}
			if !found {
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: "role not found", RoleAction: "delete", RoleSlug: currentSlug})
				return
			}
			if _, err := s.identity.UpdateOrganization(r.Context(), sessionSecret, user.OrgSlug, org.Name, org.LogoFileID, updatedRoles); err != nil {
				s.logAndRenderOrgAdminError(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: "failed to delete role", RoleAction: "delete", RoleSlug: currentSlug, RoleName: targetRow.Name}, err, "failed to delete role %s from organization %s", currentSlug, user.OrgSlug)
				return
			}
		default:
			s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: "unsupported action"})
			return
		}
		http.Redirect(w, r, organizationPath("roles"), http.StatusSeeOther)
		return
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleOrgAdminUsers(w http.ResponseWriter, r *http.Request) {
	admin, ok := s.requireOrgAdmin(w, r)
	if !ok {
		return
	}
	if s.identity == nil {
		http.Error(w, "identity unavailable", http.StatusServiceUnavailable)
		return
	}
	if r.Method == http.MethodGet {
		http.Redirect(w, r, organizationPath("profile"), http.StatusSeeOther)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	contentType := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if strings.HasPrefix(contentType, "multipart/form-data") {
		r.Body = http.MaxBytesReader(w, r.Body, organizationLogoMaxBytes())
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			if isRequestTooLarge(err) {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Organization: "logo file too large"})
				return
			}
			logAndHTTPError(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse org-admin multipart form")
			return
		}
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
	} else if err := r.ParseForm(); err != nil {
		logAndHTTPError(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse org-admin users form")
		return
	}
	intent := strings.TrimSpace(r.FormValue("intent"))
	if intent == "" {
		intent = "invite"
	}

	switch intent {
	case "invite":
		email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
		if email == "" {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: "email is required"})
			return
		}
		org, err := s.identity.GetOrganizationBySlug(r.Context(), admin.OrgSlug)
		if err != nil || org == nil {
			if err != nil {
				logRequestError(r, err, "failed to load organization %s for invite", admin.OrgSlug)
			}
			http.NotFound(w, r)
			return
		}
		selectedRoles := requestedRoleSlugs(r.Form)
		isOrgAdmin := formRequestsOrgAdmin(r.Form)
		allowedRoles := organizationCatalogRoles(rolesFromIdentityOrg(*org))
		allowed := make(map[string]struct{}, len(allowedRoles))
		for _, role := range allowedRoles {
			allowed[strings.TrimSpace(role.Slug)] = struct{}{}
		}
		for _, roleSlug := range selectedRoles {
			if isOrgAdminRoleSlug(roleSlug) {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: "Org admin is not an organization role"})
				return
			}
			if _, ok := allowed[strings.TrimSpace(roleSlug)]; !ok {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: "role not found"})
				return
			}
		}
		businessRoles := append([]string(nil), selectedRoles...)
		memberships, err := s.identity.ListOrganizationMemberships(r.Context(), admin.OrgSlug)
		if err != nil {
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: "failed to create invite"}, err, "failed to list memberships for organization %s during invite", admin.OrgSlug)
			return
		}
		for _, membership := range memberships {
			if !strings.EqualFold(strings.TrimSpace(membership.Email), email) {
				continue
			}
			if membership.Confirmed {
				labels := make([]string, 0, len(businessRoles)+1)
				for _, roleSlug := range businessRoles {
					labels = append(labels, encodeIdentityRoleLabel(roleSlug))
				}
				if isOrgAdmin {
					labels = append(labels, identityOrgAdminLabel)
				}
				if _, err := s.identity.UpdateUserLabels(r.Context(), membership.UserID, labels); err != nil {
					s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: "failed to update user roles"}, err, "failed to update labels for invited member %s in organization %s", membership.UserID, admin.OrgSlug)
					return
				}
				http.Redirect(w, r, organizationPath("members"), http.StatusSeeOther)
				return
			}
			if roleSlugsKey(membership.RoleSlugs) == roleSlugsKey(businessRoles) && membership.IsOrgAdmin == isOrgAdmin {
				http.Redirect(w, r, organizationPath("members"), http.StatusSeeOther)
				return
			}
			sessionSecret, err := sessionSecretFromRequest(r)
			if err != nil {
				logAndHTTPError(w, r, http.StatusUnauthorized, "unauthorized", err, "failed to read session secret for membership update in %s", admin.OrgSlug)
				return
			}
			if _, err := s.identity.UpdateOrganizationMembership(r.Context(), sessionSecret, admin.OrgSlug, membership.ID, businessRoles, isOrgAdmin); err != nil {
				s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: "failed to create invite"}, err, "failed to update membership %s in organization %s", membership.ID, admin.OrgSlug)
				return
			}
			http.Redirect(w, r, organizationPath("members"), http.StatusSeeOther)
			return
		}
		existingUser, err := s.identity.GetUserByEmail(r.Context(), email)
		switch {
		case err == nil:
			if strings.EqualFold(strings.TrimSpace(existingUser.OrgSlug), strings.TrimSpace(admin.OrgSlug)) {
				labels := make([]string, 0, len(businessRoles)+1)
				for _, roleSlug := range businessRoles {
					labels = append(labels, encodeIdentityRoleLabel(roleSlug))
				}
				if isOrgAdmin {
					labels = append(labels, identityOrgAdminLabel)
				}
				if _, err := s.identity.UpdateUserLabels(r.Context(), existingUser.ID, labels); err != nil {
					s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: "failed to update user roles"}, err, "failed to update labels for existing user %s in organization %s", existingUser.ID, admin.OrgSlug)
					return
				}
				http.Redirect(w, r, organizationPath("members"), http.StatusSeeOther)
				return
			}
			if s.affiliationService().IsAffiliated(existingUser) {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: "email already belongs to another organization"})
				return
			}
		case err != nil && !errors.Is(err, ErrIdentityNotFound):
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: "failed to load existing user"}, err, "failed to look up existing user %s during invite", email)
			return
		}
		sessionSecret, err := sessionSecretFromRequest(r)
		if err != nil {
			logAndHTTPError(w, r, http.StatusUnauthorized, "unauthorized", err, "failed to read session secret for invite creation in %s", admin.OrgSlug)
			return
		}
		if _, err := s.affiliationService().InviteUser(r.Context(), InviteUserCommand{
			OrgSlug:       admin.OrgSlug,
			Email:         email,
			RedirectURL:   inviteRedirectURL(r),
			RoleSlugs:     businessRoles,
			IsOrgAdmin:    isOrgAdmin,
			SessionSecret: sessionSecret,
		}); err != nil {
			if errors.Is(err, ErrAffiliationAlreadyAffiliated) {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: "email already belongs to another organization"})
				return
			}
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: "failed to create invite"}, err, "failed to create invite for %s in organization %s", email, admin.OrgSlug)
			return
		}
		http.Redirect(w, r, organizationPath("members"), http.StatusSeeOther)
	case "update_org":
		name := strings.TrimSpace(r.FormValue("name"))
		if name == "" {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Organization: "organization name is required"})
			return
		}
		org, err := s.identity.GetOrganizationBySlug(r.Context(), admin.OrgSlug)
		if err != nil || org == nil {
			if err != nil {
				logRequestError(r, err, "failed to load organization %s for update", admin.OrgSlug)
			}
			http.NotFound(w, r)
			return
		}
		targetOrgSlug := canonifySlug(name)
		if targetOrgSlug != strings.TrimSpace(org.Slug) {
			if existing, err := s.identity.GetOrganizationBySlug(r.Context(), targetOrgSlug); err == nil && existing != nil && strings.TrimSpace(existing.ID) != strings.TrimSpace(org.ID) {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Organization: "organization slug already exists"})
				return
			}
		}
		logoUpload, logoErrMsg := s.readOrganizationLogoUpload(r)
		if logoErrMsg != "" {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Organization: logoErrMsg})
			return
		}
		previousLogoFileID := strings.TrimSpace(org.LogoFileID)
		logoFileID := previousLogoFileID
		if logoUpload != nil {
			logoFile, err := s.identity.UploadOrganizationLogo(r.Context(), targetOrgSlug, IdentityFile{
				Filename:    logoUpload.Filename,
				ContentType: logoUpload.ContentType,
				Data:        logoUpload.Data,
			})
			if err != nil {
				s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Organization: "failed to upload logo"}, err, "failed to upload updated logo for organization %s", targetOrgSlug)
				return
			}
			logoFileID = logoFile.ID
		}
		sessionSecret, err := sessionSecretFromRequest(r)
		if err != nil {
			logAndHTTPError(w, r, http.StatusUnauthorized, "unauthorized", err, "failed to read session secret for organization update in %s", admin.OrgSlug)
			return
		}
		updatedOrg, err := s.identity.UpdateOrganization(r.Context(), sessionSecret, admin.OrgSlug, name, logoFileID, append([]IdentityRole(nil), org.Roles...))
		if err != nil {
			if isDuplicateSlugError(err) {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Organization: "organization slug already exists"})
				return
			}
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Organization: "failed to update organization"}, err, "failed to update organization %s", admin.OrgSlug)
			return
		}
		if logoUpload != nil && previousLogoFileID != "" && previousLogoFileID != strings.TrimSpace(updatedOrg.LogoFileID) {
			if err := s.identity.DeleteOrganizationLogo(r.Context(), previousLogoFileID); err != nil && !errors.Is(err, ErrIdentityNotFound) {
				log.Printf("failed to delete previous organization logo %q: %v", previousLogoFileID, err)
			}
		}
		http.Redirect(w, r, organizationPath("profile"), http.StatusSeeOther)
	case "set_roles":
		userID := strings.TrimSpace(r.FormValue("userId"))
		if userID == "" {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: "user is required"})
			return
		}
		org, err := s.identity.GetOrganizationBySlug(r.Context(), admin.OrgSlug)
		if err != nil || org == nil {
			if err != nil {
				logRequestError(r, err, "failed to load organization %s for role update", admin.OrgSlug)
			}
			http.NotFound(w, r)
			return
		}
		targetUsers, err := s.identity.ListOrganizationUsers(r.Context(), admin.OrgSlug)
		if err != nil {
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: "user not found"}, err, "failed to list organization users for %s", admin.OrgSlug)
			return
		}
		var target *IdentityUser
		for idx := range targetUsers {
			targetKey := firstNonEmpty(targetUsers[idx].ID, targetUsers[idx].Email)
			if strings.TrimSpace(targetKey) == userID {
				target = &targetUsers[idx]
				break
			}
		}
		if target == nil {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: "user not found"})
			return
		}
		if isPlatformAdminIdentityUser(*target) {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: "user not found"})
			return
		}
		selectedRoles := requestedRoleSlugs(r.Form)
		isOrgAdmin := formRequestsOrgAdmin(r.Form)
		allowedRoles := organizationCatalogRoles(rolesFromIdentityOrg(*org))
		allowed := make(map[string]struct{}, len(allowedRoles))
		for _, role := range allowedRoles {
			allowed[strings.TrimSpace(role.Slug)] = struct{}{}
		}
		for _, roleSlug := range selectedRoles {
			if isOrgAdminRoleSlug(roleSlug) {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: "Org admin is not an organization role"})
				return
			}
			if _, ok := allowed[strings.TrimSpace(roleSlug)]; !ok {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: "role not found"})
				return
			}
		}
		if target.IsOrgAdmin && !isOrgAdmin {
			otherAdmins := 0
			for _, orgUser := range targetUsers {
				if isPlatformAdminIdentityUser(orgUser) {
					continue
				}
				if !orgUser.IsOrgAdmin {
					continue
				}
				if firstNonEmpty(orgUser.ID, orgUser.Email) == firstNonEmpty(target.ID, target.Email) {
					continue
				}
				otherAdmins++
			}
			if decision := CanChangeOrgAdmin(true, false, otherAdmins); !decision.Allowed {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: decision.Reason})
				return
			}
		}
		labels := make([]string, 0, len(target.Labels)+len(selectedRoles)+1)
		for _, label := range target.Labels {
			if isManagedIdentityLabel(label) {
				continue
			}
			labels = append(labels, strings.TrimSpace(label))
		}
		for _, roleSlug := range selectedRoles {
			labels = append(labels, encodeIdentityRoleLabel(roleSlug))
		}
		if isOrgAdmin {
			labels = append(labels, identityOrgAdminLabel)
		}
		if _, err := s.identity.UpdateUserLabels(r.Context(), target.ID, labels); err != nil {
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: "failed to update user roles"}, err, "failed to update labels for user %s in organization %s", target.ID, admin.OrgSlug)
			return
		}
		http.Redirect(w, r, organizationPath("members"), http.StatusSeeOther)
	case "delete_user":
		userID := strings.TrimSpace(r.FormValue("userId"))
		if userID == "" {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: "user is required"})
			return
		}
		memberships, err := s.identity.ListOrganizationMemberships(r.Context(), admin.OrgSlug)
		if err != nil {
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: "user not found"}, err, "failed to list memberships for organization %s during delete", admin.OrgSlug)
			return
		}
		var target *IdentityMembership
		for idx := range memberships {
			targetKey := firstNonEmpty(memberships[idx].UserID, memberships[idx].Email)
			if strings.TrimSpace(targetKey) == userID {
				target = &memberships[idx]
				break
			}
		}
		if target == nil {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: "user not found"})
			return
		}
		if isPlatformAdminMembership(*target) {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: "user not found"})
			return
		}
		if decision := CanDeleteMember(firstNonEmpty(admin.IdentityUserID, admin.Email), firstNonEmpty(target.UserID, target.Email)); !decision.Allowed {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: decision.Reason})
			return
		}
		sessionSecret, err := sessionSecretFromRequest(r)
		if err != nil {
			logAndHTTPError(w, r, http.StatusUnauthorized, "unauthorized", err, "failed to read session secret for membership delete in %s", admin.OrgSlug)
			return
		}
		if err := s.affiliationService().RemoveOrganizationMember(r.Context(), sessionSecret, admin.OrgSlug, target.ID, target.UserID); err != nil {
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: "failed to delete user"}, err, "failed to delete membership %s in organization %s", target.ID, admin.OrgSlug)
			return
		}
		http.Redirect(w, r, organizationPath("members"), http.StatusSeeOther)
	case "delete_invite":
		membershipID := strings.TrimSpace(r.FormValue("membership_id"))
		if membershipID == "" {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: "invite is required"})
			return
		}
		sessionSecret, err := sessionSecretFromRequest(r)
		if err != nil {
			logAndHTTPError(w, r, http.StatusUnauthorized, "unauthorized", err, "failed to read session secret for invite delete in %s", admin.OrgSlug)
			return
		}
		if err := s.affiliationService().CancelPendingInvite(r.Context(), sessionSecret, admin.OrgSlug, membershipID); err != nil {
			if errors.Is(err, ErrAffiliationNotFound) {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: "invite not found"})
				return
			}
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: "failed to delete invite"}, err, "failed to delete invite membership %s in organization %s", membershipID, admin.OrgSlug)
			return
		}
		http.Redirect(w, r, organizationPath("members"), http.StatusSeeOther)
	case "approve_join":
		requestIDHex := strings.TrimSpace(r.FormValue("request_id"))
		requestID, err := primitive.ObjectIDFromHex(requestIDHex)
		if err != nil {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: "join request not found"})
			return
		}
		if _, err := s.affiliationService().ApproveJoinRequest(r.Context(), requestID, identityUserForAffiliation(admin)); err != nil {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: affiliationJoinDecideFormError(err)})
			return
		}
		http.Redirect(w, r, orgAdminPostRedirect(r, organizationPath("members")), http.StatusSeeOther)
	case "reject_join":
		requestIDHex := strings.TrimSpace(r.FormValue("request_id"))
		requestID, err := primitive.ObjectIDFromHex(requestIDHex)
		if err != nil {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: "join request not found"})
			return
		}
		reason := strings.TrimSpace(r.FormValue("reason"))
		if _, err := s.affiliationService().RejectJoinRequest(r.Context(), requestID, identityUserForAffiliation(admin), reason); err != nil {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: affiliationJoinDecideFormError(err)})
			return
		}
		http.Redirect(w, r, orgAdminPostRedirect(r, organizationPath("members")), http.StatusSeeOther)
	default:
		s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: "unsupported action"})
	}
}

func cloneRequestWithPath(r *http.Request, path string) *http.Request {
	clone := r.Clone(r.Context())
	if clone.URL != nil {
		copied := *clone.URL
		copied.Path = path
		clone.URL = &copied
	}
	clone.RequestURI = path
	return clone
}

func cloneRequestWithSelectedSubstep(r *http.Request, substepID string) *http.Request {
	clone := r.Clone(r.Context())
	if clone.URL != nil {
		copied := *clone.URL
		query := copied.Query()
		substepID = strings.TrimSpace(substepID)
		if substepID == "" {
			query.Del("substep")
		} else {
			query.Set("substep", substepID)
		}
		copied.RawQuery = query.Encode()
		clone.URL = &copied
	}
	if clone.URL != nil {
		clone.RequestURI = clone.URL.RequestURI()
	}
	return clone
}

func (s *Server) handleStreamRoutes(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/streams/")
	parts := strings.Split(path, "/")
	if len(parts) == 0 || strings.TrimSpace(parts[0]) == "" {
		http.NotFound(w, r)
		return
	}
	workflowKey := strings.TrimSpace(parts[0])
	user, _, _ := s.currentUser(r)
	cfg, err := s.resolveWorkflowForUser(r.Context(), workflowKey, user)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	scopedReq := r.WithContext(context.WithValue(r.Context(), workflowContextKey{}, workflowContextValue{
		Key: workflowKey,
		Cfg: cfg,
	}))
	if len(parts) == 1 || (len(parts) == 2 && parts[1] == "") {
		s.handleWorkflowHome(w, scopedReq)
		return
	}
	tail := "/" + strings.Join(parts[1:], "/")
	switch {
	case tail == "/instance/start":
		s.handleStartProcess(w, cloneRequestWithPath(scopedReq, tail))
		return
	case tail == "/delete":
		if cfg.isOrgKind() {
			http.NotFound(w, r)
			return
		}
		s.handleDeleteWorkflow(w, cloneRequestWithPath(scopedReq, tail))
		return
	case strings.HasPrefix(tail, "/instance/"):
		s.handleProcessRoutes(w, cloneRequestWithPath(scopedReq, tail))
		return
	case tail == "/events":
		if cfg.isOrgKind() {
			http.NotFound(w, r)
			return
		}
		s.handleEvents(w, cloneRequestWithPath(scopedReq, tail))
		return
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handleDeleteWorkflow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	user, _, ok := s.requireVerifiedPage(w, r)
	if !ok {
		return
	}
	workflowKey, cfg, err := s.selectedWorkflowUnvalidated(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if s.store == nil {
		http.Error(w, "store not configured", http.StatusInternalServerError)
		return
	}

	streamID, err := primitive.ObjectIDFromHex(workflowKey)
	if err != nil {
		redirectHomeWithMessage(w, r, "error", "Only saved streams can be deleted.")
		return
	}
	stream, err := s.store.LoadFormataBuilderStreamByID(r.Context(), streamID)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			redirectHomeWithMessage(w, r, "error", "Stream not found.")
			return
		}
		http.Error(w, "failed to load stream", http.StatusInternalServerError)
		return
	}

	hasProcesses, err := s.store.HasProcessesByWorkflow(r.Context(), workflowKey)
	if err != nil {
		http.Error(w, "failed to check stream processes", http.StatusInternalServerError)
		return
	}
	if s.authorizer == nil {
		http.Error(w, "cerbos check failed", http.StatusBadGateway)
		return
	}
	allowed, err := s.authorizer.CanDeleteStream(r.Context(), user, workflowKey, formataStreamCreatorID(*stream), hasProcesses)
	if err != nil {
		logRequestError(r, err, "cerbos check failed for stream %s delete", workflowKey)
		http.Error(w, "cerbos check failed", http.StatusBadGateway)
		return
	}
	canPurgeWorkflowData, err := s.canPurgeWorkflowData(r.Context(), user, workflowKey)
	if err != nil {
		logRequestError(r, err, "cerbos check failed for stream %s purge_history", workflowKey)
		http.Error(w, "cerbos check failed", http.StatusBadGateway)
		return
	}
	if !allowed {
		switch {
		case hasProcesses && !canPurgeWorkflowData:
			redirectHomeWithMessage(w, r, "error", cfg.Workflow.Name+" cannot be deleted because one or more processes have already been started.")
		default:
			redirectHomeWithMessage(w, r, "error", "Only the stream creator or a platform admin can delete "+cfg.Workflow.Name+".")
		}
		return
	}

	if canPurgeWorkflowData {
		if err := s.store.DeleteWorkflowData(r.Context(), workflowKey); err != nil {
			http.Error(w, "failed to delete stream data", http.StatusInternalServerError)
			return
		}
	}
	if err := s.store.DeleteFormataBuilderStream(r.Context(), streamID); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			redirectHomeWithMessage(w, r, "error", "Stream not found.")
			return
		}
		http.Error(w, "failed to delete stream", http.StatusInternalServerError)
		return
	}

	redirectHomeWithMessage(w, r, "confirmation", cfg.Workflow.Name+" was deleted.")
}

func (s *Server) buildWorkflowHomeView(ctx context.Context, r *http.Request, user *AccountUser, workflowKey string, cfg RuntimeConfig, workflowError string) HomeView {
	sortKey := normalizeHomeSortKey(strings.TrimSpace(r.URL.Query().Get("sort")))
	statusFilter := normalizeHomeStatusFilter(r.URL.Query().Get("filter"))
	page := parsePositiveInt(r.URL.Query().Get("page"), 1)
	processesRaw, err := s.store.ListRecentProcessesByWorkflow(ctx, workflowKey, 0)
	if err != nil {
		logRequestError(r, err, "failed to list recent processes for workflow %s", workflowKey)
		processesRaw = nil
	}
	actor := actorFromAccountUser(user, workflowKey)
	if len(actor.RoleSlugs) == 0 && !s.enforceAuth {
		actor.RoleSlugs = s.roles(cfg)
		if len(actor.RoleSlugs) > 0 {
			actor.Role = actor.RoleSlugs[0]
		}
	}
	roleMeta := s.roleMetaIndex(ctx)

	totalSubsteps := countWorkflowSubsteps(cfg.Workflow)
	var processes []StreamInstanceCard
	path := streamPath(workflowKey)
	for _, process := range processesRaw {
		process.Progress = normalizeProgressKeys(process.Progress)
		status := deriveProcessStatus(cfg.Workflow, &process)
		doneCount, lastDoneAt, lastDigest := processProgressStats(cfg.Workflow, &process)
		percent := 0
		if totalSubsteps > 0 {
			percent = int(float64(doneCount) / float64(totalSubsteps) * 100)
		}
		item := StreamInstanceCard{
			ID:                 process.ID.Hex(),
			Name:               strings.TrimSpace(process.Name),
			Status:             status,
			StatusLabel:        processStatusLabel(status),
			DetailHref:         streamInstancePath(workflowKey, process.ID.Hex()),
			CreatedAt:          humanReadableTraceabilityTime(process.CreatedAt),
			CreatedAtISO:       rfc3339UTC(process.CreatedAt),
			CreatedAtTime:      process.CreatedAt,
			DoneSubsteps:       doneCount,
			TotalSubsteps:      totalSubsteps,
			Percent:            percent,
			LastNotarizedAt:    humanReadableTraceabilityTime(lastDoneAt),
			LastNotarizedAtISO: rfc3339UTC(lastDoneAt),
			LastDigestShort:    lastDigest,
		}
		if item.Status == "active" {
			if _, ok := nextAuthorizedSubstepBody(cfg.Workflow, &process, workflowKey, actor, roleMeta, cfg.Roles); ok {
				item.Status = "available"
				item.StatusLabel = processStatusLabel(item.Status)
			}
		}
		processes = append(processes, item)
	}

	filterOptions := buildHomeFilterOptions(processes)
	activeGroup := buildHomeActiveProcessGroup(path, processes, statusFilter, sortKey, page)

	preview := makeStreamInstanceDetailReadOnly(
		s.buildStreamInstanceDetailView(ctx, cfg, workflowKey, buildWorkflowPreviewProcess(cfg.Workflow, workflowKey), actor, "", "", streamInstanceDetailOptions{}),
		"Preview only. Start an instance to submit data.",
	)
	preview.HideStatus = true

	base := s.pageBaseForUser(user, "home_body", workflowKey, cfg.Workflow.Name)
	if r != nil {
		base.ToastError = toastErrorMessage(r)
	}
	view := HomeView{
		PageBase:            base,
		Breadcrumbs:         buildStreamBreadcrumbs(workflowKey, cfg.Workflow.Name),
		WorkflowDescription: normalizeOptionalText(cfg.Workflow.Description),
		Error:               workflowError,
		Sort:                sortKey,
		StatusFilter:        statusFilter,
		FilterOptions:       filterOptions,
		ProcessGroups:       []ProcessStatusGroup{activeGroup},
		Preview:             preview,
		ShowPreview:         true,
		LiveUpdates:         true,
	}
	if streamIsStartable(user, cfg) {
		view.Start = &StartStreamInstanceView{
			DialogID:    "new-instance-dialog",
			StartAction: streamPath(workflowKey) + "/instance/start",
			ReturnPath:  streamPath(workflowKey) + "/",
		}
	}
	return view
}

func (s *Server) buildOrgWorkflowHomeView(ctx context.Context, r *http.Request, user *AccountUser, workflowKey string, cfg RuntimeConfig, workflowError string) HomeView {
	sortKey := normalizeHomeSortKey(strings.TrimSpace(r.URL.Query().Get("sort")))
	statusFilter := normalizeHomeStatusFilter(r.URL.Query().Get("filter"))
	page := parsePositiveInt(r.URL.Query().Get("page"), 1)

	scope := org.Scope{Org: strings.TrimSpace(user.OrgSlug), Stream: cfg.OrgStreamKey}
	orgCfg, err := s.loadOrgActiveConfig(ctx, scope)
	if err != nil {
		logRequestError(r, err, "failed to load Org Config for stream %s", workflowKey)
		orgCfg = org.OrgConfig{}
	}
	domain := org.EmptyDomain()
	if s.orgDomains != nil {
		if loaded, domainErr := s.orgDomains.Get(ctx, scope); domainErr == nil {
			domain = loaded
		} else if !errors.Is(domainErr, org.ErrNotFound) {
			logRequestError(r, domainErr, "failed to load Org Domain for stream %s", workflowKey)
		}
	}
	op := org.OperatorIdentity{
		Org:   scope.Org,
		Roles: append([]string(nil), user.RoleSlugs...),
	}
	processes := orgStreamInstanceCards(orgCfg, domain, op, workflowKey)
	path := streamPath(workflowKey)
	filterOptions := buildHomeFilterOptions(processes)
	activeGroup := buildHomeActiveProcessGroup(path, processes, statusFilter, sortKey, page)

	base := s.pageBaseForUser(user, "home_body", workflowKey, cfg.Workflow.Name)
	if r != nil {
		base.ToastError = toastErrorMessage(r)
	}
	view := HomeView{
		PageBase:            base,
		Breadcrumbs:         buildStreamBreadcrumbs(workflowKey, cfg.Workflow.Name),
		WorkflowDescription: normalizeOptionalText(cfg.Workflow.Description),
		Error:               workflowError,
		Sort:                sortKey,
		StatusFilter:        statusFilter,
		FilterOptions:       filterOptions,
		ProcessGroups:       []ProcessStatusGroup{activeGroup},
		ShowPreview:         false,
		LiveUpdates:         true,
		OrgEventsStream:     strings.TrimSpace(cfg.OrgStreamKey),
	}
	if orgStreamIsStartable(user, orgCfg) {
		view.Start = &StartStreamInstanceView{
			DialogID:    "new-instance-dialog",
			StartAction: streamPath(workflowKey) + "/instance/start",
			ReturnPath:  streamPath(workflowKey) + "/",
			Direct:      true,
		}
	}
	return view
}

func (s *Server) renderStreamDashboard(w http.ResponseWriter, view HomeView) {
	if err := s.tmpl.ExecuteTemplate(w, "stream.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) renderStreamDashboardResults(w http.ResponseWriter, view HomeView) {
	if err := s.tmpl.ExecuteTemplate(w, "stream_dashboard_results", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handleWorkflowHome(w http.ResponseWriter, r *http.Request) {
	user, _, ok := s.requireVerifiedPage(w, r)
	if !ok {
		return
	}
	workflowKey, cfg, err := s.selectedWorkflowUnvalidated(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	ctx := r.Context()
	workflowError := homePickerMessage(r, "error")
	if !cfg.isOrgKind() {
		if validationErr := s.validateWorkflowRefs(ctx, cfg); validationErr != nil {
			var refErr *WorkflowRefValidationError
			if !errors.As(validationErr, &refErr) {
				http.Error(w, validationErr.Error(), http.StatusInternalServerError)
				return
			}
			if workflowError == "" {
				workflowError = refErr.Error()
			}
		}
	}

	var view HomeView
	if cfg.isOrgKind() {
		view = s.buildOrgWorkflowHomeView(ctx, r, user, workflowKey, cfg, workflowError)
	} else {
		view = s.buildWorkflowHomeView(ctx, r, user, workflowKey, cfg, workflowError)
	}
	if isHTMXRequest(r) {
		s.renderStreamDashboardResults(w, view)
		return
	}
	s.renderStreamDashboard(w, view)
}

func (s *Server) handleStartProcess(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	workflowKey, cfg, ok := s.selectedWorkflowOrRedirectHome(w, r)
	if !ok {
		return
	}
	user, _, ok := s.requireVerifiedPage(w, r)
	if !ok {
		return
	}
	if cfg.isOrgKind() {
		s.handleOrgStartProcess(w, r, user, cfg)
		return
	}
	fallbackReturn := streamPath(workflowKey) + "/"
	_ = r.ParseForm()
	returnPath := safeReturnPath(r.FormValue("next"), fallbackReturn)
	name := normalizeProcessName(r.FormValue("name"))
	if name == "" {
		redirectWithToastError(w, r, returnPath, errInstanceNameRequired)
		return
	}
	if !streamIsStartable(user, cfg) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	ctx := r.Context()
	process := Process{
		WorkflowDefID: s.workflowDefID,
		WorkflowKey:   workflowKey,
		Name:          name,
		CreatedAt:     s.nowUTC(),
		CreatedBy:     "demo",
		Status:        "active",
		Progress:      map[string]ProcessStep{},
	}
	for _, step := range sortedSteps(cfg.Workflow) {
		for _, sub := range sortedSubsteps(step) {
			process.Progress[encodeProgressKey(sub.SubstepID)] = ProcessStep{State: "pending"}
		}
	}
	id, err := s.store.InsertProcess(ctx, process)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.broadcastWorkflowLive(workflowKey, cfg)
	http.Redirect(w, r, streamInstancePath(workflowKey, id.Hex()), http.StatusSeeOther)
}

func (s *Server) handleOrgStartProcess(w http.ResponseWriter, r *http.Request, user *AccountUser, cfg RuntimeConfig) {
	scope := org.Scope{Org: strings.TrimSpace(user.OrgSlug), Stream: cfg.OrgStreamKey}
	orgCfg, err := s.loadOrgActiveConfig(r.Context(), scope)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !orgStreamIsStartable(user, orgCfg) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	http.Redirect(w, r, appOrgStreamNewPath(cfg.OrgStreamKey), http.StatusSeeOther)
}

const maxProcessNameRunes = 80

func normalizeProcessName(input string) string {
	name := strings.Join(strings.Fields(input), " ")
	if name == "" {
		return ""
	}
	runes := []rune(name)
	if len(runes) > maxProcessNameRunes {
		return string(runes[:maxProcessNameRunes])
	}
	return name
}

func (s *Server) defaultWorkflowKey() string {
	catalog, err := s.workflowCatalog()
	if err == nil {
		if _, ok := catalog["workflow"]; ok {
			return "workflow"
		}
		keys := sortedWorkflowKeys(catalog)
		if len(keys) > 0 {
			return keys[0]
		}
	}
	base := strings.TrimSpace(filepath.Base(strings.TrimSpace(s.configDir)))
	if base == "" || base == "." || base == string(filepath.Separator) || base == "config" {
		return "workflow"
	}
	return strings.TrimSpace(base)
}

func (s *Server) processBelongsToWorkflow(process *Process, workflowKey string) bool {
	if process == nil {
		return false
	}
	current := strings.TrimSpace(process.WorkflowKey)
	if current == workflowKey {
		return true
	}
	return current == "" && workflowKey == s.defaultWorkflowKey()
}

func (s *Server) handleProcessRoutes(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/instance/")
	parts := strings.Split(path, "/")
	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	processID := parts[0]
	_, cfg, _ := s.selectedWorkflowUnvalidated(r)
	if cfg.isOrgKind() {
		if len(parts) == 1 && r.Method == http.MethodGet {
			s.handleProcessPage(w, r, processID)
			return
		}
		http.NotFound(w, r)
		return
	}
	if len(parts) == 1 && r.Method == http.MethodGet {
		s.handleProcessPage(w, r, processID)
		return
	}
	if len(parts) == 2 && parts[1] == "files.zip" && r.Method == http.MethodGet {
		s.handleDownloadAllFiles(w, r, processID)
		return
	}
	if len(parts) == 2 && parts[1] == "notarized.json" && r.Method == http.MethodGet {
		s.handleNotarizedJSON(w, r, processID)
		return
	}
	if len(parts) == 2 && parts[1] == "merkle.json" && r.Method == http.MethodGet {
		s.handleMerkleJSON(w, r, processID)
		return
	}
	if len(parts) == 2 && parts[1] == "content" && r.Method == http.MethodGet {
		s.handleProcessContentPartial(w, r, processID)
		return
	}
	if len(parts) == 2 && parts[1] == "downloads" && r.Method == http.MethodGet {
		s.handleProcessDownloadsPartial(w, r, processID)
		return
	}
	if len(parts) == 2 && parts[1] == "terminate" && r.Method == http.MethodPost {
		s.handleTerminateProcess(w, r, processID)
		return
	}
	if len(parts) == 4 && parts[1] == "substep" && parts[3] == "complete" && r.Method == http.MethodPost {
		s.handleCompleteSubstep(w, r, processID, parts[2])
		return
	}
	if len(parts) == 4 && parts[1] == "substep" && parts[3] == "override" {
		switch r.Method {
		case http.MethodGet:
			s.handleGetSubstepOverride(w, r, processID, parts[2])
		case http.MethodPost:
			s.handleSaveSubstepOverride(w, r, processID, parts[2])
		default:
			http.NotFound(w, r)
		}
		return
	}
	if len(parts) == 4 && parts[1] == "attachment" && parts[3] == "file" && r.Method == http.MethodGet {
		s.handleDownloadProcessAttachment(w, r, processID, parts[2])
		return
	}
	http.NotFound(w, r)
}

func (s *Server) handleProcessPage(w http.ResponseWriter, r *http.Request, processID string) {
	user, _, ok := s.requireVerifiedPage(w, r)
	if !ok {
		return
	}
	workflowKey, cfg, ok := s.selectedWorkflowOrRedirectHome(w, r)
	if !ok {
		return
	}
	if cfg.isOrgKind() {
		s.handleOrgProcessPage(w, r, user, workflowKey, cfg, processID)
		return
	}
	ctx := r.Context()
	process, err := s.loadProcess(ctx, processID)
	if err != nil {
		http.Error(w, "process not found", http.StatusNotFound)
		return
	}
	if !s.processBelongsToWorkflow(process, workflowKey) {
		http.Error(w, "process not found", http.StatusNotFound)
		return
	}
	process = s.ensureProcessCompletionArtifacts(ctx, cfg, workflowKey, process)
	actor := Actor{
		ID:          accountActorID(user),
		OrgSlug:     user.OrgSlug,
		RoleSlugs:   append([]string(nil), user.RoleSlugs...),
		WorkflowKey: workflowKey,
	}
	if len(actor.RoleSlugs) == 0 && !s.enforceAuth {
		actor.RoleSlugs = s.roles(cfg)
	}
	if len(actor.RoleSlugs) > 0 {
		actor.Role = actor.RoleSlugs[0]
	}
	selectedSubstepID := strings.TrimSpace(r.URL.Query().Get("substep"))
	view := s.buildProcessPageView(
		ctx,
		s.pageBaseForUser(user, "process_body", workflowKey, cfg.Workflow.Name),
		cfg,
		workflowKey,
		process,
		actor,
		selectedSubstepID,
		"",
	)
	if err := s.tmpl.ExecuteTemplate(w, "process.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handleOrgProcessPage(w http.ResponseWriter, r *http.Request, user *AccountUser, workflowKey string, cfg RuntimeConfig, instanceID string) {
	instanceID = strings.TrimSpace(instanceID)
	if instanceID == "" {
		http.Error(w, "process not found", http.StatusNotFound)
		return
	}
	scope := org.Scope{Org: strings.TrimSpace(user.OrgSlug), Stream: cfg.OrgStreamKey}
	orgCfg, err := s.loadOrgActiveConfig(r.Context(), scope)
	if err != nil {
		http.Error(w, "process not found", http.StatusNotFound)
		return
	}
	domain := org.EmptyDomain()
	if s.orgDomains != nil {
		if loaded, domainErr := s.orgDomains.Get(r.Context(), scope); domainErr == nil {
			domain = loaded
		} else if !errors.Is(domainErr, org.ErrNotFound) {
			http.Error(w, "process not found", http.StatusNotFound)
			return
		}
	}
	if !org.StreamInstanceExists(orgCfg, domain, instanceID) {
		http.Error(w, "process not found", http.StatusNotFound)
		return
	}
	// One Org timeline surface: SPA instance home (templates remain for Formata).
	http.Redirect(w, r, org.AppOrgInstancePath(cfg.OrgStreamKey, instanceID), http.StatusFound)
}

func (s *Server) buildProcessPageView(ctx context.Context, pageBase PageBase, cfg RuntimeConfig, workflowKey string, process *Process, actor Actor, selectedSubstepID, message string) ProcessPageView {
	detail := s.buildStreamInstanceDetailView(ctx, cfg, workflowKey, process, actor, selectedSubstepID, message, streamInstanceDetailOptions{
		ShowMineFilter: true,
	})
	processID := ""
	instanceName := ""
	status := processStatusActive
	if process != nil {
		processID = process.ID.Hex()
		instanceName = strings.TrimSpace(process.Name)
		status = deriveProcessStatus(cfg.Workflow, process)
	}
	return ProcessPageView{
		PageBase:     pageBase,
		Breadcrumbs:  buildProcessBreadcrumbs(workflowKey, pageBase.WorkflowName, instanceName, processID),
		ProcessID:    processID,
		InstanceName: instanceName,
		Status:       status,
		StatusLabel:  processStatusLabel(status),
		Detail:       detail,
		DPPURL:       detail.DPPURL,
		DPPGS1:       detail.DPPGS1,
		Attachments:  detail.Attachments,
		LiveUpdates:  true,
	}
}

func buildWorkflowPreviewProcess(def WorkflowDef, workflowKey string) *Process {
	process := &Process{
		WorkflowKey: workflowKey,
		Status:      "active",
		Progress:    map[string]ProcessStep{},
	}
	for _, step := range sortedSteps(def) {
		for _, sub := range sortedSubsteps(step) {
			process.Progress[sub.SubstepID] = ProcessStep{State: "pending"}
		}
	}
	return process
}

func makeStreamInstanceDetailReadOnly(view StreamInstanceDetailView, reason string) StreamInstanceDetailView {
	reason = strings.TrimSpace(reason)
	view.CanTerminate = false
	view.TerminateAction = ""
	view.TerminateSubstep = ""
	view.TerminateRoles = nil
	// Preview/read-only timelines should not auto-open a substep (avoids ?substep= URL sync).
	view.SelectedSubstepID = ""
	view.SelectedBody = nil
	for stepIndex := range view.Timeline {
		view.Timeline[stepIndex].Expanded = false
		for substepIndex := range view.Timeline[stepIndex].Substeps {
			view.Timeline[stepIndex].Substeps[substepIndex].Selected = false
			action := view.Timeline[stepIndex].Substeps[substepIndex].Body
			if action == nil {
				continue
			}
			actionCopy := *action
			actionCopy.ReadOnly = true
			actionCopy.Reason = reason
			view.Timeline[stepIndex].Substeps[substepIndex].Body = &actionCopy
		}
	}
	return view
}

func actorFromAccountUser(user *AccountUser, workflowKey string) Actor {
	actor := Actor{
		WorkflowKey: workflowKey,
	}
	if user == nil {
		return actor
	}
	actor.ID = accountActorID(user)
	actor.OrgSlug = strings.TrimSpace(user.OrgSlug)
	actor.RoleSlugs = append([]string(nil), user.RoleSlugs...)
	if len(actor.RoleSlugs) > 0 {
		actor.Role = actor.RoleSlugs[0]
	}
	return actor
}

func (s *Server) applyDoneByIdentityFallbackToDPPTraceability(ctx context.Context, traceability []TimelineStep) []TimelineStep {
	if len(traceability) == 0 {
		return traceability
	}
	cache := map[string]userIdentityView{}
	for stepIdx := range traceability {
		for subIdx := range traceability[stepIdx].Substeps {
			sub := &traceability[stepIdx].Substeps[subIdx]
			doneBy := strings.TrimSpace(sub.DoneBy)
			if doneBy == "" && sub.Body != nil {
				doneBy = strings.TrimSpace(sub.Body.DoneBy)
			}
			if doneBy == "" {
				continue
			}
			displayID := doneBy
			if identity, ok := s.lookupUserIdentityByActorID(ctx, doneBy, cache); ok && strings.TrimSpace(identity.fallbackID) != "" {
				displayID = identity.fallbackID
			}
			if userID, ok := parseAppwriteActorID(displayID); ok {
				displayID = userID
			}
			sub.DoneBy = displayID
			if sub.Body != nil {
				sub.Body.DoneBy = displayID
			}
		}
	}
	return traceability
}

func (s *Server) handleDigitalLinkDPP(w http.ResponseWriter, r *http.Request) {
	if gtin, lot, serial, attachmentID, ok, err := parseDigitalLinkAttachmentPath(r.URL.Path); ok {
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if _, found := s.loadOrgDPPByIdentity(r.Context(), gtin, lot, serial); found {
			// Living DPPs do not expose Stream attachment downloads.
			http.NotFound(w, r)
			return
		}
		s.handleDigitalLinkDPPAttachment(w, r, gtin, lot, serial, attachmentID)
		return
	}
	if gtin, lot, serial, ok, err := parseDigitalLinkEventsPath(r.URL.Path); ok {
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if _, found := s.loadOrgDPPByIdentity(r.Context(), gtin, lot, serial); found {
			s.serveOrgDPPEventsGone(w)
			return
		}
		s.handleDigitalLinkEvents(w, r, gtin, lot, serial)
		return
	}
	gtin, lot, serial, err := parseDigitalLinkPath(r.URL.Path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if rec, found := s.loadOrgDPPByIdentity(r.Context(), gtin, lot, serial); found {
		s.serveOrgDPP(w, r, rec)
		return
	}
	process, err := s.store.LoadProcessByDigitalLink(r.Context(), gtin, lot, serial)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	process.Progress = normalizeProgressKeys(process.Progress)
	process.Overrides = normalizeSubstepOverrideKeys(process.Overrides)

	workflowKey := strings.TrimSpace(process.WorkflowKey)
	if workflowKey == "" {
		workflowKey = s.defaultWorkflowKey()
	}
	cfg, err := s.workflowByKey(workflowKey)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	link := digitalLinkURL(gtin, lot, serial)
	// UNTP Identity Resolver: GS1 resolver-style linkType filtering (IDR-07).
	if linkType := strings.TrimSpace(r.URL.Query().Get("linkType")); linkType != "" {
		scope, ok := untpLinksetScope(linkType)
		if !ok {
			http.NotFound(w, r)
			return
		}
		s.serveUNTPLinkset(w, r, link, scope)
		return
	}
	if prefersLinksetResponse(r) {
		s.serveUNTPLinkset(w, r, link, "all")
		return
	}
	export := buildNotarizedExport(cfg.Workflow, process)
	if prefersJSONResponse(r) {
		writeJSON(w, buildUNTPDPPCredential(requestBaseURL(r), cfg, workflowKey, process, link))
		return
	}

	issuedAt := ""
	if process.DPP != nil && !process.DPP.GeneratedAt.IsZero() {
		issuedAt = process.DPP.GeneratedAt.UTC().Format(time.RFC3339)
	}
	traceability := buildDPPTraceabilityView(cfg.Workflow, process, workflowKey, s.roleMetaIndex(r.Context()), cfg.Roles, organizationNameMap(cfg))
	traceability = decorateTimelineOrganizationLogos(traceability, organizationLogoURLMap(r.Context(), s.identity))
	traceability = publicDPPTraceabilityAttachmentURLs(traceability, link)
	traceability = s.applyDoneByIdentityFallbackToDPPTraceability(r.Context(), traceability)
	view := DPPPageView{
		PageBase:     s.pageBase("dpp_body", workflowKey, cfg.Workflow.Name),
		ProcessID:    process.ID.Hex(),
		DigitalLink:  link,
		GTIN:         gtin,
		Lot:          lot,
		Serial:       serial,
		IssuedAt:     issuedAt,
		Workflow:     cfg.Workflow,
		Traceability: traceability,
		Integrity:    buildDPPIntegrityView(export.Merkle),
		Export:       export,
		Termination:  s.buildStreamTerminationDetailsView(r.Context(), cfg.Workflow, Actor{}, process.Termination),
	}
	if err := s.tmpl.ExecuteTemplate(w, "dpp.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handleDigitalLinkDPPAttachment(w http.ResponseWriter, r *http.Request, gtin, lot, serial, attachmentID string) {
	process, err := s.store.LoadProcessByDigitalLink(r.Context(), gtin, lot, serial)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	process.Progress = normalizeProgressKeys(process.Progress)

	workflowKey := strings.TrimSpace(process.WorkflowKey)
	if workflowKey == "" {
		workflowKey = s.defaultWorkflowKey()
	}
	cfg, err := s.workflowByKey(workflowKey)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !dppProcessHasAttachment(cfg.Workflow, process, attachmentID) {
		http.NotFound(w, r)
		return
	}
	s.streamProcessAttachment(w, r, process, attachmentID)
}

func publicDPPTraceabilityAttachmentURLs(traceability []TimelineStep, digitalLink string) []TimelineStep {
	base := strings.TrimRight(strings.TrimSpace(digitalLink), "/")
	if base == "" {
		return traceability
	}
	for stepIndex := range traceability {
		for substepIndex := range traceability[stepIndex].Substeps {
			body := traceability[stepIndex].Substeps[substepIndex].Body
			if body == nil {
				continue
			}
			attachments := body.Attachments
			for attachmentIndex := range attachments {
				attachmentID := strings.TrimSpace(attachments[attachmentIndex].AttachmentID)
				if attachmentID == "" {
					continue
				}
				downloadURL := base + "/attachment/" + url.PathEscape(attachmentID) + "/file"
				attachments[attachmentIndex].URL = downloadURL
				attachments[attachmentIndex].PreviewURL = actionAttachmentPreviewURL(downloadURL, attachments[attachmentIndex].PreviewKind)
			}
			body.Attachments = attachments
		}
	}
	return traceability
}

func dppProcessHasAttachment(def WorkflowDef, process *Process, attachmentID string) bool {
	attachmentID = strings.TrimSpace(attachmentID)
	if process == nil || attachmentID == "" {
		return false
	}
	for _, file := range collectProcessAttachments(def, process) {
		if strings.TrimSpace(file.AttachmentID) == attachmentID {
			return true
		}
	}
	return false
}

func (s *Server) handleProcessContentPartial(w http.ResponseWriter, r *http.Request, processID string) {
	user, _, ok := s.requireVerifiedPage(w, r)
	if !ok {
		return
	}
	workflowKey, cfg, ok := s.selectedWorkflowOrRedirectHome(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	process, err := s.loadProcess(ctx, processID)
	if err != nil {
		http.Error(w, "process not found", http.StatusNotFound)
		return
	}
	if !s.processBelongsToWorkflow(process, workflowKey) {
		http.Error(w, "process not found", http.StatusNotFound)
		return
	}
	process = s.ensureProcessCompletionArtifacts(ctx, cfg, workflowKey, process)
	actor := Actor{
		ID:          accountActorID(user),
		OrgSlug:     user.OrgSlug,
		RoleSlugs:   append([]string(nil), user.RoleSlugs...),
		WorkflowKey: workflowKey,
	}
	if len(actor.RoleSlugs) == 0 && !s.enforceAuth {
		actor.RoleSlugs = s.roles(cfg)
	}
	if len(actor.RoleSlugs) > 0 {
		actor.Role = actor.RoleSlugs[0]
	}
	view := s.buildProcessPageView(
		ctx,
		s.pageBaseForUser(user, "process_body", workflowKey, cfg.Workflow.Name),
		cfg,
		workflowKey,
		process,
		actor,
		strings.TrimSpace(r.URL.Query().Get("substep")),
		"",
	)
	if err := s.tmpl.ExecuteTemplate(w, "process_content.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handleProcessDownloadsPartial(w http.ResponseWriter, r *http.Request, processID string) {
	workflowKey, cfg, ok := s.selectedWorkflowOrRedirectHome(w, r)
	if !ok {
		return
	}
	process, err := s.loadProcess(r.Context(), processID)
	if err != nil {
		http.Error(w, "process not found", http.StatusNotFound)
		return
	}
	if !s.processBelongsToWorkflow(process, workflowKey) {
		http.Error(w, "process not found", http.StatusNotFound)
		return
	}
	process = s.ensureProcessCompletionArtifacts(r.Context(), cfg, workflowKey, process)
	view := ProcessPageView{
		PageBase:  s.pageBase("process_body", workflowKey, cfg.Workflow.Name),
		ProcessID: process.ID.Hex(),
	}
	view.Attachments = buildProcessDownloadAttachments(workflowKey, process, collectProcessAttachments(cfg.Workflow, process))
	if process.DPP != nil {
		view.DPPURL = digitalLinkURL(process.DPP.GTIN, process.DPP.Lot, process.DPP.Serial)
		view.DPPGS1 = gs1ElementString(process.DPP.GTIN, process.DPP.Lot, process.DPP.Serial)
	}
	if err := s.tmpl.ExecuteTemplate(w, "process_downloads", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) ensureProcessCompletionArtifacts(ctx context.Context, cfg RuntimeConfig, workflowKey string, process *Process) *Process {
	return s.processService().EnsureCompletionArtifacts(ctx, cfg, workflowKey, process)
}

func (s *Server) handleDownloadAllFiles(w http.ResponseWriter, r *http.Request, processID string) {
	workflowKey, cfg, ok := s.selectedWorkflowOrRedirectHome(w, r)
	if !ok {
		return
	}
	process, err := s.loadProcess(r.Context(), processID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !s.processBelongsToWorkflow(process, workflowKey) {
		http.NotFound(w, r)
		return
	}

	files := collectProcessAttachments(cfg.Workflow, process)
	filename := fmt.Sprintf("process-%s-files.zip", process.ID.Hex())
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))

	zipWriter := zip.NewWriter(w)
	defer zipWriter.Close()

	manifest := map[string]interface{}{
		"process_id": process.ID.Hex(),
		"generated":  s.nowUTC().Format(time.RFC3339),
		"files":      files,
	}
	if data, err := json.MarshalIndent(manifest, "", "  "); err == nil {
		if entry, err := zipWriter.Create("manifest.json"); err == nil {
			_, _ = entry.Write(data)
		}
	}

	nameCounts := map[string]int{}
	for _, file := range files {
		attachmentID, err := primitive.ObjectIDFromHex(file.AttachmentID)
		if err != nil {
			continue
		}
		download, err := s.store.OpenAttachmentDownload(r.Context(), attachmentID)
		if err != nil {
			continue
		}
		defer download.Close()

		safeName := sanitizeAttachmentFilename(file.Filename)
		baseName := fmt.Sprintf("%s-%s", strings.ReplaceAll(file.SubstepID, ".", "_"), safeName)
		nameCounts[baseName]++
		entryName := baseName
		if nameCounts[baseName] > 1 {
			entryName = fmt.Sprintf("%s-%d", baseName, nameCounts[baseName])
		}
		entry, err := zipWriter.Create(entryName)
		if err != nil {
			continue
		}
		_, _ = io.Copy(entry, download)
	}
}

func (s *Server) handleNotarizedJSON(w http.ResponseWriter, r *http.Request, processID string) {
	workflowKey, cfg, ok := s.selectedWorkflowOrRedirectHome(w, r)
	if !ok {
		return
	}
	process, err := s.loadProcess(r.Context(), processID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !s.processBelongsToWorkflow(process, workflowKey) {
		http.NotFound(w, r)
		return
	}
	export := buildNotarizedExport(cfg.Workflow, process)
	writeJSON(w, export)
}

func (s *Server) handleMerkleJSON(w http.ResponseWriter, r *http.Request, processID string) {
	workflowKey, cfg, ok := s.selectedWorkflowOrRedirectHome(w, r)
	if !ok {
		return
	}
	process, err := s.loadProcess(r.Context(), processID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !s.processBelongsToWorkflow(process, workflowKey) {
		http.NotFound(w, r)
		return
	}
	export := buildNotarizedExport(cfg.Workflow, process)
	writeJSON(w, export.Merkle)
}

func (s *Server) handleDownloadProcessAttachment(w http.ResponseWriter, r *http.Request, processID, attachmentID string) {
	workflowKey, _, ok := s.selectedWorkflowOrRedirectHome(w, r)
	if !ok {
		return
	}
	process, err := s.loadProcess(r.Context(), processID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !s.processBelongsToWorkflow(process, workflowKey) {
		http.NotFound(w, r)
		return
	}
	s.streamProcessAttachment(w, r, process, attachmentID)
}

func (s *Server) streamProcessAttachment(w http.ResponseWriter, r *http.Request, process *Process, attachmentID string) {
	if process == nil {
		http.NotFound(w, r)
		return
	}
	attachmentObjectID, err := primitive.ObjectIDFromHex(strings.TrimSpace(attachmentID))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	attachment, err := s.store.LoadAttachmentByID(r.Context(), attachmentObjectID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if attachment.ProcessID != process.ID {
		http.NotFound(w, r)
		return
	}
	download, err := s.store.OpenAttachmentDownload(r.Context(), attachmentObjectID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer download.Close()

	contentType := strings.TrimSpace(attachment.ContentType)
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	filename := sanitizeAttachmentFilename(attachment.Filename)
	w.Header().Set("Content-Type", contentType)
	disposition := "attachment"
	if strings.TrimSpace(r.URL.Query().Get("inline")) != "" {
		disposition = "inline"
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("%s; filename=%q", disposition, filename))
	if _, err := io.Copy(w, download); err != nil {
		return
	}
}

func actorForSubstepUser(user *AccountUser, workflowKey string) Actor {
	actor := Actor{
		ID:          accountActorID(user),
		OrgSlug:     user.OrgSlug,
		RoleSlugs:   append([]string(nil), user.RoleSlugs...),
		WorkflowKey: workflowKey,
	}
	if len(user.RoleSlugs) > 0 {
		actor.Role = user.RoleSlugs[0]
	}
	return actor
}

func (s *Server) authorizeSubstepOverrideRequest(r *http.Request, user *AccountUser, workflowKey string, cfg RuntimeConfig, processID, substepID string) (*Process, WorkflowSub, WorkflowStep, Actor, int, string, bool) {
	actor := actorForSubstepUser(user, workflowKey)
	process, err := s.loadProcess(r.Context(), processID)
	if err != nil {
		return process, WorkflowSub{}, WorkflowStep{}, actor, http.StatusNotFound, "Process not found.", false
	}
	if !s.processBelongsToWorkflow(process, workflowKey) {
		return process, WorkflowSub{}, WorkflowStep{}, actor, http.StatusNotFound, "Process not found.", false
	}
	canonical, step, err := findSubstep(cfg.Workflow, substepID)
	if err != nil {
		return process, WorkflowSub{}, WorkflowStep{}, actor, http.StatusNotFound, "Substep not found.", false
	}
	if !substepSupportsLocalOverride(canonical) {
		return process, canonical, step, actor, http.StatusBadRequest, "Local adaptation is supported only for Formata/schema substeps.", false
	}
	if progress, ok := process.Progress[substepID]; ok && progress.State == "done" {
		return process, canonical, step, actor, http.StatusConflict, "Completed substeps cannot be adapted.", false
	}
	sequenceOK := isSequenceOK(cfg.Workflow, process, substepID)
	if !sequenceOK {
		return process, canonical, step, actor, http.StatusConflict, "Step is locked: complete previous steps first.", false
	}
	allowedRoles := substepRoles(canonical)
	ownedRoles := append([]string(nil), actor.RoleSlugs...)
	if len(ownedRoles) == 0 && strings.TrimSpace(actor.Role) != "" {
		ownedRoles = []string{strings.TrimSpace(actor.Role)}
	}
	matchingRoles := intersectRoles(allowedRoles, ownedRoles)
	if !s.enforceAuth && len(matchingRoles) == 0 && len(allowedRoles) > 0 {
		matchingRoles = []string{allowedRoles[0]}
		actor.RoleSlugs = append([]string(nil), allowedRoles...)
	}
	if len(matchingRoles) == 0 {
		return process, canonical, step, actor, http.StatusForbidden, "Not authorized for this action.", false
	}
	actor.Role = matchingRoles[0]
	if s.authorizer == nil {
		return process, canonical, step, actor, http.StatusBadGateway, "Cerbos check failed.", false
	}
	allowed, err := s.authorizer.CanComplete(r.Context(), actor, processID, workflowKey, canonical, step.Order, step.OrganizationSlug, sequenceOK)
	if err != nil {
		logRequestError(r, err, "cerbos check failed for process %s substep %s override", processID, substepID)
		return process, canonical, step, actor, http.StatusBadGateway, "Cerbos check failed.", false
	}
	if !allowed {
		return process, canonical, step, actor, http.StatusForbidden, "Not authorized for this action.", false
	}
	return process, canonical, step, actor, http.StatusOK, "", true
}

func (s *Server) handleGetSubstepOverride(w http.ResponseWriter, r *http.Request, processID, substepID string) {
	user, _, ok := s.requireVerifiedPage(w, r)
	if !ok {
		return
	}
	workflowKey, cfg, selected := s.selectedWorkflowOrRedirectHome(w, r)
	if !selected {
		return
	}
	process, canonical, _, _, status, message, ok := s.authorizeSubstepOverrideRequest(r, user, workflowKey, cfg, processID, substepID)
	if !ok {
		http.Error(w, message, status)
		return
	}
	override := process.Overrides[strings.TrimSpace(substepID)]
	effective := effectiveSubstep(canonical, &override)
	if strings.TrimSpace(override.SubstepID) == "" {
		effective = canonical
	}
	view := SubstepOverrideEditorView{
		ProcessID:      process.ID.Hex(),
		WorkflowKey:    workflowKey,
		SubstepID:      canonical.SubstepID,
		Title:          canonical.Title,
		Schema:         marshalJSONCompact(effective.Schema),
		UISchema:       marshalJSONCompact(effective.UISchema),
		Reason:         strings.TrimSpace(override.Reason),
		FormataArchURL: "",
		SaveURL:        streamInstancePath(workflowKey, process.ID.Hex()) + "/substep/" + canonical.SubstepID + "/override",
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tmpl.ExecuteTemplate(w, "substep_override_editor.html", view); err != nil {
		logRequestError(r, err, "failed to render substep override editor for process %s substep %s", processID, substepID)
	}
}

func (s *Server) handleSaveSubstepOverride(w http.ResponseWriter, r *http.Request, processID, substepID string) {
	user, _, ok := s.requireVerifiedPost(w, r)
	if !ok {
		return
	}
	workflowKey, cfg, selected := s.selectedWorkflowOrRedirectHome(w, r)
	if !selected {
		return
	}
	process, canonical, _, actor, status, message, ok := s.authorizeSubstepOverrideRequest(r, user, workflowKey, cfg, processID, substepID)
	if !ok {
		http.Error(w, message, status)
		return
	}
	var body struct {
		Schema       json.RawMessage `json:"schema"`
		UISchema     json.RawMessage `json:"uiSchema"`
		ChangeReason string          `json:"changeReason"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&body); err != nil {
		http.Error(w, "Invalid override payload.", http.StatusBadRequest)
		return
	}
	reason := strings.TrimSpace(body.ChangeReason)
	if reason == "" {
		http.Error(w, "Reason is required.", http.StatusBadRequest)
		return
	}
	schema, err := decodeJSONObject(body.Schema)
	if err != nil || len(schema) == 0 {
		http.Error(w, "Schema must be a JSON object.", http.StatusBadRequest)
		return
	}
	uiSchema := map[string]interface{}{}
	if len(body.UISchema) > 0 && string(body.UISchema) != "null" {
		uiSchema, err = decodeJSONObject(body.UISchema)
		if err != nil {
			http.Error(w, "uiSchema must be a JSON object.", http.StatusBadRequest)
			return
		}
	}
	now := s.nowUTC()
	override := SubstepOverride{
		SubstepID:      canonical.SubstepID,
		Schema:         schema,
		UISchema:       uiSchema,
		Reason:         reason,
		ModifiedBy:     actor.ID,
		ModifiedByOrg:  actor.OrgSlug,
		ModifiedByRole: actor.Role,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.store.SaveSubstepOverride(r.Context(), process.ID, workflowKey, canonical.SubstepID, override); err != nil {
		logRequestError(r, err, "failed to save substep override for process %s substep %s", process.ID.Hex(), canonical.SubstepID)
		http.Error(w, "Failed to save local adaptation.", http.StatusInternalServerError)
		return
	}
	if s.sse != nil {
		s.sse.Broadcast("process:"+workflowKey+":"+process.ID.Hex(), "process-updated")
	}
	writeJSON(w, map[string]interface{}{"ok": true})
}

func decodeJSONObject(raw json.RawMessage) (map[string]interface{}, error) {
	if len(raw) == 0 {
		return nil, errors.New("missing object")
	}
	var decoded interface{}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, err
	}
	object, ok := decoded.(map[string]interface{})
	if !ok {
		return nil, errors.New("not an object")
	}
	return object, nil
}

func (s *Server) handleCompleteSubstep(w http.ResponseWriter, r *http.Request, processID, substepID string) {
	user, _, ok := s.requireVerifiedPost(w, r)
	if !ok {
		return
	}
	workflowKey, cfg, selected := s.selectedWorkflowOrRedirectHome(w, r)
	if !selected {
		return
	}
	actor := Actor{
		ID:          accountActorID(user),
		OrgSlug:     user.OrgSlug,
		RoleSlugs:   append([]string(nil), user.RoleSlugs...),
		WorkflowKey: workflowKey,
	}
	if len(user.RoleSlugs) > 0 {
		actor.Role = user.RoleSlugs[0]
	}
	if actor.WorkflowKey != "" && actor.WorkflowKey != workflowKey {
		s.renderActionErrorForRequest(w, r, http.StatusForbidden, "Not authorized for this action.", nil, actor)
		return
	}

	ctx := r.Context()
	process, err := s.loadProcess(ctx, processID)
	if err != nil {
		if !errors.Is(err, mongo.ErrNoDocuments) {
			logRequestError(r, err, "failed to load process %s for substep %s completion", processID, substepID)
		}
		s.renderActionErrorForRequest(w, r, http.StatusNotFound, "Process not found.", process, actor)
		return
	}
	if !s.processBelongsToWorkflow(process, workflowKey) {
		s.renderActionErrorForRequest(w, r, http.StatusNotFound, "Process not found.", process, actor)
		return
	}

	substep, step, err := findSubstep(cfg.Workflow, substepID)
	if err != nil {
		s.renderActionErrorForRequest(w, r, http.StatusNotFound, "Substep not found.", process, actor)
		return
	}
	if len(actor.RoleSlugs) == 0 && strings.TrimSpace(actor.Role) != "" {
		actor.RoleSlugs = []string{strings.TrimSpace(actor.Role)}
	}
	r.Body = http.MaxBytesReader(w, r.Body, completionFormMaxBytes())
	if err := r.ParseForm(); err != nil {
		if isRequestTooLarge(err) {
			s.renderActionErrorForRequest(w, r, http.StatusRequestEntityTooLarge, "File too large.", process, actor)
			return
		}
		s.renderActionErrorForRequest(w, r, http.StatusBadRequest, "Invalid form.", process, actor)
		return
	}
	activeRole := strings.TrimSpace(r.FormValue("activeRole"))
	if activeRole == "" && len(actor.RoleSlugs) == 1 {
		activeRole = actor.RoleSlugs[0]
	}
	allowedRoles := substepRoles(substep)
	if !s.enforceAuth && activeRole == "" && len(allowedRoles) > 0 {
		activeRole = allowedRoles[0]
		actor.RoleSlugs = append([]string(nil), allowedRoles...)
	}
	if activeRole == "" || !containsRole(actor.RoleSlugs, activeRole) || !containsRole(allowedRoles, activeRole) {
		s.renderActionErrorForRequest(w, r, http.StatusForbidden, "Not authorized for this action.", process, actor)
		return
	}
	actor.Role = activeRole

	sequenceOK := isSequenceOK(cfg.Workflow, process, substepID)
	if s.authorizer == nil {
		s.renderActionErrorForRequest(w, r, http.StatusBadGateway, "Cerbos check failed.", process, actor)
		return
	}
	allowed, err := s.authorizer.CanComplete(r.Context(), actor, processID, workflowKey, substep, step.Order, step.OrganizationSlug, sequenceOK)
	if err != nil {
		logRequestError(r, err, "cerbos check failed for process %s substep %s", processID, substepID)
		s.renderActionErrorForRequest(w, r, http.StatusBadGateway, "Cerbos check failed.", process, actor)
		return
	}
	if !sequenceOK {
		if progress, ok := process.Progress[substepID]; ok && progress.State == "done" && containsRole(allowedRoles, actor.Role) {
			nextReq := cloneRequestWithSelectedSubstep(r, "")
			if isProcessContentTargetRequest(r) {
				s.renderProcessContent(w, nextReq, process, actor, "")
				return
			}
			if isHTMXRequest(r) {
				s.renderProcessContent(w, nextReq, process, actor, "")
				return
			}
			s.renderDepartmentProcessPage(w, nextReq, process, actor, "")
			return
		}
		s.renderActionErrorForRequest(w, r, http.StatusConflict, "Step is locked: complete previous steps first.", process, actor)
		return
	}
	if !allowed {
		s.renderActionErrorForRequest(w, r, http.StatusForbidden, "Not authorized for this action.", process, actor)
		return
	}

	override := process.Overrides[strings.TrimSpace(substepID)]
	effective := effectiveSubstep(substep, &override)
	if strings.TrimSpace(override.SubstepID) == "" {
		effective = substep
	}
	now := s.nowUTC()
	payload, err := s.parseCompletionPayload(r, process.ID, effective, now)
	if err != nil {
		switch {
		case errors.Is(err, ErrAttachmentTooLarge):
			s.renderActionErrorForRequest(w, r, http.StatusRequestEntityTooLarge, "File too large.", process, actor)
		case errors.Is(err, errInvalidForm):
			s.renderActionErrorForRequest(w, r, http.StatusBadRequest, "Invalid form.", process, actor)
		default:
			s.renderActionErrorForRequest(w, r, http.StatusBadRequest, err.Error(), process, actor)
		}
		return
	}

	process, err = s.processService().CompleteSubstep(ctx, CompleteSubstepCmd{
		Process:     process,
		WorkflowKey: workflowKey,
		SubstepID:   substepID,
		Substep:     substep,
		Actor:       actor,
		Payload:     payload,
		Config:      cfg,
		Now:         now,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrProgressUpdate):
			logRequestError(r, err, "failed to update process %s substep %s", process.ID.Hex(), substepID)
			s.renderActionErrorForRequest(w, r, http.StatusInternalServerError, "Failed to update process.", process, actor)
		case errors.Is(err, ErrNotarization):
			logRequestError(r, err, "failed to notarize process %s substep %s", process.ID.Hex(), substepID)
			s.renderActionErrorForRequest(w, r, http.StatusInternalServerError, "Failed to notarize payload.", process, actor)
		default:
			logRequestError(r, err, "failed to complete process %s substep %s", process.ID.Hex(), substepID)
			s.renderActionErrorForRequest(w, r, http.StatusInternalServerError, "Failed to update process.", process, actor)
		}
		return
	}

	s.sse.Broadcast("process:"+workflowKey+":"+processID, "process-updated")
	s.broadcastWorkflowLive(workflowKey, cfg)
	nextReq := cloneRequestWithSelectedSubstep(r, "")
	if isProcessContentTargetRequest(r) {
		s.renderProcessContent(w, nextReq, process, actor, "")
		return
	}
	if isHTMXRequest(r) {
		s.renderProcessContent(w, nextReq, process, actor, "")
		return
	}
	s.renderDepartmentProcessPage(w, nextReq, process, actor, "")
}

func (s *Server) handleTerminateProcess(w http.ResponseWriter, r *http.Request, processID string) {
	user, _, ok := s.requireVerifiedPost(w, r)
	if !ok {
		return
	}
	workflowKey, cfg, selected := s.selectedWorkflowOrRedirectHome(w, r)
	if !selected {
		return
	}
	actor := actorFromAccountUser(user, workflowKey)
	if len(actor.RoleSlugs) == 0 && !s.enforceAuth {
		actor.RoleSlugs = s.roles(cfg)
	}

	process, err := s.loadProcess(r.Context(), processID)
	if err != nil {
		if !errors.Is(err, mongo.ErrNoDocuments) {
			logRequestError(r, err, "failed to load process %s for termination", processID)
		}
		s.renderActionErrorForRequest(w, r, http.StatusNotFound, "Process not found.", process, actor)
		return
	}
	if !s.processBelongsToWorkflow(process, workflowKey) {
		s.renderActionErrorForRequest(w, r, http.StatusNotFound, "Process not found.", process, actor)
		return
	}
	if isProcessClosed(cfg.Workflow, process) {
		s.renderActionErrorForRequest(w, r, http.StatusConflict, "Stream is already ended.", process, actor)
		return
	}

	_ = r.ParseForm()
	reason := strings.TrimSpace(r.FormValue("reason"))
	if len([]rune(reason)) > 1000 {
		s.renderActionErrorForRequest(w, r, http.StatusBadRequest, "Reason is too long.", process, actor)
		return
	}

	action, ok := nextAuthorizedSubstepBody(cfg.Workflow, process, workflowKey, actor, s.roleMetaIndex(r.Context()), cfg.Roles)
	if !ok {
		s.renderActionErrorForRequest(w, r, http.StatusForbidden, "Not authorized for this action.", process, actor)
		return
	}
	substep, step, err := findSubstep(cfg.Workflow, action.SubstepID)
	if err != nil {
		s.renderActionErrorForRequest(w, r, http.StatusNotFound, "Substep not found.", process, actor)
		return
	}
	activeRole := strings.TrimSpace(r.FormValue("activeRole"))
	if activeRole == "" && len(action.MatchingRoles) == 1 {
		activeRole = action.MatchingRoles[0].Slug
	}
	allowedRoles := substepRoles(substep)
	if !s.enforceAuth && activeRole == "" && len(allowedRoles) > 0 {
		activeRole = allowedRoles[0]
		actor.RoleSlugs = append([]string(nil), allowedRoles...)
	}
	if activeRole == "" || !containsRole(actor.RoleSlugs, activeRole) || !containsRole(allowedRoles, activeRole) {
		s.renderActionErrorForRequest(w, r, http.StatusForbidden, "Not authorized for this action.", process, actor)
		return
	}
	actor.Role = activeRole

	if s.authorizer == nil {
		s.renderActionErrorForRequest(w, r, http.StatusBadGateway, "Cerbos check failed.", process, actor)
		return
	}
	allowed, err := s.authorizer.CanComplete(r.Context(), actor, processID, workflowKey, substep, step.Order, step.OrganizationSlug, true)
	if err != nil {
		logRequestError(r, err, "cerbos check failed for process %s termination at substep %s", processID, substep.SubstepID)
		s.renderActionErrorForRequest(w, r, http.StatusBadGateway, "Cerbos check failed.", process, actor)
		return
	}
	if !allowed {
		s.renderActionErrorForRequest(w, r, http.StatusForbidden, "Not authorized for this action.", process, actor)
		return
	}

	now := s.nowUTC()
	termination := ProcessTermination{
		Reason:    reason,
		EndedAt:   now,
		Actor:     &actor,
		SubstepID: substep.SubstepID,
	}
	if err := s.store.UpdateProcessTermination(r.Context(), process.ID, workflowKey, termination); err != nil {
		logRequestError(r, err, "failed to terminate process %s", process.ID.Hex())
		s.renderActionErrorForRequest(w, r, http.StatusInternalServerError, "Failed to end stream.", process, actor)
		return
	}
	process, _ = s.loadProcess(r.Context(), processID)
	if process != nil && cfg.DPP.Enabled && process.DPP == nil {
		dpp, dppErr := buildProcessDPP(cfg.Workflow, cfg.DPP, process, now)
		if dppErr != nil {
			log.Printf("failed to build dpp for terminated process %s: %v", process.ID.Hex(), dppErr)
		} else if updateErr := s.store.UpdateProcessDPP(r.Context(), process.ID, workflowKey, dpp); updateErr != nil {
			log.Printf("failed to persist dpp for terminated process %s: %v", process.ID.Hex(), updateErr)
		}
		process, _ = s.loadProcess(r.Context(), processID)
	}

	s.sse.Broadcast("process:"+workflowKey+":"+processID, "process-updated")
	s.broadcastWorkflowLive(workflowKey, cfg)
	nextReq := cloneRequestWithSelectedSubstep(r, "")
	if isProcessContentTargetRequest(r) {
		s.renderProcessContent(w, nextReq, process, actor, "")
		return
	}
	if isHTMXRequest(r) {
		s.renderProcessContent(w, nextReq, process, actor, "")
		return
	}
	s.renderDepartmentProcessPage(w, nextReq, process, actor, "")
}

var (
	errInvalidForm = errors.New("invalid form")
)

func (s *Server) parseCompletionPayload(r *http.Request, processID primitive.ObjectID, substep WorkflowSub, now time.Time) (map[string]interface{}, error) {
	return s.parseFormataPayload(r, processID, substep, now)
}

type decodedDataURL struct {
	ContentType string
	Data        []byte
}

func (s *Server) parseFormataPayload(r *http.Request, processID primitive.ObjectID, substep WorkflowSub, now time.Time) (map[string]interface{}, error) {
	payload, err := parseFormataScalarPayload(r, substep)
	if err != nil {
		return nil, err
	}
	converted, err := s.persistFormataAttachments(r.Context(), processID, substep, payload, now, nil)
	if err != nil {
		return nil, err
	}
	convertedPayload, ok := converted.(map[string]interface{})
	if !ok {
		return nil, errInvalidForm
	}
	return convertedPayload, nil
}

func parseFormataScalarPayload(r *http.Request, substep WorkflowSub) (map[string]interface{}, error) {
	if err := r.ParseForm(); err != nil {
		return nil, errInvalidForm
	}
	rawValue := strings.TrimSpace(r.FormValue("value"))
	if rawValue == "" {
		fallback := formMapWithoutValue(r.PostForm)
		if len(fallback) == 0 {
			rawValue = "{}"
		} else {
			data, err := json.Marshal(fallback)
			if err != nil {
				return nil, errInvalidForm
			}
			rawValue = string(data)
		}
	}
	payload, err := normalizePayload(substep, rawValue)
	if err != nil {
		return nil, err
	}
	return payload, nil
}

func formMapWithoutValue(values url.Values) map[string]interface{} {
	if len(values) == 0 {
		return nil
	}
	result := map[string]interface{}{}
	for key, rawValues := range values {
		trimmedKey := strings.TrimSpace(key)
		if trimmedKey == "" || trimmedKey == "value" {
			continue
		}
		switch len(rawValues) {
		case 0:
			continue
		case 1:
			result[trimmedKey] = strings.TrimSpace(rawValues[0])
		default:
			items := make([]string, 0, len(rawValues))
			for _, item := range rawValues {
				items = append(items, strings.TrimSpace(item))
			}
			result[trimmedKey] = items
		}
	}
	return result
}

func (s *Server) persistFormataAttachments(ctx context.Context, processID primitive.ObjectID, substep WorkflowSub, raw interface{}, now time.Time, path []string) (interface{}, error) {
	switch typed := raw.(type) {
	case map[string]interface{}:
		normalized := make(map[string]interface{}, len(typed))
		for key, value := range typed {
			nextPath := append(append([]string(nil), path...), key)
			converted, err := s.persistFormataAttachments(ctx, processID, substep, value, now, nextPath)
			if err != nil {
				return nil, err
			}
			normalized[key] = converted
		}
		return normalized, nil
	case primitive.M:
		return s.persistFormataAttachments(ctx, processID, substep, map[string]interface{}(typed), now, path)
	case []interface{}:
		normalized := make([]interface{}, len(typed))
		for index, value := range typed {
			nextPath := append(append([]string(nil), path...), strconv.Itoa(index))
			converted, err := s.persistFormataAttachments(ctx, processID, substep, value, now, nextPath)
			if err != nil {
				return nil, err
			}
			normalized[index] = converted
		}
		return normalized, nil
	case string:
		dataURL, ok := decodeDataURL(typed)
		if !ok {
			return typed, nil
		}
		filename := formataAttachmentFilename(substep.SubstepID, path, dataURL.ContentType)
		attachment, err := s.store.SaveAttachment(ctx, AttachmentUpload{
			ProcessID:   processID,
			SubstepID:   substep.SubstepID,
			Filename:    filename,
			ContentType: dataURL.ContentType,
			MaxBytes:    attachmentMaxBytes(),
			UploadedAt:  now,
		}, bytes.NewReader(dataURL.Data))
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{
			"attachmentId": attachment.ID.Hex(),
			"filename":     attachment.Filename,
			"contentType":  attachment.ContentType,
			"size":         attachment.SizeBytes,
			"sha256":       attachment.SHA256,
		}, nil
	default:
		return raw, nil
	}
}

func decodeDataURL(raw string) (decodedDataURL, bool) {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(strings.ToLower(trimmed), "data:") {
		return decodedDataURL{}, false
	}
	commaIndex := strings.Index(trimmed, ",")
	if commaIndex < 0 {
		return decodedDataURL{}, false
	}
	metadata := strings.TrimSpace(trimmed[len("data:"):commaIndex])
	payload := trimmed[commaIndex+1:]
	if payload == "" {
		return decodedDataURL{}, false
	}

	isBase64 := strings.HasSuffix(strings.ToLower(metadata), ";base64")
	if isBase64 {
		metadata = strings.TrimSpace(metadata[:len(metadata)-len(";base64")])
	}
	contentType := metadata
	if semicolon := strings.Index(contentType, ";"); semicolon >= 0 {
		contentType = contentType[:semicolon]
	}
	contentType = strings.TrimSpace(contentType)
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	if isBase64 {
		cleaned := strings.Map(func(r rune) rune {
			switch r {
			case '\n', '\r', '\t', ' ':
				return -1
			default:
				return r
			}
		}, payload)
		data, err := base64.StdEncoding.DecodeString(cleaned)
		if err != nil {
			return decodedDataURL{}, false
		}
		return decodedDataURL{ContentType: contentType, Data: data}, true
	}

	decoded, err := url.PathUnescape(payload)
	if err != nil {
		return decodedDataURL{}, false
	}
	return decodedDataURL{ContentType: contentType, Data: []byte(decoded)}, true
}

func formataAttachmentFilename(substepID string, path []string, contentType string) string {
	normalizedPath := make([]string, 0, len(path))
	for _, segment := range path {
		normalizedPath = append(normalizedPath, normalizeFormataPathSegment(segment))
	}
	fieldPath := strings.TrimSpace(strings.Join(normalizedPath, "_"))
	fieldPath = strings.Trim(strings.ReplaceAll(fieldPath, ".", "_"), "_")
	if fieldPath == "" {
		fieldPath = "attachment"
	}
	fieldPath = sanitizeAttachmentFilename(fieldPath)
	if !strings.Contains(fieldPath, ".") {
		mediaType, _, _ := mime.ParseMediaType(contentType)
		extensions, _ := mime.ExtensionsByType(strings.TrimSpace(mediaType))
		if len(extensions) > 0 {
			fieldPath += extensions[0]
		}
	}
	prefix := strings.Trim(strings.ReplaceAll(strings.TrimSpace(substepID), ".", "_"), "_")
	if prefix == "" {
		return fieldPath
	}
	return prefix + "-" + fieldPath
}

func normalizeFormataPathSegment(value string) string {
	trimmed := strings.TrimSpace(value)
	return strings.TrimSuffix(trimmed, "[]")
}

func isRequestTooLarge(err error) bool {
	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "request body too large") || strings.Contains(msg, "message too large")
}

func asString(value interface{}) (string, bool) {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed), true
	case fmt.Stringer:
		return strings.TrimSpace(typed.String()), true
	case nil:
		return "", false
	default:
		return strings.TrimSpace(fmt.Sprintf("%v", typed)), true
	}
}

func asInt64(value interface{}) (int64, bool) {
	switch typed := value.(type) {
	case int:
		return int64(typed), true
	case int32:
		return int64(typed), true
	case int64:
		return typed, true
	case float32:
		return int64(typed), true
	case float64:
		return int64(typed), true
	case json.Number:
		parsed, err := typed.Int64()
		return parsed, err == nil
	case string:
		parsed, err := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

func sanitizeAttachmentFilename(filename string) string {
	filename = strings.TrimSpace(filename)
	if filename == "" {
		return "attachment"
	}
	replacer := strings.NewReplacer(
		"\x00", "",
		"\r", "_",
		"\n", "_",
		"\\", "_",
		"/", "_",
		"\"", "",
	)
	filename = replacer.Replace(filename)
	if filename == "" {
		return "attachment"
	}
	return filename
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.requireVerifiedPost(w, r); !ok {
		return
	}
	workflowKey, cfg, err := s.selectedWorkflow(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	queryWorkflow := strings.TrimSpace(r.URL.Query().Get("workflow"))
	if queryWorkflow != "" && queryWorkflow != workflowKey {
		http.Error(w, "workflow mismatch", http.StatusBadRequest)
		return
	}
	processID := r.URL.Query().Get("processId")
	role := r.URL.Query().Get("role")
	list := r.URL.Query().Get("list") == "1"
	if processID == "" && role == "" && !list {
		http.Error(w, "processId, role, or list required", http.StatusBadRequest)
		return
	}
	if role != "" && !s.isKnownRole(cfg, role) {
		http.Error(w, "unknown role", http.StatusBadRequest)
		return
	}
	flusher, ok := sse.PrepareResponse(w)
	if !ok {
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	streamKey := "process:" + workflowKey + ":" + processID
	eventName := "process-updated"
	switch {
	case list:
		streamKey = "list:" + workflowKey
		eventName = "list-updated"
	case role != "":
		streamKey = "role:" + workflowKey + ":" + role
		eventName = "role-updated"
	}
	ch := s.sse.Subscribe(streamKey)
	defer s.sse.Unsubscribe(streamKey, ch)

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-ch:
			sse.WriteEvent(w, eventName, msg)
			flusher.Flush()
		}
	}
}

// broadcastWorkflowLive notifies stream-list and role dashboards after instance create/update.
func (s *Server) broadcastWorkflowLive(workflowKey string, cfg RuntimeConfig) {
	if s.sse == nil {
		return
	}
	s.sse.Broadcast("list:"+workflowKey, "list-updated")
	for _, role := range s.roles(cfg) {
		s.sse.Broadcast("role:"+workflowKey+":"+role, "role-updated")
	}
}

func (s *Server) loadProcess(ctx context.Context, id string) (*Process, error) {
	objectID, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, err
	}
	process, err := s.store.LoadProcessByID(ctx, objectID)
	if err != nil {
		return nil, err
	}
	process.Progress = normalizeProgressKeys(process.Progress)
	process.Overrides = normalizeSubstepOverrideKeys(process.Overrides)
	return process, nil
}

func (s *Server) runtimeConfig() (RuntimeConfig, error) {
	if s.configProvider != nil {
		return s.configProvider()
	}
	key := s.defaultWorkflowKey()
	cfg, err := s.workflowByKey(key)
	if err != nil {
		return RuntimeConfig{}, err
	}
	return cfg, nil
}

func sortedWorkflowKeys(catalog map[string]RuntimeConfig) []string {
	keys := make([]string, 0, len(catalog))
	for key := range catalog {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sameCatalogModTimes(a, b map[string]time.Time) bool {
	if len(a) != len(b) {
		return false
	}
	for path, modA := range a {
		modB, ok := b[path]
		if !ok || !modA.Equal(modB) {
			return false
		}
	}
	return true
}

func cloneWorkflowCatalog(catalog map[string]RuntimeConfig) map[string]RuntimeConfig {
	cloned := make(map[string]RuntimeConfig, len(catalog))
	for key, cfg := range catalog {
		cloned[key] = cfg
	}
	return cloned
}

func parseRuntimeConfigData(source string, data []byte) (RuntimeConfig, error) {
	var cfg RuntimeConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return RuntimeConfig{}, fmt.Errorf("parse config %s: %w", source, err)
	}
	normalizeWorkflowConfig(&cfg)
	if cfg.Workflow.Name == "" || len(cfg.Workflow.Steps) == 0 {
		return RuntimeConfig{}, fmt.Errorf("workflow config is empty in %s", source)
	}
	if err := validateWorkflowCategoryPair(cfg.Workflow); err != nil {
		return RuntimeConfig{}, fmt.Errorf("%s: %w", source, err)
	}
	if err := normalizeInputTypes(&cfg.Workflow); err != nil {
		return RuntimeConfig{}, fmt.Errorf("%s: %w", source, err)
	}
	if err := normalizeDPPConfig(&cfg.DPP); err != nil {
		return RuntimeConfig{}, fmt.Errorf("%s: %w", source, err)
	}
	return cfg, nil
}

func (s *Server) workflowByKey(key string) (RuntimeConfig, error) {
	catalog, err := s.workflowCatalog()
	if err != nil {
		return RuntimeConfig{}, err
	}
	cfg, ok := catalog[key]
	if !ok {
		return RuntimeConfig{}, fmt.Errorf("workflow %q not found", key)
	}
	return cfg, nil
}

// normalizeOptionalText clears blank and common sentinel placeholders (e.g. YAML/Python "None").
func normalizeOptionalText(s string) string {
	s = strings.TrimSpace(s)
	switch strings.ToLower(s) {
	case "", "none", "null", "nil", "undefined":
		return ""
	default:
		return s
	}
}

func normalizeWorkflowConfig(cfg *RuntimeConfig) {
	if cfg == nil {
		return
	}
	cfg.Workflow.Description = normalizeOptionalText(cfg.Workflow.Description)
	defaultOrg := ""
	if len(cfg.Organizations) > 0 {
		defaultOrg = strings.TrimSpace(cfg.Organizations[0].Slug)
	}
	if defaultOrg == "" && len(cfg.Departments) > 0 {
		defaultOrg = "default-org"
		cfg.Organizations = []WorkflowOrganization{
			{
				Slug: defaultOrg,
				Name: "Default organization",
			},
		}
	}

	if len(cfg.Roles) == 0 && len(cfg.Departments) > 0 {
		for _, dept := range cfg.Departments {
			cfg.Roles = append(cfg.Roles, WorkflowRole{
				OrgSlug: defaultOrg,
				Slug:    strings.TrimSpace(dept.ID),
				Name:    strings.TrimSpace(dept.Name),
			})
		}
	}

	for stepIdx := range cfg.Workflow.Steps {
		step := &cfg.Workflow.Steps[stepIdx]
		if strings.TrimSpace(step.OrganizationSlug) == "" {
			step.OrganizationSlug = defaultOrg
		}
		for subIdx := range step.Substep {
			sub := &step.Substep[subIdx]
			if len(sub.Roles) == 0 && strings.TrimSpace(sub.Role) != "" {
				sub.Roles = []string{strings.TrimSpace(sub.Role)}
			}
			if strings.TrimSpace(sub.Role) == "" && len(sub.Roles) > 0 {
				sub.Role = strings.TrimSpace(sub.Roles[0])
			}
		}
	}
}

func (s *Server) isKnownRole(cfg RuntimeConfig, role string) bool {
	for _, item := range cfg.Roles {
		if item.Slug == role {
			return true
		}
	}
	for _, dept := range cfg.Departments {
		if dept.ID == role {
			return true
		}
	}
	return false
}

func (s *Server) roles(cfg RuntimeConfig) []string {
	var roles []string
	for _, item := range cfg.Roles {
		roles = append(roles, item.Slug)
	}
	if len(roles) > 0 {
		return roles
	}
	for _, dept := range cfg.Departments {
		roles = append(roles, dept.ID)
	}
	return roles
}

func containsRole(roles []string, role string) bool {
	target := strings.TrimSpace(role)
	for _, item := range roles {
		if strings.TrimSpace(item) == target {
			return true
		}
	}
	return false
}

func substepRoles(sub WorkflowSub) []string {
	if len(sub.Roles) > 0 {
		out := make([]string, 0, len(sub.Roles))
		for _, role := range sub.Roles {
			trimmed := strings.TrimSpace(role)
			if trimmed == "" {
				continue
			}
			out = append(out, trimmed)
		}
		if len(out) > 0 {
			return out
		}
	}
	if strings.TrimSpace(sub.Role) != "" {
		return []string{strings.TrimSpace(sub.Role)}
	}
	return nil
}

func intersectRoles(allowed []string, owned []string) []string {
	ownedSet := map[string]struct{}{}
	for _, role := range owned {
		ownedSet[strings.TrimSpace(role)] = struct{}{}
	}
	var matches []string
	for _, role := range allowed {
		trimmed := strings.TrimSpace(role)
		if _, ok := ownedSet[trimmed]; ok {
			matches = append(matches, trimmed)
		}
	}
	return matches
}

func sortedSteps(def WorkflowDef) []WorkflowStep {
	steps := append([]WorkflowStep(nil), def.Steps...)
	sort.Slice(steps, func(i, j int) bool { return steps[i].Order < steps[j].Order })
	return steps
}

func sortedSubsteps(step WorkflowStep) []WorkflowSub {
	subs := append([]WorkflowSub(nil), step.Substep...)
	sort.Slice(subs, func(i, j int) bool { return subs[i].Order < subs[j].Order })
	return subs
}

func organizationNameMap(cfg RuntimeConfig) map[string]string {
	out := map[string]string{}
	for _, org := range cfg.Organizations {
		slug := strings.TrimSpace(org.Slug)
		if slug == "" {
			continue
		}
		name := strings.TrimSpace(org.Name)
		if name == "" {
			name = slug
		}
		out[slug] = name
	}
	return out
}

func organizationLogoURLMap(ctx context.Context, identity IdentityStore) map[string]string {
	if identity == nil {
		return map[string]string{}
	}
	orgs, err := identity.ListOrganizations(ctx)
	if err != nil {
		return map[string]string{}
	}
	out := map[string]string{}
	for _, org := range orgs {
		slug := strings.TrimSpace(org.Slug)
		if slug == "" || strings.TrimSpace(org.LogoFileID) == "" {
			continue
		}
		out[slug] = "/organization/logo/" + url.PathEscape(slug)
	}
	return out
}

func organizationDisplayName(slug string, orgNames map[string]string) string {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return ""
	}
	if name, ok := orgNames[slug]; ok && strings.TrimSpace(name) != "" {
		return strings.TrimSpace(name)
	}
	return slug
}

type ProcessAttachmentExport struct {
	SubstepID    string `json:"substep_id"`
	AttachmentID string `json:"attachment_id"`
	Filename     string `json:"filename"`
	ContentType  string `json:"content_type,omitempty"`
	SizeBytes    int64  `json:"size_bytes,omitempty"`
	SHA256       string `json:"sha256,omitempty"`
}

func collectProcessAttachments(def WorkflowDef, process *Process) []ProcessAttachmentExport {
	if process == nil {
		return nil
	}
	var files []ProcessAttachmentExport
	seen := map[string]struct{}{}
	for _, sub := range orderedSubsteps(def) {
		progress, ok := process.Progress[sub.SubstepID]
		if !ok || progress.State != "done" {
			continue
		}
		for _, meta := range attachmentsFromValue(progress.Data) {
			if meta.AttachmentID == "" {
				continue
			}
			key := sub.SubstepID + ":" + meta.AttachmentID
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			files = append(files, ProcessAttachmentExport{
				SubstepID:    sub.SubstepID,
				AttachmentID: meta.AttachmentID,
				Filename:     meta.Filename,
				ContentType:  meta.ContentType,
				SizeBytes:    meta.SizeBytes,
				SHA256:       meta.SHA256,
			})
		}
	}
	return files
}

func buildProcessDownloadAttachments(workflowKey string, process *Process, files []ProcessAttachmentExport) []ProcessDownloadAttachment {
	if process == nil || len(files) == 0 {
		return nil
	}
	ordered := append([]ProcessAttachmentExport(nil), files...)
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].SubstepID != ordered[j].SubstepID {
			return ordered[i].SubstepID < ordered[j].SubstepID
		}
		if ordered[i].Filename != ordered[j].Filename {
			return ordered[i].Filename < ordered[j].Filename
		}
		return ordered[i].AttachmentID < ordered[j].AttachmentID
	})
	views := make([]ProcessDownloadAttachment, 0, len(ordered))
	for _, file := range ordered {
		if strings.TrimSpace(file.AttachmentID) == "" {
			continue
		}
		views = append(views, ProcessDownloadAttachment{
			SubstepID: file.SubstepID,
			Filename:  sanitizeAttachmentFilename(file.Filename),
			URL:       fmt.Sprintf("%s/attachment/%s/file", streamInstancePath(workflowKey, process.ID.Hex()), file.AttachmentID),
		})
	}
	return views
}

func attachmentsFromValue(raw interface{}) []NotarizedAttachment {
	var files []NotarizedAttachment
	collectAttachmentsFromValue(raw, &files)
	return files
}

type keyedAttachmentView struct {
	Key  string
	Meta NotarizedAttachment
}

func attachmentViewsFromValue(raw interface{}) []keyedAttachmentView {
	if typed, ok := raw.(map[string]interface{}); ok {
		var files []keyedAttachmentView
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			value := typed[key]
			if isAttachmentMetaValue(value) {
				collectAttachmentViews(normalizeFormataPathSegment(key), value, &files)
				continue
			}
			collectAttachmentViews("", value, &files)
		}
		return files
	}
	if typed, ok := raw.(primitive.M); ok {
		return attachmentViewsFromValue(map[string]interface{}(typed))
	}
	var files []keyedAttachmentView
	collectAttachmentViews("", raw, &files)
	return files
}

func collectAttachmentViews(path string, raw interface{}, files *[]keyedAttachmentView) {
	switch typed := raw.(type) {
	case map[string]interface{}:
		if meta := attachmentMetaFromMap(typed); meta != nil {
			key := strings.TrimSpace(path)
			if key == "" {
				key = "value"
			}
			*files = append(*files, keyedAttachmentView{Key: key, Meta: *meta})
			return
		}
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			nextPath := normalizeFormataPathSegment(key)
			if strings.TrimSpace(path) != "" {
				nextPath = path + "." + normalizeFormataPathSegment(key)
			}
			collectAttachmentViews(nextPath, typed[key], files)
		}
	case primitive.M:
		collectAttachmentViews(path, map[string]interface{}(typed), files)
	case []interface{}:
		for idx, nested := range typed {
			nextPath := fmt.Sprintf("[%d]", idx)
			if strings.TrimSpace(path) != "" {
				nextPath = fmt.Sprintf("%s[%d]", path, idx)
			}
			collectAttachmentViews(nextPath, nested, files)
		}
	case primitive.A:
		for idx, nested := range typed {
			nextPath := fmt.Sprintf("[%d]", idx)
			if strings.TrimSpace(path) != "" {
				nextPath = fmt.Sprintf("%s[%d]", path, idx)
			}
			collectAttachmentViews(nextPath, nested, files)
		}
	}
}

func collectAttachmentsFromValue(raw interface{}, files *[]NotarizedAttachment) {
	switch typed := raw.(type) {
	case map[string]interface{}:
		if meta := attachmentMetaFromMap(typed); meta != nil {
			*files = append(*files, *meta)
		}
		for _, nested := range typed {
			collectAttachmentsFromValue(nested, files)
		}
	case primitive.M:
		collectAttachmentsFromValue(map[string]interface{}(typed), files)
	case []interface{}:
		for _, nested := range typed {
			collectAttachmentsFromValue(nested, files)
		}
	case primitive.A:
		for _, nested := range typed {
			collectAttachmentsFromValue(nested, files)
		}
	}
}

func attachmentMetaFromMap(payload map[string]interface{}) *NotarizedAttachment {
	if payload == nil {
		return nil
	}
	meta := &NotarizedAttachment{}
	if value, ok := asString(payload["attachmentId"]); ok {
		meta.AttachmentID = value
	}
	if value, ok := asString(payload["filename"]); ok {
		meta.Filename = value
	}
	if value, ok := asString(payload["contentType"]); ok {
		meta.ContentType = value
	}
	if value, ok := asString(payload["sha256"]); ok {
		meta.SHA256 = value
	}
	if value, ok := asInt64(payload["size"]); ok {
		meta.SizeBytes = value
	}
	if meta.AttachmentID == "" && meta.Filename == "" && meta.SHA256 == "" {
		return nil
	}
	return meta
}

func buildNotarizedExport(def WorkflowDef, process *Process) NotarizedProcessExport {
	export := NotarizedProcessExport{}
	if process == nil {
		return export
	}
	status := deriveProcessStatus(def, process)
	export.ProcessID = process.ID.Hex()
	export.CreatedAt = process.CreatedAt.Format(time.RFC3339)
	export.Status = status
	if process.Termination != nil {
		export.Termination = notarizedProcessTermination(process.Termination)
	}

	availableMap := computeAvailability(def, process)
	var leaves []MerkleLeaf
	for _, step := range sortedSteps(def) {
		stepEntry := NotarizedStep{StepID: step.StepID, Title: step.Title}
		for _, sub := range sortedSubsteps(step) {
			entry := NotarizedSubstep{
				SubstepID: sub.SubstepID,
				Title:     sub.Title,
				Role:      sub.Role,
			}
			state := "locked"
			if progress, ok := process.Progress[sub.SubstepID]; ok && progress.State == "done" {
				state = "done"
				if progress.DoneAt != nil {
					entry.DoneAt = progress.DoneAt.Format(time.RFC3339)
				}
				if progress.DoneBy != nil {
					entry.DoneBy = progress.DoneBy.ID
					entry.DoneRole = progress.DoneBy.Role
				}
				entry.Description = progress.Description
				entry.Payload = progress.Data
				entry.Digest = digestPayload(progress.Data)
				if override, ok := process.Overrides[sub.SubstepID]; ok && strings.TrimSpace(override.SubstepID) != "" {
					entry.LocalAdaptationReason = strings.TrimSpace(override.Reason)
				}
			} else if availableMap[sub.SubstepID] {
				state = "available"
			}
			entry.Status = state

			leafHash := hashMerkleLeaf(sub.SubstepID, entry)
			leaves = append(leaves, MerkleLeaf{SubstepID: sub.SubstepID, Hash: leafHash})
			stepEntry.Substeps = append(stepEntry.Substeps, entry)
		}
		export.Steps = append(export.Steps, stepEntry)
	}
	export.Merkle = buildMerkleTree(leaves)
	return export
}

func notarizedProcessTermination(termination *ProcessTermination) *NotarizedProcessTermination {
	if termination == nil {
		return nil
	}
	view := &NotarizedProcessTermination{
		Reason:    strings.TrimSpace(termination.Reason),
		EndedAt:   termination.EndedAt.UTC().Format(time.RFC3339),
		SubstepID: strings.TrimSpace(termination.SubstepID),
	}
	if termination.Actor != nil {
		view.EndedBy = strings.TrimSpace(termination.Actor.ID)
		view.EndedRole = strings.TrimSpace(termination.Actor.Role)
	}
	return view
}

func processTerminationView(termination *ProcessTermination) *ProcessTerminationView {
	if termination == nil {
		return nil
	}
	view := &ProcessTerminationView{
		Reason:    strings.TrimSpace(termination.Reason),
		SubstepID: strings.TrimSpace(termination.SubstepID),
	}
	if !termination.EndedAt.IsZero() {
		view.EndedAt = termination.EndedAt.UTC().Format(time.RFC3339)
		view.EndedAtHuman = humanReadableTraceabilityTime(termination.EndedAt)
	}
	if termination.Actor != nil {
		view.EndedBy = strings.TrimSpace(termination.Actor.ID)
		view.EndedRole = strings.TrimSpace(termination.Actor.Role)
	}
	return view
}

func hashMerkleLeaf(substepID string, entry NotarizedSubstep) string {
	payload := struct {
		SubstepID string                 `json:"substep_id"`
		Status    string                 `json:"status"`
		DoneAt    string                 `json:"done_at,omitempty"`
		DoneBy    string                 `json:"done_by,omitempty"`
		DoneRole  string                 `json:"done_role,omitempty"`
		Payload   map[string]interface{} `json:"payload,omitempty"`
	}{
		SubstepID: substepID,
		Status:    entry.Status,
		DoneAt:    entry.DoneAt,
		DoneBy:    entry.DoneBy,
		DoneRole:  entry.DoneRole,
		Payload:   entry.Payload,
	}
	data, _ := json.Marshal(payload)
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

func buildMerkleTree(leaves []MerkleLeaf) MerkleTree {
	tree := MerkleTree{Leaves: leaves}
	if len(leaves) == 0 {
		return tree
	}
	level := make([]string, 0, len(leaves))
	for _, leaf := range leaves {
		level = append(level, leaf.Hash)
	}
	tree.Levels = append(tree.Levels, append([]string(nil), level...))
	for len(level) > 1 {
		var next []string
		for i := 0; i < len(level); i += 2 {
			left := level[i]
			right := left
			if i+1 < len(level) {
				right = level[i+1]
			}
			sum := sha256.Sum256([]byte(left + right))
			next = append(next, hex.EncodeToString(sum[:]))
		}
		level = next
		tree.Levels = append(tree.Levels, append([]string(nil), level...))
	}
	tree.Root = level[0]
	return tree
}

func writeJSON(w http.ResponseWriter, value interface{}) {
	w.Header().Set("Content-Type", "application/json")
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(value)
}

func orderedSubsteps(def WorkflowDef) []WorkflowSub {
	var ordered []WorkflowSub
	for _, step := range sortedSteps(def) {
		for _, sub := range sortedSubsteps(step) {
			ordered = append(ordered, sub)
		}
	}
	return ordered
}

func substepOrganizationMap(def WorkflowDef) map[string]string {
	orgs := map[string]string{}
	for _, step := range sortedSteps(def) {
		orgSlug := strings.TrimSpace(step.OrganizationSlug)
		for _, sub := range sortedSubsteps(step) {
			orgs[sub.SubstepID] = orgSlug
		}
	}
	return orgs
}

func nextAvailableSubstep(def WorkflowDef, process *Process) (WorkflowSub, bool) {
	if process == nil {
		return WorkflowSub{}, false
	}
	availMap := computeAvailability(def, process)
	for _, sub := range orderedSubsteps(def) {
		if availMap[sub.SubstepID] {
			return sub, true
		}
	}
	return WorkflowSub{}, false
}

func flattenDisplayValues(inputKey string, raw interface{}) []SubstepKV {
	key := strings.TrimSpace(inputKey)
	var out []SubstepKV
	collectDisplayValues(key, raw, &out)
	if len(out) > 1 {
		sort.Slice(out, func(i, j int) bool {
			return out[i].Key < out[j].Key
		})
	}
	return out
}

func collectDisplayValues(path string, raw interface{}, out *[]SubstepKV) {
	switch typed := raw.(type) {
	case map[string]interface{}:
		if isAttachmentMetaMap(typed) {
			return
		}
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			nextPath := normalizeFormataPathSegment(key)
			if strings.TrimSpace(path) != "" {
				nextPath = path + "." + normalizeFormataPathSegment(key)
			}
			collectDisplayValues(nextPath, typed[key], out)
		}
	case primitive.M:
		collectDisplayValues(path, map[string]interface{}(typed), out)
	case []interface{}:
		for idx, nested := range typed {
			nextPath := fmt.Sprintf("[%d]", idx)
			if strings.TrimSpace(path) != "" {
				nextPath = fmt.Sprintf("%s[%d]", path, idx)
			}
			collectDisplayValues(nextPath, nested, out)
		}
	case primitive.A:
		for idx, nested := range typed {
			nextPath := fmt.Sprintf("[%d]", idx)
			if strings.TrimSpace(path) != "" {
				nextPath = fmt.Sprintf("%s[%d]", path, idx)
			}
			collectDisplayValues(nextPath, nested, out)
		}
	default:
		value := truncateDisplayValue(strings.TrimSpace(fmt.Sprintf("%v", typed)))
		key := path
		if strings.TrimSpace(key) == "" {
			key = "value"
		}
		*out = append(*out, SubstepKV{Key: key, Value: value})
	}
}

func truncateDisplayValue(value string) string {
	const maxLen = 200
	if len(value) <= maxLen {
		return value
	}
	return value[:maxLen] + "..."
}

func buildDPPIntegrityView(tree MerkleTree) DPPIntegrityView {
	view := DPPIntegrityView{
		Root: DPPIntegrityHashView{
			Full:  tree.Root,
			Short: shortHashLabel(tree.Root),
		},
		Leaves: make([]DPPIntegrityLeafView, 0, len(tree.Leaves)),
	}
	for _, leaf := range tree.Leaves {
		view.Leaves = append(view.Leaves, DPPIntegrityLeafView{
			SubstepID: leaf.SubstepID,
			Hash: DPPIntegrityHashView{
				Full:  leaf.Hash,
				Short: shortHashLabel(leaf.Hash),
			},
		})
	}
	return view
}

func shortHashLabel(hash string) string {
	hash = strings.TrimSpace(hash)
	const shortLen = 7
	if len(hash) <= shortLen {
		return hash
	}
	return hash[:shortLen]
}

func isAttachmentMetaValue(raw interface{}) bool {
	switch typed := raw.(type) {
	case map[string]interface{}:
		return isAttachmentMetaMap(typed)
	case primitive.M:
		return isAttachmentMetaMap(map[string]interface{}(typed))
	default:
		return false
	}
}

func isAttachmentMetaMap(payload map[string]interface{}) bool {
	return attachmentMetaFromMap(payload) != nil
}

func buildSubstepAttachments(workflowKey string, process *Process, data map[string]interface{}) []SubstepAttachmentView {
	if process == nil {
		return nil
	}
	seen := map[string]struct{}{}
	attachments := make([]SubstepAttachmentView, 0)
	for _, item := range attachmentViewsFromValue(data) {
		meta := item.Meta
		id := strings.TrimSpace(meta.AttachmentID)
		if id == "" {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		downloadURL := fmt.Sprintf("%s/attachment/%s/file", streamInstancePath(workflowKey, process.ID.Hex()), id)
		previewKind := actionAttachmentPreviewKind(meta)
		attachments = append(attachments, SubstepAttachmentView{
			AttachmentID: id,
			Key:          item.Key,
			Filename:     sanitizeAttachmentFilename(meta.Filename),
			URL:          downloadURL,
			PreviewURL:   actionAttachmentPreviewURL(downloadURL, previewKind),
			PreviewKind:  previewKind,
			SHA256:       strings.TrimSpace(meta.SHA256),
		})
	}
	sort.Slice(attachments, func(i, j int) bool {
		if attachments[i].Key != attachments[j].Key {
			return attachments[i].Key < attachments[j].Key
		}
		if attachments[i].Filename != attachments[j].Filename {
			return attachments[i].Filename < attachments[j].Filename
		}
		return attachments[i].URL < attachments[j].URL
	})
	return attachments
}

func actionAttachmentPreviewKind(meta NotarizedAttachment) string {
	contentType := strings.ToLower(strings.TrimSpace(meta.ContentType))
	filename := strings.ToLower(strings.TrimSpace(meta.Filename))
	switch {
	case strings.HasPrefix(contentType, "image/"):
		return "image"
	case contentType == "application/pdf":
		return "document"
	}
	switch filepath.Ext(filename) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".svg":
		return "image"
	case ".pdf":
		return "document"
	default:
		return ""
	}
}

func actionAttachmentPreviewURL(downloadURL, previewKind string) string {
	if previewKind == "" {
		return ""
	}
	inlineURL := downloadURL + "?inline=1"
	if previewKind == "document" {
		return inlineURL + "#page=1&toolbar=0&navpanes=0&view=FitH"
	}
	return inlineURL
}

func marshalJSONCompact(value interface{}) string {
	if value == nil {
		return ""
	}
	data, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return string(data)
}

func processIDString(process *Process) string {
	if process == nil {
		return ""
	}
	return process.ID.Hex()
}

func encodeProgressKey(key string) string {
	return strings.ReplaceAll(key, ".", "_")
}

func normalizeProgressKeys(progress map[string]ProcessStep) map[string]ProcessStep {
	if progress == nil {
		return map[string]ProcessStep{}
	}
	normalized := make(map[string]ProcessStep, len(progress))
	for key, value := range progress {
		decoded := strings.ReplaceAll(key, "_", ".")
		normalized[decoded] = value
	}
	return normalized
}

func normalizeSubstepOverrideKeys(overrides map[string]SubstepOverride) map[string]SubstepOverride {
	if overrides == nil {
		return map[string]SubstepOverride{}
	}
	normalized := make(map[string]SubstepOverride, len(overrides))
	for key, value := range overrides {
		decoded := strings.ReplaceAll(key, "_", ".")
		if strings.TrimSpace(value.SubstepID) != "" {
			decoded = strings.TrimSpace(value.SubstepID)
		}
		normalized[decoded] = value
	}
	return normalized
}

func substepSupportsLocalOverride(sub WorkflowSub) bool {
	return normalizeInputTypeForCheck(sub.InputType) == "formata" && len(sub.Schema) > 0
}

func normalizeInputTypeForCheck(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "formata", "schema", "jsonschema":
		return "formata"
	default:
		return strings.ToLower(strings.TrimSpace(value))
	}
}

func effectiveSubstep(canonical WorkflowSub, override *SubstepOverride) WorkflowSub {
	effective := canonical
	if override == nil {
		return effective
	}
	if override.Schema != nil {
		effective.Schema = cloneInterfaceMap(override.Schema)
	}
	if override.UISchema != nil {
		effective.UISchema = cloneInterfaceMap(override.UISchema)
	}
	return effective
}

func isHTMXRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	return strings.EqualFold(r.Header.Get("HX-Request"), "true")
}

func cssValue(value, fallback string) template.CSS {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		trimmed = strings.TrimSpace(fallback)
	}
	return template.CSS(trimmed)
}

func computeAvailability(def WorkflowDef, process *Process) map[string]bool {
	available := map[string]bool{}
	if isProcessClosed(def, process) {
		for _, sub := range orderedSubsteps(def) {
			available[sub.SubstepID] = false
		}
		return available
	}
	ordered := orderedSubsteps(def)
	allPrevDone := true
	for _, sub := range ordered {
		done := false
		if process != nil {
			if entry, ok := process.Progress[sub.SubstepID]; ok && entry.State == "done" {
				done = true
			}
		}
		if done {
			available[sub.SubstepID] = false
			continue
		}
		if allPrevDone {
			available[sub.SubstepID] = true
			allPrevDone = false
		} else {
			available[sub.SubstepID] = false
		}
	}
	return available
}

func isSequenceOK(def WorkflowDef, process *Process, substepID string) bool {
	ordered := orderedSubsteps(def)
	for _, sub := range ordered {
		if sub.SubstepID == substepID {
			return true
		}
		if process == nil {
			return false
		}
		if entry, ok := process.Progress[sub.SubstepID]; !ok || entry.State != "done" {
			return false
		}
	}
	return false
}

func isProcessDone(def WorkflowDef, process *Process) bool {
	for _, sub := range orderedSubsteps(def) {
		entry, ok := process.Progress[sub.SubstepID]
		if !ok || entry.State != "done" {
			return false
		}
	}
	return true
}

func findSubstep(def WorkflowDef, substepID string) (WorkflowSub, WorkflowStep, error) {
	for _, step := range def.Steps {
		for _, sub := range step.Substep {
			if sub.SubstepID == substepID {
				return sub, step, nil
			}
		}
	}
	return WorkflowSub{}, WorkflowStep{}, errors.New("not found")
}

func normalizeInputTypes(workflow *WorkflowDef) error {
	for stepIndex := range workflow.Steps {
		for substepIndex := range workflow.Steps[stepIndex].Substep {
			substep := &workflow.Steps[stepIndex].Substep[substepIndex]
			inputType, err := normalizeInputType(substep.InputType)
			if err != nil {
				return fmt.Errorf("invalid inputType for substep %s: %w", substep.SubstepID, err)
			}
			substep.InputType = inputType
			if err := normalizeSubstepInputConfig(substep); err != nil {
				return fmt.Errorf("invalid inputType for substep %s: %w", substep.SubstepID, err)
			}
		}
	}
	return nil
}

func normalizeInputType(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "formata", "schema", "jsonschema":
		return "formata", nil
	default:
		return "", fmt.Errorf("unsupported value %q (allowed: formata)", value)
	}
}

func normalizeSubstepInputConfig(substep *WorkflowSub) error {
	if len(substep.Schema) == 0 {
		return errors.New("schema is required when inputType=formata")
	}
	return nil
}

func normalizeDPPConfig(cfg *DPPConfig) error {
	cfg.GTIN = strings.TrimSpace(cfg.GTIN)
	cfg.LotInputKey = strings.TrimSpace(cfg.LotInputKey)
	cfg.LotDefault = strings.TrimSpace(cfg.LotDefault)
	cfg.SerialInputKey = strings.TrimSpace(cfg.SerialInputKey)
	cfg.SerialStrategy = strings.TrimSpace(cfg.SerialStrategy)
	cfg.ProductName = strings.TrimSpace(cfg.ProductName)
	cfg.ProductDescription = strings.TrimSpace(cfg.ProductDescription)
	cfg.OwnerName = strings.TrimSpace(cfg.OwnerName)

	if cfg.LotInputKey == "" {
		cfg.LotInputKey = "batchId"
	}
	if cfg.LotDefault == "" {
		cfg.LotDefault = "defaultProduct"
	}
	if cfg.SerialStrategy == "" {
		cfg.SerialStrategy = "process_id_hex"
	}
	normalizedStrategy, err := normalizeDPPSerialStrategy(cfg.SerialStrategy)
	if err != nil {
		return err
	}
	cfg.SerialStrategy = normalizedStrategy

	if !cfg.Enabled {
		return nil
	}

	normalizedGTIN, err := normalizeGTIN(cfg.GTIN)
	if err != nil {
		return err
	}
	cfg.GTIN = normalizedGTIN
	return nil
}

func normalizeGTIN(raw string) (string, error) {
	gtin, err := untp.NormalizeGTIN(raw)
	if err != nil {
		switch {
		case errors.Is(err, untp.ErrGTINRequired):
			return "", errors.New("dpp.gtin is required when dpp.enabled=true")
		case errors.Is(err, untp.ErrGTINNonDigit):
			return "", fmt.Errorf("dpp.gtin must contain only digits: %q", raw)
		case errors.Is(err, untp.ErrGTINTooLong):
			return "", fmt.Errorf("dpp.gtin must be at most 14 digits: %q", raw)
		default:
			return "", err
		}
	}
	return gtin, nil
}

func normalizeDPPSerialStrategy(raw string) (string, error) {
	strategy := strings.TrimSpace(raw)
	if strategy == "" {
		strategy = "process_id_hex"
	}
	switch strategy {
	case "process_id_hex":
		return strategy, nil
	default:
		return "", fmt.Errorf("unsupported dpp.serialStrategy %q (allowed: process_id_hex)", raw)
	}
}

func substepDataKey(sub WorkflowSub) string {
	source := strings.TrimSpace(sub.Title)
	if source == "" {
		source = strings.TrimSpace(sub.InputKey)
	}
	if source == "" {
		source = strings.TrimSpace(sub.SubstepID)
	}
	return canonifySlug(source)
}

func substepDataKeys(sub WorkflowSub) []string {
	keys := []string{substepDataKey(sub)}
	legacy := strings.TrimSpace(sub.InputKey)
	if legacy != "" && legacy != keys[0] {
		keys = append(keys, legacy)
	}
	return keys
}

func processStepDescription(progress ProcessStep, sub WorkflowSub) string {
	if progress.Description != nil {
		return *progress.Description
	}
	return strings.TrimSpace(sub.InputKey)
}

func processStepDataValue(progress ProcessStep, sub WorkflowSub) (interface{}, bool) {
	if progress.Data == nil {
		return nil, false
	}
	return progress.Data, true
}

func normalizePayload(sub WorkflowSub, value string) (map[string]interface{}, error) {
	var decoded interface{}
	if err := json.Unmarshal([]byte(value), &decoded); err != nil {
		return nil, errors.New("Value must be a valid JSON object.")
	}
	valueObject, ok := decoded.(map[string]interface{})
	if !ok {
		return nil, errors.New("Value must be a valid JSON object.")
	}
	return valueObject, nil
}

func prefersJSONResponse(r *http.Request) bool {
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("format")), "json") {
		return true
	}
	accept := strings.ToLower(strings.TrimSpace(r.Header.Get("Accept")))
	return strings.Contains(accept, "application/json")
}

func digestPayload(payload map[string]interface{}) string {
	data, _ := json.Marshal(payload)
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

func (s *Server) nowUTC() time.Time {
	if s.now == nil {
		return time.Now().UTC()
	}
	return s.now().UTC()
}

func (s *Server) processService() *ProcessService {
	if s.process != nil {
		return s.process
	}
	s.process = &ProcessService{store: s.store, now: s.now}
	return s.process
}

func (s *Server) affiliationService() *Affiliation {
	if s.affiliation != nil {
		return s.affiliation
	}
	mailer := s.mailer
	if mailer == nil {
		mailer = noopMailer{}
	}
	affStore, ok := s.store.(affiliationStore)
	if !ok {
		// API tests often omit a full Store; use an empty memory port so
		// invite/compatibility checks and chrome helpers do not panic.
		affStore = NewMemoryStore()
	}
	var notifyEmails []string
	if email, _, ok := platformAdminCredentials(); ok {
		notifyEmails = []string{email}
	}
	s.affiliation = NewAffiliation(s.identity, affStore, mailer, s.now, notifyEmails)
	return s.affiliation
}

func (s *Server) emailVerificationService() *EmailVerification {
	if s.emailVerification != nil {
		return s.emailVerification
	}
	s.emailVerification = NewEmailVerification(s.identity)
	return s.emailVerification
}

func (s *Server) renderActionErrorForRequest(w http.ResponseWriter, r *http.Request, status int, message string, process *Process, actor Actor) {
	w.WriteHeader(status)
	if isProcessContentTargetRequest(r) {
		s.renderProcessContent(w, r, process, actor, message)
		return
	}
	if isHTMXRequest(r) {
		s.renderProcessContent(w, r, process, actor, message)
		return
	}
	s.renderDepartmentProcessPage(w, r, process, actor, message)
}

func isProcessContentTargetRequest(r *http.Request) bool {
	if r == nil || !isHTMXRequest(r) {
		return false
	}
	return strings.TrimSpace(r.Header.Get("HX-Target")) == "process-page-content"
}

func (s *Server) renderDepartmentProcessPage(w http.ResponseWriter, r *http.Request, process *Process, actor Actor, message string) {
	workflowKey := s.defaultWorkflowKey()
	cfg := RuntimeConfig{}
	var err error
	selectedSubstepID := ""
	if r != nil {
		workflowKey, cfg, err = s.selectedWorkflow(r)
		selectedSubstepID = strings.TrimSpace(r.URL.Query().Get("substep"))
	} else {
		cfg, err = s.runtimeConfig()
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	ctx := context.Background()
	if r != nil {
		ctx = r.Context()
	}
	view := s.buildProcessPageView(
		ctx,
		s.pageBase("process_body", workflowKey, cfg.Workflow.Name),
		cfg,
		workflowKey,
		process,
		actor,
		selectedSubstepID,
		message,
	)
	if err := s.tmpl.ExecuteTemplate(w, "process.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) renderProcessContent(w http.ResponseWriter, r *http.Request, process *Process, actor Actor, message string) {
	workflowKey := s.defaultWorkflowKey()
	cfg := RuntimeConfig{}
	var err error
	selectedSubstepID := ""
	if r != nil {
		workflowKey, cfg, err = s.selectedWorkflow(r)
		selectedSubstepID = strings.TrimSpace(r.URL.Query().Get("substep"))
	} else {
		cfg, err = s.runtimeConfig()
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	ctx := context.Background()
	if r != nil {
		ctx = r.Context()
	}
	view := s.buildProcessPageView(
		ctx,
		s.pageBase("process_body", workflowKey, cfg.Workflow.Name),
		cfg,
		workflowKey,
		process,
		actor,
		selectedSubstepID,
		message,
	)
	if err := s.tmpl.ExecuteTemplate(w, "process_content.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func newSSEHub() *SSEHub {
	return &SSEHub{stream: map[string]map[chan string]struct{}{}}
}

func (h *SSEHub) Subscribe(processID string) chan string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stream[processID] == nil {
		h.stream[processID] = map[chan string]struct{}{}
	}
	ch := make(chan string, 5)
	h.stream[processID][ch] = struct{}{}
	return ch
}

func (h *SSEHub) Unsubscribe(processID string, ch chan string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if subs, ok := h.stream[processID]; ok {
		delete(subs, ch)
		close(ch)
		if len(subs) == 0 {
			delete(h.stream, processID)
		}
	}
}

func (h *SSEHub) Broadcast(processID, message string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.stream[processID] {
		select {
		case ch <- message:
		default:
		}
	}
}
