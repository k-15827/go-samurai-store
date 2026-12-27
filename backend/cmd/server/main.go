package main

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/mysql"

	// _ を付けたブランクインポートの場合、
	// パッケージ内の関数は直接使わないが、初期化処理（init関数）だけは実行したい
	_ "github.com/golang-migrate/migrate/v4/source/file"

	"github.com/k-15827/go-samurai-store/backend/internal/database"
	"github.com/k-15827/go-samurai-store/backend/internal/handler"
	"github.com/k-15827/go-samurai-store/backend/internal/middleware"
)

func main() {
	if os.Getenv("JWT_SECRET") == "" {
		log.Fatal("エラー: 環境変数JWT_SECRETが設定されていません")
	}

	runMigration()

	// db接続初期化
	database.InitDB()

	// Ginのデフォルトルーターを作成
	// Ginの機能を使うための「ルーター（サーバーの司令塔）」
	// アクセスログの出力など便利な機能があらかじめセットされた状態で作成
	router := gin.Default()

	frontendOrigin := os.Getenv("FRONTEND_BASE_URL")
	if frontendOrigin == "" {
		frontendOrigin = "http://localhost:3000"
	}

	// CORSの設定
	// ここに設定した処理は、APIへのすべてのリクエストに対して共通で実行
	router.Use(cors.New(cors.Config{
		// 許可するオリジン（フロントエンドが動いている場所）
		AllowOrigins: []string{frontendOrigin},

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

		// product.goはhandlerパッケージだから、handler.GetProductsHandler()となる
		api.GET("/products", handler.GetProductsHandler)
		api.GET("/products/:id", handler.GetProductByIDHandler)
		api.GET("/home", handler.GetHomePageProductsHandler)
		api.GET("/products/:id/reviews", handler.GetReviewsHandler)

		api.POST("/users", handler.RegisterUserHandler)
		api.POST("/inquiries", handler.CreateInquiryHandler)
		api.POST("/orders/webhook", handler.StripeWebhookHandler)

		// 共通のURLパス（プレフィックス）や共通のミドルウェア（認証・ログなどの前処理）を
		// まとめて適用するためのルートのかたまり（RouterGroup）
		auth := api.Group("/auth")
		{
			auth.POST("/login", handler.LoginHandler)
			auth.POST("logout", handler.LogoutHandler)
		}

		// 認証が必要なルートグループ
		// これらのルートは、先にミドルウェア関数AuthMiddlewareが実行される
		authorized := api.Group("/")
		authorized.Use(middleware.AuthMiddleware())
		{
			authorized.GET("/users/me", handler.GetUserMeHandler)
			authorized.PUT("/users", handler.UpdateUserHandler)
			authorized.PUT("/users/password", handler.UpdatePasswordHandler)

			authorized.POST("/orders/checkout", handler.CreateCheckoutSessionHandler)
			authorized.GET("/orders", handler.GetOrdersHandler)

			authorized.POST("/products/:id/reviews", handler.CreateReviewHandler)
			authorized.GET("/favorites", handler.ListFavoritesHandler)
			authorized.GET("/favorites/:productId", handler.ListFavoritesHandler)
			authorized.POST("/favorites", handler.AddFavoriteHandler)
			authorized.DELETE("/favorites/:productId", handler.RemoveFavoriteHandler)
		}

		// 管理者権限が必要なルートグループ
		// これらのルートは、先にミドルウェア関数AuthMiddlewareとAdminAuthMiddlewareが実行される
		admin := api.Group("/")
		admin.Use(middleware.AuthMiddleware())
		admin.Use(middleware.AdminAuthMiddleware())
		{
			// 管理者権限が必要なルートを追加
			admin.POST("/products", handler.AdminCreateProductHandler)
			admin.PUT("/products/:id", handler.AdminUpdateProductsHandler)
			admin.DELETE("/products/:id", handler.AdminDeleteProductHandler)
			admin.GET("/inquiries", handler.ListInquiriesHandler)
		}
	}

	// コンテナがリッスン（接続待機）すべきポート番号が
	// 環境変数PORTとして自動的に渡される
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("Ginサーバーをポート%sで起動します", port)
	router.Run(":" + port)
}

func runMigration() {
	dbUser := os.Getenv("DB_USER")
	dbPass := os.Getenv("DB_PASSWORD")
	dbName := os.Getenv("DB_NAME")
	dbSocketPath := os.Getenv("DB_SOCKET_PATH")

	// Data Source Name：データソース名
	// DBに接続するために必要な情報を1本の文字列にまとめたもの
	var dsn string
	if dbSocketPath != "" {
		dsn = fmt.Sprintf("%s:%s@unix(%s)/%s?charset=utf8mb4&parseTime=true&loc=Local&multiStatements=true",
			dbUser, dbPass, dbSocketPath, dbName)
	} else {
		// 開発環境では.envファイルから環境変数DB_DSNを直接読み込む
		dsn = os.Getenv("DB_DSN")
		if dsn == "" {
			log.Fatal("エラー: 環境変数DB_DSN（開発環境）かDB_SOCKET_PATH（本番環境）のいずれかを設定してください")
		}
	}

	log.Println("マイグレーションを開始します...")

	// Go標準の機能を使ってデータベースへの接続を確立し、通信できるか⓵
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		log.Fatalf("データベースへの接続準備に失敗しました: %v", err)
	}

	defer db.Close()

	// Go標準の機能を使ってデータベースへの接続を確立し、通信できるか②
	err = db.Ping()
	if err != nil {
		log.Fatalf("データベースへの接続に失敗しました: %v", err)
	}

	// マイグレーション用のデータベースドライバーの作成
	// DB情報をマイグレーションツールが利用できる形（ドライバー）に変換
	// データベースドライバー：Goの命令をMySQLが理解できる通信形式に翻訳する
	driver, err := mysql.WithInstance(db, &mysql.Config{})
	if err != nil {
		log.Fatalf("マイグレーション用のデータベースドライバーの作成に失敗しました: %v", err)
	}

	// マイグレーションのソースの場所を指定
	// Dockerfile.devのWORKDIRからの相対パス
	sourceURL := "file://db/migrations"

	// SQLファイルが置いてある場所とDB接続情報をセットして、マイグレーション実行の準備
	m, err := migrate.NewWithDatabaseInstance(sourceURL, "mysql", driver)
	if err != nil {
		log.Fatalf("マイグレーションのセットアップに失敗しました: %v", err)
	}

	// m.Up()でマイグレーション実行
	// でに最新の状態である場合に返されるmigrate.ErrNoChangeというエラーは、実質的なエラーではないため無視する
	if err := m.Up(); err != migrate.ErrNoChange {
		log.Fatalf("マイグレーションに失敗しました: %v", err)
	}

	log.Println("マイグレーションに成功しました！")
}
