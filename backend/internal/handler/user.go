package handler

import (
	"log"
	"net/http"
	"regexp"

	"github.com/gin-gonic/gin"
	"github.com/k-15827/go-samurai-store/backend/internal/database"
	"golang.org/x/crypto/bcrypt"
)

// binding:"required"で必須項目にする
// requiredは「ゼロ値（数値の0や、真偽値のfalse）でないこと」をチェック
//
//	intやboolで注意が必要
//		そのため、「在庫数：0」や「メルマガ購読：いいえ（false）」といった有効な値であっても、
//		未入力とみなされてエラー
//	→これを防ぐには、フィールドの型をポインタ型（*intや*bool）にするなどの工夫が必要
type UserRegisterRequest struct {
	Name     string `json:"name" binding:"required"`
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

// 会員情報レスポンス
type UserMeResponse struct {
	UserID  int    `json:"userId"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	IsAdmin bool   `json:"isAdmin"`
}

func RegisterUserHandler(c *gin.Context) {
	var req UserRegisterRequest

	// 送られてきたJSONデータをGoの構造体に変換できる
	// binding: requiredをつけておくとバリデーションを行ってくれる
	// ここでHTTPリクエストボディ（JSON）を読み込み、
	// &req（req のメモリアドレス） にデータを詰め込む。
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("HTTPリクエストボディのバインドエラー: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "入力内容が正しくありません"})
		return
	}

	// regexpパッケージ（正規表現）
	emailPattern := regexp.MustCompile(`^[a-zA-Z0-9.]+@[a-zA-Z0-9.]+$`)
	if !emailPattern.MatchString(req.Email) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "正しいメールアドレスの形式で入力してください"})
		return
	}

	if len(req.Password) < 8 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "パスワードは8文字以上で入力してください"})
		return
	}

	db := database.GetDB()
	var count int
	err := db.QueryRow("SELECT COUNT(*) FROM users WHERE email = ?", req.Email).Scan(&count)
	if err != nil {
		log.Printf("メールアドレス重複チェックSQL実行エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}
	if count > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "このメールアドレスは既に登録されています"})
		return
	}

	// bcrypt.DefaultCost は、パスワードをハッシュ化するときの「計算の重さ（コスト・ストレッチング回数）」の「標準的・推奨のコスト値」
	// ハッシュが速すぎると攻撃者が総当たり（ブルートフォース）できてしまう
	// 重すぎるとCPU不可になる
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("パスワードハッシュ化エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	insertQuery := `
		INSERT INTO users (name, email, password, is_admin, enabled)
		VALUES (?, ?, ?, false, true)
	`
	// データの登録・更新・削除など、結果セット（行データ）が返ってこないSQLを実行する場合は、db.Exec()メソッド
	_, err = db.Exec(insertQuery, req.Name, req.Email, string(hashedPassword))
	if err != nil {
		log.Printf("ユーザー登録エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "会員登録が完了しました"})
}

func GetUserMeHandler(c *gin.Context) {
	userClaims, exists := c.Get("user")
	if !exists {
		log.Println("GetUserMeHandler: コンテキストにユーザー情報が見つかりません")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	claims, ok := userClaims.(*JWTCustomClaims)
	if !ok {
		log.Println("GetUserMeHandler: ユーザー情報の型アサーションに失敗しました")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	responce := UserMeResponse{
		UserID:  claims.UserID,
		Name:    claims.Name,
		Email:   claims.Email,
		IsAdmin: claims.IsAdmin,
	}

	c.JSON(http.StatusOK, responce)
}
