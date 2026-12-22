package main

import (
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
	"github.com/CLOSERPROJECT/attesta/server/internal/palette"
	"github.com/CLOSERPROJECT/attesta/server/internal/publicorigin"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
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
	identity           IdentityStore
	mailer             Mailer
	affiliation        *Affiliation
	emailVerification  *EmailVerification
	tmpl               *template.Template
	tmplByLocale       map[string]*template.Template
	catalogs           Catalogs
	authorizer         Authorizer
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
	orgFiles           org.FileStore
	orgChanges         *org.DomainChangeHub
	orgAuthorizer      org.Authorizer
	orgHttpPort        org.HttpPort
	streams            *streams.Catalog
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
	OrgStreamKey  string                 `yaml:"-"`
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

type PageBase struct {
	Body string
	// Title goes before "Attesta" in the browser tab.
	Title                   string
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
	LocaleNext              string
}

type HomeWorkflowPickerView struct {
	PageBase
	Groups                     []MyHomeStreamGroupView
	Sidebar                    CategorySidebarView
	DiscoveryStreams           []ManagedPublicStreamCardView
	DiscoveryCatalog           *StreamTaxonomyCatalogView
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

type HomeView struct {
	PageBase
	Breadcrumbs         BreadcrumbsView
	WorkflowDescription string
	Start               *StartStreamInstanceView
	PreviewIframeSrc    string // empty hides the preview button
	OrgEventsURL        string // /api/org/events?…; the page re-reads itself when it fires
	Org                 OrgStreamPageView
}

type LoginView struct {
	PageBase
	Next         string
	Email        string
	ErrorKey     string
	Confirmation string
	ShowSignup   bool
}

type SignupView struct {
	PageBase
	Email    string
	Name     string
	ErrorKey string
}

type InviteView struct {
	PageBase
	Token    string
	Email    string
	Org      string
	Roles    []string
	ErrorKey string
}

type ResetRequestView struct {
	PageBase
	Email        string
	ResetLink    string
	Confirmation string
	ErrorKey     string
}

type ResetSetView struct {
	PageBase
	Token      string
	ErrorKey   string
	ActionPath string
}

type VerifyEmailView struct {
	PageBase
	Email                  string
	ErrorKey               string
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
	Streams                    AdminStreamsView
	Stream                     *AdminStreamView
	StreamVanished             *AdminStreamVanishedView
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

type ProcessPageView struct {
	PageBase
	Breadcrumbs  BreadcrumbsView
	ProcessID    string
	InstanceName string
	Status       string
	Timeline     []TimelineStep
}

func defaultRolePaletteFromInput(raw string) string {
	normalized := strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(raw)), " "))
	if normalized == "" || len(palette.Keys) == 0 {
		return "red"
	}
	hasher := fnv.New32a()
	_, _ = hasher.Write([]byte(normalized))
	return palette.Keys[int(hasher.Sum32()%uint32(len(palette.Keys)))]
}

func rolePaletteKeyFromStyle(color, fallbackName string) string {
	trimmedColor := strings.TrimSpace(color)
	for _, key := range palette.Keys {
		if trimmedColor == "var(--role-"+key+"-bg)" {
			return key
		}
	}
	return defaultRolePaletteFromInput(fallbackName)
}

