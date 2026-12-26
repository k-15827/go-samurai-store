package handler

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/k-15827/go-samurai-store/backend/internal/database"
	"golang.org/x/crypto/bcrypt"
)

type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

type userForAuth struct {
	ID       int
	Name     string
	Email    string
	Password string
	IsAdmin  bool
}

// JWTトークンに含めるクレーム（Payload）
type JWTCustomClaims struct {
	UserID               int    `json:"userId"`
	Name                 string `json:"name"`
	Email                string `json:"email"`
	IsAdmin              bool   `json:"isAdmin"`
	jwt.RegisteredClaims        // 標準クレーム（iss, exp, iatなど）を埋め込む
}

// 秘密鍵を環境変数から取得
var JWTSecret = []byte(os.Getenv("JWT_SECRET"))

var Domain = os.Getenv("COOKIE_DOMAIN")

// 環境変数APP_ENVがproduction（本番環境）のとき
// 開発環境ではHTTP, 本番環境ではHTTPS
var IsSecure = os.Getenv("APP_ENV") == "production"

// ブラウザのクッキーに保存する際のクッキー名
const AuthTokenCookieName = "authToken"

func VerifyToken(tokenString string) (*JWTCustomClaims, error) {
	// 関数ParseWithClaimsを使ってJWTトークンをパース・署名検証
	// 結果のクレームをJWTCustomClaims構造体にマッピング
	token, err := jwt.ParseWithClaims(tokenString, &JWTCustomClaims{}, func(token *jwt.Token) (any, error) {
		// 署名方法がHS256であることを確認する
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("予期しない署名方法です")
		}

		// ParseWithClaimsに署名検証のために秘密鍵を返す
		return JWTSecret, nil
	})

	if err != nil {
		log.Printf("トークン検証エラー: %v", err)
		return nil, err
	}

	if claims, ok := token.Claims.(*JWTCustomClaims); ok && token.Valid {
		return claims, nil
	} else {
		return nil, errors.New("無効なトークンです")
	}
}

func LoginHandler(c *gin.Context) {
	var req LoginRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("ログインリクエストのバインドエラー: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "メールアドレスまたはパスワードが正しくありません"})
		return
	}

	db := database.GetDB()
	var user userForAuth
	query := `
		SELECT
			id, name, email, password, is_admin
		FROM users
		WHERE email = ? AND enabled = TRUE 
	`
	err := db.QueryRow(query, req.Email).Scan(
		&user.ID, &user.Name, &user.Email, &user.Password, &user.IsAdmin,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			log.Printf("ログイン失敗 (ユーザーが見つからないか無効): email=%s", req.Email)
		} else {
			log.Printf("ユーザー検索エラー: %v", err)
		}
		c.JSON(http.StatusUnauthorized, gin.H{"error": "メールアドレスまたはパスワードが違います"})
		return
	}

	// パスワード検証
	err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password))
	if err != nil {
		log.Printf("ログイン失敗 (パスワード不一致): email=%s", req.Email)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "メールアドレスとパスワードが違います"})
		return
	}

	expirationTime := time.Now().Add(1 * time.Hour)
	claims := &JWTCustomClaims{
		UserID:  user.ID,
		Name:    user.Name,
		Email:   user.Email,
		IsAdmin: user.IsAdmin,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expirationTime),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	// トークン生成
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	// JWTトークンに署名する
	tokenString, err := token.SignedString(JWTSecret)
	if err != nil {
		log.Printf("JWT署名エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	c.SetCookie(
		AuthTokenCookieName, // クッキー名
		tokenString,         // JWTトークンの文字列
		3600,                // 有効期限（秒）
		"/",                 // パス
		Domain,              // ドメイン
		IsSecure,            // 暗号化通信(HTTPS)のみを許可するか
		true,                // JavaScriptからのアクセスを禁止するHttpOnly属性を付与するか(HttpOnly属性)
	)

	c.JSON(http.StatusOK, gin.H{"message": "ログイン成功", "isAdmin": user.IsAdmin})
}

// ログアウト処理
func LogoutHandler(c *gin.Context) {
	// クッキーの有効期限を過去に設定することで削除する
	c.SetCookie(
		AuthTokenCookieName,
		"", // クッキー名は空文字列
		-1, // 有効期限を過去に設定
		"/",
		Domain,
		IsSecure,
		true,
	)

	// フロントエンドのURLにリダイレクトさせる
	// クエリパラメーターで付与し、ログアウトを通知
	c.Redirect(http.StatusFound, "/?logged-out=1")
}
