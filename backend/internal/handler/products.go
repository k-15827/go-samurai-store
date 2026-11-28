package handler

import (
	"database/sql"
	"fmt"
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
	// クエリパラメータ（?page=X）からページ番号を取得
	pageStr := c.DefaultQuery("page", "1")
	// string型 -> int型
	page, err := strconv.Atoi(pageStr)
	// 存在しない、または不正な値の場合はデフォルトで1を設定する
	if err != nil || page < 1 {
		page = 1
	}

	// クエリパラメータ（?perPage=X）から「1ページあたりの商品数」を取得する
	// クエリパラメータが存在しない、または不正な値の場合はデフォルトで16を設定する
	perPageStr := c.DefaultQuery("perPage", "16")
	perPage, err := strconv.Atoi(perPageStr)
	if err != nil || perPage < 1 {
		perPage = 16
	}

	sort := c.DefaultQuery("sort", "new")

	// 「priceAscなら価格が安い順」「newなら新着順」と決められた値（ホワイトリスト）のみを許可
	var orderByClause string
	switch sort {
	case "priceAsc":
		orderByClause = "ORDER BY price ASC"
	case "new":
		orderByClause = "ORDER BY created_at DESC"
	default:
		orderByClause = "ORDER BY created_at DESC"
	}

	keyword := c.DefaultQuery("keyword", "")

	// 検索条件
	var whereClause string
	var whereParams []any
	if keyword != "" {
		whereClause = "WHERE (name LIKE ? OR description LIKE ?)"
		likeKeyword := "%" + keyword + "%"
		whereParams = append(whereParams, likeKeyword, likeKeyword)
	}

	// SQLを実行するために、db := database.GetDB() と書いて、
	// すでに作られている *sql.DB を取り出しています。
	db := database.GetDB()

	var totalItems int
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM products %s", whereClause)
	// countQueryのSQLを実行し、totalItemsに結果を格納する
	// whereParams...でスライスの内容を展開する
	err = db.QueryRow(countQuery, whereParams...).Scan(&totalItems)
	if err != nil {
		log.Printf("商品総数の取得エラー: %v", err)
		// エラーコード500
		// gin.H は map[string]any の別名（ショートカット）で、サクッとJSONオブジェクトを作るための便利な型
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	// ページネーション情報を計算
	// 合計件数を1ページあたりの商品件数で割る
	// math.Ceilは小数切り上げ
	// 今回は1ページ目なら0番目から、2ページ目なら16番目から取得する
	totalPages := int(math.Ceil(float64(totalItems) / float64(perPage)))
	// 開始件数を計算
	offset := (page - 1) * perPage

	query := fmt.Sprintf(`
						SELECT
							id,
							name,
							price,
							image_url
						FROM products
						%s
						%s
						LIMIT ? OFFSET ?
					`, whereClause, orderByClause)
	queryParams := append(whereParams, perPage, offset)
	rows, err := db.Query(query, queryParams...)
	if err != nil {
		log.Printf("商品一覧の取得エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	defer rows.Close()

	products := []Product{}

	for rows.Next() {
		var p Product

		// image_urlカラムがNULLの場合に対応するため、sql.NullString型の変数imageUrlを用意する
		var imageUrl sql.NullString

		if err := rows.Scan(&p.ID, &p.Name, &p.Price, &imageUrl); err != nil {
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

	// 終わったあと（正常終了か、それとも途中でエラーが起きて止まったか）を確認する
	if err = rows.Err(); err != nil {
		log.Printf("商品一覧データ取得中の行エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	pagination := Pagination{
		CurrentPage: page,       // 現在のページ
		PerPage:     perPage,    // 1ページあたりの商品数
		TotalItems:  totalItems, // 全商品数
		TotalPages:  totalPages, // 総ページ数
	}

	// 最終的なレスポンスの形にまとめる
	response := ProductsPageData{
		Products:   products,
		Pagination: pagination,
	}

	c.JSON(http.StatusOK, response)
}