func resolveRolePalette(role IdentityRole) string {
	if key := canonifySlug(role.Palette); key != "" {
		if palette.Valid(key) || key == palette.Fallback {
			return key
		}
	}
	if color := strings.TrimSpace(role.Color); color != "" {
		return rolePaletteKeyFromStyle(color, role.Name)
	}
	return palette.Fallback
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

	catalogs, err := loadCatalogs(messagesDir)
	if err != nil {
		log.Fatal(err)
	}
	tmpl, err := parseTemplates(catalogs)
	if err != nil {
		log.Fatal(err)
	}
	tmplByLocale, err := localizeTemplates(tmpl, catalogs)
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
		tmplByLocale:       tmplByLocale,
		catalogs:           catalogs,
		authorizer:         NewCerbosAuthorizer(envOr("CERBOS_URL", "http://localhost:3592"), http.DefaultClient, time.Now),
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
	if err := bootstrapTaxonomy(ctx, server.store, configDir); err != nil {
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
	go server.cleanUpOrgFiles(ctx)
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
	return safeRelativePath(next, fallback)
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

// sessionCookieBaseName is the production/default cookie when the request Host has no
// port (typical reverse-proxy deployments). Local worktrees listen on distinct
// localhost ports; browsers do not isolate cookies by port, so the name is suffixed
// with the request port to keep parallel checkouts from sharing sessions.
const sessionCookieBaseName = "attesta_session"

func requestHostPort(r *http.Request) string {
	if r == nil {
		return ""
	}
	host := strings.TrimSpace(r.Host)
	if host == "" && r.URL != nil {
		host = strings.TrimSpace(r.URL.Host)
	}
	if host == "" {
		return ""
	}
	_, port, err := net.SplitHostPort(host)
	if err != nil {
		return ""
	}
	return port
}

func sessionCookieName(r *http.Request) string {
	if port := requestHostPort(r); port != "" {
		return sessionCookieBaseName + "_" + port
	}
	return sessionCookieBaseName
}

func clearSessionCookies(w http.ResponseWriter, r *http.Request) {
	name := sessionCookieName(r)
	clearCookie(w, r, name)
	// Drop the legacy unscoped name so an older shared localhost cookie cannot linger.
	if name != sessionCookieBaseName {
		clearCookie(w, r, sessionCookieBaseName)
	}
}

const (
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

func pathWithNotice(path, notice string) string {
	path = strings.TrimSpace(path)
	notice = strings.TrimSpace(notice)
	if path == "" || notice == "" {
		return path
	}
	return path + "?notice=" + url.QueryEscape(notice)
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
	cookie, err := r.Cookie(sessionCookieName(r))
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
	cookie, err := r.Cookie(sessionCookieName(r))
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

func (s *Server) pageBase(r *http.Request, body, workflowKey, workflowName string) PageBase {
	base := PageBase{
		Body:             body,
		BuildVersion:     s.buildVersion,
		ViteDevServer:    s.viteDevServer,
		TurnstileSiteKey: s.configuredTurnstileSiteKey(),
		WorkflowKey:      strings.TrimSpace(workflowKey),
		WorkflowName:     strings.TrimSpace(workflowName),
		LocaleNext:       localeNextFromRequest(r),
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
	cerbosResourceOrgAdminConsole      = "org_admin_console"
	cerbosResourcePlatformAdminConsole = "platform_admin_console"

	cerbosActionAccess = "access"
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

func logCapabilityCheckError(err error, message string, args ...interface{}) {
	if err == nil {
		return
	}
	log.Printf(message+": %v", append(args, err)...)
}

func (s *Server) pageBaseForUser(r *http.Request, user *AccountUser, body, workflowKey, workflowName string) PageBase {
	base := s.pageBase(r, body, workflowKey, workflowName)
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
	ctx := context.Background()
	if r != nil {
		ctx = r.Context()
	}
	s.populateAttention(ctx, &base, user)
	return base
}

func redirectHomeWithMessage(w http.ResponseWriter, r *http.Request, queryKey, catalogCode string) {
	target := appHomePath
	trimmedKey := strings.TrimSpace(queryKey)
	trimmedCode := strings.TrimSpace(catalogCode)
	if trimmedKey != "" && trimmedCode != "" {
		target += "?" + url.Values{trimmedKey: []string{trimmedCode}}.Encode()
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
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
	r = r.WithContext(withActNowMemo(r.Context()))
	var discoveryStreams []ManagedPublicStreamCardView
	var discoveryCatalog *StreamTaxonomyCatalogView
	if !user.IsPlatformAdmin {
		items, err := s.listDiscoveryStreams(r.Context(), user)
		if err != nil {
			logRequestError(r, err, "list discovery streams")
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		discoveryStreams = s.buildDiscoveryManagedCards(r.Context(), user, items)
		if candidates, ok := prepareDiscoveryTaxonomyCandidates(items, discoveryStreams); ok {
			var categories []TaxonomyCategoryNode
			if s.store != nil {
				categories, err = loadTaxonomyTree(r.Context(), s.store, localeFromRequest(r))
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
				EmptyHintKey:    "my_home_discovery_empty_hint",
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
	base := s.pageBaseForUser(r, user, "home_picker_body", "", "")
	view := HomeWorkflowPickerView{
		PageBase:                   base,
		DiscoveryStreams:           discoveryStreams,
		DiscoveryCatalog:           discoveryCatalog,
		PendingJoinRequests:        joinRequestsBand.PendingJoinRequests,
		PendingStreamActions:       yourTurnBand.PendingStreamActions,
		UpcomingStreams:            upcomingBand.UpcomingStreams,
		YourTurnBand:               yourTurnBand,
		UpcomingBand:               upcomingBand,
		JoinRequestsBand:           joinRequestsBand,
		OrgCreationBand:            orgCreationBand,
		PendingOrgCreationRequests: orgCreationBand.PendingOrgCreationRequests,
		Error:                      s.flashCodeFromURL(r, homeErrorQueryKey),
		Confirmation:               s.flashCodeFromURL(r, homeConfirmationQueryKey),
	}
	if key := s.flashCodeFromURL(r, "notice"); key != "" {
		view.Confirmation = key
	}
	if err := s.render(w, r, "home.html", view); err != nil {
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

func (s *Server) newMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("../web/dist"))))
	mux.HandleFunc("/docs", s.handleDocs)
	mux.HandleFunc("/docs/", s.handleDocs)
	mux.HandleFunc("/about", s.handleAbout)
	// One prefix so new org.API.ServeHTTP leaves do not need a second mux.Handle (#445).
	mux.Handle("/api/org/", s.orgAPI())
	mux.HandleFunc("/01/", s.handleDigitalLinkDPP)
	mux.HandleFunc("/locale", s.handleLocale)
	mux.HandleFunc("/login", s.handleLogin)
	mux.HandleFunc("/signup", s.handleSignup)
	mux.HandleFunc("/logout", s.handleLogout)
	mux.HandleFunc("/verify", s.handleEmailVerificationWaiting)
	mux.HandleFunc("/verify/confirm", s.handleEmailVerificationConfirm)
	mux.HandleFunc("/admin", s.handleAdminRoot)
	mux.HandleFunc("/admin/{$}", s.handleAdminRoot)
	mux.HandleFunc("/admin/organizations", s.handleAdminOrgs)
	mux.HandleFunc("/admin/organizations/", s.handleAdminOrgs)
	mux.HandleFunc("/admin/stages", s.handleAdminStages)
	mux.HandleFunc("/admin/streams", s.handleAdminStreams)
	mux.HandleFunc("/admin/streams/", s.handleAdminStreamRoutes)
	mux.HandleFunc("/admin/categories", s.handleAdminCategories)
	mux.HandleFunc("/admin/categories/", s.handleAdminCategoriesPath)
	mux.HandleFunc("/invite/", s.handleInvite)
	mux.HandleFunc("/reset", s.handleResetRequest)
	mux.HandleFunc("/reset/", s.handleResetSet)
	mux.HandleFunc("/app", s.handleAppSPA)
	mux.HandleFunc("/app/", s.handleAppSPA)
	mux.HandleFunc("/organization/logo/", s.handleOrganizationLogo)
	mux.HandleFunc("/streams/public", s.handlePublicStreamsPartial)
	mux.HandleFunc("/streams/", s.handlePublicStream)
	mux.HandleFunc("/my", s.handleHome)
	mux.HandleFunc("/my/", s.handleMyRoutes)
	mux.HandleFunc("/", s.handlePublicHome)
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

func (s *Server) serveOpenAPIFile(w http.ResponseWriter, r *http.Request, filename, contentType string) {
	var foundPath string
	for _, candidate := range openAPIDocCandidates(filename) {
		if _, err := os.Stat(candidate); err == nil {
			foundPath = candidate
			break
		}
	}
	if foundPath == "" {
		http.Error(w, "OpenAPI spec not found. Run `mise run server:generate`.", http.StatusNotFound)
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
	w.Header().Set("Content-Type", contentType)
	_, _ = w.Write(data)
}

func (s *Server) writeSessionCookie(w http.ResponseWriter, r *http.Request, session IdentitySession) error {
	if strings.TrimSpace(session.Secret) == "" {
		return errors.New("session secret required")
	}
	name := sessionCookieName(r)
	if name != sessionCookieBaseName {
		clearCookie(w, r, sessionCookieBaseName)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     name,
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
			PageBase:     s.pageBase(r, "login_body", "", ""),
			Next:         safeNextPath(r, appHomePath),
			Confirmation: s.flashCodeFromURL(r, "notice"),
			ShowSignup:   anyoneCanCreateAccount(),
		}
		if err := s.render(w, r, "login.html", view); err != nil {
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
				PageBase:   s.pageBase(r, "login_body", "", ""),
				Email:      email,
				Next:       next,
				ErrorKey:   "login_error_verification_failed",
				ShowSignup: anyoneCanCreateAccount(),
			}
			_ = s.renderStatus(w, r, http.StatusBadRequest, "login.html", view)
			return
		}

		if adminEmail, adminPassword, ok := platformAdminCredentials(); ok && strings.EqualFold(email, adminEmail) {
			if subtle.ConstantTimeCompare([]byte(password), []byte(adminPassword)) != 1 {
				view := LoginView{
					PageBase:   s.pageBase(r, "login_body", "", ""),
					Email:      email,
					Next:       next,
					ErrorKey:   "login_error_invalid_credentials",
					ShowSignup: anyoneCanCreateAccount(),
				}
				_ = s.renderStatus(w, r, http.StatusUnauthorized, "login.html", view)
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
				PageBase:   s.pageBase(r, "login_body", "", ""),
				Email:      email,
				Next:       next,
				ErrorKey:   "login_error_invalid_credentials",
				ShowSignup: anyoneCanCreateAccount(),
			}
			_ = s.renderStatus(w, r, http.StatusUnauthorized, "login.html", view)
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
		view := SignupView{PageBase: s.pageBase(r, "signup_body", "", "")}
		if err := s.render(w, r, "signup.html", view); err != nil {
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
			_ = s.renderStatus(w, r, http.StatusBadRequest, "signup.html", SignupView{
				PageBase: s.pageBase(r, "signup_body", "", ""),
				Email:    email,
				Name:     name,
				ErrorKey: "signup_error_name_required",
			})
			return
		}
		if len(name) > 128 {
			_ = s.renderStatus(w, r, http.StatusBadRequest, "signup.html", SignupView{
				PageBase: s.pageBase(r, "signup_body", "", ""),
				Email:    email,
				Name:     name,
				ErrorKey: "signup_error_name_too_long",
			})
			return
		}
		if password != confirmPassword {
			_ = s.renderStatus(w, r, http.StatusBadRequest, "signup.html", SignupView{
				PageBase: s.pageBase(r, "signup_body", "", ""),
				Email:    email,
				Name:     name,
				ErrorKey: "signup_error_password_mismatch",
			})
			return
		}
		if err := validatePassword(password); err != nil {
			_ = s.renderStatus(w, r, http.StatusBadRequest, "signup.html", SignupView{
				PageBase: s.pageBase(r, "signup_body", "", ""),
				Email:    email,
				Name:     name,
				ErrorKey: passwordPolicyErrorKey(err),
			})
			return
		}
		if err := s.verifyTurnstile(r); err != nil {
			logRequestError(r, err, "failed to verify signup turnstile response")
			_ = s.renderStatus(w, r, http.StatusBadRequest, "signup.html", SignupView{
				PageBase: s.pageBase(r, "signup_body", "", ""),
				Email:    email,
				Name:     name,
				ErrorKey: "signup_error_verification_failed",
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
			redirectTarget = emailVerificationPath() + "?notice=" + url.QueryEscape("verify_notice_send_failed")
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
	if cookie, err := r.Cookie(sessionCookieName(r)); err == nil && strings.TrimSpace(cookie.Value) != "" {
		if s.identity != nil && !isPlatformAdminSessionValue(cookie.Value) {
			if deleteErr := s.identity.DeleteSession(r.Context(), strings.TrimSpace(cookie.Value)); deleteErr != nil {
				logRequestError(r, deleteErr, "failed to delete session during logout")
			}
		}
	}
	clearSessionCookies(w, r)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func validatePassword(value string) error {
	password := strings.TrimSpace(value)
	if len(password) < 12 {
		return errors.New("password must be at least 12 characters")
	}
	return nil
}

func passwordPolicyErrorKey(err error) string {
	if err == nil {
		return ""
	}
	if strings.Contains(strings.ToLower(err.Error()), "12 characters") {
		return "auth_error_password_min_length"
	}
	return "auth_error_generic"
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
			PageBase: s.pageBaseForUser(r, user, "invite_body", "", ""),
			Token:    "password",
			Email:    strings.TrimSpace(user.Email),
			Org:      strings.TrimSpace(user.OrgSlug),
			Roles:    append([]string(nil), user.RoleSlugs...),
		}
		if err := s.render(w, r, "invite.html", view); err != nil {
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
			_ = s.renderStatus(w, r, http.StatusBadRequest, "invite.html", InviteView{
				PageBase: s.pageBaseForUser(r, user, "invite_body", "", ""),
				Token:    "password",
				Email:    strings.TrimSpace(user.Email),
				Org:      strings.TrimSpace(user.OrgSlug),
				Roles:    append([]string(nil), user.RoleSlugs...),
				ErrorKey: "invite_error_password_mismatch",
			})
			return
		}
		if err := validatePassword(password); err != nil {
			_ = s.renderStatus(w, r, http.StatusBadRequest, "invite.html", InviteView{
				PageBase: s.pageBaseForUser(r, user, "invite_body", "", ""),
				Token:    "password",
				Email:    strings.TrimSpace(user.Email),
				Org:      strings.TrimSpace(user.OrgSlug),
				Roles:    append([]string(nil), user.RoleSlugs...),
				ErrorKey: passwordPolicyErrorKey(err),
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
	if base := publicorigin.FromEnv(); base != "" {
		return base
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
			PageBase:     s.pageBase(r, "reset_request_body", "", ""),
			Confirmation: s.flashCodeFromURL(r, "notice"),
		}
		if err := s.render(w, r, "reset_request.html", view); err != nil {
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
					http.Redirect(w, r, "/reset?notice="+url.QueryEscape("reset_notice_request_sent"), http.StatusSeeOther)
					return
				}
				logRequestError(r, err, "failed to create password recovery for %s", email)
				_ = s.renderStatus(w, r, http.StatusBadGateway, "reset_request.html", ResetRequestView{
					PageBase: s.pageBase(r, "reset_request_body", "", ""),
					Email:    email,
					ErrorKey: "reset_request_error_send_failed",
				})
				return
			}
		}
		http.Redirect(w, r, "/reset?notice="+url.QueryEscape("reset_notice_request_sent"), http.StatusSeeOther)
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
			PageBase: s.pageBase(r, "reset_set_body", "", ""),
			Token:    "confirm?userId=" + url.QueryEscape(userID) + "&secret=" + url.QueryEscape(secret),
		}
		if err := s.render(w, r, "reset_set.html", view); err != nil {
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
			_ = s.renderStatus(w, r, http.StatusBadRequest, "reset_set.html", ResetSetView{
				PageBase: s.pageBase(r, "reset_set_body", "", ""),
				Token:    "confirm?userId=" + url.QueryEscape(userID) + "&secret=" + url.QueryEscape(secret),
				ErrorKey: "reset_set_error_password_mismatch",
			})
			return
		}
		if err := validatePassword(password); err != nil {
			_ = s.renderStatus(w, r, http.StatusBadRequest, "reset_set.html", ResetSetView{
				PageBase: s.pageBase(r, "reset_set_body", "", ""),
				Token:    "confirm?userId=" + url.QueryEscape(userID) + "&secret=" + url.QueryEscape(secret),
				ErrorKey: passwordPolicyErrorKey(err),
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
		return nil, adminErrorLogoUploadSingle
	}
	part := files[0]
	if part.Size <= 0 {
		return nil, adminErrorLogoEmpty
	}
	file, err := part.Open()
	if err != nil {
		return nil, adminErrorLogoInvalid
	}
	defer file.Close()

	contentType := strings.TrimSpace(part.Header.Get("Content-Type"))
	header := make([]byte, 512)
	count, readErr := io.ReadFull(file, header)
	switch {
	case readErr == nil:
	case errors.Is(readErr, io.EOF), errors.Is(readErr, io.ErrUnexpectedEOF):
	default:
		return nil, adminErrorLogoInvalid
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
		return nil, adminErrorLogoType
	}
	data, err := io.ReadAll(io.MultiReader(bytes.NewReader(header[:count]), file))
	if err != nil {
		return nil, adminErrorLogoInvalid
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
			return "", paErrorLogoTooLarge
		default:
			return "", adminErrorLogoUploadFailed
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

func redirectPlatformAdminWithMessage(w http.ResponseWriter, r *http.Request, query string, page int, catalogCode string, msgArgs ...any) {
	target := platformAdminPath(query, page)
	trimmed := strings.TrimSpace(catalogCode)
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
	for i := 0; i+1 < len(msgArgs); i += 2 {
		key := strings.TrimSpace(fmt.Sprint(msgArgs[i]))
		if key == "" {
			continue
		}
		values.Set("flash_"+key, strings.TrimSpace(fmt.Sprint(msgArgs[i+1])))
	}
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
			row.OrgAdminStatus, row.OrgAdminStatusClassName = platformOrgAdminStatusKey(row.OrgAdminEmails, row.PendingOrgAdminEmails)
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
			return paConfirmationOrgAdminAccessAssigned, nil
		}
		if _, err := s.identity.UpdateOrganizationMembershipAsAdmin(ctx, org.Slug, membership.ID, nil, true); err != nil {
			return "", err
		}
		return paConfirmationOrgAdminAccessUpdated, nil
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
	return paConfirmationInviteSent, nil
}

func (s *Server) platformAdminView(r *http.Request, user *AccountUser, confirmation string, errs PlatformAdminErrors) PlatformAdminView {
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
	confirmationKey := strings.TrimSpace(confirmation)
	confirmationOut := confirmationKey
	if confirmationKey != "" && s.flashCodeFromURL(r, flashDetailQueryKey) != "" {
		confirmationOut = s.flashMessage(r, confirmationKey)
	}
	view := PlatformAdminView{
		PageBase:    s.pageBaseForUser(r, user, "platform_admin_body", "", ""),
		ActivePanel: "organizations",
		Breadcrumbs: buildPlatformAdminBreadcrumbs("organizations"),
		SearchQuery: errs.SearchQuery,
		CurrentPage: currentPage,
		TotalPages:  totalPages,
		Pagination: PaginationView{
			AriaLabelKey:    "platform_admin_pagination_aria",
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
		Confirmation:               confirmationOut,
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
	view := s.platformAdminView(r, user, confirmation, errs)
	if wantsAdminConsolePartial(r) {
		if err := s.render(w, r, "admin_console", view.Console); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}
	if err := s.render(w, r, "platform_admin.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) renderPlatformAdminResults(w http.ResponseWriter, r *http.Request, user *AccountUser, confirmation string, errs PlatformAdminErrors) {
	view := s.platformAdminView(r, user, confirmation, errs)
	if err := s.render(w, r, "platform_admin_results", view); err != nil {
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
		confirmation := s.flashCodeFromURL(r, "confirmation")
		if isHTMXRequest(r) && htmxTargetID(r) == "platform-admin-results" {
			s.renderPlatformAdminResults(w, r, admin, confirmation, PlatformAdminErrors{SearchQuery: searchQuery, Page: page})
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
					s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: paErrorLogoTooLarge})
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
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Invite: paErrorEmailRequired, DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email, SearchQuery: searchQuery, Page: page})
				return
			}
			if orgSlug == "" {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Invite: paErrorOrganizationRequired, DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email, SearchQuery: searchQuery, Page: page})
				return
			}
			redirectURL := inviteRedirectURL(r)
			org, err := s.identity.GetOrganizationBySlug(r.Context(), orgSlug)
			if err != nil || org == nil {
				if err != nil {
					logRequestError(r, err, "failed to load organization %s for platform admin invite", orgSlug)
				}
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Invite: paErrorOrganizationNotFound, DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email, SearchQuery: searchQuery, Page: page})
				return
			}
			platformSession, err := s.ensurePlatformAdminOwnsOrganization(r.Context(), org.Slug, redirectURL)
			if err != nil {
				s.logAndRenderPlatformAdminError(w, r, admin, "", PlatformAdminErrors{Invite: paErrorInviteFailed, DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email, SearchQuery: searchQuery, Page: page}, err, "failed to ensure platform admin owns organization %s for invite %s", org.Slug, email)
				return
			}
			defer func() {
				_ = s.identity.DeleteSession(r.Context(), platformSession.Secret)
			}()
			message, err := s.inviteOrganizationAdminWithSession(r.Context(), platformSession.Secret, *org, email, redirectURL)
			if errors.Is(err, errPlatformAdminInviteCrossOrg) {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Invite: paErrorEmailCrossOrg, DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email, SearchQuery: searchQuery, Page: page})
				return
			}
			if err != nil {
				s.logAndRenderPlatformAdminError(w, r, admin, "", PlatformAdminErrors{Invite: paErrorInviteFailed, DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email, SearchQuery: searchQuery, Page: page}, err, "failed to create org admin invite for %s in %s", email, org.Slug)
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
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: paErrorOrgCreationNotFound, SearchQuery: searchQuery, Page: page})
				return
			}
			_, _, err = s.affiliationService().ApproveOrganizationCreationRequest(r.Context(), requestID, identityUserForAffiliation(admin))
			if err != nil {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: affiliationOrganizationCreationErrorKey(err), SearchQuery: searchQuery, Page: page})
				return
			}
			if next := orgAdminPostRedirect(r, ""); next != "" {
				http.Redirect(w, r, next, http.StatusSeeOther)
				return
			}
			redirectPlatformAdminWithMessage(w, r, searchQuery, page, "pa_confirmation_org_creation_approved")
			return
		case "reject_org_creation":
			requestIDHex := strings.TrimSpace(r.FormValue("request_id"))
			requestID, err := primitive.ObjectIDFromHex(requestIDHex)
			if err != nil {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: paErrorOrgCreationNotFound, SearchQuery: searchQuery, Page: page})
				return
			}
			reason := strings.TrimSpace(r.FormValue("reason"))
			_, err = s.affiliationService().RejectOrganizationCreationRequest(r.Context(), requestID, identityUserForAffiliation(admin), reason)
			if err != nil {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: affiliationOrganizationCreationErrorKey(err), SearchQuery: searchQuery, Page: page})
				return
			}
			if next := orgAdminPostRedirect(r, ""); next != "" {
				http.Redirect(w, r, next, http.StatusSeeOther)
				return
			}
			redirectPlatformAdminWithMessage(w, r, searchQuery, page, "pa_confirmation_org_creation_rejected")
			return
		case "create_org":
			name := strings.TrimSpace(r.FormValue("name"))
			inviteEmail := strings.ToLower(strings.TrimSpace(r.FormValue("invite_email")))
			if name == "" {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: paErrorOrgNameRequired, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail, SearchQuery: searchQuery, Page: page})
				return
			}
			orgSlug := canonifySlug(name)
			if existing, err := s.identity.GetOrganizationBySlug(r.Context(), orgSlug); err == nil && existing != nil {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: paErrorOrgSlugExists, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail, SearchQuery: searchQuery, Page: page})
				return
			}
			logoUpload, logoErrMsg := s.readOrganizationLogoUpload(r)
			if logoErrMsg != "" {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: logoErrMsg, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail, SearchQuery: searchQuery, Page: page})
				return
			}
			platformSession, err := s.platformAdminIdentitySession(r.Context())
			if err != nil {
				s.logAndRenderPlatformAdminError(w, r, admin, "", PlatformAdminErrors{Organization: paErrorOrgCreateFailed, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail, SearchQuery: searchQuery, Page: page}, err, "failed to create platform admin session for organization creation")
				return
			}
			defer func() {
				_ = s.identity.DeleteSession(r.Context(), platformSession.Secret)
			}()
			createdOrg, err := s.identity.CreateOrganization(r.Context(), platformSession.Secret, name)
			if err != nil {
				if isDuplicateSlugError(err) {
					s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: paErrorOrgSlugExists, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail, SearchQuery: searchQuery, Page: page})
					return
				}
				s.logAndRenderPlatformAdminError(w, r, admin, "", PlatformAdminErrors{Organization: paErrorOrgCreateFailed, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail, SearchQuery: searchQuery, Page: page}, err, "failed to create organization %s", name)
				return
			}
			if logoUpload != nil {
				logoFile, err := s.identity.UploadOrganizationLogo(r.Context(), createdOrg.Slug, IdentityFile{
					Filename:    logoUpload.Filename,
					ContentType: logoUpload.ContentType,
					Data:        logoUpload.Data,
				})
				if err != nil {
					s.logAndRenderPlatformAdminError(w, r, admin, "", PlatformAdminErrors{Organization: paErrorLogoUploadFailed, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail, SearchQuery: searchQuery, Page: page}, err, "failed to upload logo for organization %s", createdOrg.Slug)
					return
				}
				if _, err := s.identity.UpdateOrganizationAsAdmin(r.Context(), createdOrg.Slug, createdOrg.Name, logoFile.ID, createdOrg.Roles); err != nil {
					s.logAndRenderPlatformAdminError(w, r, admin, "", PlatformAdminErrors{Organization: paErrorOrgUpdateFailed, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail, SearchQuery: searchQuery, Page: page}, err, "failed to attach logo to organization %s", createdOrg.Slug)
					return
				}
			}
			if inviteEmail != "" {
				message, err := s.inviteOrganizationAdminWithSession(r.Context(), platformSession.Secret, createdOrg, inviteEmail, inviteRedirectURL(r))
				if errors.Is(err, errPlatformAdminInviteCrossOrg) {
					s.renderPlatformAdmin(w, r, admin, paConfirmationOrganizationCreated, PlatformAdminErrors{Invite: paErrorEmailCrossOrg, DialogAction: "invite", OrgSlug: createdOrg.Slug, InviteEmail: inviteEmail, SearchQuery: searchQuery, Page: page})
					return
				}
				if err != nil {
					s.logAndRenderPlatformAdminError(w, r, admin, paConfirmationOrganizationCreated, PlatformAdminErrors{Invite: paErrorInviteFailed, DialogAction: "invite", OrgSlug: createdOrg.Slug, InviteEmail: inviteEmail, SearchQuery: searchQuery, Page: page}, err, "failed to create org admin invite for new organization %s", createdOrg.Slug)
					return
				}
				redirectPlatformAdminWithMessage(w, r, searchQuery, page, paConfirmationOrganizationCreatedNamed, "detail", message)
				return
			}
			redirectPlatformAdminWithMessage(w, r, searchQuery, page, paConfirmationOrganizationCreated)
			return
		case "set_org":
			currentSlug := strings.TrimSpace(r.FormValue("org_slug"))
			name := strings.TrimSpace(r.FormValue("name"))
			if currentSlug == "" {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: paErrorOrganizationNotFound, DialogAction: "edit", SearchQuery: searchQuery, Page: page})
				return
			}
			if name == "" {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: paErrorOrgNameRequired, DialogAction: "edit", OrgSlug: currentSlug, OrgName: name, SearchQuery: searchQuery, Page: page})
				return
			}
			org, err := s.identity.GetOrganizationBySlug(r.Context(), currentSlug)
			if err != nil || org == nil {
				if err != nil {
					logRequestError(r, err, "failed to load organization %s for platform admin update", currentSlug)
				}
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: paErrorOrganizationNotFound, DialogAction: "edit", OrgSlug: currentSlug, OrgName: name, SearchQuery: searchQuery, Page: page})
				return
			}
			targetOrgSlug := canonifySlug(name)
			if targetOrgSlug != strings.TrimSpace(org.Slug) {
				if existing, err := s.identity.GetOrganizationBySlug(r.Context(), targetOrgSlug); err == nil && existing != nil && strings.TrimSpace(existing.ID) != strings.TrimSpace(org.ID) {
					s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: paErrorOrgSlugExists, DialogAction: "edit", OrgSlug: currentSlug, OrgName: name, SearchQuery: searchQuery, Page: page})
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
					s.logAndRenderPlatformAdminError(w, r, admin, "", PlatformAdminErrors{Organization: paErrorLogoUploadFailed, DialogAction: "edit", OrgSlug: currentSlug, OrgName: name, SearchQuery: searchQuery, Page: page}, err, "failed to upload updated logo for organization %s", targetOrgSlug)
					return
				}
				logoFileID = logoFile.ID
			}
			updatedOrg, err := s.identity.UpdateOrganizationAsAdmin(r.Context(), currentSlug, name, logoFileID, append([]IdentityRole(nil), org.Roles...))
			if err != nil {
				if isDuplicateSlugError(err) {
					s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: paErrorOrgSlugExists, DialogAction: "edit", OrgSlug: currentSlug, OrgName: name, SearchQuery: searchQuery, Page: page})
					return
				}
				s.logAndRenderPlatformAdminError(w, r, admin, "", PlatformAdminErrors{Organization: paErrorOrgUpdateFailed, DialogAction: "edit", OrgSlug: currentSlug, OrgName: name, SearchQuery: searchQuery, Page: page}, err, "failed to update organization %s", currentSlug)
				return
			}
			if logoUpload != nil && previousLogoFileID != "" && previousLogoFileID != strings.TrimSpace(updatedOrg.LogoFileID) {
				if err := s.identity.DeleteOrganizationLogo(r.Context(), previousLogoFileID); err != nil && !errors.Is(err, ErrIdentityNotFound) {
					log.Printf("failed to delete previous organization logo %q: %v", previousLogoFileID, err)
				}
			}
			s.renderPlatformAdmin(w, r, admin, paConfirmationOrganizationUpdated, PlatformAdminErrors{SearchQuery: searchQuery, Page: page})
			return
		case "delete_org":
			currentSlug := strings.TrimSpace(r.FormValue("org_slug"))
			if currentSlug == "" {
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: paErrorOrganizationNotFound, DialogAction: "delete", SearchQuery: searchQuery, Page: page})
				return
			}
			org, err := s.identity.GetOrganizationBySlug(r.Context(), currentSlug)
			if err != nil || org == nil {
				if err != nil {
					logRequestError(r, err, "failed to load organization %s for platform admin deletion", currentSlug)
				}
				s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: paErrorOrganizationNotFound, DialogAction: "delete", OrgSlug: currentSlug, SearchQuery: searchQuery, Page: page})
				return
			}
			previousLogoFileID := strings.TrimSpace(org.LogoFileID)
			if err := s.affiliationService().DeleteOrganization(r.Context(), currentSlug); err != nil {
				s.logAndRenderPlatformAdminError(w, r, admin, "", PlatformAdminErrors{Organization: paErrorOrgDeleteFailed, DialogAction: "delete", OrgSlug: currentSlug, OrgName: org.Name, SearchQuery: searchQuery, Page: page}, err, "failed to delete organization %s", currentSlug)
				return
			}
			if previousLogoFileID != "" {
				if err := s.identity.DeleteOrganizationLogo(r.Context(), previousLogoFileID); err != nil && !errors.Is(err, ErrIdentityNotFound) {
					log.Printf("failed to delete organization logo %q after deleting org %s: %v", previousLogoFileID, currentSlug, err)
				}
			}
			s.renderPlatformAdmin(w, r, admin, paConfirmationOrganizationDeleted, PlatformAdminErrors{SearchQuery: searchQuery, Page: page})
			return
		default:
			s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: paErrorUnsupportedAction, SearchQuery: searchQuery, Page: page})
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
		PageBase:            s.pageBaseForUser(r, user, "org_admin_body", "", ""),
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
		if err := s.render(w, r, "admin_console", orgAdminConsole(view)); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}
	if err := s.render(w, r, "org_admin.html", view); err != nil {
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
			s.logAndRenderOrgAdminError(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleLoadUsersFailed}, listUsersErr, "failed to list organization users for role action in %s", user.OrgSlug)
			return
		}
		memberships, membershipsErr := s.identity.ListOrganizationMemberships(r.Context(), user.OrgSlug)
		if membershipsErr != nil {
			s.logAndRenderOrgAdminError(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleLoadUsersFailed}, membershipsErr, "failed to list organization memberships for role action in %s", user.OrgSlug)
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
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleNameRequired, RoleAction: "create", RolePalette: palette})
				return
			}
			roleSlug := canonifyIdentityRoleSlug(name)
			if roleSlug == "" {
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleNameInvalid, RoleAction: "create", RoleName: name, RolePalette: palette})
				return
			}
			if palette == "" {
				palette = defaultRolePaletteFromInput(name)
			}
			for _, existingRole := range ensureOrgAdminRoleOption(rolesFromIdentityOrg(*org)) {
				if strings.EqualFold(canonifyIdentityRoleSlug(existingRole.Slug), roleSlug) {
					s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleSlugExists, RoleAction: "create", RoleName: name, RolePalette: palette})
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
					s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleSlugExists, RoleAction: "create", RoleName: name, RolePalette: palette})
					return
				}
				s.logAndRenderOrgAdminError(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleCreateFailed, RoleAction: "create", RoleName: name, RolePalette: palette}, err, "failed to update organization %s with new role %s", user.OrgSlug, roleSlug)
				return
			}
		case "set_role":
			currentSlug := strings.TrimSpace(r.FormValue("role_slug"))
			name := strings.TrimSpace(r.FormValue("name"))
			palette := strings.TrimSpace(r.FormValue("palette"))
			if currentSlug == "" {
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleNotFound, RoleAction: "edit"})
				return
			}
			if name == "" {
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleNameRequired, RoleAction: "edit", RoleSlug: currentSlug, RolePalette: palette})
				return
			}
			targetRow := findRoleRow(currentSlug)
			if targetRow == nil {
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleNotFound, RoleAction: "edit", RoleSlug: currentSlug, RoleName: name, RolePalette: palette})
				return
			}
			if targetRow.InUse {
				decision := CanEditCatalogRole(true)
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: decision.Reason, RoleAction: "edit", RoleSlug: currentSlug, RoleName: targetRow.Name, RolePalette: targetRow.Palette})
				return
			}
			roleSlug := canonifyIdentityRoleSlug(name)
			if roleSlug == "" {
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleNameInvalid, RoleAction: "edit", RoleSlug: currentSlug, RoleName: name, RolePalette: palette})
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
						s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleSlugExists, RoleAction: "edit", RoleSlug: currentSlug, RoleName: name, RolePalette: palette})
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
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleNotFound, RoleAction: "edit", RoleSlug: currentSlug, RoleName: name, RolePalette: palette})
				return
			}
			if _, err := s.identity.UpdateOrganization(r.Context(), sessionSecret, user.OrgSlug, org.Name, org.LogoFileID, updatedRoles); err != nil {
				if isDuplicateSlugError(err) {
					s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleSlugExists, RoleAction: "edit", RoleSlug: currentSlug, RoleName: name, RolePalette: palette})
					return
				}
				s.logAndRenderOrgAdminError(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleUpdateFailed, RoleAction: "edit", RoleSlug: currentSlug, RoleName: name, RolePalette: palette}, err, "failed to update role %s in organization %s", currentSlug, user.OrgSlug)
				return
			}
		case "delete_role":
			currentSlug := strings.TrimSpace(r.FormValue("role_slug"))
			if currentSlug == "" {
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleNotFound, RoleAction: "delete"})
				return
			}
			targetRow := findRoleRow(currentSlug)
			if targetRow == nil {
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleNotFound, RoleAction: "delete", RoleSlug: currentSlug})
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
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleNotFound, RoleAction: "delete", RoleSlug: currentSlug})
				return
			}
			if _, err := s.identity.UpdateOrganization(r.Context(), sessionSecret, user.OrgSlug, org.Name, org.LogoFileID, updatedRoles); err != nil {
				s.logAndRenderOrgAdminError(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleDeleteFailed, RoleAction: "delete", RoleSlug: currentSlug, RoleName: targetRow.Name}, err, "failed to delete role %s from organization %s", currentSlug, user.OrgSlug)
				return
			}
		default:
			s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleUnsupported})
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
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Organization: oaErrorLogoTooLarge})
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
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: oaErrorEmailRequired})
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
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: oaErrorInviteOrgAdminNotRole})
				return
			}
			if _, ok := allowed[strings.TrimSpace(roleSlug)]; !ok {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: oaErrorRoleNotFound})
				return
			}
		}
		businessRoles := append([]string(nil), selectedRoles...)
		memberships, err := s.identity.ListOrganizationMemberships(r.Context(), admin.OrgSlug)
		if err != nil {
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: oaErrorInviteLoadUsersFailed}, err, "failed to list memberships for organization %s during invite", admin.OrgSlug)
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
					s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: oaErrorInviteUpdateRolesFailed}, err, "failed to update labels for invited member %s in organization %s", membership.UserID, admin.OrgSlug)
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
				s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: oaErrorInviteFailed}, err, "failed to update membership %s in organization %s", membership.ID, admin.OrgSlug)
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
					s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: oaErrorInviteUpdateRolesFailed}, err, "failed to update labels for existing user %s in organization %s", existingUser.ID, admin.OrgSlug)
					return
				}
				http.Redirect(w, r, organizationPath("members"), http.StatusSeeOther)
				return
			}
			if s.affiliationService().IsAffiliated(existingUser) {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: oaErrorEmailCrossOrg})
				return
			}
		case err != nil && !errors.Is(err, ErrIdentityNotFound):
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: oaErrorInviteLoadUserFailed}, err, "failed to look up existing user %s during invite", email)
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
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: oaErrorEmailCrossOrg})
				return
			}
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: oaErrorInviteFailed}, err, "failed to create invite for %s in organization %s", email, admin.OrgSlug)
			return
		}
		http.Redirect(w, r, organizationPath("members"), http.StatusSeeOther)
	case "update_org":
		name := strings.TrimSpace(r.FormValue("name"))
		if name == "" {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Organization: oaErrorOrgNameRequired})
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
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Organization: oaErrorOrgSlugExists})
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
				s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Organization: oaErrorLogoUploadFailed}, err, "failed to upload updated logo for organization %s", targetOrgSlug)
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
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Organization: oaErrorOrgSlugExists})
				return
			}
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Organization: oaErrorOrgUpdateFailed}, err, "failed to update organization %s", admin.OrgSlug)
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
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUserRequired})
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
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUserNotFound}, err, "failed to list organization users for %s", admin.OrgSlug)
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
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUserNotFound})
			return
		}
		if isPlatformAdminIdentityUser(*target) {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUserNotFound})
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
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorInviteOrgAdminNotRole})
				return
			}
			if _, ok := allowed[strings.TrimSpace(roleSlug)]; !ok {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorRoleNotFound})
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
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUsersUpdateRolesFailed}, err, "failed to update labels for user %s in organization %s", target.ID, admin.OrgSlug)
			return
		}
		http.Redirect(w, r, organizationPath("members"), http.StatusSeeOther)
	case "delete_user":
		userID := strings.TrimSpace(r.FormValue("userId"))
		if userID == "" {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUserRequired})
			return
		}
		memberships, err := s.identity.ListOrganizationMemberships(r.Context(), admin.OrgSlug)
		if err != nil {
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUserNotFound}, err, "failed to list memberships for organization %s during delete", admin.OrgSlug)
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
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUserNotFound})
			return
		}
		if isPlatformAdminMembership(*target) {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUserNotFound})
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
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUsersDeleteFailed}, err, "failed to delete membership %s in organization %s", target.ID, admin.OrgSlug)
			return
		}
		http.Redirect(w, r, organizationPath("members"), http.StatusSeeOther)
	case "delete_invite":
		membershipID := strings.TrimSpace(r.FormValue("membership_id"))
		if membershipID == "" {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorInviteRequired})
			return
		}
		sessionSecret, err := sessionSecretFromRequest(r)
		if err != nil {
			logAndHTTPError(w, r, http.StatusUnauthorized, "unauthorized", err, "failed to read session secret for invite delete in %s", admin.OrgSlug)
			return
		}
		if err := s.affiliationService().CancelPendingInvite(r.Context(), sessionSecret, admin.OrgSlug, membershipID); err != nil {
			if errors.Is(err, ErrAffiliationNotFound) {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorInviteNotFound})
				return
			}
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUsersDeleteInviteFailed}, err, "failed to delete invite membership %s in organization %s", membershipID, admin.OrgSlug)
			return
		}
		http.Redirect(w, r, organizationPath("members"), http.StatusSeeOther)
	case "approve_join":
		requestIDHex := strings.TrimSpace(r.FormValue("request_id"))
		requestID, err := primitive.ObjectIDFromHex(requestIDHex)
		if err != nil {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorJoinRequestNotFound})
			return
		}
		if _, err := s.affiliationService().ApproveJoinRequest(r.Context(), requestID, identityUserForAffiliation(admin)); err != nil {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: affiliationJoinDecideErrorKey(err)})
			return
		}
		http.Redirect(w, r, orgAdminPostRedirect(r, organizationPath("members")), http.StatusSeeOther)
	case "reject_join":
		requestIDHex := strings.TrimSpace(r.FormValue("request_id"))
		requestID, err := primitive.ObjectIDFromHex(requestIDHex)
		if err != nil {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorJoinRequestNotFound})
			return
		}
		reason := strings.TrimSpace(r.FormValue("reason"))
		if _, err := s.affiliationService().RejectJoinRequest(r.Context(), requestID, identityUserForAffiliation(admin), reason); err != nil {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: affiliationJoinDecideErrorKey(err)})
			return
		}
		http.Redirect(w, r, orgAdminPostRedirect(r, organizationPath("members")), http.StatusSeeOther)
	default:
		s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUsersUnsupported})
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

