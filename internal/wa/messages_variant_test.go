package wa

import (
	"testing"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func associatedImage(kind *waE2E.MessageAssociation_AssociationType, onOuter bool) *waProto.Message {
	inner := &waProto.Message{ImageMessage: &waProto.ImageMessage{
		Caption: proto.String("caption"), Mimetype: proto.String("image/jpeg"),
		DirectPath: proto.String("/synthetic/hd"), MediaKey: []byte{1, 2, 3}, FileLength: proto.Uint64(328431),
	}}
	outer := &waProto.Message{AssociatedChildMessage: &waE2E.FutureProofMessage{Message: inner}}
	if kind != nil {
		info := &waE2E.MessageContextInfo{MessageAssociation: &waE2E.MessageAssociation{
			AssociationType:  kind,
			ParentMessageKey: &waCommon.MessageKey{ID: proto.String(" parent-photo-1 ")},
		}}
		if onOuter {
			outer.MessageContextInfo = info
		} else {
			inner.MessageContextInfo = info
		}
	}
	return outer
}

func parseBoth(m *waProto.Message) map[string]ParsedMessage {
	return map[string]ParsedMessage{
		"live":    ParseLiveMessage(liveEvent(m)),
		"history": ParseHistoryMessage("15555550123@g.us", &waProto.WebMessageInfo{Message: m}),
	}
}

func TestMediaVariantsNameTheirParent(t *testing.T) {
	for _, kind := range []waE2E.MessageAssociation_AssociationType{
		waE2E.MessageAssociation_HD_IMAGE_DUAL_UPLOAD,
		waE2E.MessageAssociation_HD_VIDEO_DUAL_UPLOAD,
		waE2E.MessageAssociation_HEVC_VIDEO_DUAL_UPLOAD,
		waE2E.MessageAssociation_MOTION_PHOTO,
	} {
		for _, onOuter := range []bool{true, false} {
			for mode, pm := range parseBoth(associatedImage(kind.Enum(), onOuter)) {
				if !pm.IsMediaVariant || pm.VariantParentID != "parent-photo-1" || pm.Text != "" || pm.UnhandledPayload != "" {
					t.Errorf("%s %s outer=%t: %+v", mode, kind, onOuter, pm)
				}
				if pm.Media == nil || pm.Media.DirectPath != "/synthetic/hd" || pm.Media.FileLength != 328431 || pm.Media.Caption != "caption" {
					t.Errorf("%s %s outer=%t media: %+v", mode, kind, onOuter, pm.Media)
				}
			}
		}
	}
}

func TestMediaVariantWithoutMediaIsNotUnhandled(t *testing.T) {
	m := associatedImage(waE2E.MessageAssociation_HD_IMAGE_DUAL_UPLOAD.Enum(), true)
	m.AssociatedChildMessage.Message = &waProto.Message{StickerSyncRmrMessage: &waProto.StickerSyncRMRMessage{}}
	for mode, pm := range parseBoth(m) {
		if !pm.IsMediaVariant || pm.Media != nil || pm.UnhandledPayload != "" {
			t.Errorf("%s: %+v", mode, pm)
		}
	}
}

func TestOtherAssociatedChildrenStayMessages(t *testing.T) {
	for name, m := range map[string]*waProto.Message{
		"album outer": associatedImage(waE2E.MessageAssociation_MEDIA_ALBUM.Enum(), true),
		"album inner": associatedImage(waE2E.MessageAssociation_MEDIA_ALBUM.Enum(), false),
		"none":        associatedImage(nil, false),
	} {
		for mode, pm := range parseBoth(m) {
			if pm.IsMediaVariant || pm.VariantParentID != "" || pm.Text != "caption" || pm.Media == nil {
				t.Errorf("%s %s: %+v", mode, name, pm)
			}
		}
	}
}
