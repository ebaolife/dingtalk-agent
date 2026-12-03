package store

import "testing"

func TestSortUnread(t *testing.T) {
	list := []UnreadConv{
		{CID: "old-group", Type: "group", LastTime: 100},
		{CID: "bot-single", Type: "single", IsBot: true, LastTime: 500},
		{CID: "new-group", Type: "group", LastTime: 400},
		{CID: "person", Type: "single", LastTime: 200},
		{CID: "at-me", Type: "group", MentionsMe: true, LastTime: 50},
	}
	sortUnread(list)
	want := []string{"at-me", "person", "new-group", "old-group", "bot-single"}
	for i, c := range list {
		if c.CID != want[i] {
			t.Fatalf("order[%d] = %s, want %v", i, c.CID, want)
		}
	}
}

func TestUnreadTail(t *testing.T) {
	msgs := []*Message{
		{ID: 1, Text: "a"}, {ID: 2, Text: "mine", IsMine: true}, {ID: 3, Text: "b"},
		{ID: 4, Text: "tip", IsSystem: true}, {ID: 5, Text: "c"},
	}
	got := unreadTail(msgs, 2)
	if len(got) != 2 || got[0].ID != 3 || got[1].ID != 5 {
		t.Errorf("want the last 2 messages from others in order, got %+v", got)
	}
	if got := unreadTail(msgs, 10); len(got) != 3 {
		t.Errorf("cap above available: got %d", len(got))
	}
}