// handleStreamRoutes serves /my/streams/{key} and what is below it. The caller has
// cut "/my" off the path.
func (s *Server) handleStreamRoutes(w http.ResponseWriter, r *http.Request) {
	user, _, ok := s.requireVerifiedPage(w, r)
	if !ok {
		return
	}
	workflowKey, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/streams/"), "/")
	cfg, err := s.resolveWorkflowForUser(r.Context(), workflowKey, user)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if rest == "" {
		s.handleWorkflowHome(w, r, user, workflowKey, cfg)
		return
	}
	instanceID, isInstance := strings.CutPrefix(rest, "instance/")
	switch {
	case !isInstance || instanceID == "" || strings.Contains(instanceID, "/"):
		http.NotFound(w, r)
	case instanceID == "start":
		s.handleStartProcess(w, r, user, cfg)
	default:
		s.handleProcessPage(w, r, user, cfg, instanceID)
	}
}

type orgWorkflowHomeOptions struct {
	Scope           org.Scope
	PathBase        string // WorkflowPath / filter hx-get base (no trailing slash)
	Present         orgStreamPageMode
	Breadcrumbs     BreadcrumbsView
	OrgEventsStream string
	AllowStart      bool
	// OrgConfig, when non-nil, is used as Active Config (no second load).
	OrgConfig *org.OrgConfig
}

