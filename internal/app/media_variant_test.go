package app

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

var (
	variantChat   = types.JID{User: "15555550123", Server: types.GroupServer}
	variantSender = types.JID{User: "15555550124", Server: types.DefaultUserServer}
	variantOther  = types.JID{User: "15555550125", Server: types.DefaultUserServer}
)

const variantParentID = "parent-photo-1"

func variantEvent(id string, sender types.JID, m *waProto.Message) *events.Message {
	return &events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{Chat: variantChat, Sender: sender, IsGroup: true},
			ID:            id,
			Timestamp:     time.Unix(1700000000, 0),
		},
		Message: m,
	}
}

func parentPhoto() *events.Message {
	return variantEvent(variantParentID, variantSender, &waProto.Message{ImageMessage: &waProto.ImageMessage{
		Mimetype: proto.String("image/jpeg"), DirectPath: proto.String("/synthetic/sd"), MediaKey: []byte{1},
		FileLength: proto.Uint64(78579), Width: proto.Uint32(1200), Height: proto.Uint32(1600),
	}})
}

func associatedChild(id string, sender types.JID, kind waE2E.MessageAssociation_AssociationType, inner *waProto.Message) *events.Message {
	return variantEvent(id, sender, &waProto.Message{
		AssociatedChildMessage: &waE2E.FutureProofMessage{Message: inner},
		MessageContextInfo: &waE2E.MessageContextInfo{MessageAssociation: &waE2E.MessageAssociation{
			AssociationType:  kind.Enum(),
			ParentMessageKey: &waCommon.MessageKey{ID: proto.String(variantParentID)},
		}},
	})
}

func hdPhoto() *waProto.Message {
	return &waProto.Message{ImageMessage: &waProto.ImageMessage{
		Mimetype: proto.String("image/jpeg"), DirectPath: proto.String("/synthetic/hd"), MediaKey: []byte{2},
		FileLength: proto.Uint64(328431), Width: proto.Uint32(3060), Height: proto.Uint32(4080),
	}}
}

// deliver sends events through one sync path and returns the media it enqueued.
func deliver(a *App, history bool, evts ...*events.Message) []string {
	var enqueued []string
	enqueue := func(_, id string) { enqueued = append(enqueued, id) }
	var stored, last atomic.Int64
	opts := SyncOptions{DownloadMedia: true}
	if !history {
		for _, evt := range evts {
			a.handleLiveSyncMessage(context.Background(), opts, evt, &stored, enqueue, nil)
		}
		return enqueued
	}
	conv := &waHistorySync.Conversation{ID: proto.String(variantChat.String())}
	for _, evt := range evts {
		conv.Messages = append(conv.Messages, &waHistorySync.HistorySyncMsg{Message: &waWeb.WebMessageInfo{
			Key: &waCommon.MessageKey{
				ID: proto.String(evt.Info.ID), RemoteJID: proto.String(variantChat.String()),
				Participant: proto.String(evt.Info.Sender.String()),
			},
			MessageTimestamp: proto.Uint64(uint64(evt.Info.Timestamp.Unix())),
			Message:          evt.Message,
		}})
	}
	a.handleHistorySync(context.Background(), opts, &events.HistorySync{Data: &waHistorySync.HistorySync{
		Conversations: []*waHistorySync.Conversation{conv},
	}}, &stored, &last, enqueue)
	return enqueued
}

func newVariantApp(t *testing.T) *App {
	t.Helper()
	a := newTestApp(t)
	a.wa = newFakeWA()
	return a
}

func assertVariantRows(t *testing.T, a *App, wantRows int64, wantPath string) {
	t.Helper()
	if n, err := a.db.CountMessages(); err != nil || n != wantRows {
		t.Fatalf("messages = %d, %v; want %d", n, err, wantRows)
	}
	m, err := a.db.GetMessage(variantChat.String(), variantParentID)
	if err != nil || m.DirectPath != wantPath || m.MediaType != "image" {
		t.Fatalf("parent = %+v, %v; want image at %s", m, err, wantPath)
	}
}

