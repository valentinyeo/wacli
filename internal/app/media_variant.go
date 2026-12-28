package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/openclaw/wacli/internal/store"
	"github.com/openclaw/wacli/internal/wa"
)

func (a *App) applyMediaVariants(ctx context.Context, opts SyncOptions, variants []wa.ParsedMessage, enqueueMedia func(string, string), limits ...*syncStorageLimits) {
	for _, pm := range variants {
		a.applyMediaVariant(ctx, opts, pm, enqueueMedia, limits...)
	}
}

// applyMediaVariant moves a dual upload's media onto the message it belongs to.
// The variant itself is never a message, so it is dropped when that fails.
func (a *App) applyMediaVariant(ctx context.Context, opts SyncOptions, pm wa.ParsedMessage, enqueueMedia func(string, string), limits ...*syncStorageLimits) {
	chatJID := canonicalJIDString(a.canonicalStoreJID(ctx, pm.Chat))
	upgraded, err := a.upgradeVariantParent(ctx, chatJID, pm)
	if err != nil {
		for _, limit := range limits {
			if limit != nil {
				limit.persistenceFailed.Store(true)
			}
		}
		a.emitWarning(
			"media_variant_store_failed",
			fmt.Sprintf("warning: failed to upgrade media of message %s: %v", pm.VariantParentID, err),
			map[string]any{"message_id": pm.VariantParentID, "error": err.Error()},
		)
		return
	}
	if upgraded && opts.DownloadMedia && enqueueMedia != nil {
		enqueueMedia(chatJID, pm.VariantParentID)
	}
}

func (a *App) upgradeVariantParent(ctx context.Context, chatJID string, pm wa.ParsedMessage) (bool, error) {
	if pm.VariantParentID == "" || pm.Media == nil || pm.Media.DirectPath == "" {
		return false, nil
	}
	parent, err := a.db.GetMessage(chatJID, pm.VariantParentID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// The parent ID is chosen by the sender: only the author may replace media.
	if parent.FromMe != pm.FromMe || (!pm.FromMe &&
		a.canonicalStoreJIDString(ctx, parent.SenderJID) != a.canonicalStoreJIDString(ctx, pm.SenderJID)) {
		return false, nil
	}
	return a.db.UpgradeMessageMedia(chatJID, pm.VariantParentID, store.UpgradeMediaParams{
		MediaType:     pm.Media.Type,
		MediaCaption:  pm.Media.Caption,
		Filename:      pm.Media.Filename,
		MimeType:      pm.Media.MimeType,
		DirectPath:    pm.Media.DirectPath,
		MediaKey:      pm.Media.MediaKey,
		FileSHA256:    pm.Media.FileSHA256,
		FileEncSHA256: pm.Media.FileEncSHA256,
		FileLength:    pm.Media.FileLength,
	})
}
