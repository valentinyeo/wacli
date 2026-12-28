package wa

import (
	"strings"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/proto/waE2E"
)

// mediaVariantAssociation returns the parent message ID when an associated
// child is another upload of its parent's media. WhatsApp attaches the
// association to either the wrapper or the wrapped message. Albums and other
// associations carry distinct messages and are not variants.
func mediaVariantAssociation(outer, inner *waProto.Message) (parentID string, ok bool) {
	for _, m := range []*waProto.Message{outer, inner} {
		assoc := m.GetMessageContextInfo().GetMessageAssociation()
		switch assoc.GetAssociationType() {
		case waE2E.MessageAssociation_HD_IMAGE_DUAL_UPLOAD,
			waE2E.MessageAssociation_HD_VIDEO_DUAL_UPLOAD,
			waE2E.MessageAssociation_HEVC_VIDEO_DUAL_UPLOAD,
			waE2E.MessageAssociation_MOTION_PHOTO:
			return strings.TrimSpace(assoc.GetParentMessageKey().GetID()), true
		}
	}
	return "", false
}

// extractMediaVariant records only the child's media. Its caption belongs to
// the parent message and must not become text here.
func extractMediaVariant(child *waProto.Message, parentID string, pm *ParsedMessage) *waProto.Message {
	leaf := child
	for inner := contentWrapper(leaf); inner != nil; inner = contentWrapper(leaf) {
		leaf = inner
	}
	var extracted ParsedMessage
	extractMedia(leaf, &extracted)
	pm.IsMediaVariant = true
	pm.VariantParentID = parentID
	pm.Media = extracted.Media
	return leaf
}
