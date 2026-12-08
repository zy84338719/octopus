package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yi-nology/octopus/pkg/channelcfg"
)

type langbotFakeView struct{ cfg channelcfg.ChannelConfig }

func (v langbotFakeView) ParseConfig() (*channelcfg.ChannelConfig, error) {
	c := v.cfg
	return &c, nil
}

func TestOneBotGroupSend(t *testing.T) {
	var gotPath, gotBody, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"status":"ok","retcode":0}`))
	}))
	defer srv.Close()

	adp := NewOneBotAdapter()
	view := langbotFakeView{cfg: channelcfg.ChannelConfig{
		ApiBase:     srv.URL,
		AccessToken: "onebot-token",
		TargetType:  "group",
		TargetId:    "123456",
	}}
	if _, err := adp.Send(context.Background(), view, "hello onebot", ""); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if gotPath != "/send_group_msg" {
		t.Fatalf("path=%s", gotPath)
	}
	if gotAuth != "Bearer onebot-token" {
		t.Fatalf("auth=%s", gotAuth)
	}
	var payload map[string]interface{}
	if json.Unmarshal([]byte(gotBody), &payload) != nil {
		t.Fatalf("body=%s", gotBody)
	}
	if payload["message"] != "hello onebot" || payload["group_id"] != float64(123456) {
		t.Fatalf("payload=%s", gotBody)
	}
}

func TestQQOfficialGroupSend(t *testing.T) {
	allowPrivateGuard(t)
	appID := fmt.Sprintf("app-test-%d", time.Now().UnixNano())
	var gotTokenPath, gotPath, gotAuth, gotBody string
	mux := http.NewServeMux()
	mux.HandleFunc("/app/getAppAccessToken", func(w http.ResponseWriter, r *http.Request) {
		gotTokenPath = r.URL.Path
		_, _ = w.Write([]byte(`{"access_token":"qq-token","expires_in":7200}`))
	})
	mux.HandleFunc("/v2/groups/g1/messages", func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"id":"m1"}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	origToken, origBase := qqOfficialTokenURL, qqOfficialAPIBase
	qqOfficialTokenURL = srv.URL + "/app/getAppAccessToken"
	qqOfficialAPIBase = srv.URL
	defer func() { qqOfficialTokenURL, qqOfficialAPIBase = origToken, origBase }()

	adp := NewQQOfficialAdapter()
	view := langbotFakeView{cfg: channelcfg.ChannelConfig{
		AppId:      appID,
		AppSecret:  "qq-secret",
		TargetType: "group",
		TargetId:   "g1",
	}}
	if _, err := adp.Send(context.Background(), view, "hello qq", ""); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if gotTokenPath != "/app/getAppAccessToken" || gotPath != "/v2/groups/g1/messages" {
		t.Fatalf("tokenPath=%s path=%s", gotTokenPath, gotPath)
	}
	if gotAuth != "QQBot qq-token" {
		t.Fatalf("auth=%s", gotAuth)
	}
	var payload map[string]interface{}
	if json.Unmarshal([]byte(gotBody), &payload) != nil {
		t.Fatalf("body=%s", gotBody)
	}
	if payload["content"] != "hello qq" || payload["msg_type"] != float64(0) {
		t.Fatalf("payload=%s", gotBody)
	}
	if seq, _ := payload["msg_seq"].(float64); seq <= 0 {
		t.Fatalf("msg_seq=%v", payload["msg_seq"])
	}
}

func TestLineSend(t *testing.T) {
	allowPrivateGuard(t)
	var gotPath, gotAuth, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	orig := linePushURL
	linePushURL = srv.URL + "/v2/bot/message/push"
	defer func() { linePushURL = orig }()

	adp := NewLineAdapter()
	view := langbotFakeView{cfg: channelcfg.ChannelConfig{
		ChannelAccessToken: "line-token",
		TargetId:           "U123",
	}}
	if _, err := adp.Send(context.Background(), view, "hello line", ""); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if gotPath != "/v2/bot/message/push" || gotAuth != "Bearer line-token" {
		t.Fatalf("path=%s auth=%s", gotPath, gotAuth)
	}
	var payload map[string]interface{}
	if json.Unmarshal([]byte(gotBody), &payload) != nil || payload["to"] != "U123" {
		t.Fatalf("payload=%s", gotBody)
	}
	msgs, _ := payload["messages"].([]interface{})
	if len(msgs) != 1 {
		t.Fatalf("messages=%v", payload["messages"])
	}
}

func TestKookSend(t *testing.T) {
	allowPrivateGuard(t)
	var gotAuth, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"code":0,"message":"ok"}`))
	}))
	defer srv.Close()

	orig := kookMessageURL
	kookMessageURL = srv.URL + "/api/v3/message/create"
	defer func() { kookMessageURL = orig }()

	adp := NewKookAdapter()
	view := langbotFakeView{cfg: channelcfg.ChannelConfig{
		Token:      "kook-token",
		ChannelId:  "chan-1",
		TargetType: "group",
	}}
	if _, err := adp.Send(context.Background(), view, "hello kook", ""); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if gotAuth != "Bot kook-token" {
		t.Fatalf("auth=%s", gotAuth)
	}
	var payload map[string]interface{}
	if json.Unmarshal([]byte(gotBody), &payload) != nil || payload["target_id"] != "chan-1" || payload["content"] != "hello kook" {
		t.Fatalf("payload=%s", gotBody)
	}
}

