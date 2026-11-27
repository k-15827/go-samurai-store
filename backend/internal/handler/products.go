package handler

import (
	"database/sql"
	"log"
	"math"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/k-15827/go-samurai-store/backend/internal/database"
)

// json:"..."というタグをつけて、Goプログラムでは大文字で扱いつつ、
// JSONレスポンスでは小文字にするなどできる
type Product struct {
	ID       int     `json:"id"`
	Name     string  `json:"name"`
	Price    int     `json:"price"`
	ImageURL *string `json:"image_url"` //NULL許容
}

type Pagination struct {
	CurrentPage int `json:"currentPage"`
	PerPage     int `json:"perPage"`
	TotalItems  int `json:"totalItems"`
	TotalPages  int `json:"totalPages"`
}

type ProductsPageData struct {
	Products   []Product  `json:"products"`
	Pagination Pagination `json:"pagination"`
}

func GetProductsHandler(c *gin.Context) {
	// クエリパラメータからページ番号を取得
	pageStr := c.DefaultQuery("page", "1")
	page, err := strconv.Atoi(pageStr)
	// 存在しない、または不正な値の場合はデフォルトで1を設定する
	if err != nil || page < 1 {
		page = 1
	}

	perPageStr := c.DefaultQuery("perPage", "16")
	perPage, err := strconv.Atoi(perPageStr)
	if err != nil || perPage < 1 {
		perPage = 16
	}

	db := database.GetDB()

	var totalItems int
	countQuery := "SELECT COUNT(*) FROM products"
	err = db.QueryRow(countQuery).Scan(&totalItems)
	if err != nil {
		log.Printf("商品総数の取得エラー: %v", err)
		// エラーコード500
		// gin.H は map[string]any の別名（ショートカット）で、サクッとJSONオブジェクトを作るための便利な型
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	totalPages := int(math.Ceil(float64(totalItems) / float64(perPage)))
	offset := (page - 1) * perPage

	query := `
						SELECT
							id,
							name,
							price,
							image_url
						FROM products
						LIMIT ? OFFSET ?
					`
	rows, err := db.Query(query, perPage, offset)
	if err != nil {
		log.Printf("商品一覧の取得エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	defer rows.Close()

	products := []Product{}

	for rows.Next() {
		var p Product

		var imageUrl sql.NullString

		if err := rows.Scan(&p.ID, &p.Name, &p.Price, &p.ImageURL); err != nil {
			log.Printf("商品データのスキャンエラー: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
			return
		}

		// imageUrlがNULL出ない場合にのみ、Product構造改のImageURLフィールドに値セット
		if imageUrl.Valid {
			p.ImageURL = &imageUrl.String
		}
		products = append(products, p)
	}

	if err = rows.Err(); err != nil {
		log.Printf("商品一覧データ取得中の行エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	pagination := Pagination{
		CurrentPage: page,
		PerPage:     perPage,
		TotalItems:  totalItems,
		TotalPages:  totalPages,
	}

	// 最終的なレスポンスの形にまとめる
	response := ProductsPageData{
		Products:   products,
		Pagination: pagination,
	}

	c.JSON(http.StatusOK, response)
}
