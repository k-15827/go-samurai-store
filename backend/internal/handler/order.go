package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/k-15827/go-samurai-store/backend/internal/database"
	"github.com/stripe/stripe-go/v83"
	"github.com/stripe/stripe-go/v83/checkout/session"
	"github.com/stripe/stripe-go/v83/webhook"
)

// カート内商品
type CartItem struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Price    int    `json:"price"`
	ImageURL string `json:"imageUrl"`
	Quantity int    `json:"quantity"`
}

// Stripe Checkoutセッション作成リクエスト
type CheckoutRequest struct {
	Items  []CartItem `json:"items"`
	Adress string     `json:"address" binding:"required"`
}

// 商品情報レスポンスの構造体（在庫チェック、価格計算用）
type productForOrder struct {
	ID    int
	Name  string
	Price int
	Stock int
}

// 注文明細の構造体
type OrderItem struct {
	ProductName string `json:"productName"`
	Quantity    int    `json:"quantity"`
	UnitPrice   int    `json:"unitPrice"`
}

// 注文情報レスポンスの構造体
type OrderData struct {
	ID            int         `json:"id"`
	TotalPrice    int         `json:"totalPrice"`
	Status        string      `json:"status"`
	PaymentStatus string      `json:"paymentStatus"`
	CreatedAt     time.Time   `json:"createdAt"`
	Items         []OrderItem `json:"items"`
}

// 注文と注文明細の結合レコードの構造体
type orderJoinRecord struct {
	ID            int
	TotalPrice    int
	Status        string
	PaymentStatus string
	CreatedAt     time.Time
	ProductName   string
	Quantity      int
	UnitPrice     int
}

// 注文ステータス（ordersテーブルに対応）
const (
	OrderStatusPending    = "未処理"
	OrderStatusProcessing = "処理中"
)

// 決済ステータス（ordersテーブルに対応）
const (
	PaymentStatusUnpaid = "未決済"
	PaymentStatusPaid   = "決済成功"
)

// 送料
const shippingCost = 500

func init() {
	stripe.Key = os.Getenv("STRIPE_SECRET_KEY")
	if stripe.Key != "" {
		log.Println("警告: 環境変数STRIPE_SECRET_KEY が設定されていません")
	}
}