func (s *Server) buildOrgWorkflowHomeView(ctx context.Context, r *http.Request, user *AccountUser, workflowKey string, cfg RuntimeConfig) HomeView {
	path := streamPath(workflowKey)
	streamKey := strings.TrimSpace(cfg.OrgStreamKey)
	return s.buildOrgWorkflowHomeViewWith(ctx, r, user, workflowKey, cfg, orgWorkflowHomeOptions{
		Scope:           org.Scope{Org: strings.TrimSpace(user.OrgSlug), Stream: streamKey},
		PathBase:        path,
		Present:         appOrgStreamPageMode(streamKey, path),
		Breadcrumbs:     buildStreamBreadcrumbs(workflowKey, cfg.Workflow.Name),
		OrgEventsStream: streamKey,
		AllowStart:      true,
	})
}

func (s *Server) buildOrgWorkflowHomeViewWith(ctx context.Context, r *http.Request, user *AccountUser, workflowKey string, cfg RuntimeConfig, opts orgWorkflowHomeOptions) HomeView {
	scope := opts.Scope
	var orgCfg org.OrgConfig
	if opts.OrgConfig != nil {
		orgCfg = *opts.OrgConfig
	} else {
		loaded, err := s.loadOrgActiveConfig(ctx, scope)
		if err != nil {
			logRequestError(r, err, "failed to load Org Config for stream %s", workflowKey)
		} else {
			orgCfg = loaded
		}
	}
	path := strings.TrimSuffix(strings.TrimSpace(opts.PathBase), "/")
	paths := opts.Present.Paths
	page, pageErr := s.presentOrgStreamPage(ctx, orgCfg, scope, user.RoleSlugs, opts.Present, r.URL.Query(), localeFromRequest(r))
	if pageErr != nil {
		logRequestError(r, pageErr, "failed to present Org stream page for stream %s", workflowKey)
	}

	base := s.pageBaseForUser(r, user, "home_body", workflowKey, cfg.Workflow.Name)
	base.WorkflowPath = path
	view := HomeView{
		PageBase:            base,
		Breadcrumbs:         opts.Breadcrumbs,
		WorkflowDescription: normalizeOptionalText(cfg.Workflow.Description),
		OrgEventsURL:        orgEventsURL(opts.OrgEventsStream, scope.Org),
		Org:                 page,
	}
	if paths.PreviewHref != nil {
		view.PreviewIframeSrc = paths.PreviewHref(cfg.OrgStreamKey, scope.Org)
	}
	if opts.AllowStart && orgStreamIsStartable(user, orgCfg) {
		view.Start = &StartStreamInstanceView{StartAction: path + "/instance/start"}
	}
	return view
}

