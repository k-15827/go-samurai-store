# ===================
#   ビルドステージ
# ===================
# Goの公式イメージをベースにする
FROM golang:1.25-alpine AS builder
LABEL stage=builder

# ビルドに必要なツールをインストール
RUN apk update && apk add --no-cache git ca-certificates tzdata && update-ca-certificates

# コンテナ内の作業ディレクトリ
WORKDIR /app

# Goモジュールの依存関係を先にコピーしてダウンロード
# Dockerは直前までと変更がなければキャッシュを再利用するため、
# ソースコード（.go ファイル）だけを直したときは、
# go.mod と go.sum が変わらないため 
# go mod download のキャッシュが効き、ライブラリ再取得
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# アプリケーションをビルドする
# CGO_ENABLED=0: C言語のライブラリを使わない静的バイナリを作成する
# GOOS=linux: Linux 環境向けのバイナリを作成する
# -ldflags="-w -s": デバッグ情報などを削除し、バイナリサイズを削減する
# -o /app/server: 出力ファイル名を指定する
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /app/server ./cmd/server/main.go

# ===================
#     実行ステージ
# ===================
FROM alpine:latest

COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

# タイムゾーンを日本時間に設定する
ENV TZ=Asia/Tokyo

# コンテナ内の作業ディレクトリ
WORKDIR /app

# ビルドステージからコピー
# コンパイル済みの実行バイナリのみをコピー
COPY --from=builder /app/server /app/server
# マイグレーションファイルもコピーする
COPY --from=builder /app/db /app/db
# アップロードファイル保存用ディレクトリもコピー
COPY --from=builder /app/uploads /app/uploads

# アプリケーションがリッスンするポート
EXPOSE 8080

# コンテナ起動
CMD ["/app/server"]