// Stripe Checkoutセッションを作成（Post /api/orders/checkout）
func CreateCheckoutSessionHandler(c *gin.Context) {
	var req CheckoutRequest
	// リクエスト受け取り
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("Checkoutリクエストのバインドエラー: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "リクエスト内容が正しくありません"})
		return
	}

	// カートの中身チェック
	if len(req.Items) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "カートがカラです"})
		return
	}

	// HTTPリクエストからユーザー情報を取得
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
	userEmail := claims.Email

	db := database.GetDB()

	// カート内の商品IDリストを格納するスライス
	productIDs := []any{}
	// カート内の商品IDごとの数量を保持する
	quantityMap := map[int]int{}

	// 商品IDの数値チェック
	for _, item := range req.Items {
		id, err := strconv.Atoi(item.ID)
		if err != nil {
			log.Printf("不正な商品IDです: %s", item.ID)
			c.JSON(http.StatusBadRequest, gin.H{"error": "カート内の商品IDが不正です"})
			return
		}

		productIDs = append(productIDs, id)
		quantityMap[id] = item.Quantity
	}

	// DBから対象商品の情報を取得する
	// 商品IDの数に合わせてプレースホルダを動的に生成する
	// 最後に余分なカンマが入らないように最後だけ直書き
	placeholders := strings.Repeat("?,", len(productIDs)-1) + "?"
	query := fmt.Sprintf(`SELECT id, name, price, stock FROM products WHERE id IN (%s)`, placeholders)

	rows, err := db.Query(query, productIDs...)
	if err != nil {
		log.Printf("在庫チェック時の商品取得エラー: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}
	defer rows.Close()

	// カート内の商品IDをキーにしたmap
	dbProducts := make(map[int]productForOrder)
	// 在庫不足の商品名リスト
	shortageItems := []string{}

	// 在庫不足チェック & shortageItemsに商品名を入れていく
	for rows.Next() {
		var p productForOrder
		if err := rows.Scan(&p.ID, &p.Name, &p.Price, &p.Stock); err != nil {
			log.Printf("在庫チェック時の商品スキャンエラー: %v", err)
			c.JSON(http.StatusInternalServerError, "サーバーエラーが発生しました")
			return
		}
		dbProducts[p.ID] = p
		// 在庫 < カートに入れた商品IDごとの数量
		if p.Stock < quantityMap[p.ID] {
			shortageItems = append(shortageItems, p.Name)
		}
	}

	if err = rows.Err(); err != nil {
		log.Printf("在庫チェック時の行エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	// カート内の商品IDがDBに存在しない場合
	if len(dbProducts) != len(productIDs) {
		log.Printf("カート内の商品が見つかりません: %v vd %v", len(dbProducts), len(productIDs))
		c.JSON(http.StatusBadRequest, gin.H{"error": "カート内の一部商品が見つかりませんでした"})
		return
	}

	if len(shortageItems) > 0 {
		errMsg := fmt.Sprintf("在庫不足の商品があります: %s", strings.Join(shortageItems, "、"))
		c.JSON(http.StatusBadRequest, gin.H{"error": errMsg})
		return
	}

	// 商品IDから取得する
	// 取得したデータをmapに入れて
	// そこから一つずつ確認していく
	// 販売停止中（is_suspendはboolean）とか、在庫チェックや購入可能な商品かどうか
	// ビジネスフローをEMLなどに起こして確認していく

	// db.Begin()：トランザクションを開始
	// トランザクション：
	// 		データベースにおける
	//		「関連する複数の処理を『全部やるか、まったくやらないか』の1つのまとまりとして扱う仕組み」
	tx, err := db.Begin()
	if err != nil {
		log.Printf("トランザクション開始エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}
	// コミットされなかった場合に関数終了後にロールバックする
	defer tx.Rollback()

	// 合計金額の計算
	totalPrice := 0
	for _, item := range req.Items {
		id, _ := strconv.Atoi(item.ID)
		product := dbProducts[id]
		totalPrice += product.Price * item.Quantity
	}
	totalPrice += shippingCost

	orderQuery := `
		INSERT INTO orders (user_id, total_price, status, payment_status, shipping_address)
		VALUES (?, ?, ?, ?, ?)
	`

	result, err := tx.Exec(orderQuery, userID, totalPrice, OrderStatusPending, PaymentStatusUnpaid, req.Adress)
	if err != nil {
		log.Printf("注文登録エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "注文の登録に失敗しました"})
		return
	}

	// 登録した注文IDを取得
	orderID, err := result.LastInsertId() // 直前のINSERTでAUTOINCREMENTで裁判されたIDを取得
	if err != nil {
		log.Printf("注文ID取得エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "注文の登録に失敗しました"})
		return
	}

	itemQuery := `
		INSERT INTO order_items (order_id, product_id, product_name, quantity, unit_price)
		VALUES (?, ?, ?, ?, ?)
	`

	// プリペアードステートメント（SQL実行の前のGo側でコンパイル
	// sqlを吐き出して、DBはSQLのみを実行する
	// 他の言語でも
	// SQLインジェクション：DB操作不正な値を入れてデータを盗まれてしまう
	// 	→ それが数値かどうかとか正しい
	//  → Select文
	// ゼロトラスト：基本的に攻撃される前提で設計しよう
	// GOのフレームワークがない、Javaとか他の言語はフレームワークであまり意識しなくて済む部分もある
	stmt, err := tx.Prepare(itemQuery)
	if err != nil {
		log.Printf("注文明細 INSERT準備エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "注文の登録に失敗しました"})
		return
	}
	defer stmt.Close()

	for _, item := range req.Items {
		id, _ := strconv.Atoi(item.ID)
		product := dbProducts[id]
		_, err := stmt.Exec(orderID, product.ID, product.Name, item.Quantity, product.Price)
		if err != nil {
			log.Printf("注文明細 INSERT実行エラー: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "注文の登録に失敗しました"})
			return
		}
	}

	// stripe checkout セッションを作成
	lineItems := []*stripe.CheckoutSessionLineItemParams{}
	for _, item := range req.Items {
		id, _ := strconv.Atoi(item.ID)
		product := dbProducts[id]
		lineItems = append(lineItems, &stripe.CheckoutSessionLineItemParams{
			PriceData: &stripe.CheckoutSessionLineItemPriceDataParams{
				Currency: stripe.String(string(stripe.CurrencyJPY)),
				ProductData: &stripe.CheckoutSessionLineItemPriceDataProductDataParams{
					Name: stripe.String(product.Name),
				},
				UnitAmount: stripe.Int64(int64(product.Price)),
			},
			Quantity: stripe.Int64(int64(item.Quantity)),
		})
	}
	// 送料を追加する
	lineItems = append(lineItems, &stripe.CheckoutSessionLineItemParams{
		PriceData: &stripe.CheckoutSessionLineItemPriceDataParams{
			Currency: stripe.String(string(stripe.CurrencyJPY)),
			ProductData: &stripe.CheckoutSessionLineItemPriceDataProductDataParams{
				Name: stripe.String("送料"),
			},
			UnitAmount: stripe.Int64(int64(shippingCost)),
		},
		Quantity: stripe.Int64(1),
	})

	// フロントエンドのベースURL(リダイレクト先構築用)
	// 本番環境では、.envなどから取得する
	frontendBaseURL := os.Getenv("FRONTEND_BASE_URL")
	if frontendBaseURL == "" {
		frontendBaseURL = "http://localhost:3000"
	}

	params := &stripe.CheckoutSessionParams{
		LineItems:     lineItems,
		Mode:          stripe.String(string(stripe.CheckoutSessionModePayment)),
		SuccessURL:    stripe.String(fmt.Sprintf("%s/account?session_id={CHECKOUT_SESSION_ID}", frontendBaseURL)), // 成功時のリダイレクト先
		CancelURL:     stripe.String(fmt.Sprintf("%s/order-confirm", frontendBaseURL)),                            // キャンセル時のリダイレクト先
		CustomerEmail: stripe.String(userEmail),                                                                   // 注文者のメールアドレス
		// メタデータ
		// Stripe Webhookで決済完了通知を受け取った際に「どの注文の決済だったか」がわかる
		// 基本情報のほかにアプリ側で独自に管理したいデータを紐づける場所
		Metadata: map[string]string{
			"orderId": strconv.FormatInt(orderID, 10),
			"userId":  strconv.Itoa(userID),
		},
	}

	s, err := session.New(params)
	if err != nil {
		log.Printf("Stripe Checkout セッション作成エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "決済ページの生成に失敗しました"})
		return
	}

	if err := tx.Commit(); err != nil {
		log.Printf("トランザクションコミットエラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "注文の確定に失敗しました"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"url": s.URL})
}

// Stripe Webhook イベントを処理する関数（POST /api/orders/webhook）
func StripeWebhookHandler(c *gin.Context) {
	webHookSecret := os.Getenv("STRIPE_WEBHOOK_SECRET")
	if webHookSecret == "" {
		log.Println("警告: 環境変数 STRIPE_WEBHOOK_SECRET が設定されていません")
		c.Status(http.StatusInternalServerError)
		return
	}

	payload, err := io.ReadAll(c.Request.Body)
	if err != nil {
		log.Printf("Webhook リクエストボディ読み込みエラー: %v", err)
		c.Status(http.StatusBadRequest)
		return
	}

	signature := c.GetHeader("Stripe-Signature")
	// 「共通鍵（シークレットキー）を使った電子署名（HMAC署名）の検証」
	// 受信したWebhookの署名を検証し、JSONペイロードから stripe.Event 構造体を生成する関数
	event, err := webhook.ConstructEventWithOptions(
		payload,
		signature,
		webHookSecret,
		webhook.ConstructEventOptions{
			IgnoreAPIVersionMismatch: true, // APIバージョンの違いによるエラーは無視する
		},
	)
	if err != nil {
		log.Printf("Webhook 署名検証エラー: %v", err)
		c.Status(http.StatusBadRequest)
		return
	}

	if event.Type == "checkout.session.completed" {
		var session stripe.CheckoutSession
		err := json.Unmarshal(event.Data.Raw, &session)
		if err != nil {
			log.Printf("Webhook イベントデータ解析エラー: %v", err)
			c.Status(http.StatusBadRequest)
			return
		}

		// メタデータからorderIdとuserIdを取得する
		orderIDStr, okOrderId := session.Metadata["orderId"]
		userIDStr, okUserId := session.Metadata["userId"]
		if !okOrderId || !okUserId {
			log.Printf("Webhook メタデータ不足: orderId=%s, userId=%s", orderIDStr, userIDStr)
			c.Status(http.StatusBadRequest)
			return
		}

		// 第二引数: 文字列を10進数として解釈すること
		// 変換後の整数を格納する符号付き整数のビット幅（最大64ビット）
		// 戻り値の1つ目は常に int64 型
		// 最初から int64 が必要なとき、または 16進数・2進数など10進数以外 を変換したいとき。
		orderID, errOrderId := strconv.ParseInt(orderIDStr, 10, 64)
		// strconv.Atoi(userIDStr) は ParseInt(s, 10, 0)（プラットフォームの int サイズ・10進数）の短縮形
		// 基本はこれ。 10進数の文字列を普通の int にしたいとき（ページ番号、個数、ユーザーIDなど）。
		userID, errUserId := strconv.Atoi(userIDStr)
		if errOrderId != nil || errUserId != nil {
			log.Printf("Webhook メタデータ形式エラー: orderId=%s, userId=%s", orderIDStr, userIDStr)
			c.Status(http.StatusBadRequest)
			return
		}

		log.Printf("Webhook 受信 (checkout.session.completed: OrderID=%d, UserID=%d", orderID, userID)
		db := database.GetDB()
		// トランザクション開始
		tx, err := db.Begin()
		if err != nil {
			log.Printf("Webhook: トランザクション開始エラー: %v", err)
			c.Status(http.StatusInternalServerError)
			return
		}
		defer tx.Rollback()

		updateOrderQuery := `
			UPDATE orders
			SET status = ?, payment_status =?
			WHERE id = ? AND user_id =? AND payment_status != ?
		`

		result, err := tx.Exec(updateOrderQuery, OrderStatusProcessing, PaymentStatusPaid, orderID, userID, PaymentStatusPaid)
		if err != nil {
			log.Printf("Webhook: 注文ステータス更新エラー (OrderID=%d): %v", orderID, err)
			c.Status(http.StatusInternalServerError)
			return
		}

		// データベース内で実際に更新・削除・挿入された行数（影響を受けた行数）を返すメソッド
		rowAffected, _ := result.RowsAffected()
		if rowAffected == 0 {
			log.Printf("Webhook: 注文ステータス更新対象なし (OrderID=%d, UserID=%d)", orderID, userID)
			// Stripe側には成功を返す（イベントは受け取ったため）
			c.Status(http.StatusOK)
			return
		}

		// 注文された商品と数量を取得する
		itemsQuery := "SELECT product_id, quantity FROM order_items WHERE order_id = ?"
		// 1つの注文（orderID）に対して、注文明細（order_items）は複数行存在する可能性があるため、
		// 単一行取得の QueryRow や更新系の Exec ではなく Query が使われています。
		rows, err := tx.Query(itemsQuery, orderID)
		if err != nil {
			log.Printf("Webhook: 注文明細取得エラー (OrderID=%d): %v", orderID, err)
			c.Status(http.StatusInternalServerError)
			return
		}

		type orderItem struct{ ProductID, Quantity int }
		itemsToUpdate := []orderItem{}
		for rows.Next() {
			var item orderItem
			if err := rows.Scan(&item.ProductID, &item.Quantity); err != nil {
				log.Printf("Webhook: 注文明細スキャンエラー (OrderID=%d): %v", orderID, err)
				c.Status(http.StatusInternalServerError)
				rows.Close()
				return
			}
			itemsToUpdate = append(itemsToUpdate, item)
		}
		rows.Close()
		if err = rows.Err(); err != nil {
			log.Printf("Webhook: 注文明細行エラー(OrderID=%d: %v)", orderID, err)
			c.Status(http.StatusInternalServerError)
			return
		}

		// 在庫数を更新するSQL文を準備する
		// 在庫が十分あることを再確認 (念のため)
		updateStockQuery := `
			UPDATE products
			SET stock = stock - ?, sales_count = sales_count + ?
			WHERE id = ? AND stock >= ?
		`
		stmt, err := tx.Prepare(updateStockQuery)
		if err != nil {
			log.Printf("Webhook: 在庫更新準備エラー: %v", err)
			c.Status(http.StatusInternalServerError)
			return
		}
		defer stmt.Close()

		for _, item := range itemsToUpdate {
			res, err := stmt.Exec(item.Quantity, item.Quantity, item.ProductID, item.Quantity)
			if err != nil {
				log.Printf("Webhook: 在庫更新実行エラー (ProductID=%d): %v", item.ProductID, err)
				c.Status(http.StatusInternalServerError)
				return
			}
			affected, _ := res.RowsAffected()
			if affected == 0 {
				log.Printf("Webhook: 在庫不足または商品が見つかりません (ProductID=%d)", item.ProductID)
				c.Status(http.StatusInternalServerError)
				return
			}
		}

		// トランザクションをコミットする
		if err := tx.Commit(); err != nil {
			log.Printf("Webhook: トランザクションコミットエラー (OrderID=%d): %v", orderID, err)
			c.Status(http.StatusInternalServerError)
			return
		}

		log.Printf("Webhook 処理成功 (OrderID=%d)", orderID)
	} else {
		// checkout.session.completed以外のイベントは無視する（ログには残す）
		log.Printf("Webhook受信（無視するイベント）: %s", event.Type)
	}

	c.Status(http.StatusOK)
}

func GetOrdersHandler(c *gin.Context) {
	// HTTPリクエストのコンテキストからユーザー情報を取得する
	userClaims, exists := c.Get("user")

	if !exists {
		log.Println("GetOrdersHandler: ユーザー情報がコンテキストにありません")
		c.JSON(http.StatusUnauthorized, gin.H{"error": "認証が必要です"})
		return
	}
	claims, ok := userClaims.(*JWTCustomClaims)
	if !ok {
		log.Println("GetOrdersHandler: ユーザー情報の型アサーションに失敗しました")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}
	userID := claims.UserID

	db := database.GetDB()
	query := `
		SELECT
			o.id, o.total_price, o.status, o.payment_status, o.created_at,
			oi.product_name, oi.quantity, oi.unit_price
		FROM orders AS o
		JOIN order_items AS oi ON o.id = oi.order_id
		WHERE o.user_id = ?
		ORDER BY o.created_at DESC, oi.id ASC
	`
	rows, err := db.Query(query, userID)
	if err != nil {
		log.Printf("注文履歴取得エラー (UserID=%d): %v", userID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}
	defer rows.Close()

	// 注文情報を格納するMAP
	ordersMap := make(map[int]*OrderData)
	// スキャン結果を一時的に格納する変数
	// SQLで結合を行うと、「注文ID」が同じ行が「商品明細の数」だけ重複する
	// → データを階層構造（注文 ＞ 明細リスト）に整理
	var record orderJoinRecord

	for rows.Next() {
		err := rows.Scan(
			&record.ID, &record.TotalPrice, &record.Status, &record.PaymentStatus, &record.CreatedAt,
			&record.ProductName, &record.Quantity, &record.UnitPrice,
		)

		if err != nil {
			log.Printf("注文履歴スキャンエラー（UserID=%d）: %v", userID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
			return
		}

		// 注文情報マップを使って注文IDをキーにしてデータを集める
		orderData, exists := ordersMap[record.ID]
		if !exists {
			// マップにまだ注文IDがなければ新しくポインタを作成して追加
			orderData = &OrderData{
				ID:            record.ID,
				TotalPrice:    record.TotalPrice,
				Status:        record.Status,
				PaymentStatus: record.PaymentStatus,
				CreatedAt:     record.CreatedAt,
				Items:         []OrderItem{}, // 空のスライスで初期化
			}
			ordersMap[record.ID] = orderData
		}
		item := OrderItem{
			ProductName: record.ProductName,
			Quantity:    record.Quantity,
			UnitPrice:   record.UnitPrice,
		}
		orderData.Items = append(orderData.Items, item)
	}
	if err = rows.Err(); err != nil {
		log.Printf("注文履歴行エラー (UserID=%d): %v", userID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	// 最終的なレスポンス用スライスを作成
	orders := make([]OrderData, 0, len(ordersMap))
	for _, order := range ordersMap {
		orders = append(orders, *order) // ポインタの中身を追加
	}

	// 作成日時が新しい順にソート
	// sort.Slice の無名関数は「i を j より前に並べるべきなら true」
	// 比較するiとjはsort.Slice が内部で決めている
	// Goでスライスを任意の条件で並べ替えるときは、ほぼ毎回この形
	sort.Slice(orders, func(i, j int) bool {
		return orders[i].CreatedAt.After(orders[j].CreatedAt)
	})

	c.JSON(http.StatusOK, gin.H{"orders": orders})
}
