package otherchats

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// assistantRecord is the assistant's chat as a record from before it was
// named, titled by its first message.
var assistantRecord = model.ChatRecord{ID: "helper", Agent: "claude", Title: "What is on today", Folder: testcheck.Abs("/data/assistant/home"),
	Assistant: true, HasMessages: true, Updated: time.Date(2026, 3, 4, 14, 0, 0, 0, time.UTC)}

// A project chat's chats_list, chat_read and chats_activity list the
// assistant's chat, which the chats list only while it is on, by the
// title "Assistant", whatever its record holds, as any other chat.
func TestTheAssistantsChatIsListedAsAssistant(t *testing.T) {
	s, f := activitySet(true)
	f.records = append(f.records, assistantRecord)
	f.activity = append(f.activity, model.ChatActivity{Record: assistantRecord, Copy: true,
		Turns: []model.TurnActivity{{Prompt: &model.Item{Text: "What is on today?", Sent: day(8, 0)}, End: "done"}}})

	text, err := call(t, s, listTool, `{}`)
	testcheck.NoErr(t, err)
	var list struct {
		Chats []listed `json:"chats"`
	}
	testcheck.NoErr(t, json.Unmarshal([]byte(text), &list))
	if list.Chats[0].ID != "helper" || list.Chats[0].Title != "Assistant" {
		t.Errorf("chats_list's first chat %+v", list.Chats[0])
	}

	f.items = map[string][]model.Item{"helper": {{ID: "item-1", Kind: model.UserMessage, Text: "What is on today?"}}}
	read, err := call(t, s, readTool, `{"id":"helper"}`)
	testcheck.NoErr(t, err)
	if !strings.HasPrefix(read, `The chat "Assistant" (Claude, `) {
		t.Errorf("chat_read's head:\n%s", read)
	}

	text, err = call(t, s, activityTool, `{"from":"2026-03-10"}`)
	testcheck.NoErr(t, err)
	var answer activityAnswer
	testcheck.NoErr(t, json.Unmarshal([]byte(text), &answer))
	last := answer.Chats[len(answer.Chats)-1]
	if last.ID != "helper" || last.Title != "Assistant" || len(last.Turns) != 1 {
		t.Errorf("chats_activity's assistant chat %+v", last)
	}
}