func (s *Server) renderStreamDashboard(w http.ResponseWriter, r *http.Request, view HomeView) {
	if err := s.render(w, r, "stream.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) renderStreamDashboardResults(w http.ResponseWriter, r *http.Request, view HomeView) {
	if err := s.render(w, r, "stream_dashboard_results", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handleWorkflowHome(w http.ResponseWriter, r *http.Request, user *AccountUser, workflowKey string, cfg RuntimeConfig) {
	view := s.buildOrgWorkflowHomeView(r.Context(), r, user, workflowKey, cfg)
	if isHTMXRequest(r) {
		s.renderStreamDashboardResults(w, r, view)
		return
	}
	s.renderStreamDashboard(w, r, view)
}

func (s *Server) handleStartProcess(w http.ResponseWriter, r *http.Request, user *AccountUser, cfg RuntimeConfig) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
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

func (s *Server) handleProcessPage(w http.ResponseWriter, r *http.Request, user *AccountUser, cfg RuntimeConfig, instanceID string) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	scope := org.Scope{Org: strings.TrimSpace(user.OrgSlug), Stream: cfg.OrgStreamKey}
	orgCfg, err := s.loadOrgActiveConfig(r.Context(), scope)
	if err != nil || s.orgDomains == nil {
		http.Error(w, "process not found", http.StatusNotFound)
		return
	}
	if _, err := org.ReadStreamInstanceDomain(r.Context(), s.orgDomains, orgCfg, scope, instanceID); err != nil {
		http.Error(w, "process not found", http.StatusNotFound)
		return
	}
	// The timeline of an instance has one home, in /app.
	http.Redirect(w, r, org.AppOrgInstancePath(cfg.OrgStreamKey, instanceID), http.StatusFound)
}

// handleDigitalLinkDPP serves a Passport at its GS1 Digital Link, and what it is made
// of at /chain below it.
func (s *Server) handleDigitalLinkDPP(w http.ResponseWriter, r *http.Request) {
	serve := s.serveOrgDPPChain
	gtin, lot, serial, isChain, err := untp.ParseChainPath(r.URL.Path)
	if !isChain {
		serve = s.serveOrgDPP
		gtin, lot, serial, err = untp.ParsePath(r.URL.Path)
	}
	if err != nil {
		http.NotFound(w, r)
		return
	}
	rec, found := s.loadOrgDPPByIdentity(r.Context(), gtin, lot, serial)
	if !found {
		http.NotFound(w, r)
		return
	}
	serve(w, r, rec)
}

func isRequestTooLarge(err error) bool {
	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "request body too large") || strings.Contains(msg, "message too large")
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

func containsRole(roles []string, role string) bool {
	target := strings.TrimSpace(role)
	for _, item := range roles {
		if strings.TrimSpace(item) == target {
			return true
		}
	}
	return false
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

type ProcessAttachmentExport struct {
	SubstepID    string `json:"substep_id"`
	AttachmentID string `json:"attachment_id"`
	Filename     string `json:"filename"`
	ContentType  string `json:"content_type,omitempty"`
	SizeBytes    int64  `json:"size_bytes,omitempty"`
	SHA256       string `json:"sha256,omitempty"`
}

func writeJSON(w http.ResponseWriter, value interface{}) {
	w.Header().Set("Content-Type", "application/json")
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(value)
}

func encodeProgressKey(key string) string {
	return strings.ReplaceAll(key, ".", "_")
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

func prefersJSONResponse(r *http.Request) bool {
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("format")), "json") {
		return true
	}
	accept := strings.ToLower(strings.TrimSpace(r.Header.Get("Accept")))
	return strings.Contains(accept, "application/json")
}

func (s *Server) nowUTC() time.Time {
	if s.now == nil {
		return time.Now().UTC()
	}
	return s.now().UTC()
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
