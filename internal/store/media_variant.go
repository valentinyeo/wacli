package store

import (
	"fmt"
	"strings"
)

// UpgradeMediaParams describes a better upload of media a message already has.
type UpgradeMediaParams struct {
	MediaType     string
	MediaCaption  string
	Filename      string
	MimeType      string
	DirectPath    string
	MediaKey      []byte
	FileSHA256    []byte
	FileEncSHA256 []byte
	FileLength    uint64
}

// UpgradeMessageMedia points an existing message at a better upload of the same
// kind of media, and reports whether a row matched. It never creates a message,
// changes its kind of media, or replaces a file with a smaller one. A changed
// direct path clears the recorded download so the new file can be fetched.
func (d *DB) UpgradeMessageMedia(chatJID, parentMsgID string, p UpgradeMediaParams) (bool, error) {
	chatJID = strings.TrimSpace(chatJID)
	parentMsgID = strings.TrimSpace(parentMsgID)
	if chatJID == "" || parentMsgID == "" || strings.TrimSpace(p.DirectPath) == "" || len(p.MediaKey) == 0 {
		return false, nil
	}
	// The key, hashes and length describe one file: replace them together.
	res, err := d.sql.Exec(`
		UPDATE messages SET
			mime_type = COALESCE(NULLIF(?1, ''), mime_type),
			filename = COALESCE(NULLIF(?2, ''), filename),
			media_caption = COALESCE(NULLIF(media_caption, ''), NULLIF(?3, '')),
			direct_path = ?4,
			media_key = ?5,
			file_sha256 = ?6,
			file_enc_sha256 = ?7,
			file_length = ?8,
			local_path = CASE WHEN direct_path IS ?4 THEN local_path ELSE NULL END,
			downloaded_at = CASE WHEN direct_path IS ?4 THEN downloaded_at ELSE NULL END,
			media_unavailable_at = CASE WHEN direct_path IS ?4 THEN media_unavailable_at ELSE NULL END
		WHERE chat_jid = ?9 AND msg_id = ?10 AND media_type = ?11
			AND revoked = 0 AND deleted_for_me = 0 AND deleted_at IS NULL AND payload_purged_at IS NULL
			AND (?8 = 0 OR ?8 >= COALESCE(file_length, 0))`,
		p.MimeType, p.Filename, p.MediaCaption, p.DirectPath, p.MediaKey, p.FileSHA256, p.FileEncSHA256,
		int64(p.FileLength), chatJID, parentMsgID, p.MediaType)
	if err != nil {
		return false, fmt.Errorf("upgrade message media: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("upgrade message media: %w", err)
	}
	return n > 0, nil
}
