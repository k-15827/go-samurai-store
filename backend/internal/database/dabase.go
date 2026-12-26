package database

import (
	"database/sql"
	"fmt"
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
	dbUser := os.Getenv("DB_USER")
	dbPass := os.Getenv("DB_PASSWORD")
	dbName := os.Getenv("DB_NAME")
	dbSocketPath := os.Getenv("DB_SOCKET_PATH")

	var dsn string
	if dbSocketPath != "" {
		// multiStatements=true
		// 複数のSQL文を一度に実行することを許可する
		dsn = fmt.Sprintf("%s:%s@unix(%s)/%s?charset=utf8mb4&parseTime=true&loc=Local",
			dbUser, dbPass, dbSocketPath, dbName)
	} else {
		// 開発環境では.envファイルから環境変数DB_DSNを直接読み込む
		dsn = os.Getenv("DB_DSN")
		if dsn == "" {
			log.Fatal("エラー: 環境変数DB_DSN（開発環境）またはDB_SOCKET_PATH（本番環境）が設定されていません")
		}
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
