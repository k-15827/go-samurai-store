package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// json:"..."というタグをつけて、Goプログラムでは大文字で扱いつつ、
// JSONレスポンスでは小文字にするなどできる
type Product struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Price    int    `json:"price"`
	ImageURL string `json:"image_url"`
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
	products := []Product{
		{
			ID:       1,
			Name:     "イヤホン",
			Price:    5000,
			ImageURL: "product01.jpg",
		},
		{
			ID:       2,
			Name:     "ブランケット",
			Price:    3000,
			ImageURL: "product02.jpg",
		},
		{
			ID:       3,
			Name:     "折りたたみ傘",
			Price:    1500,
			ImageURL: "product03.jpg",
		},
	}

	// ダミーのページネーション情報を作成する
	pagination := Pagination{
		CurrentPage: 1,  // 現在のページ
		PerPage:     16, // 1ページあたりの商品数
		TotalItems:  3,  // 全商品数
		TotalPages:  1,  // 総ページ数
	}

	// 最終的なレスポンスの形にまとめる
	response := ProductsPageData{
		Products:   products,
		Pagination: pagination,
	}

	// JSONとしてレスポンスを返す
	c.JSON(http.StatusOK, response)
}
