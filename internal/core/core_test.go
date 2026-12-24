/*
Copyright © 2026 Kirill Zenuk <wishpersofthedev@gmail.com>
*/

package core

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cyril-zenuk/go-fox/internal/ports"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type contextKey struct{}

type logEntry struct {
	level string
	msg   string
	args  []any
}

type spyLogger struct {
	entries []logEntry
}

func (l *spyLogger) add(level, msg string, args ...any) {
	l.entries = append(l.entries, logEntry{
		level: level,
		msg:   msg,
		args:  append([]any(nil), args...),
	})
}

func (l *spyLogger) Info(msg string, args ...any)  { l.add("info", msg, args...) }
func (l *spyLogger) Error(msg string, args ...any) { l.add("error", msg, args...) }
func (l *spyLogger) Warn(msg string, args ...any)  { l.add("warn", msg, args...) }
func (l *spyLogger) Debug(msg string, args ...any) { l.add("debug", msg, args...) }

func (l *spyLogger) byLevel(level string) []logEntry {
	var entries []logEntry
	for _, entry := range l.entries {
		if entry.level == level {
			entries = append(entries, entry)
		}
	}
	return entries
}

type stubAPI struct {
	pingCalled   bool
	uploadCalled bool
	pingFn       func(context.Context) error
	uploadFn     func(context.Context, io.Reader, string) error
}

func (a *stubAPI) Ping(ctx context.Context) error {
	a.pingCalled = true
	if a.pingFn != nil {
		return a.pingFn(ctx)
	}
	return nil
}

func (a *stubAPI) Upload(ctx context.Context, r io.Reader, name string) error {
	a.uploadCalled = true
	if a.uploadFn != nil {
		return a.uploadFn(ctx, r, name)
	}
	return nil
}

type stubWalker struct {
	called bool
	paths  []string
	err    error
}

func (w *stubWalker) Walk() ([]string, error) {
	w.called = true
	return w.paths, w.err
}

type stubArchiver struct {
	called bool
	paths  []string
	path   string
	err    error
}

func (a *stubArchiver) Start(paths ...string) (string, error) {
	a.called = true
	a.paths = append([]string(nil), paths...)
	return a.path, a.err
}

type testFixture struct {
	svc      *coreService
	api      *stubAPI
	archiver *stubArchiver
	logger   *spyLogger
	walker   *stubWalker
}

func newTestFixture() *testFixture {
	api := &stubAPI{}
	archiver := &stubArchiver{}
	logger := &spyLogger{}
	walker := &stubWalker{paths: []string{"file1.txt", "file2.txt"}}

	return &testFixture{
		svc:      New(api, archiver, logger, walker),
		api:      api,
		archiver: archiver,
		logger:   logger,
		walker:   walker,
	}
}

func (f *testFixture) writeArchive(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "archive.tar.gz")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	f.archiver.path = path

	return path
}

func TestNew(t *testing.T) {
	t.Run("creates a service with all dependencies", func(t *testing.T) {
		f := newTestFixture()

		require.NotNil(t, f.svc)
		assert.Equal(t, f.api, f.svc.api)
		assert.Equal(t, f.archiver, f.svc.archiver)
		assert.Equal(t, f.logger, f.svc.logger)
		assert.Equal(t, f.walker, f.svc.walker)
	})

	tests := []struct {
		name     string
		api      ports.API
		archiver ports.Archiver
		logger   ports.Logger
		walker   ports.Walker
		want     string
	}{
		{
			name:     "nil api",
			archiver: &stubArchiver{},
			logger:   &spyLogger{},
			walker:   &stubWalker{},
			want:     "core: api is nil",
		},
		{
			name:   "nil archiver",
			api:    &stubAPI{},
			logger: &spyLogger{},
			walker: &stubWalker{},
			want:   "core: archiver is nil",
		},
		{
			name:     "nil logger",
			api:      &stubAPI{},
			archiver: &stubArchiver{},
			walker:   &stubWalker{},
			want:     "core: logger is nil",
		},
		{
			name:     "nil walker",
			api:      &stubAPI{},
			archiver: &stubArchiver{},
			logger:   &spyLogger{},
			want:     "core: walker is nil",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.PanicsWithValue(t, tt.want, func() {
				New(tt.api, tt.archiver, tt.logger, tt.walker)
			})
		})
	}
}

func TestRun_Success(t *testing.T) {
	f := newTestFixture()
	const archiveContent = "archive content"
	archivePath := f.writeArchive(t, archiveContent)

	ctx := context.WithValue(context.Background(), contextKey{}, "request-id")

	var (
		pingCtx            context.Context
		uploadCtx          context.Context
		pingCtxErrAtUpload error
		uploadedName       string
		uploadedContent    []byte
		pingDeadline       time.Time
		pingDeadlineSet    bool
	)

	f.api.pingFn = func(c context.Context) error {
		pingCtx = c
		pingDeadline, pingDeadlineSet = c.Deadline()
		return nil
	}
	f.api.uploadFn = func(c context.Context, r io.Reader, name string) error {
		uploadCtx = c
		uploadedName = name
		if pingCtx != nil {
			pingCtxErrAtUpload = pingCtx.Err()
		}

		data, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		uploadedContent = data
		return nil
	}

	require.NoError(t, f.svc.Run(ctx))

	require.NotNil(t, pingCtx)
	assert.Equal(t, "request-id", pingCtx.Value(contextKey{}))
	require.True(t, pingDeadlineSet)
	assert.WithinDuration(t, time.Now().Add(5*time.Second), pingDeadline, 2*time.Second)
	assert.ErrorIs(t, pingCtxErrAtUpload, context.Canceled)

	require.NotNil(t, uploadCtx)
	assert.Equal(t, "request-id", uploadCtx.Value(contextKey{}))
	assert.Equal(t, archivePath, uploadedName)
	assert.Equal(t, archiveContent, string(uploadedContent))

	assert.True(t, f.api.pingCalled)
	assert.True(t, f.walker.called)
	assert.True(t, f.archiver.called)
	assert.True(t, f.api.uploadCalled)
	assert.Equal(t, []string{"file1.txt", "file2.txt"}, f.archiver.paths)

	assert.NotEmpty(t, f.logger.byLevel("info"))
	assert.NotEmpty(t, f.logger.byLevel("debug"))
	assert.Empty(t, f.logger.byLevel("error"))
}

