package inbox

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func testPolicy() Policy {
	return Policy{AllowedUsers: []string{"42"}, AllowedChats: []string{"42"}, AllowedChannels: []string{"-10077"}}
}

const direct = `{"update_id":7,"message":{"message_id":13,"date":1700000000,"chat":{"id":42,"type":"private"},"from":{"id":42,"username":"untrusted"},"text":"plain <b>text</b>"}}`
const forwarded = `{"update_id":8,"message":{"message_id":14,"date":1700000001,"chat":{"id":42,"type":"private"},"from":{"id":42},"text":"A post","forward_origin":{"type":"channel","date":1699999999,"chat":{"id":-10077,"type":"channel","username":"News_channel"},"message_id":900}}}`
const channelPost = `{"update_id":9,"channel_post":{"message_id":900,"date":1700000000,"chat":{"id":-10077,"type":"channel","username":"News_channel"},"text":"A post"}}`

func TestNormalizeDirect(t *testing.T) {
	if _, err := Normalize([]byte(strings.Replace(direct, "plain <b>text</b>", `invalid\u0000text`, 1)), testPolicy()); !errors.Is(err, ErrInvalid) {
		t.Fatal("PostgreSQL-incompatible NUL accepted", err)
	}
	m, err := Normalize([]byte(direct), testPolicy())
	if err != nil {
		t.Fatal(err)
	}
	if m.UpdateID != 7 || m.ChatID != "42" || m.MessageID != 13 || m.SenderID != "42" || m.Kind != "message" || m.Text != "plain <b>text</b>" || m.SourceChatID != "" || m.SourceURL != "" || m.EditedAt != nil || !m.SentAt.Equal(time.Unix(1700000000, 0)) || len(m.ContentHash) != 64 {
		t.Fatalf("unexpected normalization: %+v", m)
	}
}

func TestReceivingPolicies(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		policy    Policy
		want      error
	}{
		{"allowed user and chat", direct, testPolicy(), nil},
		{"unlisted user", strings.Replace(direct, `"from":{"id":42`, `"from":{"id":43`, 1), testPolicy(), ErrDenied},
		{"unlisted receiving chat", strings.Replace(direct, `"chat":{"id":42`, `"chat":{"id":43`, 1), testPolicy(), ErrDenied},
		{"username is no identity", strings.Replace(direct, `"from":{"id":42,"username":"untrusted"}`, `"from":{"username":"42"}`, 1), testPolicy(), ErrInvalid},
		{"missing user", strings.Replace(direct, `"from":{"id":42,"username":"untrusted"},`, ``, 1), testPolicy(), ErrDenied},
		{"allowed channel without users", channelPost, Policy{AllowedChannels: []string{"-10077"}}, nil},
		{"chat grant is not channel grant", channelPost, Policy{AllowedUsers: []string{"42"}, AllowedChats: []string{"-10077"}}, ErrDenied},
		{"unlisted channel", channelPost, Policy{AllowedChannels: []string{"-10078"}}, ErrDenied},
		{"channel identity cannot enter as message", strings.Replace(channelPost, `"channel_post"`, `"message"`, 1), testPolicy(), ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Normalize([]byte(tc.raw), tc.policy)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error %v, want %v", err, tc.want)
			}
		})
	}
}

func TestForwardSourcePolicies(t *testing.T) {
	p := testPolicy()
	p.SourceChannels = []string{"-10077"}
	m, err := Normalize([]byte(forwarded), p)
	if err != nil {
		t.Fatal(err)
	}
	if m.ChatID != "42" || m.SenderID != "42" || m.SourceChatID != "-10077" || m.SourceURL != "https://t.me/News_channel/900" {
		t.Fatalf("unexpected source: %+v", m)
	}
	for _, tc := range []struct {
		name, raw  string
		restricted bool
		want       error
	}{
		{"unlisted source", strings.Replace(forwarded, `-10077`, `-10078`, 1), true, ErrDenied},
		{"source does not permit receiver", strings.Replace(forwarded, `"from":{"id":42}`, `"from":{"id":43}`, 1), true, ErrDenied},
		{"direct unknown source", direct, true, ErrDenied},
		{"hidden restricted", withOrigin(t, `{"type":"hidden_user","date":1699999999,"sender_user_name":"News_channel"}`), true, ErrDenied},
		{"hidden unrestricted", withOrigin(t, `{"type":"hidden_user","date":1699999999,"sender_user_name":"News_channel"}`), false, nil},
		{"future restricted", withOrigin(t, `{"type":"future_origin","date":1699999999,"chat":{"id":-10077}}`), true, ErrDenied},
		{"user restricted", withOrigin(t, `{"type":"user","date":1699999999,"sender_user":{"id":42}}`), true, ErrDenied},
		{"chat origin permitted", withOrigin(t, `{"type":"chat","date":1699999999,"sender_chat":{"id":-10077,"type":"channel","username":"News_channel"}}`), true, nil},
		{"direct channel source restricted", channelPost, true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			policy := testPolicy()
			if tc.restricted {
				policy.SourceChannels = p.SourceChannels
			}
			_, err := Normalize([]byte(tc.raw), policy)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error %v, want %v", err, tc.want)
			}
		})
	}
	chatOrigin := withOrigin(t, `{"type":"chat","date":1699999999,"sender_chat":{"id":-10077,"type":"channel","username":"News_channel"}}`)
	m, err = Normalize([]byte(chatOrigin), p)
	if err != nil || m.SourceURL != "" {
		t.Fatalf("chat origin without message ID must have no link: %+v %v", m, err)
	}
}

