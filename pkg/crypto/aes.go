// Package crypto 提供通道敏感字段的静态加密：AES-256-GCM 信封（oekit/pkg/secretx，
// 上游 pkg#177 收编各仓手搓 AES 的统一原语），密文形态 "v1:" + base64(nonce ‖ ct)。
//
// 本包保留的是 octopus 自己的数据兼容策略，不是密码学实现：
//   - SetKey/SetKeyRing 的「右侧补零/截断到 32 字节」派生与旧版手搓实现逐字节
//     一致，存量密文沿用原钥可解，不迁移；
//   - Decrypt 读旧写新：存量无前缀密文（base64(nonce‖ct)，与 v1 负载逐字节
//     兼容）补 "v1:" 后走标准解封；仍是旧明文（加密功能上线前入库的行）解不出
//     时原样透传，编辑保存后自然升级为 v1 密文。
//   - 主密钥轮换（pkg#691，secretx.KeyRing）：SetKeyRing(primary, old...) 后
//     Encrypt 恒用新主钥封装，Decrypt 按序试新主钥 + 历史钥——旧密文继续可读，
//     编辑保存即完成重封；历史钥数量上限 8（库侧构造期 fail-fast）。
//
// 与旧版的行为变化：Encrypt 缺钥不再明文透传入库（pkg#177 诉求，缺钥
// fail-fast）；本地开发请配置任意 encryption_key（派生规则接受任意长度）。
package crypto

import (
	"errors"
	"strings"
	"sync"

	"github.com/oekit/pkg/secretx"
)

var (
	mu       sync.RWMutex
	ring     *secretx.KeyRing
	ErrNoKey = errors.New("crypto: encryption key not set（配置 encryption_key 后再入库，不再明文透传）")
)

// deriveKey 任意长度字符串 → 32 字节定长 AES-256 钥（右侧补零/截断）。
// 派生规则与旧版手搓实现逐字节一致，存量密文沿用原钥可解。
func deriveKey(key string) []byte {
	buf := make([]byte, 32)
	copy(buf, []byte(key))
	return buf
}

// SetKey 设置全局加密密钥（等价于 SetKeyRing(key)，清空历史钥）：
// 任意长度字符串，右侧补零/截断到 32 字节后构造钥环。传空串=解除密钥
// （回到未初始化状态，Encrypt 报 ErrNoKey）。
func SetKey(key string) {
	_ = SetKeyRing(key)
}

// SetKeyRing 设置主密钥 + 历史钥（主密钥轮换，pkg#691）：primary 用于封装，
// old 仅用于解封历史密文（按序尝试）。空串历史钥项被忽略。
//
// 返回错误时钥环被清空（Encrypt 转 ErrNoKey）——轮换配置错误不静默降级。
// 典型来源：历史钥超过 secretx.MaxOldKeys（8 把）或密钥长度非法（派生后
// 恒 32 字节，只可能来自库侧上限）。
func SetKeyRing(primary string, old ...string) error {
	mu.Lock()
	defer mu.Unlock()
	if primary == "" {
		ring = nil
		return nil
	}
	olds := make([][]byte, 0, len(old))
	for _, k := range old {
		if strings.TrimSpace(k) == "" {
			continue
		}
		olds = append(olds, deriveKey(k))
	}
	r, err := secretx.NewKeyRing(deriveKey(primary), olds...)
	if err != nil {
		ring = nil
		return err
	}
	ring = r
	return nil
}

func getRing() *secretx.KeyRing {
	mu.RLock()
	defer mu.RUnlock()
	return ring
}

// Encrypt 加密敏感字段，返回 "v1:" + base64(nonce ‖ ct)。空串原样返回；
// 缺钥报 ErrNoKey（fail-fast，不透传明文入库）。
func Encrypt(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	r := getRing()
	if r == nil {
		return "", ErrNoKey
	}
	return r.Seal([]byte(plaintext))
}

// Decrypt 解密敏感字段（读旧写新，失败一律原样透传，读路径不报错）：
//   - "v1:" 标准密文走钥环 Open（primary → 历史钥按序）；
//   - 存量无前缀密文（base64(nonce‖ct)）补 "v1:" 后解封——负载与 v1 逐字节兼容；
//   - 仍是旧明文（加密上线前入库的行）/ 解不出的值原样透传，编辑保存后升级为 v1。
func Decrypt(ciphertext string) (string, error) {
	if ciphertext == "" {
		return "", nil
	}
	r := getRing()
	if r == nil {
		// 未配置密钥：只读透传，旧明文行维持可读（Encrypt 侧已改 fail-fast）
		return ciphertext, nil
	}
	ct := ciphertext
	if !strings.Contains(ct, ":") {
		ct = secretx.VersionV1 + ":" + ct
	}
	plain, err := r.Open(ct)
	if err != nil {
		// 旧明文数据或解不出的值：原样透传（与旧版手搓语义一致）
		return ciphertext, nil
	}
	return string(plain), nil
}

// Mask 对敏感字符串脱敏：保留首 2 个字符和末 2 个字符，中间替换为 ****。
// 按 rune 计数——按字节切片会把中文/emoji 凭证腰斩成非法 UTF-8（日志/前端
// 回显出现乱码），ASCII 行为与旧实现逐字节一致。
func Mask(secret string) string {
	if secret == "" {
		return ""
	}
	r := []rune(secret)
	if len(r) <= 4 {
		return "****"
	}
	return string(r[:2]) + "****" + string(r[len(r)-2:])
}
