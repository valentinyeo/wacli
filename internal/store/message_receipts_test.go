package store

import (
	"testing"
	"time"
)

func seedOutgoing(t *testing.T, db *DB, chat, msgID string, at time.Time) {
	t.Helper()
	if err := db.UpsertChat(chat, "dm", "Alice", at); err != nil {
		t.Fatalf("UpsertChat: %v", err)
	}
	if err := db.UpsertMessage(UpsertMessageParams{
		ChatJID: chat, MsgID: msgID, Timestamp: at, FromMe: true, Text: "hello",
	}); err != nil {
		t.Fatalf("UpsertMessage: %v", err)
	}
}

func TestMessageReceiptsOnlyEverMoveForward(t *testing.T) {
	db := openTestDB(t)
	chat := "123@s.whatsapp.net"
	at := time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC)
	seedOutgoing(t, db, chat, "m1", at)

	if err := db.UpsertMessageReceipt(chat, "m1", chat, "delivered", at.Add(time.Minute)); err != nil {
		t.Fatalf("delivered: %v", err)
	}
	counts, err := db.MessageReceipts(chat, "m1")
	if err != nil {
		t.Fatalf("MessageReceipts: %v", err)
	}
	if counts.Delivered != 1 || counts.Read != 0 {
		t.Fatalf("after delivery = %+v, want one delivery and no read", counts)
	}

	if err := db.UpsertMessageReceipt(chat, "m1", chat, "read", at.Add(2*time.Minute)); err != nil {
		t.Fatalf("read: %v", err)
	}
	counts, _ = db.MessageReceipts(chat, "m1")
	if counts.Delivered != 1 || counts.Read != 1 || counts.Played != 0 {
		t.Fatalf("after read = %+v, want the same recipient counted once, as read", counts)
	}

	// A late delivery receipt must not take the message back to gray ticks.
	if err := db.UpsertMessageReceipt(chat, "m1", chat, "delivered", at.Add(3*time.Minute)); err != nil {
		t.Fatalf("late delivery: %v", err)
	}
	counts, _ = db.MessageReceipts(chat, "m1")
	if counts.Read != 1 {
		t.Fatalf("after a late delivery = %+v, want the read kept", counts)
	}

	// Playing goes further than reading, and a late read must not undo it.
	for _, status := range []string{"played", "read"} {
		if err := db.UpsertMessageReceipt(chat, "m1", chat, status, at.Add(4*time.Minute)); err != nil {
			t.Fatalf("%s: %v", status, err)
		}
		counts, err = db.MessageReceipts(chat, "m1")
		if err != nil {
			t.Fatalf("MessageReceipts after %s: %v", status, err)
		}
		if want := (MessageReceiptCounts{Delivered: 1, Read: 1, Played: 1}); counts != want {
			t.Fatalf("after %s = %+v, want %+v", status, counts, want)
		}
	}

	if err := db.UpsertMessageReceipt(chat, "m1", chat, "typing", at); err == nil {
		t.Fatal("an unknown status was accepted")
	}
	if err := db.UpsertMessageReceipt(chat, "m1", "  ", "read", at); err == nil {
		t.Fatal("an empty recipient was accepted")
	}
}

func TestReceiptsForMessagesWeDoNotHaveAreDropped(t *testing.T) {
	db := openTestDB(t)
	chat := "123@s.whatsapp.net"
	at := time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC)
	seedOutgoing(t, db, chat, "m1", at)

	// A message this store never saw, in a chat it never saw: neither is worth
	// a row, and neither is an error.
	if err := db.UpsertMessageReceipt(chat, "unknown-message", chat, "read", at); err != nil {
		t.Fatalf("unknown message: %v", err)
	}
	if err := db.UpsertMessageReceipt("999@s.whatsapp.net", "m1", chat, "read", at); err != nil {
		t.Fatalf("unknown chat: %v", err)
	}
	// A message they sent us has no ticks of ours to report on.
	if err := db.UpsertMessage(UpsertMessageParams{
		ChatJID: chat, MsgID: "theirs", Timestamp: at, Text: "hi",
	}); err != nil {
		t.Fatalf("UpsertMessage: %v", err)
	}
	if err := db.UpsertMessageReceipt(chat, "theirs", chat, "played", at); err != nil {
		t.Fatalf("incoming message: %v", err)
	}
	for _, c := range [][2]string{{chat, "unknown-message"}, {"999@s.whatsapp.net", "m1"}, {chat, "theirs"}} {
		counts, err := db.MessageReceipts(c[0], c[1])
		if err != nil {
			t.Fatalf("MessageReceipts: %v", err)
		}
		if counts != (MessageReceiptCounts{}) {
			t.Fatalf("%v carries %+v, want nothing stored", c, counts)
		}
	}
}

