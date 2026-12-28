package store

import (
	"testing"
	"time"
)

const (
	variantTestChat   = "15555550123@g.us"
	variantTestParent = "parent-photo-1"
)

func newVariantTestDB(t *testing.T) *DB {
	t.Helper()
	db := openTestDB(t)
	stamp := time.Unix(1700000000, 0)
	if err := db.UpsertChat(variantTestChat, "group", "Synthetic", stamp); err != nil {
		t.Fatalf("UpsertChat: %v", err)
	}
	if err := db.UpsertMessage(UpsertMessageParams{
		ChatJID: variantTestChat, MsgID: variantTestParent, SenderJID: "15555550124@s.whatsapp.net",
		Timestamp: stamp, Text: "hello", DisplayText: "hello", MediaType: "image", MediaCaption: "hello",
		MimeType: "image/jpeg", DirectPath: "/synthetic/sd", MediaKey: []byte{1}, FileLength: 78579,
	}); err != nil {
		t.Fatalf("UpsertMessage: %v", err)
	}
	if err := db.MarkMediaDownloaded(variantTestChat, variantTestParent, "/synthetic/local.jpg", stamp); err != nil {
		t.Fatalf("MarkMediaDownloaded: %v", err)
	}
	return db
}

func hdVariant() UpgradeMediaParams {
	return UpgradeMediaParams{
		MediaType: "image", MediaCaption: "other", MimeType: "image/jpeg", DirectPath: "/synthetic/hd",
		MediaKey: []byte{2}, FileSHA256: []byte{3}, FileEncSHA256: []byte{4}, FileLength: 328431,
	}
}

func TestUpgradeMessageMediaReplacesFileOnly(t *testing.T) {
	db := newVariantTestDB(t)
	before, err := db.GetMessage(variantTestChat, variantTestParent)
	if err != nil {
		t.Fatalf("GetMessage: %v", err)
	}
	if ok, err := db.UpgradeMessageMedia(variantTestChat, variantTestParent, hdVariant()); err != nil || !ok {
		t.Fatalf("upgrade = %t, %v", ok, err)
	}
	info, err := db.GetMediaDownloadInfo(variantTestChat, variantTestParent)
	if err != nil {
		t.Fatalf("GetMediaDownloadInfo: %v", err)
	}
	if info.DirectPath != "/synthetic/hd" || info.FileLength != 328431 || info.LocalPath != "" ||
		string(info.MediaKey) != "\x02" || string(info.FileSHA256) != "\x03" || string(info.FileEncSHA256) != "\x04" {
		t.Fatalf("upgraded media = %+v", info)
	}
	after, err := db.GetMessage(variantTestChat, variantTestParent)
	if err != nil {
		t.Fatalf("GetMessage: %v", err)
	}
	if after.Text != before.Text || after.DisplayText != before.DisplayText || after.MediaCaption != before.MediaCaption ||
		after.SenderJID != before.SenderJID || !after.Timestamp.Equal(before.Timestamp) {
		t.Fatalf("message changed: before %+v after %+v", before, after)
	}

	// Replaying the same variant must keep a finished HD download.
	if err := db.MarkMediaDownloaded(variantTestChat, variantTestParent, "/synthetic/hd.jpg", time.Unix(1700000100, 0)); err != nil {
		t.Fatalf("MarkMediaDownloaded: %v", err)
	}
	if ok, err := db.UpgradeMessageMedia(variantTestChat, variantTestParent, hdVariant()); err != nil || !ok {
		t.Fatalf("replay = %t, %v", ok, err)
	}
	if info, err = db.GetMediaDownloadInfo(variantTestChat, variantTestParent); err != nil || info.LocalPath != "/synthetic/hd.jpg" {
		t.Fatalf("replayed media = %+v, %v", info, err)
	}
}

func TestUpgradeMessageMediaLeavesRowAlone(t *testing.T) {
	for name, tc := range map[string]struct {
		msgID   string
		prepare func(*testing.T, *DB)
		change  func(*UpgradeMediaParams)
	}{
		"smaller file":   {change: func(p *UpgradeMediaParams) { p.FileLength = 100 }},
		"no direct path": {change: func(p *UpgradeMediaParams) { p.DirectPath = "" }},
		"no media key":   {change: func(p *UpgradeMediaParams) { p.MediaKey = nil }},
		"other media":    {change: func(p *UpgradeMediaParams) { p.MediaType = "video" }},
		"missing parent": {msgID: "missing-1"},
		"revoked": {prepare: func(t *testing.T, db *DB) {
			if err := db.MarkMessageRevoked(variantTestChat, variantTestParent); err != nil {
				t.Fatalf("MarkMessageRevoked: %v", err)
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			db := newVariantTestDB(t)
			if tc.prepare != nil {
				tc.prepare(t, db)
			}
			p, msgID := hdVariant(), variantTestParent
			if tc.change != nil {
				tc.change(&p)
			}
			if tc.msgID != "" {
				msgID = tc.msgID
			}
			if ok, err := db.UpgradeMessageMedia(variantTestChat, msgID, p); err != nil || ok {
				t.Fatalf("upgrade = %t, %v; want no match", ok, err)
			}
			if n, err := db.CountMessages(); err != nil || n != 1 {
				t.Fatalf("messages = %d, %v; want 1", n, err)
			}
			msg, err := db.GetMessage(variantTestChat, variantTestParent)
			if err != nil || msg.DirectPath != "/synthetic/sd" || msg.MediaType != "image" {
				t.Fatalf("parent = %+v, %v", msg, err)
			}
		})
	}
}