func withOrigin(t *testing.T, origin string) string {
	t.Helper()
	var u map[string]any
	if err := json.Unmarshal([]byte(direct), &u); err != nil {
		t.Fatal(err)
	}
	var o any
	if err := json.Unmarshal([]byte(origin), &o); err != nil {
		t.Fatal(err)
	}
	u["message"].(map[string]any)["forward_origin"] = o
	b, err := json.Marshal(u)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSafeSourceURLs(t *testing.T) {
	for _, name := range []string{"", "evil.com/path", "News_channel/../evil", "News_channel?x=1", "@News_channel", "12345", "a", "https://evil.test", strings.Repeat("a", 33)} {
		raw := strings.Replace(forwarded, `News_channel`, name, 1)
		m, err := Normalize([]byte(raw), testPolicy())
		if err != nil {
			t.Fatal(err)
		}
		if m.SourceURL != "" {
			t.Fatalf("unsafe username %q generated %q", name, m.SourceURL)
		}
	}
	legacy := strings.Replace(direct, `"text":`, `"forward_from_chat":{"id":-10077,"username":"News_channel"},"forward_from_message_id":900,"source_url":"https://evil.test","text":`, 1)
	m, err := Normalize([]byte(legacy), testPolicy())
	if err != nil || m.SourceURL != "" || m.SourceChatID != "" {
		t.Fatalf("legacy/untrusted source trusted: %+v %v", m, err)
	}
}

func TestExactNumericIDs(t *testing.T) {
	raw := strings.ReplaceAll(direct, `42`, `9007199254740993`)
	p := Policy{AllowedUsers: []string{"9007199254740993"}, AllowedChats: []string{"9007199254740993"}}
	m, err := Normalize([]byte(raw), p)
	if err != nil {
		t.Fatal(err)
	}
	if m.ChatID != "9007199254740993" || m.SenderID != "9007199254740993" {
		t.Fatalf("identity rounded: %+v", m)
	}
	raw = strings.Replace(raw, `"update_id":7`, `"update_id":9223372036854775807`, 1)
	m, err = Normalize([]byte(raw), p)
	if err != nil || m.UpdateID != int64(9223372036854775807) {
		t.Fatalf("max signed64: %+v %v", m, err)
	}
}

func TestPhotoAndCanonicalMetadata(t *testing.T) {
	raw := strings.Replace(direct, `"text":"plain <b>text</b>"`, `"photo":[{"file_id":"small","width":20,"height":30},{"file_id":"large","width":200,"height":300}]`, 1)
	m, err := Normalize([]byte(raw), testPolicy())
	if err != nil || m.Text != "" {
		t.Fatalf("photo: %+v %v", m, err)
	}
	reordered := strings.Replace(raw, `{"file_id":"small","width":20,"height":30}`, `{"height":30,"width":20,"file_id":"small"}`, 1)
	again, err := Normalize([]byte(reordered), testPolicy())
	if err != nil || again.ContentHash != m.ContentHash {
		t.Fatalf("metadata ordering changed hash: %v", err)
	}
	boundary := strings.Replace(direct, `plain <b>text</b>`, strings.Repeat("x", MaxTextBytes), 1)
	if _, err := Normalize([]byte(boundary), testPolicy()); err != nil {
		t.Fatalf("exact text boundary: %v", err)
	}
}

func TestMediaEditsAndContentHash(t *testing.T) {
	raw := strings.Replace(direct, `"text":"plain <b>text</b>"`, `"caption":"a caption","document":{"file_id":"f1","file_unique_id":"u1","file_name":"untrusted.html"}`, 1)
	m, err := Normalize([]byte(raw), testPolicy())
	if err != nil || m.Text != "a caption" {
		t.Fatalf("caption: %+v %v", m, err)
	}
	captionless := strings.Replace(raw, `"caption":"a caption",`, ``, 1)
	media, err := Normalize([]byte(captionless), testPolicy())
	if err != nil || media.Text != "" {
		t.Fatalf("captionless: %+v %v", media, err)
	}
	replaced, err := Normalize([]byte(strings.Replace(captionless, `"f1"`, `"f2"`, 1)), testPolicy())
	if err != nil {
		t.Fatal(err)
	}
	if replaced.ContentHash == media.ContentHash {
		t.Fatal("media replacement must change content hash")
	}
	edit := strings.Replace(raw, `"message":`, `"edited_message":`, 1)
	edit = strings.Replace(edit, `"date":1700000000`, `"date":1700000000,"edit_date":1700000010`, 1)
	edit = strings.Replace(edit, `"update_id":7`, `"update_id":8`, 1)
	edited, err := Normalize([]byte(edit), testPolicy())
	if err != nil {
		t.Fatal(err)
	}
	if edited.EditedAt == nil || edited.EditedAt.Unix() != 1700000010 || edited.Kind != "edited_message" || edited.ContentHash != m.ContentHash {
		t.Fatalf("edit/hash mismatch: %+v", edited)
	}
	var formatted bytes.Buffer
	if err := json.Indent(&formatted, []byte(raw), "", "  "); err != nil {
		t.Fatal(err)
	}
	again, err := Normalize(formatted.Bytes(), testPolicy())
	if err != nil || again.ContentHash != m.ContentHash {
		t.Fatalf("JSON whitespace changed hash: %v", err)
	}
	changed := strings.Replace(raw, `a caption`, `new caption`, 1)
	changedMessage, err := Normalize([]byte(changed), testPolicy())
	if err != nil || changedMessage.ContentHash == m.ContentHash {
		t.Fatalf("text changed without hash: %v", err)
	}
	channelEdit := strings.Replace(channelPost, `"channel_post":`, `"edited_channel_post":`, 1)
	channelEdit = strings.Replace(channelEdit, `"date":1700000000`, `"date":1700000000,"edit_date":1700000010`, 1)
	if _, err := Normalize([]byte(channelEdit), testPolicy()); err != nil {
		t.Fatal(err)
	}
}

func TestMalformedAndUnsupported(t *testing.T) {
	cases := []struct {
		name, raw string
		want      error
	}{
		{"empty", "", ErrInvalid}, {"array", "[]", ErrInvalid}, {"null", "null", ErrInvalid},
		{"truncated", direct[:len(direct)-1], ErrInvalid}, {"extra JSON", direct + ` {}`, ErrInvalid},
		{"invalid UTF8", direct + string([]byte{0xff}), ErrInvalid}, {"too big", strings.Repeat(" ", MaxRawBytes+1), ErrInvalid},
		{"missing update", strings.Replace(direct, `"update_id":7,`, ``, 1), ErrInvalid},
		{"negative update", strings.Replace(direct, `"update_id":7`, `"update_id":-1`, 1), ErrInvalid},
		{"scientific update", strings.Replace(direct, `"update_id":7`, `"update_id":7e0`, 1), ErrInvalid},
		{"fraction ID", strings.Replace(direct, `"id":42`, `"id":42.0`, 1), ErrInvalid},
		{"string ID", strings.Replace(direct, `"id":42`, `"id":"42"`, 1), ErrInvalid},
		{"scientific ID", strings.Replace(direct, `"id":42`, `"id":4.2e1`, 1), ErrInvalid},
		{"overflow", strings.Replace(direct, `"id":42`, `"id":9223372036854775808`, 1), ErrInvalid},
		{"zero message", strings.Replace(direct, `"message_id":13`, `"message_id":0`, 1), ErrInvalid},
		{"zero date", strings.Replace(direct, `1700000000`, `0`, 1), ErrInvalid},
		{"far future date", strings.Replace(direct, `1700000000`, `9223372036854775807`, 1), ErrInvalid},
		{"null date", strings.Replace(direct, `1700000000`, `null`, 1), ErrInvalid},
		{"duplicate update", strings.Replace(direct, `"update_id":7`, `"update_id":7,"update_id":8`, 1), ErrInvalid},
		{"duplicate identity", strings.Replace(direct, `"id":42`, `"id":43,"id":42`, 1), ErrInvalid},
		{"ambiguous variants", strings.Replace(direct, `"update_id":7`, `"update_id":7,"channel_post":{}`, 1), ErrInvalid},
		{"known unsupported variant mixed", strings.Replace(direct, `"update_id":7`, `"update_id":7,"callback_query":{}`, 1), ErrInvalid},
		{"null message", `{"update_id":1,"message":null}`, ErrInvalid},
		{"unsupported", `{"update_id":1,"callback_query":{}}`, ErrUnsupported},
		{"service message", strings.Replace(direct, `"text":"plain <b>text</b>"`, `"new_chat_title":"hi"`, 1), ErrUnsupported},
		{"fake media", strings.Replace(direct, `"text":"plain <b>text</b>"`, `"document":{}`, 1), ErrInvalid},
		{"null media", strings.Replace(direct, `"text":"plain <b>text</b>"`, `"photo":null`, 1), ErrInvalid},
		{"nonstring text", strings.Replace(direct, `"text":"plain <b>text</b>"`, `"text":123`, 1), ErrInvalid},
		{"missing edit date", strings.Replace(direct, `"message":`, `"edited_message":`, 1), ErrInvalid},
		{"long text", strings.Replace(direct, `plain <b>text</b>`, strings.Repeat("x", MaxTextBytes+1), 1), ErrInvalid},
		{"nesting", strings.Replace(direct, `"update_id":7`, `"update_id":7,"unknown":`+strings.Repeat("[", 70)+"0"+strings.Repeat("]", 70), 1), ErrInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Normalize([]byte(tc.raw), testPolicy())
			if !errors.Is(err, tc.want) {
				t.Fatalf("error %v, want %v", err, tc.want)
			}
		})
	}
	unknown := strings.Replace(direct, `"update_id":7`, `"update_id":7,"future_field":{"id":"not an identity", "nested":[1,true,null]}`, 1)
	if _, err := Normalize([]byte(unknown), testPolicy()); err != nil {
		t.Fatalf("unknown fields should be tolerated: %v", err)
	}
	zeroUpdate := strings.Replace(direct, `"update_id":7`, `"update_id":0`, 1)
	if _, err := Normalize([]byte(zeroUpdate), testPolicy()); err != nil {
		t.Fatal(err)
	}
}

