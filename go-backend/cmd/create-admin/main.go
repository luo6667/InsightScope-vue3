package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"golang.org/x/term"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"insightscope/go-backend/internal/auth"
	"insightscope/go-backend/internal/data"
)

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func main() {
	username := flag.String("username", "admin", "登录名，3–32 位英文、数字、下划线或连字符")
	name := flag.String("name", "管理员", "显示名称")
	flag.Parse()
	if !auth.ValidUsername(*username) || strings.TrimSpace(*name) == "" || len([]rune(*name)) > 100 {
		log.Fatal("账号或显示名称不合法")
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		log.Fatal("请在终端中交互运行，此命令不会从参数读取密码")
	}
	fmt.Fprint(os.Stderr, "设置管理员密码（12–72 字节）：")
	password, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		log.Fatal(err)
	}
	hash, err := auth.HashPassword(string(password))
	if err != nil {
		log.Fatal(err)
	}
	dsn := (&mysqlDriver.Config{User: env("MYSQL_USER", "root"), Passwd: env("MYSQL_PASSWORD", "1234"), Net: "tcp",
		Addr: env("MYSQL_HOST", "127.0.0.1") + ":" + env("MYSQL_PORT", "3306"), DBName: env("MYSQL_DATABASE", "plfx"),
		ParseTime: true, Params: map[string]string{"charset": "utf8mb4"}}).FormatDSN()
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatal("MySQL connection failed: ", err)
	}
	if !db.Migrator().HasTable("users") {
		log.Fatal("请先运行 go run ./cmd/migrate")
	}
	var count int64
	if err := db.Model(&data.User{}).Where("role = ?", "admin").Count(&count).Error; err != nil {
		log.Fatal(err)
	}
	if count > 0 {
		log.Fatal("管理员已存在；请在系统内管理账号")
	}
	user := data.User{Username: *username, DisplayName: strings.TrimSpace(*name), PasswordHash: hash, Role: "admin", Active: true}
	if err := db.Create(&user).Error; err != nil {
		log.Fatal(err)
	}
	fmt.Println("管理员创建成功：", user.Username)
}
