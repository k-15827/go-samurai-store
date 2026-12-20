package handler

import (
	"database/sql"
	"log"
	"net/http"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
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

// 会員編集のリクエスト
type UserUpdateRequest struct {
	Name  string `json:"name" binding:"required"`
	Email string `json:"email" binding:"required,email"`
}

// パスワード変更のリクエスト
type PasswordUpdateRequest struct {
	OldPassword string `json:"oldPassword" binding:"required"`
	NewPassword string `json:"newPassword" binding:"required"`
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

func UpdateUserHandler(c *gin.Context) {
	// JWTトークン（Cookie）から認証済みユーザーを特定する処理
	userClaims, exists := c.Get("user")
	if !exists {
		log.Println("UpdateUserHandler: ユーザー情報がコンテキストにありません")
		c.JSON(http.StatusBadRequest, gin.H{"error": "認証が必要です"})
		return
	}

	// 型アサーションを使って、インターフェース型（any / interface{}）として入っている値を
	// 具体的なポインタ型 *JWTCustomClaims に取り出す
	claims, ok := userClaims.(*JWTCustomClaims)
	if !ok {
		log.Println("UpdateUserHandler: ユーザー情報の型アサーションに失敗しました")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}
	userID := claims.UserID

	var req UserUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("会員編集リクエストのバインドエラー: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "入力内容が正しくありません"})
		return
	}

	emailPattern := regexp.MustCompile(`^[a-zA-Z0-9.]+@[a-zA-Z0-9.]+$`)
	if !emailPattern.MatchString(req.Email) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "正しいメールアドレスの形式で入力してください"})
		return
	}

	db := database.GetDB()
	var count int
	err := db.QueryRow("SELECT COUNT(*) FROM users WHERE email = ? AND id != ?", req.Email, userID).Scan(&count)
	if err != nil {
		log.Printf("メールアドレス重複チェックエラー (更新時): %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}
	if count > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "このメールアドレスは既に登録されています"})
		return
	}

	updateQuery := "UPDATE users SET name = ?, email = ? WHERE id = ?"
	_, err = db.Exec(updateQuery, req.Name, req.Email, userID)
	if err != nil {
		log.Printf("会員情報更新エラー (UserID=%d): %v", userID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	// データベースを更新してもトークンの中身は自動的に変わらないため、
	// JWTトークンがそのままでは「画面上の表示は古い名前のまま」という不整合が起きる
	expirationTime := time.Now().Add(1 * time.Hour)
	newClaims := &JWTCustomClaims{
		UserID:  userID,
		Name:    req.Name,
		Email:   req.Email,
		IsAdmin: claims.IsAdmin,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expirationTime),
			IssuedAt:  jwt.NewNumericDate(time.Now()), // 発行日を更新する
		},
	}
	newToken := jwt.NewWithClaims(jwt.SigningMethodHS256, newClaims)

	// JTWトークンに署名
	newTokenString, err := newToken.SignedString(JWTSecret)
	if err != nil {
		// DB更新は成功しているため、エラーログだけ出して後続処理は続ける
		log.Printf("JWT署名エラー（更新時）: %v", err)
	}

	if newTokenString != "" {
		c.SetCookie(
			AuthTokenCookieName, // クッキー名（auth.goファイルで定義した定数）
			newTokenString,      // 新しいJWTトークンの文字列
			3600,                // 有効期限 (秒)
			"/",                 // パス
			"",                  // ドメイン
			false,               // 暗号化通信（HTTPS）のみを許可するかどうか（本番環境ではtrue）
			true,                // JavaScriptからのアクセスを禁止するHttpOnly属性を付与するかどうか
		)
	}

	c.JSON(http.StatusOK, gin.H{"message": "会員情報を編集しました"})
}

func UpdatePasswordHandler(c *gin.Context) {
	userClaims, exists := c.Get("user")
	if !exists {
		log.Println("UpdatePasswordHandler: ユーザー情報がコンテキストにありません")
		c.JSON(http.StatusUnauthorized, gin.H{"error": "認証が必要です"})
		return
	}
	claims, ok := userClaims.(*JWTCustomClaims)
	if !ok {
		log.Println("UpdatePasswordHandler: ユーザー情報の型アサーションに失敗しました")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}
	userID := claims.UserID

	var req PasswordUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("パスワード変更リクエストのバインドエラー: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "入力内容が正しくありません"})
		return
	}

	if len(req.NewPassword) < 8 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "パスワードは8文字以上で入力してください"})
		return
	}

	db := database.GetDB()
	var currentPasswordHash string
	// ユーザーIDから現在のパスワードを取得
	err := db.QueryRow("SELECT password FROM users WHERE id = ?", userID).Scan(&currentPasswordHash)
	if err != nil {
		if err == sql.ErrNoRows {
			log.Printf("パスワード変更エラー: ユーザーが見つかりません（UserID=%d）", userID)
			c.JSON(http.StatusNotFound, gin.H{"error": "ユーザー情報が見つかりません"})
		} else {
			log.Printf("現在のパスワード取得エラー（UserID=%d）: %v", userID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		}
		return
	}

	// 現在のパスワードが正しいか判定
	err = bcrypt.CompareHashAndPassword([]byte(currentPasswordHash), []byte(req.OldPassword))
	if err != nil {
		log.Printf("パスワード変更失敗（現在のパスワード不一致）: UserID=%d", userID)
		c.JSON(http.StatusBadRequest, gin.H{"error": "現在のパスワードが正しくありません"})
		return
	}

	newPasswordHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("新しいパスワードのハッシュ化エラー（UserID=%d）: %v", userID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}
	updateQuery := "UPDATE users SET password = ? WHERE id = ?"
	_, err = db.Exec(updateQuery, string(newPasswordHash), userID)
	if err != nil {
		log.Printf("パスワード更新エラー（UserID=%d）: %v", userID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "パスワードを変更しました"})
}
