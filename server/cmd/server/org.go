package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/publicorigin"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"go.mongodb.org/mongo-driver/mongo"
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

func (s *Server) orgMongoDB() *mongo.Database {
	if s == nil {
		return nil
	}
	ms, ok := s.store.(*MongoStore)
	if !ok || ms == nil {
		return nil
	}
	return ms.db
}

func (s *Server) newOrgDomainStore() org.DomainStore {
	if db := s.orgMongoDB(); db != nil {
		return org.NewMongoDomainStore(db)
	}
	return org.NewMemoryDomainStore()
}

func (s *Server) newOrgConfigStore() org.ConfigStore {
	if db := s.orgMongoDB(); db != nil {
		return org.NewMongoConfigStore(db)
	}
	return org.NewMemoryConfigStore()
}

func (s *Server) newOrgLinkStore() org.LinkStore {
	if db := s.orgMongoDB(); db != nil {
		return org.NewMongoLinkStore(db)
	}
	return org.NewMemoryLinkStore()
}

func (s *Server) newOrgDPPStore() org.DPPStore {
	if db := s.orgMongoDB(); db != nil {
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

const orgFileCleanupEvery = 6 * time.Hour

func (s *Server) newOrgFileStore() org.FileStore {
	if db := s.orgMongoDB(); db != nil {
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

// cleanUpOrgFiles runs until ctx ends.
func (s *Server) cleanUpOrgFiles(ctx context.Context) {
	s.ensureOrgStores()
	cleanup := org.FileCleanup{Files: s.orgFiles, Submissions: s.orgDomains, Now: s.now}
	cleanup.Run(ctx, orgFileCleanupEvery)
}

func (s *Server) newStreamRecords() streams.Records {
	if db := s.orgMongoDB(); db != nil {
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
		Locale: localeFromRequest,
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

func (s *Server) orgDomainHandler() http.Handler {
	return s.orgAPI()
}

func (s *Server) orgVerifiedGate(w http.ResponseWriter, r *http.Request) (org.OperatorIdentity, bool) {
	user, _, ok := s.requireVerifiedPost(w, r)
	if !ok {
		return org.OperatorIdentity{}, false
	}
	orgSlug := ""
	roles := []string(nil)
	userID := ""
	displayName := ""
	if user != nil {
		orgSlug = operatorOrgSlug(user.IsPlatformAdmin, user.OrgSlug, r.URL.Query().Get("org"))
		roles = append([]string(nil), user.RoleSlugs...)
		userID = strings.TrimSpace(user.IdentityUserID)
		displayName = strings.TrimSpace(user.Email)
		if userID == "" {
			userID = displayName
		}
		if displayName == "" {
			displayName = userID
		}
	}
	return org.OperatorIdentity{UserID: userID, DisplayName: displayName, Org: orgSlug, Roles: roles}, true
}
