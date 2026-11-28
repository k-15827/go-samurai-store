package database

import (
	"database/sql"
	"log"
	"os"

	// mysqlドライバーの初期化
	// メモリ上にmysqlという名で登録
	// sql.Open("mysql", dsn) が呼ばれたとき、同じメモリ上のマップから "mysql" をキーにして検索し、対応するドライバーを取り出す
	_ "github.com/go-sql-driver/mysql"
)

var db *sql.DB

func InitDB() {
	// DB_DSN: 「誰が、どのパスワードで、どこの、どのデータベース」に接続するか
	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		log.Fatal("エラー: 環境DB_DSNが設定されていません")
	}

	// 「どのドライバー（翻訳機）を使うか」を選ぶため
	conn, err := sql.Open("mysql", dsn)
	if err != nil {
		log.Fatalf("データベースへの接続準備に失敗しました: %v", err)
	}

	err = conn.Ping()
	if err != nil {
		log.Fatalf("データベースの接続に失敗しました: %v", err)
	}

	log.Println("データベースへの接続に成功しました！")

	// 接続まで成功したらグローバル変数に保存
	db = conn
}

/*
**
APIのリクエストが来るたびに毎回接続し直すのではなく、
一度確立した接続を使い回すことが可能
*/
func GetDB() *sql.DB {
	if db == nil {
		log.Fatal("データベースが初期化されていません")
	}
	return db
}
