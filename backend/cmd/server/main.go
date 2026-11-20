package main

import (
	"log"
	"net/http"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"github.com/k-15827/go-samurai-store/backend/internal/handler"
)

func main() {
	// Ginのデフォルトルーターを作成
	// Ginの機能を使うための「ルーター（サーバーの司令塔）」
	// アクセスログの出力など便利な機能があらかじめセットされた状態で作成
	router := gin.Default()

	// CORSの設定
	// ここに設定した処理は、APIへのすべてのリクエストに対して共通で実行
	router.Use(cors.New(cors.Config{
		// 許可するオリジン（フロントエンドが動いている場所）
		AllowOrigins: []string{"http://localhost:3000"},

		// 許可するHTTPメソッド
		// OPTIONS：ブラウザは、データを送信するPOSTなどの操作を行う際、
		// 実際にリクエストを送る前にリクエストを送っていいかサーバーに事前確認を行う
		// その事前確認でOPTIONSが使われる
		AllowMethods: []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},

		// 許可するヘッダー
		AllowHeaders: []string{"Content-Type"},

		// クッキーの送受信を許可（認証で使用）
		AllowCredentials: true,

		MaxAge: 12 * time.Hour,
	}))

	// /uploads/フォルダの内容を、URLパスの/uploads/で提供
	// DockerfileのWORKDIR[/app]から見た相対パス
	// router.StaticFS(...) ＝ 「そのフォルダの中身を、URLと紐づけて外に配信するGinの仕組み」
	// http.Dir("uploads") ＝ Dockerコンテナ内の作業ディレクトリ（/app）にあるuploadsフォルダ（/app/uploads）の中身を公開する
	router.StaticFS("/uploads", http.Dir("uploads"))

	api := router.Group("/api")
	{
		api.GET("/sample", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{
				"status":  "ok",
				"message": "Hello, World!",
			})
		})

		api.GET("/products", handler.GetProductsHandler)
	}

	log.Println("Ginサーバーをポート8080で起動します")
	router.Run(":8080")
}
