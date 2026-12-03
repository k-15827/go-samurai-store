package handler

import (
	"log"
	"net/http"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/k-15827/go-samurai-store/backend/internal/database"
)

type Inquiry struct {
	ID        int       `json:"id" binding:"required"`
	Name      string    `json:"name" binding:"required"`
	Email     string    `json:"email" binding:"required,email"`
	Message   string    `json:"message" binding:"required"`
	CreatedAt time.Time `json:"created_at"`
}

type InquiriesRequest struct {
	Name    string `json:"name" binding:"required"`
	Email   string `json:"email" binding:"required,email"`
	Message string `json:"message" binding:"required"`
}

// お問い合わせ情報を新規登録する
func CreateInquiryHandler(c *gin.Context) {
	var req InquiriesRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("リクエストボディバインドエラー: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "入力内容が正しくありません"})
		return
	}

	// メールアドレス形式エラー
	emailPattern := regexp.MustCompile(`^[a-zA-Z0-9.]+@[a-zA-Z0-9.]+$`)
	if !emailPattern.MatchString(req.Email) {
		log.Printf("メールアドレス形式エラー")
		c.JSON(http.StatusBadRequest, gin.H{"error": "正しいメールアドレスの形式で入力してください"})
		return
	}

	// inquiry insert
	db := database.GetDB()
	insertQuery := `
		INSERT INTO inquiries (name, email, message)
		VALUES (?, ?, ?)
	`
	_, err := db.Exec(insertQuery, req.Name, req.Email, req.Message)
	if err != nil {
		log.Printf("お問い合わせ登録エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "お問い合わせが送信されました"})
}

// お問い合わせ一覧を取得する
func ListInquiriesHandler(c *gin.Context) {
	db := database.GetDB()

	query := `
		SELECT id, name, email, message, created_at 
		FROM inquiries 
		ORDER BY created_at DESC
	`
	rows, err := db.Query(query)
	if err != nil {
		log.Printf("お問い合わせ取得エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	var inquiries []Inquiry
	for rows.Next() {
		var i Inquiry
		if err := rows.Scan(&i.ID, &i.Name, &i.Email, &i.Message, &i.CreatedAt); err != nil {
			log.Printf("お問い合わせスキャンエラー: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
			return
		}

		defer rows.Close()

		inquiries = append(inquiries, i)
	}

	if rows.Err() != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	c.JSON(http.StatusOK, inquiries)
}