func TestRun_PingError(t *testing.T) {
	f := newTestFixture()
	pingErr := errors.New("connection refused")
	f.api.pingFn = func(context.Context) error { return pingErr }

	err := f.svc.Run(context.Background())

	require.ErrorIs(t, err, pingErr)
	assert.False(t, f.walker.called)
	assert.False(t, f.archiver.called)
	assert.False(t, f.api.uploadCalled)

	entries := f.logger.byLevel("error")
	require.Len(t, entries, 1)
	assert.Equal(t, "core: failed to connect to api", entries[0].msg)
	assert.Equal(t, pingErr, entries[0].args[0])
}

func TestRun_PingContextCanceledWithParent(t *testing.T) {
	f := newTestFixture()
	parent, cancel := context.WithCancel(context.Background())
	cancel()

	var gotCtxErr error
	f.api.pingFn = func(ctx context.Context) error {
		gotCtxErr = ctx.Err()
		return ctx.Err()
	}

	err := f.svc.Run(parent)

	require.ErrorIs(t, err, context.Canceled)
	assert.ErrorIs(t, gotCtxErr, context.Canceled)
	assert.False(t, f.walker.called)
	assert.False(t, f.archiver.called)
	assert.False(t, f.api.uploadCalled)
}

func TestRun_WalkError(t *testing.T) {
	f := newTestFixture()
	walkErr := errors.New("permission denied")
	f.walker.err = walkErr

	err := f.svc.Run(context.Background())

	require.ErrorIs(t, err, walkErr)
	assert.True(t, f.api.pingCalled)
	assert.False(t, f.archiver.called)
	assert.False(t, f.api.uploadCalled)

	entries := f.logger.byLevel("error")
	require.Len(t, entries, 1)
	assert.Equal(t, "core: walker failed", entries[0].msg)
	assert.Equal(t, walkErr, entries[0].args[0])
}

func TestRun_EmptyPaths(t *testing.T) {
	f := newTestFixture()
	f.walker.paths = nil

	err := f.svc.Run(context.Background())

	assert.EqualError(t, err, "core: the folder is empty")
	assert.True(t, f.api.pingCalled)
	assert.True(t, f.walker.called)
	assert.False(t, f.archiver.called)
	assert.False(t, f.api.uploadCalled)

	entries := f.logger.byLevel("info")
	var found bool
	for _, entry := range entries {
		if entry.msg == "core: the list is empty" {
			found = true
			break
		}
	}
	assert.True(t, found)
}

func TestRun_ArchiverError(t *testing.T) {
	f := newTestFixture()
	archiveErr := errors.New("failed to create archive")
	f.archiver.err = archiveErr

	err := f.svc.Run(context.Background())

	require.ErrorIs(t, err, archiveErr)
	assert.True(t, f.archiver.called)
	assert.Equal(t, []string{"file1.txt", "file2.txt"}, f.archiver.paths)
	assert.False(t, f.api.uploadCalled)

	entries := f.logger.byLevel("error")
	require.Len(t, entries, 1)
	assert.Equal(t, "core: archiver failed", entries[0].msg)
	assert.Equal(t, archiveErr, entries[0].args[0])
}

func TestRun_ArchiveFileDoesNotExist(t *testing.T) {
	f := newTestFixture()
	f.archiver.path = filepath.Join(t.TempDir(), "missing.tar.gz")

	err := f.svc.Run(context.Background())

	require.Error(t, err)
	assert.True(t, os.IsNotExist(err))
	assert.False(t, f.api.uploadCalled)

	entries := f.logger.byLevel("error")
	require.Len(t, entries, 1)
	assert.Equal(t, "core: archive file does not exist", entries[0].msg)
}

func TestRun_OpenArchiveError(t *testing.T) {
	f := newTestFixture()
	f.archiver.path = "bad\x00archive.tar.gz"

	err := f.svc.Run(context.Background())

	require.Error(t, err)
	assert.False(t, os.IsNotExist(err))
	assert.False(t, f.api.uploadCalled)

	entries := f.logger.byLevel("error")
	require.Len(t, entries, 1)
	assert.Equal(t, "core: failed to open archive file", entries[0].msg)
}

func TestRun_UploadError(t *testing.T) {
	f := newTestFixture()
	f.writeArchive(t, "archive content")
	uploadErr := errors.New("storage unavailable")
	f.api.uploadFn = func(context.Context, io.Reader, string) error { return uploadErr }

	err := f.svc.Run(context.Background())

	require.ErrorIs(t, err, uploadErr)
	assert.True(t, f.api.pingCalled)
	assert.True(t, f.walker.called)
	assert.True(t, f.archiver.called)
	assert.True(t, f.api.uploadCalled)

	entries := f.logger.byLevel("error")
	require.Len(t, entries, 1)
	assert.Equal(t, "core: failed to upload archive", entries[0].msg)
	assert.Equal(t, uploadErr, entries[0].args[0])
}
