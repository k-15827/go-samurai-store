package handler

import (
	"database/sql"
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

func AdminUpdateProductsHandler(c *gin.Context) {
	// パスパラメータのうち、idから取得
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		log.Printf("不正な商品DI形式です: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "商品IDが不正です"})
		return
	}

	db := database.GetDB()

	var currentImageUrl sql.NullString
	checkQuery := `
		SELECT image_url FROM products WHERE id = ?
	`
	err = db.QueryRow(checkQuery, id).Scan(&currentImageUrl)
	if err != nil {
		if err == sql.ErrNoRows {
			log.Printf("更新対象の商品が見つかりません: ID=%d", id)
			c.JSON(http.StatusNotFound, gin.H{"error": "商品が見つかりませんでした"})
		} else {
			log.Printf("既存商品チェックエラー（id=%d): %v", id, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		}
		return
	}

	name := c.PostForm("name")
	description := c.PostForm("description")
	priceStr := c.PostForm("price")
	stockStr := c.PostForm("stock")
	isFeatureedStr := c.PostForm("isFeatured")

	fileHeader, err := c.FormFile("imageFile")
	if err != nil {
		log.Printf("画像ファイル取得中に予期せぬエラー: %v", err)
	}

	// 新しいファイルがアップロードされたかどうかのフラグ
	isNewFileUploaded := fileHeader != nil

	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "商品名は必須です"})
		return
	}

	price, err := strconv.Atoi(priceStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "価格は0以上の整数で入力してください"})
		return
	}

	stock, err := strconv.Atoi(stockStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "在庫数は0以上の整数で入力してください"})
		return
	}

	isFeatured := isFeatureedStr == "on"

	if description == "" {
		description = "商品の説明がありません"
	}

	// 教材では以下のようになっているが、Valid判定をした後で入れる方が適切と判断NULLの時は空文字
	// imageUrlToSave := currentImageUrl.String
	imageUrlToSave := "" // DBに保存するファイル名（デフォルトは既存のファイル名）
	newFileName := ""    // 新しく保存するファイル名
	oldFileName := ""    // 削除対象の古いファイル名
	if currentImageUrl.Valid {
		imageUrlToSave = currentImageUrl.String
		oldFileName = currentImageUrl.String
	}

	// 画像ファイルの保存
	if isNewFileUploaded {
		ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
		allowedExts := map[string]bool{".jpg": true, ".jpeg": true, ".png": true}
		if !allowedExts[ext] {
			c.JSON(http.StatusBadRequest, gin.H{"error": "対応していないファイル形式です（jpg, jpeg, pngのみ）"})
			return
		}

		timestamp := time.Now().UnixNano() / int64(time.Millisecond)
		random := rand.Intn(10000)

		newFileName = fmt.Sprintf("%d_%d%s", timestamp, random, ext)
		// filepath.Joinの中で実行中のosに合わせて区切り文字を自動判別する
		// 余分なスラッシュなどを整理してくれる
		// ユーザー入力のファイル名をそのまま filepath.Join に渡すと意図しない場所を参照されるリスク（パストラバーサル）があるため、
		// 教材のようにサーバー側で生成したファイル名（newFileName）やDBの固定値（oldFileName）を渡す使い方が安全
		// Webブラウザ向けのURLパス（例：/api/products/37）はOSに関係なく常に / なので、URLの組み立てには filepath.Join ではなく
		// 通常の文字列連結や path.Join（またはURL組み立て用の処理）を使う
		savePath := filepath.Join("uploads", newFileName)

		if err := c.SaveUploadedFile(fileHeader, savePath); err != nil {
			log.Printf("新しい画像ファイルの保存エラー: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "ファイルのアップロードに失敗しました"})
			return
		}
		log.Printf("新しい画像ファイルを保存しました: %s", savePath)

		imageUrlToSave = newFileName
	}

	updateQuery := `
		UPDATE products 
		SET name = ?, description = ?, price = ?, stock = ?, image_url = ?, is_featured = ?
		WHERE id = ?
	`

	_, err = db.Exec(
		updateQuery, name, description, price, stock,
		sql.NullString{String: imageUrlToSave, Valid: imageUrlToSave != ""},
		isFeatured, id,
	)

	if err != nil {
		log.Printf("商品更新エラー(id=%d): %v", id, err)
		if newFileName != "" {
			_ = os.Remove(filepath.Join("uploads", newFileName))
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	if isNewFileUploaded && oldFileName != "" && oldFileName != newFileName {
		oldFilePath := filepath.Join("uploads", oldFileName)
		log.Printf("古い画像ファイルを削除します: %s", oldFileName)
		if err := os.Remove(oldFilePath); err != nil {
			log.Printf("古い画像ファイルの削除エラー: %v", err)
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "商品を編集しました"})
}

func AdminDeleteProductHandler(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		log.Printf("不正な商品ID形式です: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "商品IDが不正です"})
		return
	}

	db := database.GetDB()

	var imageUrlToDelete sql.NullString
	checkQuery := `
		SELECT image_url FROM products WHERE id = ?
	`

	err = db.QueryRow(checkQuery, id).Scan(&imageUrlToDelete)
	if err != nil {
		if err == sql.ErrNoRows {
			log.Printf("削除対象の商品が見つかりません: ID=%d", id)
			c.JSON(http.StatusNotFound, gin.H{"error": "商品が見つかりませんでした"})
		} else {
			log.Printf("既存商品チェックエラー(ID: %d): %v", id, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		}
		return
	}

	deleteQuery := `
		DELETE FROM products
		WHERE id = ?
	`

	_, err = db.Exec(deleteQuery, id)
	if err != nil {
		log.Printf("商品削除エラー(ID: %d): %v", id, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	if imageUrlToDelete.Valid && imageUrlToDelete.String != "" {
		filePath := filepath.Join("uploads", imageUrlToDelete.String)
		log.Printf("関連する画像ファイルを削除します %s", filePath)
		if err = os.Remove(filePath); err != nil {
			log.Printf("画像ファイルの削除エラー: %v", err)
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "商品を削除しました"})
}
