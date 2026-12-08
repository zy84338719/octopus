package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/yi-nology/octopus/pkg/channelcfg"
)

// MatrixAdapter Matrix Client-Server API（send m.room.message）。
type MatrixAdapter struct{}

func NewMatrixAdapter() *MatrixAdapter { return &MatrixAdapter{} }

func (a *MatrixAdapter) Type() string { return "matrix" }

func (a *MatrixAdapter) ValidateConfig(config map[string]interface{}) error {
	for _, k := range []string{"homeserver_url", "access_token", "room_id"} {
		if v, _ := config[k].(string); strings.TrimSpace(v) == "" {
			return fmt.Errorf("%s is required", k)
		}
	}
	return nil
}

func (a *MatrixAdapter) Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error) {
	start := time.Now()
	result := &ChannelSendResult{}

	cfg, err := channel.ParseConfig()
	if err != nil {
		result.Error = err
		return result, err
	}
	base := strings.TrimRight(strings.TrimSpace(cfg.HomeserverUrl), "/")
	roomID := strings.TrimSpace(cfg.RoomId)
	if base == "" || cfg.AccessToken == "" || roomID == "" {
		err := fmt.Errorf("homeserver_url, access_token and room_id are required")
		result.Error = err
		return result, err
	}

	txnID := strconv.FormatInt(time.Now().UnixNano(), 10)
	endpoint := fmt.Sprintf("%s/_matrix/client/v3/rooms/%s/send/m.room.message/%s",
		base, url.PathEscape(roomID), txnID)
	payload := map[string]interface{}{
		"msgtype": "m.text",
		"body":    content,
	}
	body, _ := json.Marshal(payload)
	headers := map[string]string{
		"Content-Type":  "application/json",
		"Authorization": "Bearer " + cfg.AccessToken,
	}
	client := sharedHttpClient
	if isLoopbackURL(base) {
		client = loopbackHTTPClient
	}
	result = doHTTPPostWithHeadersUsing(ctx, client, endpoint, body, headers, start)
	if result.Error != nil {
		return result, result.Error
	}
	if result.StatusCode < 200 || result.StatusCode >= 300 {
		result.Error = fmt.Errorf("matrix http %d: %s", result.StatusCode, result.ResponseBody)
		return result, result.Error
	}
	return result, nil
}

// TestConfig 实现 ConfigTester
func (a *MatrixAdapter) TestConfig(cfg *channelcfg.ChannelConfig) (bool, string) {
	if cfg.HomeserverUrl == "" {
		return false, "Homeserver 地址为空"
	}
	if cfg.AccessToken == "" {
		return false, "Access Token 为空"
	}
	if cfg.RoomId == "" {
		return false, "Room ID 为空"
	}
	return true, "Matrix 已配置，Room: " + cfg.RoomId
}
