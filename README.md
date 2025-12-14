# SeaweedFS 在 Kubernetes 上的 POC 部署

## 項目概述

本專案的主要目的是驗證從 MinIO 遷移到 SeaweedFS 是否可行，並確認能夠**幾乎無痛地**完成轉換。此 POC 包含了 SeaweedFS 及 Keycloakx 在 Kubernetes 架構下的完整部署、配置及測試流程。

## 架構組件

### 1. SeaweedFS 部署

SeaweedFS 是一個開源的分散式文件系統，可作為 MinIO 的替代方案。本項目的部署文件基於 [官方 Helm Chart](https://github.com/seaweedfs/seaweedfs/tree/master/k8s/charts) 進行修改，針對我們的需求進行了以下調整：

#### 存儲配置

在 [values/seaweedfs.yaml](values/seaweedfs.yaml) 中，為各個服務配置了 storage class，使用 `local-path-provisioner`：

```yaml
data:
  type: "persistentVolumeClaim"
  size: "100Mi"
  storageClass: "local-path"
```

#### S3 Gateway 設置

啟用了獨立的 S3 Gateway，並配置了基本及進階的 IAM 認證：

```yaml
s3:
  enabled: true
  enableAuth: true
  enableAdvancedIAM: true
  existingConfigSecret: seaweedfs-s3-config # 參考 specs/seaweedfs-secrets.yaml
```

#### IAM 配置文件

[iam_config.json](iam_config.json) 包含了以下內容：

- **STS 設置**：包括 token 有效期、最大會話長度、簽名密鑰等
- **OIDC 提供者**：配置 Keycloak 作為認證提供者，指向 `http://keycloakx-http/auth/realms/seaweedfs-test`
- **角色映射**：定義了四個角色：
  - `s3-admin`：完全管理員權限
  - `s3-read-only`：僅讀權限
  - `s3-write-only`：僅寫權限
  - `s3-read-write`：讀寫權限

#### S3 Deployment 模板調整

修改 [charts/seaweedfs/seaweedfs/templates/s3/se-deployment.yaml](charts/seaweedfs/seaweedfs/templates/s3/se-deployment.yaml)，使 S3 Gateway 能夠讀取進階 IAM 配置：

```yaml
{{- if .Values.s3.enableAdvancedIAM }}
-iam.config=/etc/sw/seaweedfs_s3_iam_config \
{{- end }}
```

#### 安裝 Helm Chart

```bash
helm install seaweedfs ./charts/seaweedfs/seaweedfs \
  --namespace seaweedfs \
  --values ./values/seaweedfs.yaml \
  --create-namespace
```

### 2. Keycloakx 部署

Keycloakx 是 Keycloak 的現代化版本，作為 OIDC 提供者用於認證和授權。部署文件基於 [codecentric 提供的 Helm Chart](https://github.com/codecentric/helm-charts/tree/master/charts/keycloakx) 修改。

#### 基礎服務參數

在 [values/keycloakx.yaml](values/keycloakx.yaml) 中配置啟動參數：

```yaml
command:
  - "/opt/keycloak/bin/kc.sh"
  - "start"
  - "--http-port=8080"
  - "--hostname-strict=false"

extraEnv: |
  - name: KEYCLOAK_ADMIN
    value: admin
  - name: KEYCLOAK_ADMIN_PASSWORD
    value: admin
  - name: JAVA_OPTS_APPEND
    value: >-
      -Djgroups.dns.query={{ include "keycloak.fullname" . }}-headless
```

#### 安裝 Helm Chart

```bash
helm install keycloakx ./charts/keycloakx \
  --namespace seaweedfs \
  --values values/keycloakx.yaml
```

#### 自動化設置

執行 [setup_keycloakx.sh](setup_keycloakx.sh) 腳本來自動建立測試環境，包括：

- 創建 Realm：`seaweedfs-test`
- 創建 OIDC Client：`seaweedfs-s3`（Secret：`seaweedfs-s3-secret`）
- 創建四個測試角色：`s3-admin`, `s3-read-only`, `s3-write-only`, `s3-read-write`
- 創建四個測試用戶：
  - `admin-user`（密碼：`adminuser123`，角色：s3-admin）
  - `read-user`（密碼：`readuser123`，角色：s3-read-only）
  - `write-user`（密碼：`writeuser123`，角色：s3-read-write）
  - `write-only-user`（密碼：`writeonlyuser123`，角色：s3-write-only）

```bash
./setup_keycloakx.sh
```

## 測試執行

### 服務 Port Forward

在執行測試前，需要將必要的服務通過 port-forward 方式暴露：

```bash
# 終端 1：Keycloak
kubectl -n seaweedfs port-forward svc/keycloakx-http 8080:80

# 終端 2：SeaweedFS Filer
kubectl -n seaweedfs port-forward svc/seaweedfs-filer 8888:8888

# 終端 3：SeaweedFS S3 Gateway
kubectl -n seaweedfs port-forward svc/seaweedfs-s3 8333:8333
```

### JWT 認證注意事項

SeaweedFS 使用 JWT Token 進行認證。在配置時需要特別注意 token 中的 `issuer` 聲明必須與 `iam_config.json` 中的設定相符。

**在 Mac 上處理 localhost 與 service DNS 的差異**

由於 SeaweedFS S3 Gateway 需要透過 Kubernetes service DNS 名稱（`keycloakx-http`）連接 Keycloak，而本地 port-forward 暴露的是 `localhost:8080`，簽發的 token issuer 會不相符，需進行以下配置：

1. 修改 `/etc/hosts`，將 `keycloakx-http` 指向本地：

```bash
echo "127.0.0.1 keycloakx-http" | sudo tee -a /etc/hosts
```

2. 設置 macOS 的 `pfctl` 規則，將 80 port 轉發到 8080：

```bash
echo "rdr pass on lo0 inet proto tcp from any to any port 80 -> 127.0.0.1 port 8080" | sudo pfctl -ef -
```

這樣在執行測試時可以直接使用 `http://keycloakx-http`，簽發的 token issuer 也會正確地以 `http://keycloakx-http/...` 開頭。

> **Linux 用戶注意**：如果在 Linux 系統上運行，可能需要使用 iptables 或其他方式實現類似的 port 轉發效果。

### 測試執行流程

主程式 ([main.go](main.go)) 會依序執行兩個測試流程。

#### 基礎認證測試（MinIO 相容模式）

使用基本的 Access Key / Secret Key 進行認證（參考 [minio.go](minio.go)）：

```
accessKey: "admin"
secretKey: "admin123456"
```

測試步驟：

1. 檢查 Bucket 是否存在
2. 若不存在則創建 Bucket
3. 上傳對象（[data/hello.txt](data/hello.txt)）
4. 生成簽名 URL 下載對象
5. 刪除對象（hello.txt）
6. 生成簽名 URL 上傳對象（[data/seaweedfs.png](data/seaweedfs.png)）
7. 刪除對象（seaweedfs.png）

#### OIDC 認證測試

使用 Keycloak OIDC 進行 JWT 認證（參考 [oidc.go](oidc.go)）。

**重要限制**：SeaweedFS 官方文件明確指出，基於 JWT 的認證無法支持 Presigned URL 相關功能（簽名 URL 在代碼中已註解）。

測試步驟：

1. 向 Keycloak 取得 JWT Token
2. 檢查 Bucket 是否存在
3. 若不存在則創建 Bucket
4. 使用 JWT Token 上傳對象

#### 執行測試

執行以下命令會依序運行上述兩個測試流程：

```bash
go run .
```

## 項目文件結構

```
.
├── README.md                           # 本文件
├── aws_s3.go                           # S3 操作工具
├── main.go                             # 主入口
├── minio.go                            # 基礎認證測試
├── oidc.go                             # OIDC 認證測試
├── iam_config.json                     # SeaweedFS IAM 配置
├── setup_keycloakx.sh                  # Keycloak 自動化設置腳本
├── utils.go                            # 工具函數
├── data/                               # 測試數據文件
│   ├── hello.txt                       # 測試用文本文件
│   └── seaweedfs.png                   # 測試用圖片文件
├── keycloak/                           # Keycloak 客戶端代碼
│   └── client.go                       # Keycloak 認證相關邏輯
├── charts/                             # Helm Charts
│   ├── keycloakx/                      # Keycloakx Helm Chart（修改版）
│   └── seaweedfs/                      # SeaweedFS Helm Chart（修改版）
├── values/                             # Helm values 文件
│   ├── keycloakx.yaml                  # Keycloakx values
│   └── seaweedfs.yaml                  # SeaweedFS values
└── specs/                              # Kubernetes 規範定義
    └── seaweedfs-secrets.yaml          # SeaweedFS IAM 密鑰配置
```

## 快速開始

### 前置條件

- Kubernetes 1.19+
- Helm 3.0+
- `kubectl` 已配置
- `local-path-provisioner` 已安裝（或修改 storage class 為你的環境設定）
- Go 1.21+（用於執行測試）

### 部署流程

1. **部署 SeaweedFS**

```bash
helm install seaweedfs ./charts/seaweedfs/seaweedfs \
  --namespace seaweedfs \
  --values ./values/seaweedfs.yaml \
  --create-namespace
```

2. **部署 Keycloakx**

```bash
helm install keycloakx ./charts/keycloakx \
  --namespace seaweedfs \
  --values values/keycloakx.yaml
```

3. **設置 Keycloak 環境**

```bash
./setup_keycloakx.sh
```

4. **設置 Port Forward**

```bash
# 在不同的終端中執行
kubectl -n seaweedfs port-forward svc/keycloakx-http 8080:80
kubectl -n seaweedfs port-forward svc/seaweedfs-filer 8888:8888
kubectl -n seaweedfs port-forward svc/seaweedfs-s3 8333:8333
```

5. **執行測試**

```bash
# 基礎認證測試
go run . -test basic

# OIDC 認證測試
go run . -test oidc
```

## 關鍵配置要點

### 1. Issuer 匹配

SeaweedFS S3 Gateway 在驗證 JWT Token 時會檢查 token 中的 `issuer` 聲明。必須確保：

- Token 簽發時的 issuer：與 `iam_config.json` 中的 `providers.config.issuer` 一致
- 通常為：`http://keycloakx-http/auth/realms/seaweedfs-test`

### 2. 服務間通信

- **Pod 內通信**：SeaweedFS S3 使用 Kubernetes service DNS `keycloakx-http:80` 連接 Keycloak
- **本地開發通信**：需透過 port-forward + 本地 DNS 配置

### 3. 進階 IAM 設置

確保在 SeaweedFS values 中啟用了進階 IAM，並正確配置了密鑰：

```yaml
s3:
  enableAdvancedIAM: true
  existingConfigSecret: seaweedfs-s3-config
```

## 故障排除

### Keycloak Pod 啟動失敗

檢查資源限制和 PVC 綁定狀態：

```bash
kubectl -n seaweedfs describe pod keycloakx-0
kubectl -n seaweedfs get pvc
```

### S3 Gateway 無法連接 Keycloak

1. 驗證服務 DNS 可達性：

```bash
kubectl -n seaweedfs exec seaweedfs-s3-0 -- nslookup keycloakx-http
```

2. 檢查 IAM 配置是否正確掛載：

```bash
kubectl -n seaweedfs exec seaweedfs-s3-0 -- cat /etc/sw/seaweedfs_s3_iam_config
```

### Token Issuer 不匹配

檢查取得的 token 內容：

```bash
# 使用 jq 解析 JWT（需先裝 jq）
# 可在 oidc.go 中添加 debug log 來檢查 token 內容
```

## 參考資源

- [SeaweedFS 官方文檔](https://github.com/seaweedfs/seaweedfs)
- [Keycloak 官方文檔](https://www.keycloak.org/)
- [codecentric Keycloakx Helm Chart](https://github.com/codecentric/helm-charts)
- [MinIO Go SDK](https://github.com/minio/minio-go)

## 許可證

請根據你的項目選擇適當的許可證。

---

**更新日期**：2025 年 12 月 14 日
