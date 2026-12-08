package apikey

import (
	"errors"
	"strings"
	"testing"

	apikeymodel "github.com/zy84338719/octopus/biz/model/octopus_apikey"
	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	repomysql "github.com/zy84338719/octopus/internal/repository/mysql"
	"github.com/zy84338719/octopus/pkg"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func setupFixture(t *testing.T) *ApiKeyService {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/test.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	assert.Nil(t, err)
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	assert.Nil(t, repomysql.AutoMigrate(db))
	repomysql.SetDB(db)
	repository.Default = &repository.RepoContainer{
		ApiKey: repomysql.NewApiKeyRepo(),
	}
	t.Cleanup(func() { repository.Default = nil })
	ResetTouchThrottle()
	return NewApiKeyService()
}

func createFor(t *testing.T, svc *ApiKeyService, uid, name string, rateLimit int32) (string, *models.ApiKey) {
	t.Helper()
	req := &apikeymodel.ApiKeyCreateReq{Name: name, RateLimitPerMin: ptrI32(rateLimit)}
	full, item, err := svc.Create(t.Context(), req, uid, "")
	assert.Nil(t, err)
	row, err := svc.repo.ApiKey.FindById(t.Context(), uint(item.GetID()))
	assert.Nil(t, err)
	assert.NotNil(t, row)
	return full, row
}

func ptrStr(v string) *string { return &v }
func ptrI32(v int32) *int32   { return &v }
func ptrBool(v bool) *bool    { return &v }

func TestCreateStoresHashOnlyAndReturnsFullKeyOnce(t *testing.T) {
	svc := setupFixture(t)

	full, row := createFor(t, svc, "user-a", "监控推送", 120)

	assert.True(t, strings.HasPrefix(full, KeyTag), "key should carry the ok_ tag")
	assert.Len(t, full, len(KeyTag)+40)
	assert.Equal(t, full[:prefixLen], row.KeyPrefix)
	assert.NotEqual(t, full, row.KeyHash)
	assert.Len(t, row.KeyHash, 64, "sha256 hex")
	assert.True(t, row.Enabled)
	assert.Equal(t, "user-a", row.Uid)
}

func TestVerifyKeySemantics(t *testing.T) {
	svc := setupFixture(t)
	full, row := createFor(t, svc, "user-a", "k1", 0)

	// 正确 key 放行
	got, err := svc.VerifyKey(t.Context(), full)
	assert.Nil(t, err)
	assert.Equal(t, row.ID, got.ID)

	// 错误 key（末位篡改为不同字符——恒取 '0' 时若原串就以 '0' 结尾会变成 no-op，1/16 概率误过）
	alt := byte('0')
	if full[len(full)-1] == '0' {
		alt = '1'
	}
	_, err = svc.VerifyKey(t.Context(), full[:len(full)-1]+string(alt))
	assert.NotNil(t, err)

	// 过短输入拒绝
	_, err = svc.VerifyKey(t.Context(), KeyTag+"abc")
	assert.NotNil(t, err)

	// 停用后拒绝，且与无效 key 同语义（不给枚举探针可区分信号）
	row.Enabled = false
	assert.Nil(t, svc.repo.ApiKey.Update(t.Context(), row))
	_, err = svc.VerifyKey(t.Context(), full)
	assert.ErrorContains(t, err, "invalid api key")
}

func TestScopeIsolation(t *testing.T) {
	svc := setupFixture(t)
	_, rowA := createFor(t, svc, "user-a", "a", 0)
	_, rowB := createFor(t, svc, "user-b", "b", 0)

	// 各自只见自己的
	itemsA, totalA, err := svc.List(t.Context(), "user-a", "")
	assert.Nil(t, err)
	assert.Equal(t, int64(1), totalA)
	assert.Equal(t, int64(rowA.ID), itemsA[0].GetID())

	// user-b 改/删 user-a 的 key：not found
	upd := &apikeymodel.ApiKeyUpdateReq{ID: int64(rowA.ID), Enabled: ptrBool(false)}
	assert.ErrorContains(t, svc.Update(t.Context(), upd, "user-b", ""), "api key not found")
	assert.ErrorContains(t, svc.Delete(t.Context(), rowA.ID, "user-b", ""), "api key not found")

	// admin 可见全部
	_, totalAdmin, err := svc.List(t.Context(), "admin-x", "admin")
	assert.Nil(t, err)
	assert.Equal(t, int64(2), totalAdmin)

	// admin 改 user-a 的 key 成功
	upd2 := &apikeymodel.ApiKeyUpdateReq{ID: int64(rowA.ID), Name: ptrStr("renamed")}
	assert.Nil(t, svc.Update(t.Context(), upd2, "admin-x", "admin"))
	got, _ := svc.repo.ApiKey.FindById(t.Context(), rowA.ID)
	assert.Equal(t, "renamed", got.Name)

	// admin 删 user-b 的 key 成功
	assert.Nil(t, svc.Delete(t.Context(), rowB.ID, "admin-x", "admin"))
}

func TestCreateValidation(t *testing.T) {
	svc := setupFixture(t)

	// 空名称拒绝
	_, _, err := svc.Create(t.Context(), &apikeymodel.ApiKeyCreateReq{Name: ""}, "u", "")
	assert.NotNil(t, err)

	// 超范围配额拒绝
	_, _, err = svc.Create(t.Context(), &apikeymodel.ApiKeyCreateReq{
		Name:            "x",
		RateLimitPerMin: ptrI32(99999),
	}, "u", "")
	assert.NotNil(t, err)

	// 合法创建成功
	_, _, err = svc.Create(t.Context(), &apikeymodel.ApiKeyCreateReq{
		Name:            "ok",
		RateLimitPerMin: ptrI32(120),
	}, "u", "")
	assert.Nil(t, err)
}

func TestErrorsAreBizErrors(t *testing.T) {
	svc := setupFixture(t)

	var biz *pkg.AppError
	_, _, err := svc.Create(t.Context(), &apikeymodel.ApiKeyCreateReq{Name: ""}, "user-a", "")
	if !errors.As(err, &biz) {
		t.Fatalf("create 校验错误应为 BizError，got %v", err)
	}
	if err := svc.Delete(t.Context(), 999999, "user-a", ""); !errors.As(err, &biz) {
		t.Fatalf("not found 应为 BizError，got %v", err)
	}
}
