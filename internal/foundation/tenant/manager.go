package tenant

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/config"
	tenantDomain "github.com/divinecoid/one-backend/internal/modules/tenant/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	evictScanInterval = 5 * time.Minute
	idleEvictAfter    = 30 * time.Minute
)

type pooledConn struct {
	db       *gorm.DB
	lastUsed time.Time
}

// Manager holds one lazily-created *gorm.DB connection pool per tenant
// (company) database, keyed by company ID. Idle pools are evicted
// periodically to bound the number of open connections.
type Manager struct {
	dbCfg *config.DatabaseConfig
	repo  tenantDomain.TenantDatabaseRepository

	mu        sync.Mutex
	pools     map[uuid.UUID]*pooledConn
	restoring map[uuid.UUID]bool
	dbHooks   []func(*gorm.DB)

	stopCh chan struct{}
}

// RegisterDBHook registers a callback invoked once for every tenant *gorm.DB
// connection pool (including any already-open pools).
func (m *Manager) RegisterDBHook(fn func(*gorm.DB)) {
	if fn == nil {
		return
	}
	m.mu.Lock()
	m.dbHooks = append(m.dbHooks, fn)
	existing := make([]*gorm.DB, 0, len(m.pools))
	for _, pc := range m.pools {
		if pc != nil && pc.db != nil {
			existing = append(existing, pc.db)
		}
	}
	m.mu.Unlock()
	for _, db := range existing {
		fn(db)
	}
}

func NewManager(dbCfg *config.DatabaseConfig, repo tenantDomain.TenantDatabaseRepository) *Manager {
	m := &Manager{
		dbCfg:     dbCfg,
		repo:      repo,
		pools:     make(map[uuid.UUID]*pooledConn),
		restoring: make(map[uuid.UUID]bool),
		stopCh:    make(chan struct{}),
	}
	go m.evictLoop()
	return m
}

// SetRestoring toggles maintenance mode for a tenant database while a restore
// operation is actively swapping its schema/data.
func (m *Manager) SetRestoring(companyID uuid.UUID, active bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if active {
		m.restoring[companyID] = true
	} else {
		delete(m.restoring, companyID)
	}
}

// IsRestoring reports whether a tenant database is currently locked for restore.
func (m *Manager) IsRestoring(companyID uuid.UUID) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.restoring[companyID]
}

// Evict closes and removes any active connection pool for companyID.
func (m *Manager) Evict(companyID uuid.UUID) {
	m.mu.Lock()
	pc, ok := m.pools[companyID]
	if ok {
		delete(m.pools, companyID)
	}
	m.mu.Unlock()
	if ok && pc != nil {
		if sqlDB, err := pc.db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}
}

// GetDB returns (lazily creating if needed) the connection pool for the
// given company's tenant database.
func (m *Manager) GetDB(ctx context.Context, companyID uuid.UUID) (*gorm.DB, error) {
	m.mu.Lock()
	if m.restoring[companyID] {
		m.mu.Unlock()
		return nil, apperrors.NewServiceUnavailable("Database perusahaan sedang dalam proses restore. Mohon tunggu beberapa saat.")
	}
	if pc, ok := m.pools[companyID]; ok {
		pc.lastUsed = time.Now()
		m.mu.Unlock()
		return pc.db, nil
	}
	m.mu.Unlock()

	record, err := m.repo.GetByCompanyID(ctx, companyID)
	if err != nil {
		return nil, fmt.Errorf("failed to look up tenant database for company %s: %w", companyID, err)
	}
	if record == nil {
		return nil, fmt.Errorf("no tenant database provisioned for company %s", companyID)
	}

	db, err := gorm.Open(postgres.Open(m.dbCfg.DSNForDatabase(record.DatabaseName)), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to open tenant database connection for company %s: %w", companyID, err)
	}

	// Ensure tenant schema is up-to-date with all registered modules
	if err := MigrateAll(db); err != nil {
		slog.Warn("tenant schema auto-migration encountered error", "companyId", companyID, "database", record.DatabaseName, "error", err)
	}

	m.mu.Lock()
	hooks := make([]func(*gorm.DB), len(m.dbHooks))
	copy(hooks, m.dbHooks)
	m.mu.Unlock()

	for _, hook := range hooks {
		hook(db)
	}

	m.mu.Lock()
	if existing, ok := m.pools[companyID]; ok {
		// another goroutine won the race - close the connection we just opened
		m.mu.Unlock()
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		existing.lastUsed = time.Now()
		return existing.db, nil
	}
	m.pools[companyID] = &pooledConn{db: db, lastUsed: time.Now()}
	m.mu.Unlock()

	return db, nil
}

func (m *Manager) evictLoop() {
	ticker := time.NewTicker(evictScanInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			m.evictIdle()
		case <-m.stopCh:
			return
		}
	}
}

func (m *Manager) evictIdle() {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	for companyID, pc := range m.pools {
		if now.Sub(pc.lastUsed) > idleEvictAfter {
			if sqlDB, err := pc.db.DB(); err == nil {
				_ = sqlDB.Close()
			}
			delete(m.pools, companyID)
			slog.Info("evicted idle tenant database pool", "companyId", companyID)
		}
	}
}

// Close closes all pooled tenant connections and stops the eviction loop.
// Intended to be wired into graceful shutdown.
func (m *Manager) Close() {
	close(m.stopCh)
	m.mu.Lock()
	defer m.mu.Unlock()
	for companyID, pc := range m.pools {
		if sqlDB, err := pc.db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		delete(m.pools, companyID)
	}
}