func TestValidatePolicy(t *testing.T) {
	for _, p := range []Policy{{}, {AllowedUsers: []string{"42"}}, {AllowedChats: []string{"42"}}, {AllowedChannels: []string{"0"}}, {AllowedChannels: []string{"-01"}}, {AllowedChannels: []string{"+1"}}, {AllowedChannels: []string{" 1"}}, {AllowedChannels: []string{"1e2"}}, {AllowedChannels: []string{"1.0"}}, {AllowedChannels: []string{"9223372036854775808"}}, {AllowedChannels: []string{"-1", "-1"}}, {AllowedUsers: []string{"-42"}, AllowedChats: []string{"42"}}, {AllowedChannels: []string{"-1"}, SourceChannels: []string{"0"}}, {AllowedChannels: make([]string, 101)}} {
		if err := ValidatePolicy(p); !errors.Is(err, ErrInvalid) {
			t.Fatalf("accepted invalid policy: %+v %v", p, err)
		}
	}
	for _, p := range []Policy{testPolicy(), {AllowedChannels: []string{"-9223372036854775808"}}, {AllowedUsers: []string{"9223372036854775807"}, AllowedChats: []string{"-9223372036854775808"}}} {
		if err := ValidatePolicy(p); err != nil {
			t.Fatal(err)
		}
	}
}