func TestMatrixSend(t *testing.T) {
	allowPrivateGuard(t)
	var gotPath, gotAuth, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"event_id":"$e1"}`))
	}))
	defer srv.Close()

	adp := NewMatrixAdapter()
	view := langbotFakeView{cfg: channelcfg.ChannelConfig{
		HomeserverUrl: srv.URL,
		AccessToken:   "matrix-token",
		RoomId:        "!room:test",
	}}
	if _, err := adp.Send(context.Background(), view, "hello matrix", ""); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if !strings.Contains(gotPath, "/_matrix/client/v3/rooms/") || !strings.Contains(gotPath, "/send/m.room.message/") {
		t.Fatalf("path=%s", gotPath)
	}
	if gotAuth != "Bearer matrix-token" {
		t.Fatalf("auth=%s", gotAuth)
	}
	var payload map[string]interface{}
	if json.Unmarshal([]byte(gotBody), &payload) != nil || payload["msgtype"] != "m.text" || payload["body"] != "hello matrix" {
		t.Fatalf("payload=%s", gotBody)
	}
}

func TestSatoriSend(t *testing.T) {
	allowPrivateGuard(t)
	var gotPath, gotAuth, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"id":"msg-1"}`))
	}))
	defer srv.Close()

	adp := NewSatoriAdapter()
	view := langbotFakeView{cfg: channelcfg.ChannelConfig{
		ApiBase:   srv.URL,
		Token:     "satori-token",
		ChannelId: "channel-1",
	}}
	if _, err := adp.Send(context.Background(), view, "hello satori", ""); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if gotPath != "/message.create" || gotAuth != "Bearer satori-token" {
		t.Fatalf("path=%s auth=%s", gotPath, gotAuth)
	}
	var payload map[string]interface{}
	if json.Unmarshal([]byte(gotBody), &payload) != nil || payload["channel_id"] != "channel-1" || payload["content"] != "hello satori" {
		t.Fatalf("payload=%s", gotBody)
	}
}

func TestMattermostSend(t *testing.T) {
	allowPrivateGuard(t)
	var gotPath, gotAuth, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"post-1"}`))
	}))
	defer srv.Close()

	adp := NewMattermostAdapter()
	view := langbotFakeView{cfg: channelcfg.ChannelConfig{
		ServerUrl:   srv.URL,
		AccessToken: "mm-token",
		ChannelId:   "channel-1",
	}}
	if _, err := adp.Send(context.Background(), view, "hello mattermost", ""); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if gotPath != "/api/v4/posts" || gotAuth != "Bearer mm-token" {
		t.Fatalf("path=%s auth=%s", gotPath, gotAuth)
	}
	var payload map[string]interface{}
	if json.Unmarshal([]byte(gotBody), &payload) != nil || payload["channel_id"] != "channel-1" || payload["message"] != "hello mattermost" {
		t.Fatalf("payload=%s", gotBody)
	}
}

func TestLangBotAdaptersValidateConfig(t *testing.T) {
	cases := []struct {
		name string
		adp  ChannelAdapter
		ok   map[string]interface{}
	}{
		{"onebot", NewOneBotAdapter(), map[string]interface{}{"api_base": "http://127.0.0.1:3000", "target_type": "group", "target_id": "1"}},
		{"qq_official", NewQQOfficialAdapter(), map[string]interface{}{"app_id": "id", "app_secret": "sec", "target_type": "group", "target_id": "g1"}},
		{"line", NewLineAdapter(), map[string]interface{}{"channel_access_token": "t", "target_id": "U1"}},
		{"kook", NewKookAdapter(), map[string]interface{}{"token": "t", "target_type": "group", "channel_id": "c1"}},
		{"matrix", NewMatrixAdapter(), map[string]interface{}{"homeserver_url": "https://matrix.org", "access_token": "t", "room_id": "!r:m"}},
		{"mattermost", NewMattermostAdapter(), map[string]interface{}{"server_url": "https://mm.example.com", "access_token": "t", "channel_id": "c1"}},
		{"satori", NewSatoriAdapter(), map[string]interface{}{"api_base": "http://127.0.0.1:5600/v1", "token": "t", "channel_id": "c1"}},
	}
	for _, tc := range cases {
		if err := tc.adp.ValidateConfig(tc.ok); err != nil {
			t.Fatalf("%s valid config rejected: %v", tc.name, err)
		}
		if err := tc.adp.ValidateConfig(map[string]interface{}{}); err == nil {
			t.Fatalf("%s empty config accepted", tc.name)
		}
	}
}
