package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/publicorigin"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
)

func (s *Server) ensureOrgStores() {
	if s.orgDomains == nil {
		s.orgDomains = s.newOrgDomainStore()
	}
	if s.orgConfigs == nil {
		s.orgConfigs = s.newOrgConfigStore()
	}
	if s.orgLinks == nil {
		s.orgLinks = s.newOrgLinkStore()
	}
	if s.orgDPPs == nil {
		s.orgDPPs = s.newOrgDPPStore()
	}
	if s.orgFiles == nil {
		s.orgFiles = s.newOrgFileStore()
	}
	if s.orgChanges == nil {
		s.orgChanges = org.NewDomainChangeHub()
	}
	if s.streams == nil {
		s.streams = streams.NewCatalog(s.orgConfigs, s.newStreamRecords())
	}
}

func (s *Server) newOrgDomainStore() org.DomainStore {
	if db := s.db; db != nil {
		return org.NewMongoDomainStore(db)
	}
	return org.NewMemoryDomainStore()
}

func (s *Server) newOrgConfigStore() org.ConfigStore {
	if db := s.db; db != nil {
		return org.NewMongoConfigStore(db)
	}
	return org.NewMemoryConfigStore()
}

func (s *Server) newOrgLinkStore() org.LinkStore {
	if db := s.db; db != nil {
		return org.NewMongoLinkStore(db)
	}
	return org.NewMemoryLinkStore()
}

func (s *Server) newOrgDPPStore() org.DPPStore {
	if db := s.db; db != nil {
		store := org.NewMongoDPPStore(db)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := store.EnsureIndexes(ctx); err != nil {
			log.Printf("org: %v", err)
		}
		return store
	}
	return org.NewMemoryDPPStore()
}

func (s *Server) newOrgFileStore() org.FileStore {
	if db := s.db; db != nil {
		store := org.NewMongoFileStore(db)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := store.EnsureIndexes(ctx); err != nil {
			log.Printf("org: %v", err)
		}
		return store
	}
	return org.NewMemoryFileStore()
}

func (s *Server) newStreamRecords() streams.Records {
	if db := s.db; db != nil {
		records := streams.NewMongoRecords(db)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := records.EnsureIndexes(ctx); err != nil {
			log.Printf("streams: %v", err)
		}
		return records
	}
	return streams.NewMemoryRecords()
}

const orgFileCleanupEvery = 6 * time.Hour

// cleanUpOrgFiles runs until ctx ends.
func (s *Server) cleanUpOrgFiles(ctx context.Context) {
	s.ensureOrgStores()
	cleanup := org.FileCleanup{Files: s.orgFiles, Submissions: s.orgDomains, Now: s.now}
	cleanup.Run(ctx, orgFileCleanupEvery)
}

func (s *Server) orgProductAuthorizer() org.Authorizer {
	if s.orgAuthorizer != nil {
		return s.orgAuthorizer
	}
	now := s.now
	if now == nil {
		now = time.Now
	}
	url := strings.TrimSpace(os.Getenv("CERBOS_URL"))
	if url == "" {
		url = "http://localhost:3592"
	}
	return org.NewCerbosAuthorizer(url, http.DefaultClient, now)
}

func (s *Server) orgProductHttpPort() org.HttpPort {
	if s.orgHttpPort != nil {
		return s.orgHttpPort
	}
	return org.HttpPortFromEnv()
}

// orgProductArtifacts is the sidecar client used by the browser artifact proxy.
// Independent of HttpPort overrides so tests can plant FakeHttpPort without losing proxy config.
func (s *Server) orgProductArtifacts() *org.SidecarHttpPort {
	base := strings.TrimSpace(os.Getenv("ORG_HTTP_URL"))
	if base == "" {
		return nil
	}
	return org.NewSidecarHttpPort(base, strings.TrimSpace(os.Getenv("ORG_HTTP_TOKEN")), nil)
}

func (s *Server) orgAPI() http.Handler {
	s.ensureOrgStores()
	return &org.API{
		Locale: page.Language,
		DomainLoader: &org.DomainLoader{
			Domains:      s.orgDomains,
			Configs:      s.orgConfigs,
			LinkStore:    s.orgLinks,
			DPPs:         s.orgDPPs,
			MaxFileBytes: attachmentMaxBytes(),
		},
		TaskCommitter: &org.TaskCommitter{
			Domains:      s.orgDomains,
			Configs:      s.orgConfigs,
			Authorizer:   s.orgProductAuthorizer(),
			HttpPort:     s.orgProductHttpPort(),
			LinkStore:    s.orgLinks,
			DPPs:         s.orgDPPs,
			Changes:      s.orgChanges,
			PublicOrigin: publicorigin.FromEnv(),
			Files:        s.orgFiles,
			MaxFileBytes: attachmentMaxBytes(),
		},
		Files: &org.FileAccess{
			Files:      s.orgFiles,
			Domains:    s.orgDomains,
			Configs:    s.orgConfigs,
			Authorizer: s.orgProductAuthorizer(),
			MaxBytes:   attachmentMaxBytes(),
		},
		DPPs:      s.orgDPPs,
		Gate:      s.orgVerifiedGate,
		Artifacts: s.orgProductArtifacts(),
		Changes:   s.orgChanges,
	}
}

func (s *Server) orgDomainHandler() http.Handler {
	return s.orgAPI()
}

func (s *Server) orgVerifiedGate(w http.ResponseWriter, r *http.Request) (org.OperatorIdentity, bool) {
	caller, ok := s.guards().APICaller(w, r)
	if !ok {
		return org.OperatorIdentity{}, false
	}
	user := caller.User
	userID, displayName := strings.TrimSpace(user.IdentityUserID), strings.TrimSpace(user.Email)
	return org.OperatorIdentity{
		UserID:      firstNonEmpty(userID, displayName),
		DisplayName: firstNonEmpty(displayName, userID),
		Org:         operatorOrgSlug(user.IsPlatformAdmin, user.OrgSlug, r.URL.Query().Get("org")),
		Roles:       append([]string(nil), user.RoleSlugs...),
	}, true
}

// operatorOrgSlug picks the org for Org API / list SSE: PA uses explicit query org;
// affiliates keep session OrgSlug and ignore client org. No cookie (ADR-0017).
func operatorOrgSlug(isPlatformAdmin bool, sessionOrg, queryOrg string) string {
	if isPlatformAdmin {
		return strings.TrimSpace(queryOrg)
	}
	return strings.TrimSpace(sessionOrg)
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

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}