func FuzzNormalize(f *testing.F) {
	for _, seed := range []string{direct, forwarded, channelPost, `{}`, `null`, `{"update_id":1,"message":null}`, direct + `{}`, strings.Replace(direct, `"id":42`, `"id":4.2e1`, 1)} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		m, err := Normalize(raw, testPolicy())
		if err != nil {
			if !errors.Is(err, ErrInvalid) && !errors.Is(err, ErrDenied) && !errors.Is(err, ErrUnsupported) {
				t.Fatalf("unclassified error: %v", err)
			}
			return
		}
		if m.ChatID == "" || m.MessageID <= 0 || m.UpdateID < 0 || len(m.Text) > MaxTextBytes || len(m.ContentHash) != 64 {
			t.Fatalf("invalid normalized message: %+v", m)
		}
		if m.SourceURL != "" && !strings.HasPrefix(m.SourceURL, "https://t.me/") {
			t.Fatalf("unsafe URL: %s", m.SourceURL)
		}
		// Reformatting changes neither authorization nor normalized content.
		var pretty bytes.Buffer
		if err := json.Indent(&pretty, raw, "", "  "); err != nil {
			t.Fatal(err)
		}
		if pretty.Len() <= MaxRawBytes {
			again, err := Normalize(pretty.Bytes(), testPolicy())
			if err != nil || again.ContentHash != m.ContentHash {
				t.Fatalf("format-dependent parse: %v", err)
			}
		}
	})
}
