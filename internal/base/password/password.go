// Package password 提供密码哈希与校验工具，禁止在生产环境使用明文密码比对。
package password

import (
	"strings"

	"golang.org/x/crypto/bcrypt"

	v1 "life-mall/api/v1"
)

const bcryptCost = 10

// Hash 生成 bcrypt 密码哈希（形如 $2a$10$...）。
func Hash(plain string) (string, error) {
	if strings.TrimSpace(plain) == "" {
		return "", v1.ErrPasswordIsInvalid
	}
	hashes, err := bcrypt.GenerateFromPassword([]byte(plain), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(hashes), nil
}

// IsBcryptHash 判断字符串是否为 bcrypt 哈希。
func IsBcryptHash(hash string) bool {
	return strings.HasPrefix(hash, "$2a$") ||
		strings.HasPrefix(hash, "$2b$") ||
		strings.HasPrefix(hash, "$2y$")
}

// Verify 校验明文密码与哈希是否匹配；非 bcrypt 哈希一律判定失败（禁止明文比对）。
func Verify(hash, plain string) bool {
	if plain == "" || !IsBcryptHash(hash) {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}
