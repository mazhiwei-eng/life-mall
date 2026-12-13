// Command genpwd 用于生成 bcrypt 密码哈希，便于为管理员 / 演示账号初始化密码。
//
// 用法：
//
//	go run ./cmd/genpwd -password 'YourStrongPass' -phone 13456789001
//
// 输出 bcrypt 哈希与可直接执行的 UPDATE SQL（密码禁止明文入库）。
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"life-mall/internal/base/password"
)

func main() {
	plain := flag.String("password", "", "明文密码（必填）")
	phone := flag.String("phone", "", "手机号（可选，用于打印 UPDATE SQL）")
	flag.Parse()

	if strings.TrimSpace(*plain) == "" {
		fmt.Fprintln(os.Stderr, "usage: go run ./cmd/genpwd -password 'YourStrongPass' [-phone 13456789001]")
		os.Exit(1)
	}

	hash, err := password.Hash(*plain)
	if err != nil {
		fmt.Fprintf(os.Stderr, "生成密码哈希失败: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("bcrypt hash:")
	fmt.Println(hash)

	if strings.TrimSpace(*phone) != "" {
		fmt.Println()
		fmt.Println("UPDATE SQL:")
		fmt.Printf("UPDATE tb_user SET password = '%s' WHERE phone = '%s';\n", hash, strings.TrimSpace(*phone))
	}
}
