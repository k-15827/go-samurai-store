package handler

import (
	"database/sql"
	"fmt"
	"log"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/k-15827/go-samurai-store/backend/internal/database"
)

// json:"..."というタグをつけて、Goプログラムでは大文字で扱いつつ、
// JSONレスポンスでは小文字にするなどできる
// 商品一覧用
type ProductListItem struct {
	ID          int       `json:"id"`
	Name        string    `json:"name"`
	Price       int       `json:"price"`
	Stock       int       `json:"stock"`
	ImageURL    *string   `json:"image_url"` //NULL許容
	ReviewAvg   float64   `json:"review_avg"`
	ReviewCount int       `json:"review_count"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// 商品詳細用
type Product struct {
	ID          int       `json:"id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"` // NULL許容
	Price       int       `json:"price"`
	Stock       int       `json:"stock"`
	ImageURL    *string   `json:"image_url"` // NULL許容
	SalesCount  int       `json:"sales_count"`
	IsFeatured  bool      `json:"is_featured"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ページネーション情報用
type Pagination struct {
	CurrentPage int `json:"currentPage"`
	PerPage     int `json:"perPage"`
	TotalItems  int `json:"totalItems"`
	TotalPages  int `json:"totalPages"`
}

// 商品一覧ページ全体のレスポンス用
type ProductsPageData struct {
	Products   []ProductListItem `json:"products"`
	Pagination Pagination        `json:"pagination"`
}

type HomePageProduct struct {
	ID          int     `json:"id"`
	Name        string  `json:"name"`
	Price       int     `json:"price"`
	ImageURL    *string `json:"image_url"`
	ReviewAvg   float64 `json:"review_avg"`
	ReviewCount int     `json:"review_count"`
}

// トップページ全体のレスポンス用
type HomePageData struct {
	PickUp     []HomePageProduct `json:"pickUp"`
	NewArrival []HomePageProduct `json:"newArrival"`
	HotItems   []HomePageProduct `json:"hotItems"`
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
		orderByClause = "ORDER BY p.price ASC"
	case "new":
		orderByClause = "ORDER BY p.created_at DESC"
	default:
		orderByClause = "ORDER BY p.created_at DESC"
	}

	keyword := c.DefaultQuery("keyword", "")

	// 検索条件
	var whereClause string
	var whereParams []any
	if keyword != "" {
		whereClause = "WHERE (p.name LIKE ? OR p.description LIKE ?)"
		likeKeyword := "%" + keyword + "%"
		whereParams = append(whereParams, likeKeyword, likeKeyword)
	}

	// SQLを実行するために、db := database.GetDB() と書いて、
	// すでに作られている *sql.DB を取り出しています。
	db := database.GetDB()

	var totalItems int
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM products AS p %s", whereClause)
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
							p.id,
							p.name,
							p.price,
							p.stock,
							p.image_url,
							p.updated_at,
							COALESCE(ROUND(AVG(r.score), 1), 0.0) AS review_avg,
							COALESCE(COUNT(r.id), 0) AS review_count
						FROM products AS p
						LEFT JOIN reviews AS r ON p.id = r.product_id
						%s
						GROUP BY p.id, p.name, p.price, p.stock, p.image_url, p.updated_at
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

	products := []ProductListItem{}

	for rows.Next() {
		var p ProductListItem

		// image_urlカラムがNULLの場合に対応するため、sql.NullString型の変数imageUrlを用意する
		var imageUrl sql.NullString

		if err := rows.Scan(&p.ID, &p.Name, &p.Price, &p.Stock, &imageUrl, &p.UpdatedAt, &p.ReviewAvg, &p.ReviewCount); err != nil {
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

func GetProductByIDHandler(c *gin.Context) {
	// パスパラメータ（.../products/:idのうち、:idの部分）から「商品ID」を取得する
	// :の後ろは変数が入るという意味
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)

	if err != nil {
		log.Printf("不正な商品ID形式です: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "商品IDが不正です"})
		return
	}

	db := database.GetDB()

	query := `
		SELECT
			id, name,
			description,
			price,
			stock,
			image_url,
			sales_count,
			is_featured,
			created_at,
			updated_at
		FROM products
		WHERE id = ?
	`

	var p Product
	var description sql.NullString
	var imageUrl sql.NullString

	err = db.QueryRow(query, id).Scan(
		&p.ID, &p.Name, &description, &p.Price, &p.Stock, &imageUrl, &p.SalesCount,
		&p.IsFeatured, &p.CreatedAt, &p.UpdatedAt,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			log.Printf("商品が見つかりません: ID=%d", id)
			c.JSON(http.StatusNotFound, gin.H{"error": "商品が見つかりません"})
		} else {
			log.Printf("商品取得エラー（ID=%d): %v", id, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		}
		return
	}

	if description.Valid {
		p.Description = &description.String
	}
	if imageUrl.Valid {
		p.ImageURL = &imageUrl.String
	}

	c.JSON(http.StatusOK, p)
}

func GetHomePageProductsHandler(c *gin.Context) {
	db := database.GetDB()

	// 3つの変数を定義。すべて[]HomePageProduct型になっている
	var pickUp, newArrival, hotItems []HomePageProduct
	var pickUpErr, newArrivalErr, hotItemsErr error
	var wg sync.WaitGroup

	wg.Add(3)

	// おすすめ商品（Pick Up)
	go func() {
		defer wg.Done()

		query := `
			SELECT 
				id, name, price, image_url
			FROM products
			ORDER BY sales_count DESC
			LIMIT 3
		`
		rows, err := db.Query(query)
		if err != nil {
			log.Printf("おすすめ商品取得エラー: %v", err)
			pickUpErr = err
			return
		}
		defer rows.Close()

		for rows.Next() {
			var p HomePageProduct
			var imageUrl sql.NullString
			if err := rows.Scan(&p.ID, &p.Name, &p.Price, &imageUrl); err != nil {
				log.Printf("おすすめ商品スキャンエラー: %v", err)
				pickUpErr = err
				return
			}
			if imageUrl.Valid {
				p.ImageURL = &imageUrl.String
			}
			p.ReviewAvg = 0.0 // おすすめ商品（Pick Up）では平均評価は不要なので0.0で初期化
			p.ReviewCount = 0 // おすすめ商品（Pick Up）ではレビュー数は不要なので0で初期化
			pickUp = append(pickUp, p)
		}
		pickUpErr = rows.Err()
	}()

	// 新着（newArrive）
	go func() {
		defer wg.Done()

		query := `
			SELECT 
				p.id, p.name, p.price, p.image_url,
				COALESCE(ROUND(AVG(r.score), 1), 0.0) AS review_avg,
				COALESCE(COUNT(r.id), 0) AS review_count
			FROM products AS p
			LEFT JOIN reviews AS r ON p.id = r.product_id
			GROUP BY p.id, p.name, p.price, p.image_url, p.created_at
			ORDER BY p.created_at DESC
			LIMIT 4
		`

		rows, err := db.Query(query)
		if err != nil {
			log.Printf("新着商品取得エラー: %v", err)
			newArrivalErr = err
			return
		}

		for rows.Next() {
			var p HomePageProduct
			var imageUrl sql.NullString
			if err := rows.Scan(&p.ID, &p.Name, &p.Price, &imageUrl, &p.ReviewAvg, &p.ReviewCount); err != nil {
				log.Printf("新着商品スキャンエラー: %v", err)
				newArrivalErr = err
				return
			}
			defer rows.Close()

			if imageUrl.Valid {
				p.ImageURL = &imageUrl.String
			}
			newArrival = append(newArrival, p)
		}
		newArrivalErr = rows.Err()
	}()

	// 注目商品（Hot Item）
	go func() {
		defer wg.Done()

		query := `
			SELECT
				p.id, p.name, p.price, p.image_url,
				COALESCE(ROUND(AVG(r.score), 1), 0.0) AS review_avg,
				COALESCE(COUNT(r.id), 0) AS review_count
			FROM products AS p
			LEFT JOIN reviews AS r ON p.id = r.product_id
			WHERE p.is_featured = true
			GROUP BY p.id, p.name, p.price, p.image_url
			ORDER BY RAND()
			LIMIT 4
		`

		rows, err := db.Query(query)
		if err != nil {
			log.Printf("注目商品取得エラー: %v", err)
			hotItemsErr = err
			return
		}
		defer rows.Close()

		for rows.Next() {
			var p HomePageProduct
			var imageUrl sql.NullString
			if err := rows.Scan(&p.ID, &p.Name, &p.Price, &imageUrl, &p.ReviewAvg, &p.ReviewCount); err != nil {
				log.Printf("注目商品スキャンエラー: %v", err)
				hotItemsErr = err
				return
			}
			if imageUrl.Valid {
				p.ImageURL = &imageUrl.String
			}
			hotItems = append(hotItems, p)
		}
		hotItemsErr = rows.Err()
	}()

	wg.Wait()

	if pickUpErr != nil || newArrivalErr != nil || hotItemsErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	responce := HomePageData{
		PickUp:     pickUp,
		NewArrival: newArrival,
		HotItems:   hotItems,
	}

	c.JSON(http.StatusOK, responce)
}
