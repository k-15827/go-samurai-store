package middleware

import (
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/k-15827/go-samurai-store/backend/internal/handler"
)

func AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// HTTPリクエストのクッキーに保存されたJWTトークンを取得する
		tokenString, err := c.Cookie(handler.AuthTokenCookieName)

		if err != nil {
			log.Println("認証ミドルウェア: クッキーがありません")
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "認証が必要です"})
			return
		}

		// 関数を使用してJWTトークンを検証
		claims, err := handler.VerifyToken(tokenString)

		if err != nil {
			log.Printf("認証ミドルウェア: トークンが無効です: %v", err)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "認証トークンが無効です"})
			return
		}

		// ユーザー情報をHTTPリクエストのコンテキストに保存する
		// （後続のミドルウェア関数またはハンドラ関数がc.Get("user")で取得できるようにする）
		c.Set("user", claims)

		// main.goで定義された次のミドルウェア関数またはハンドラ関数を実行する
		c.Next()
	}
}

func AdminAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		userClaims, exists := c.Get("user")

		if !exists {
			log.Println("管理者権限ミドルウェア: ユーザー情報がコンテキストに存在しません")
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "認証が必要です"})
			return
		}

		// c.Getではany型が入ってくるため、構造体の型にして取り出す
		claims, ok := userClaims.(*handler.JWTCustomClaims)
		if !ok || !claims.IsAdmin {
			log.Printf("管理者権限ミドルウェア: 権限がありません（IsAdmin=%v）", claims.IsAdmin)
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "アクセス権限がありません"})
			return
		}

		c.Next()
	}
}