func TestMessageListCarriesReceiptCounts(t *testing.T) {
	db := openTestDB(t)
	group := "999@g.us"
	at := time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC)
	seedOutgoing(t, db, group, "g1", at)

	for _, r := range []struct{ jid, status string }{
		{"111@s.whatsapp.net", "delivered"},
		{"222@s.whatsapp.net", "read"},
		{"333@s.whatsapp.net", "played"},
	} {
		if err := db.UpsertMessageReceipt(group, "g1", r.jid, r.status, at.Add(time.Minute)); err != nil {
			t.Fatalf("receipt %s: %v", r.jid, err)
		}
	}

	msgs, err := db.ListMessages(ListMessagesParams{ChatJID: group, Limit: 5})
	if err != nil {
		t.Fatalf("ListMessages: %v", err)
	}
	if len(msgs) != 1 {
		t.Fatalf("messages = %d, want 1", len(msgs))
	}
	// Three recipients have it, two of them have read it and one of those played
	// it: enough to tell a group where everybody has read from one where somebody
	// has, and a voice note that was opened from one that was heard.
	if msgs[0].DeliveredTo != 3 || msgs[0].ReadBy != 2 || msgs[0].PlayedBy != 1 {
		t.Fatalf("counts = %d delivered, %d read, %d played; want 3, 2 and 1", msgs[0].DeliveredTo, msgs[0].ReadBy, msgs[0].PlayedBy)
	}
	counts, err := db.MessageReceipts(group, "g1")
	if err != nil {
		t.Fatalf("MessageReceipts: %v", err)
	}
	if want := (MessageReceiptCounts{Delivered: 3, Read: 2, Played: 1}); counts != want {
		t.Fatalf("MessageReceipts = %+v, want %+v", counts, want)
	}

	// One message we sent that was only read, and one they sent us.
	dm := "123@s.whatsapp.net"
	seedOutgoing(t, db, dm, "read-only", at)
	if err := db.UpsertMessageReceipt(dm, "read-only", dm, "read", at.Add(time.Minute)); err != nil {
		t.Fatalf("read receipt: %v", err)
	}
	if err := db.UpsertMessage(UpsertMessageParams{ChatJID: dm, MsgID: "theirs", Timestamp: at, Text: "hi"}); err != nil {
		t.Fatalf("UpsertMessage: %v", err)
	}
	if err := db.UpsertMessageReceipt(dm, "theirs", dm, "played", at.Add(time.Minute)); err != nil {
		t.Fatalf("incoming receipt: %v", err)
	}
	other, err := db.ListMessages(ListMessagesParams{ChatJID: dm, Limit: 5})
	if err != nil {
		t.Fatalf("ListMessages other chat: %v", err)
	}
	if len(other) != 2 {
		t.Fatalf("other chat messages = %d, want 2", len(other))
	}
	for _, m := range other {
		want := 0
		if m.MsgID == "read-only" {
			want = 1
		}
		if m.DeliveredTo != want || m.ReadBy != want || m.PlayedBy != 0 {
			t.Fatalf("%s = %d delivered, %d read, %d played; want %d, %d and 0", m.MsgID, m.DeliveredTo, m.ReadBy, m.PlayedBy, want, want)
		}
	}
}
