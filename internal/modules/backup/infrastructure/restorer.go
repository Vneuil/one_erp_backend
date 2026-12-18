package infrastructure

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/divinecoid/one-backend/internal/foundation/config"
	"github.com/divinecoid/one-backend/internal/modules/backup/domain"
)

type pgRestorer struct {
	psqlPath string
}

func NewPGRestorer(psqlPath string) domain.Restorer {
	p := strings.TrimSpace(psqlPath)
	if p == "" {
		p = "psql"
	}
	return &pgRestorer{psqlPath: p}
}

func (r *pgRestorer) CheckAvailable() (string, error) {
	cmd := exec.Command(r.psqlPath, "--version")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("psql tidak tersedia (%s): %w", r.psqlPath, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// IsGzipFile inspects the first two magic bytes of path to determine whether it
// is a gzip stream without buffering the file in memory.
func IsGzipFile(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	var hdr [2]byte
	n, err := io.ReadFull(f, hdr[:])
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return false, err
	}
	if n < 2 {
		return false, nil
	}
	return hdr[0] == 0x1f && hdr[1] == 0x8b, nil
}

func (r *pgRestorer) RestoreFromFile(
	ctx context.Context,
	dbCfg config.DatabaseConfig,
	dbName string,
	filePath string,
	isGzip bool,
) error {
	if strings.TrimSpace(dbName) == "" {
		return fmt.Errorf("database name is empty")
	}

	f, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("gagal membuka file restore: %w", err)
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return fmt.Errorf("gagal memeriksa ukuran file restore: %w", err)
	}
	if st.Size() == 0 {
		return fmt.Errorf("file backup kosong")
	}

	var sqlReader io.Reader
	var gzReader *gzip.Reader
	if isGzip {
		gzReader, err = gzip.NewReader(f)
		if err != nil {
			return fmt.Errorf("format file .sql.gz tidak valid atau korup: %w", err)
		}
		defer gzReader.Close()
		sqlReader = gzReader
	} else {
		var sample [512]byte
		n, readErr := io.ReadFull(f, sample[:])
		if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
			return fmt.Errorf("gagal membaca header file SQL: %w", readErr)
		}
		head := sample[:n]
		if bytes.IndexByte(head, 0) >= 0 || !utf8.Valid(head) {
			return fmt.Errorf("file bukan teks SQL UTF-8 yang valid")
		}
		sqlReader = io.MultiReader(bytes.NewReader(head), f)
	}

	args := []string{
		"-h", dbCfg.Host,
		"-p", strconv.Itoa(dbCfg.Port),
		"-U", dbCfg.User,
		"-d", dbName,
		"--single-transaction",
		"-v", "ON_ERROR_STOP=1",
		"--set=AUTOCOMMIT=off",
	}

	cmd := exec.CommandContext(ctx, r.psqlPath, args...)
	cmd.Env = pgEnv(dbCfg)

	stderrBuf := newLimitedBuffer(maxStderrBytes)
	stdoutBuf := newLimitedBuffer(maxStderrBytes)
	cmd.Stderr = stderrBuf
	cmd.Stdout = stdoutBuf

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("failed to attach psql stdin: %w", err)
	}

	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return fmt.Errorf("gagal menjalankan psql: %w", err)
	}

	buf := make([]byte, ioCopyBufSize)
	_, copyErr := io.CopyBuffer(stdin, sqlReader, buf)
	closeErr := stdin.Close()
	waitErr := cmd.Wait()

	if copyErr != nil || closeErr != nil || waitErr != nil {
		errMsg := stderrBuf.String()
		if errMsg == "" {
			errMsg = stdoutBuf.String()
		}
		if waitErr != nil {
			return fmt.Errorf("restore psql gagal dan telah di-rollback (%v): %s", waitErr, errMsg)
		}
		if copyErr != nil {
			return fmt.Errorf("gagal mengalirkan SQL ke psql: %w", copyErr)
		}
		return fmt.Errorf("gagal menutup input psql: %w", closeErr)
	}

	return nil
}
