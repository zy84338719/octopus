package content

import (
	"context"

	"github.com/zy84338719/octopus/internal/nnsutil"
)

func Hitokoto(ctx context.Context) string {
	resp := HitokotoResponse{}
	if err := nnsutil.CallHTTP(ctx, "moyu-server", "GET", "/api/v2/life/sentence/hitokoto/random", nil, &resp); err != nil {
		return "获取一言失败"
	}
	return resp.Data.Hitokoto + "————" + "「" + resp.Data.From + "」"
}

type HitokotoResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		CommitFrom string `json:"commit_from"`
		Creator    string `json:"creator"`
		CreatorUid int    `json:"creator_uid"`
		From       string `json:"from"`
		FromWho    string `json:"from_who"`
		Hitokoto   string `json:"hitokoto"`
		Length     int    `json:"length"`
		Reviewer   int    `json:"reviewer"`
		Type       string `json:"type"`
	} `json:"data"`
}
