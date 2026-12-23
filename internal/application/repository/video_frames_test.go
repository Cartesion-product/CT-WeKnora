package repository

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func videoFrameTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := "file:" + uuid.New().String() + "?mode=memory&cache=shared&_busy_timeout=5000"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&types.VideoAsset{}, &types.VideoKeyframe{}))
	return db
}

func TestAttachVideoFramesPointsAtTheActiveRunOnly(t *testing.T) {
	db := videoFrameTestDB(t)
	ctx := context.Background()
	require.NoError(t, db.Create(&types.VideoAsset{KnowledgeID: "k1", TenantID: 1, ActiveRunID: "run-new"}).Error)
	// Same segment id in a replaced run (an old hit) and in the active run; the
	// active run has two frames, the earlier one must win.
	for _, f := range []types.VideoKeyframe{
		{ID: "old", TenantID: 1, KnowledgeID: "k1", RunID: "run-old", SegmentID: "seg-1", FrameMS: 0, FilePath: "p/old"},
		{ID: "late", TenantID: 1, KnowledgeID: "k1", RunID: "run-new", SegmentID: "seg-1", FrameMS: 900, FilePath: "p/late"},
		{ID: "first", TenantID: 1, KnowledgeID: "k1", RunID: "run-new", SegmentID: "seg-1", FrameMS: 100, FilePath: "p/first"},
	} {
		require.NoError(t, db.Create(&f).Error)
	}

	hit := &types.MediaReference{Type: "video", SegmentID: "seg-1"}
	noFrame := &types.MediaReference{Type: "video", SegmentID: "seg-without-frame"}
	require.NoError(t, AttachVideoFrames(ctx, db, []*types.MediaReference{hit, noFrame, nil}))

	require.Equal(t, "first", hit.FrameID)
	require.Equal(t, "/api/v1/knowledge/k1/video/frame/first", hit.FramePath)
	require.Empty(t, noFrame.FrameID, "a segment with no frame must not invent one")
	require.Empty(t, noFrame.FramePath)
}

func TestAttachVideoFramesToleratesNothingToDo(t *testing.T) {
	require.NoError(t, AttachVideoFrames(context.Background(), nil, []*types.MediaReference{{SegmentID: "s"}}))
	db := videoFrameTestDB(t)
	require.NoError(t, AttachVideoFrames(context.Background(), db, nil))
	require.NoError(t, AttachVideoFrames(context.Background(), db, []*types.MediaReference{{Type: "video"}}))
}
