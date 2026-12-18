package infrastructure

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/config"
	"github.com/divinecoid/one-backend/internal/modules/backup/domain"
)

const (
	ioCopyBufSize  = 32 * 1024
	maxStderrBytes = 16 * 1024
)

// limitedBuffer caps captured process stderr/stdout in memory so verbose
// PostgreSQL errors never exhaust RAM during large dumps or restores.
type limitedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func newLimitedBuffer(limit int) *limitedBuffer {
	return &limitedBuffer{limit: limit}
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if l.limit <= 0 {
		return len(p), nil
	}
	rem := l.limit - l.buf.Len()
	if rem > 0 {
		if len(p) <= rem {
			l.buf.Write(p)
		} else {
			l.buf.Write(p[:rem])
			l.truncated = true
		}
	} else {
		l.truncated = true
	}
	return len(p), nil
}

func (l *limitedBuffer) String() string {
	s := strings.TrimSpace(l.buf.String())
	if l.truncated && s != "" {
		return s + "\n...[truncated]"
	}
	return s
}

func pgEnv(dbCfg config.DatabaseConfig) []string {
	env := os.Environ()
	if dbCfg.Password != "" {
		env = append(env, "PGPASSWORD="+dbCfg.Password)
	}
	if dbCfg.SSLMode != "" {
		env = append(env, "PGSSLMODE="+dbCfg.SSLMode)
	}
	return env
}

type pgDumper struct {
	pgDumpPath string
}

func NewPGDumper(pgDumpPath string) domain.Dumper {
	p := strings.TrimSpace(pgDumpPath)
	if p == "" {
		p = "pg_dump"
	}
	return &pgDumper{pgDumpPath: p}
}

func (d *pgDumper) CheckAvailable() (string, error) {
	cmd := exec.Command(d.pgDumpPath, "--version")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("pg_dump tidak tersedia (%s): %w", d.pgDumpPath, err)
	}
	return strings.TrimSpace(string(out)), nil
}

func (d *pgDumper) DumpGzipToFile(ctx context.Context, dbCfg config.DatabaseConfig, dbName string) (string, int64, string, error) {
	if strings.TrimSpace(dbName) == "" {
		return "", 0, "", fmt.Errorf("database name is empty")
	}

	args := []string{
		"-h", dbCfg.Host,
		"-p", strconv.Itoa(dbCfg.Port),
		"-U", dbCfg.User,
		"-d", dbName,
		"--format=plain",
		"--no-owner",
		"--no-privileges",
		"--clean",
		"--if-exists",
	}

	cmd := exec.CommandContext(ctx, d.pgDumpPath, args...)
	cmd.Env = pgEnv(dbCfg)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", 0, "", fmt.Errorf("failed to attach pg_dump stdout: %w", err)
	}
	stderrBuf := newLimitedBuffer(maxStderrBytes)
	cmd.Stderr = stderrBuf

	tmpFile, err := os.CreateTemp("", "one-erp-backup-*.sql.gz")
	if err != nil {
		return "", 0, "", fmt.Errorf("failed to create temp backup file: %w", err)
	}
	tmpPath := tmpFile.Name()
	cleanupOnErr := func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
	}

	if err := cmd.Start(); err != nil {
		cleanupOnErr()
		return "", 0, "", fmt.Errorf("gagal menjalankan pg_dump: %w", err)
	}

	hasher := sha256.New()
	multi := io.MultiWriter(tmpFile, hasher)
	gz := gzip.NewWriter(multi)
	buf := make([]byte, ioCopyBufSize)

	copyErr := func() error {
		if _, err := io.CopyBuffer(gz, stdout, buf); err != nil {
			return err
		}
		if err := gz.Close(); err != nil {
			return err
		}
		return tmpFile.Sync()
	}()

	waitErr := cmd.Wait()
	if copyErr != nil || waitErr != nil {
		cleanupOnErr()
		errMsg := stderrBuf.String()
		if waitErr != nil {
			return "", 0, "", fmt.Errorf("pg_dump gagal (%v): %s", waitErr, errMsg)
		}
		return "", 0, "", fmt.Errorf("gagal mengompresi hasil dump: %w", copyErr)
	}

	st, err := tmpFile.Stat()
	if err != nil {
		cleanupOnErr()
		return "", 0, "", fmt.Errorf("gagal membaca ukuran file backup: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", 0, "", fmt.Errorf("gagal menutup file backup: %w", err)
	}

	return tmpPath, st.Size(), hex.EncodeToString(hasher.Sum(nil)), nil
}
