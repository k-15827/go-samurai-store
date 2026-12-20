package handler

import (
	"database/sql"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/k-15827/go-samurai-store/backend/internal/database"
)

/*
*
お気に入り一覧取得
*/
func ListFavoritesHandler(c *gin.Context) {
	// コンテキストからログインユーザーIDを取得する
	userClaims, exists := c.Get("user")
	if !exists {
		log.Println("CreateCheckoutSessionHandler: ユーザー情報がコンテキストにありません")
		c.JSON(http.StatusUnauthorized, gin.H{"error": "認証が必要です"})
		return
	}

	claims, ok := userClaims.(*JWTCustomClaims)
	if !ok {
		log.Println("CreateCheckoutSessionHandler: ユーザー情報の型アサーションに失敗しました")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}
	userID := claims.UserID

	// favoritesテーブルとproductsテーブルを結合（JOIN）し、
	// ユーザーがお気に入りに登録した商品情報を取得する
	query := `
		SELECT
			p.id,
			p.name,
			p.price,
			p.image_url
		FROM favorites AS f
		LEFT JOIN products AS p ON f.product_id = p.id
		WHERE f.user_id = ?
	`
	db := database.GetDB()

	rows, err := db.Query(query, userID)
	if err != nil {
		log.Printf("お気に入り一覧取得エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	defer rows.Close()
	favorites := []ProductListItem{}

	for rows.Next() {
		var f ProductListItem
		var imageUrl sql.NullString

		if err := rows.Scan(&f.ID, &f.Name, &f.Price, &imageUrl); err != nil {
			log.Printf("お気に入り一覧スキャンエラー: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
			return
		}
		if imageUrl.Valid {
			f.ImageURL = &imageUrl.String
		}
		favorites = append(favorites, f)
	}

	if err = rows.Err(); err != nil {
		log.Printf("お気に入り一覧取得中の行エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	c.JSON(http.StatusOK, favorites)
}

/*
*
お気に入りを追加する
*/
func AddFavoriteHandler(c *gin.Context) {
	userClaims, exists := c.Get("user")
	if !exists {
		log.Println("ListFavoritesHandler: ユーザー情報がコンテキストにありません")
		c.JSON(http.StatusBadRequest, gin.H{"error": "認証が必要です"})
		return
	}

	claims, ok := userClaims.(*JWTCustomClaims)
	if !ok {
		log.Println("ListFavoritesHandler: ユーザー情報の型アサーションに失敗しました")
	}
	userID := claims.UserID

	req := map[string]int{}

	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("リクエストボディバインドエラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}
	reqProductId := req["productId"]

	db := database.GetDB()
	checkQuery := `
		SELECT COUNT(*) FROM favorites
		WHERE product_id = ? AND user_id = ?
	`
	var count int
	err := db.QueryRow(checkQuery, reqProductId, userID).Scan(&count)
	if err != nil {
		log.Printf("お気に入り重複チェックSQL実行エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}
	if count > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "この商品は既にお気に入り登録されています"})
		return
	}

	insertQuery := `
		INSERT INTO favorites (product_id, user_id, created_at)
		VALUES (?, ?, ?)
	`
	_, err = db.Exec(insertQuery, reqProductId, userID, time.Now())

	if err != nil {
		log.Printf("お気に入り登録エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "お気に入り登録が完了しました"})
}

/*
*
特定の商品がお気に入りに登録済みかどうか
*/
func GetFavoriteStatusHandler(c *gin.Context) {
	// コンテキストからログインユーザーIDを取得する
	userClaims, exists := c.Get("user")
	if !exists {
		log.Println("GetFavoriteStatusHandler: ユーザー情報がコンテキストにありません")
		c.JSON(http.StatusBadRequest, gin.H{"error": "認証が必要です"})
		return
	}

	claims, ok := userClaims.(*JWTCustomClaims)
	if !ok {
		log.Println("GetFavoriteStatusHandler: ユーザー情報の型アサーションに失敗しました")
		c.JSON(http.StatusBadRequest, gin.H{"error": "認証情報が正しくありません"})
		return
	}
	userID := claims.UserID

	// パスパラメータからproductIdを取得する
	productId := c.Param("productId")

	query := `
		SELECT COUNT(*) 
		FROM favorites 
		WHERE product_id = ? AND user_id = ?
	`

	db := database.GetDB()
	var count int
	err := db.QueryRow(query, productId, userID).Scan(&count)
	if err != nil {
		log.Printf("お気に入り登録対象のデータ取得エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}
	type res struct {
		isFavorite bool
	}
	responce := res{isFavorite: count > 0}
	if responce.isFavorite {
		log.Println("既にお気に入りに登録済みです")
	}

	c.JSON(http.StatusBadRequest, responce)
}

/*
お気に入りから削除
*/
func RemoveFavoriteHandler(c *gin.Context) {
	userClaims, exists := c.Get("user")
	if !exists {
		log.Println("RemoveFavoriteHandler: ユーザー情報がコンテキストにありません")
		c.JSON(http.StatusBadRequest, gin.H{"error": "認証が必要です。"})
		return
	}

	claims, ok := userClaims.(*JWTCustomClaims)
	if !ok {
		log.Println("RemoveFavoriteHandler: ユーザー情報の型アサーションに失敗しました")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	userID := claims.UserID
	reqProductId := c.Param("productId")

	db := database.GetDB()

	query := `
		SELECT COUNT(*) 
		FROM favorites
		WHERE product_id = ? AND user_id = ?
	`

	var count int
	err := db.QueryRow(query, reqProductId, userID).Scan(&count)
	if err != nil {
		log.Printf("お気に入り解除対象商品取得エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	if count == 0 {
		log.Printf("お気に入りに登録されていません（ProductID=%v, UserID=%v）", reqProductId, userID)
		c.JSON(http.StatusBadRequest, gin.H{"error": "お気に入りに登録されていません"})
		return
	}

	deleteQuery := `
		DELETE FROM favorites WHERE product_id = ? AND user_id = ?
	`

	_, err = db.Exec(deleteQuery, reqProductId, userID)
	if err != nil {
		log.Printf("お気に入り削除エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "お気に入りを解除しました"})
}
