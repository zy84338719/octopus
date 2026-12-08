package mysql_test

import (
	"context"
	"testing"

	"github.com/cloudwego/hertz/pkg/common/test/assert"

	"github.com/zy84338719/octopus/internal/models"
	repomysql "github.com/zy84338719/octopus/internal/repository/mysql"
	"github.com/zy84338719/octopus/internal/testdb"
)

// TestMaxTypeIncludesSoftDeleted 平台类型分配必须把软删除行计入：type 唯一
// 索引不区分软删，删掉最大 type 后若只按未删行取 MAX，会复用仍被占用的值。
func TestMaxTypeIncludesSoftDeleted(t *testing.T) {
	db, _ := testdb.Setup(t)
	repo := repomysql.NewBotTypeRepo(db)
	ctx := context.Background()

	assert.Nil(t, repo.Create(ctx, &models.BotType{Name: "a", Type: 1}))
	assert.Nil(t, repo.Create(ctx, &models.BotType{Name: "b", Type: 2}))
	assert.Nil(t, repo.Delete(ctx, 2))

	maxType, err := repo.MaxType(ctx)
	assert.Nil(t, err)
	assert.DeepEqual(t, uint(2), maxType)

	// 下一个可分配值 = 软删行之后，插入不得撞唯一索引
	assert.Nil(t, repo.Create(ctx, &models.BotType{Name: "c", Type: maxType + 1}))
}
