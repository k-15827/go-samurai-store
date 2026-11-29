package handler

import (
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/k-15827/go-samurai-store/backend/internal/database"
)

func AdminCreateProductHandler(c *gin.Context) {
	name := c.PostForm("name")
	description := c.PostForm("description")
	priceStr := c.PostForm("price")
	stockStr := c.PostForm("stock")
	isFeaturedStr := c.PostForm("isFeatured")

	fileHeader, err := c.FormFile("imageFile")
	if err != nil {
		log.Printf("画像ファイルの取得エラー: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "商品画像は必須です"})
		return
	}

	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "商品名は必須です"})
		return
	}
	price, err := strconv.Atoi(priceStr)
	if err != nil || price < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "価格は0以上の整数で入力してください"})
		return
	}
	stock, err := strconv.Atoi(stockStr)
	if err != nil || stock < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "在庫数は0以上の整数で入力してください"})
		return
	}

	// チェックボックスがONであればon, オフは空文字
	isFeatued := isFeaturedStr == "on"

	if description == "" {
		description = "商品の説明がありません。"
	}

	ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
	allowedExts := map[string]bool{".jpg": true, ".jpeg": true, ".png": true}
	if !allowedExts[ext] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "対応していないファイル形式です（jpg, jpeg, pngのみ）"})
		return
	}

	timestamp := time.Now().UnixNano() / int64(time.Millisecond)
	random := rand.Intn(10000)
	fileName := fmt.Sprintf("%d_%d%s", timestamp, random, ext)

	savePath := filepath.Join("uploads", fileName)

	if err := c.SaveUploadedFile(fileHeader, savePath); err != nil {
		log.Printf("画像ファイルの保存エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "ファイルのアップロードに失敗しました"})
		return
	}
	log.Printf("画像ファイルを保存しました: %s", savePath)

	db := database.GetDB()
	query := `
		INSERT INTO products (name, description, price, stock, image_url, is_featured)
		VALUES (?,?,?,?,?,?)
	`

	_, err = db.Exec(query, name, description, price, stock, fileName, isFeatued)
	if err != nil {
		log.Printf("商品登録エラー: %v", err)
		_ = os.Remove(savePath)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "商品を登録しました"})
}