func TestHDVariantUpgradesParentInPlace(t *testing.T) {
	for _, history := range []bool{false, true} {
		a := newVariantApp(t)
		deliver(a, history, parentPhoto())
		if err := a.db.MarkMediaDownloaded(variantChat.String(), variantParentID, "/synthetic/local.jpg", time.Unix(1700000001, 0)); err != nil {
			t.Fatalf("MarkMediaDownloaded: %v", err)
		}
		deliver(a, history,
			variantEvent("reaction-1", variantOther, &waProto.Message{ReactionMessage: &waProto.ReactionMessage{
				Key: &waCommon.MessageKey{ID: proto.String(variantParentID)}, Text: proto.String("+"),
			}}),
			variantEvent("reply-1", variantOther, &waProto.Message{ExtendedTextMessage: &waProto.ExtendedTextMessage{
				Text: proto.String("nice"), ContextInfo: &waProto.ContextInfo{StanzaID: proto.String(variantParentID)},
			}}),
		)
		before, err := a.db.GetChat(variantChat.String())
		if err != nil {
			t.Fatalf("GetChat: %v", err)
		}
		child := associatedChild("child-hd-1", variantSender, waE2E.MessageAssociation_HD_IMAGE_DUAL_UPLOAD, hdPhoto())
		child.Info.Timestamp = child.Info.Timestamp.Add(time.Hour)
		if got := deliver(a, history, child); len(got) != 1 || got[0] != variantParentID {
			t.Errorf("history=%t enqueued %v, want the parent", history, got)
		}
		assertVariantRows(t, a, 3, "/synthetic/hd")
		info, err := a.db.GetMediaDownloadInfo(variantChat.String(), variantParentID)
		if err != nil || info.FileLength != 328431 || string(info.MediaKey) != "\x02" || info.LocalPath != "" {
			t.Fatalf("history=%t media = %+v, %v", history, info, err)
		}
		after, err := a.db.GetChat(variantChat.String())
		if err != nil || after.UnreadCount != before.UnreadCount || !after.LastMessageTS.Equal(before.LastMessageTS) {
			t.Fatalf("history=%t chat before %+v after %+v, %v", history, before, after, err)
		}
		if m, err := a.db.GetMessage(variantChat.String(), "reaction-1"); err != nil || m.ReactionToID != variantParentID {
			t.Fatalf("reaction = %+v, %v", m, err)
		}
		if m, err := a.db.GetMessage(variantChat.String(), "reply-1"); err != nil || m.QuotedMsgID != variantParentID {
			t.Fatalf("reply = %+v, %v", m, err)
		}
	}
}

func TestHDVariantBeforeParent(t *testing.T) {
	child := func() *events.Message {
		return associatedChild("child-hd-1", variantSender, waE2E.MessageAssociation_HD_IMAGE_DUAL_UPLOAD, hdPhoto())
	}
	a := newVariantApp(t)
	if got := deliver(a, false, child()); len(got) != 0 {
		t.Errorf("enqueued %v without a parent", got)
	}
	if n, err := a.db.CountMessages(); err != nil || n != 0 {
		t.Fatalf("messages = %d, %v; want 0", n, err)
	}
	// One history batch may list the newer child first and still upgrades.
	a = newVariantApp(t)
	deliver(a, true, child(), parentPhoto())
	assertVariantRows(t, a, 1, "/synthetic/hd")
}

func TestVariantThatMustNotReplaceParentMedia(t *testing.T) {
	clip := &waProto.Message{VideoMessage: &waProto.VideoMessage{
		DirectPath: proto.String("/synthetic/clip"), MediaKey: []byte{3}, FileLength: proto.Uint64(900000),
	}}
	for name, child := range map[string]*events.Message{
		"another sender": associatedChild("child-hd-1", variantOther, waE2E.MessageAssociation_HD_IMAGE_DUAL_UPLOAD, hdPhoto()),
		"motion clip":    associatedChild("child-clip-1", variantSender, waE2E.MessageAssociation_MOTION_PHOTO, clip),
	} {
		t.Run(name, func(t *testing.T) {
			for _, history := range []bool{false, true} {
				a := newVariantApp(t)
				deliver(a, history, parentPhoto(), child)
				assertVariantRows(t, a, 1, "/synthetic/sd")
			}
		})
	}
}

func TestAlbumChildStaysDistinctMessage(t *testing.T) {
	for _, history := range []bool{false, true} {
		a := newVariantApp(t)
		deliver(a, history, parentPhoto(), associatedChild("child-album-1", variantSender, waE2E.MessageAssociation_MEDIA_ALBUM, hdPhoto()))
		assertVariantRows(t, a, 2, "/synthetic/sd")
		if m, err := a.db.GetMessage(variantChat.String(), "child-album-1"); err != nil || m.DirectPath != "/synthetic/hd" {
			t.Fatalf("album child = %+v, %v", m, err)
		}
	}
}
