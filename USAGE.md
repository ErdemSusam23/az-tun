# az-tun - Kullanım Rehberi

## Hızlı Başlangıç

### Gereksinimler

- Go 1.21+
- İnternete açık bir sunucu (VPS) veya lokal test için iki terminal

### 1. Derleme

```bash
# Server binary'si
go build -o bin/az-tun-server.exe ./cmd/server

# Client binary'si
go build -o bin/az-tun-client.exe ./cmd/client
```

---

## Kullanım Senaryoları

### Senaryo 1: Lokal Geliştirme ve Test

Aynı makinede hem server hem client çalıştırarak tünel mantığını öğrenmek ve test etmek için.

**Terminal 1 - Server'ı Başlat:**
```bash
go run ./cmd/server --control :7000 --public :9000 --token secret
```

Çıktı:
```
az-tun-server 2026/04/03 12:00:00 starting control listener on :7000
az-tun-server 2026/04/03 12:00:00 starting public listener on :9000
```

**Terminal 2 - Yerel Bir Servis Başlat (örnek):**
```bash
# Basit bir HTTP server
python -m http.server 8080
```

**Terminal 3 - Client'ı Başlat:**
```bash
go run ./cmd/client --server 127.0.0.1:7000 --local 127.0.0.1:8080 --token secret
```

Çıktı:
```
az-tun-client 2026/04/03 12:00:01 connecting to server 127.0.0.1:7000
az-tun-client 2026/04/03 12:00:01 forwarding public traffic to local target 127.0.0.1:8080
```

**Terminal 4 - Test Et:**
```bash
# Public port üzerinden yerel servise eriş
curl http://127.0.0.1:9000
```

> **Sonuç:** `127.0.0.1:9000`'e gelen istekler `127.0.0.1:8080`'deki servise yönlendirilir.

---

### Senaryo 2: Gerçek Tünel (VPS Üzerinden)

Yerel makinedeki bir servisi internete açmak için.

#### Ön Koşullar

| Bileşen | Gereksinim |
|---------|------------|
| VPS | Public IP, firewall açık (7000, 9000) |
| Yerel Makine | Giden bağlantı yeterli |
| Local Servis | Çalışır durumda (örn. localhost:3000) |

#### Adım 1: VPS'de Server'ı Çalıştır

```bash
# VPS'e bağlan
ssh user@vps-ip

# Binary'i kopyala (veya VPS'de derle)
scp bin/az-tun-server.exe user@vps-ip:/opt/tun/

# Çalıştır
./az-tun-server --control :7000 --public :9000 --token mySecretToken123
```

#### Adım 2: Firewall Kurallarını Ayarla

```bash
# Ubuntu/Debian (ufw)
sudo ufw allow 7000/tcp
sudo ufw allow 9000/tcp

# CentOS/RHEL (firewalld)
sudo firewall-cmd --permanent --add-port=7000/tcp
sudo firewall-cmd --permanent --add-port=9000/tcp
sudo firewall-cmd --reload
```

#### Adım 3: Yerel Makinede Client'ı Çalıştır

```bash
./az-tun-client --server vps-ip:7000 --local 127.0.0.1:3000 --token mySecretToken123
```

#### Adım 4: Dışarıdan Erişim

Artık herhangi bir kişi şu adrese erişebilir:
```
http://vps-ip:9000
```

Bu istek senin yerel makinen `localhost:3000`'e ulaşır.

---

## Komut Satırı Seçenekleri

### az-tun-server

| Flag | Varsayılan | Açıklama |
|------|------------|----------|
| `--control` | `:7000` | Control listener adresi (client bağlantıları için) |
| `--public` | `:9000` | Public listener adresi (dış kullanıcı trafiği için) |
| `--token` | *(boş)* | Shared auth token (client'lar bu token'ı kullanmalı) |

**Örnekler:**
```bash
# Özel portlar
./az-tun-server --control :8080 --public :8443 --token abc123

# Belirli IP'ye bağla
./az-tun-server --control 127.0.0.1:7000 --public 0.0.0.0:9000 --token abc123
```

### az-tun-client

| Flag | Varsayılan | Açıklama |
|------|------------|----------|
| `--server` | `127.0.0.1:7000` | Server control adresi (`host:control-port`) |
| `--local` | `127.0.0.1:8080` | Yerel hedef adresi (`host:port`) |
| `--token` | *(boş)* | Shared auth token (server ile aynı olmalı) |

**Örnekler:**
```bash
# Uzak sunucuya bağlan
./az-tun-client --server 203.0.113.50:7000 --local 127.0.0.1:8080 --token abc123

# Farklı bir local servise yönlendir
./az-tun-client --server 203.0.113.50:7000 --local 192.168.1.100:3000 --token abc123
```

---

## Kullanım Örnekleri

### 1. Webhook Test (Stripe, GitHub, vb.)

Yerel development sırasında webhook'ları test etmek için:

```bash
# Yerel webhook endpoint'in: localhost:3000/webhook
./az-tun-client --server vps:7000 --local 127.0.0.1:3000 --token secret

# Webhook URL olarak kullan:
# http://vps-ip:9000/webhook
```

### 2. Yerel API Demo

Takım arkadaşına yerel API'ni göstermek için:

```bash
# API: localhost:5000
./az-tun-client --server vps:7000 --local 127.0.0.1:5000 --token secret

# Takım arkadaşına ver:
# http://vps-ip:9000/api/users
```

### 3. SSH Tüneli

Yerel makineye SSH erişimi sağlamak için:

```bash
# Client: SSH portunu tünele
./az-tun-client --server vps:7000 --local 127.0.0.1:22 --token secret

# Dışarıdan SSH:
ssh -p 9000 user@vps-ip
```

### 4. Veritabanı Erişimi (Geliştirme)

> ⚠️ **Uyarı:** Sadece geliştirme/test için. Production'da TLS olmadan veritabanı tünellemeyin.

```bash
# Client: PostgreSQL portunu tünele
./az-tun-client --server vps:7000 --local 127.0.0.1:5432 --token secret

# Dışarıdan bağlan:
psql -h vps-ip -p 9000 -U postgres
```

---

## Sorun Giderme

### "connection refused" Hatası

**Sebep:** Server çalışmıyor veya port yanlış.

```bash
# Server'ın çalıştığını doğrula
netstat -tlnp | grep 7000
netstat -tlnp | grep 9000

# Veya
ss -tlnp | grep 7000
```

**Çözüm:** Server'ı başlat ve portların doğru olduğundan emin ol.

---

### "auth failed" Hatası

**Sebep:** Token uyuşmazlığı.

```
az-tun-client 2026/04/03 12:00:01 auth failed
```

**Çözüm:** Server ve client'ta aynı token'ı kullandığından emin ol:

```bash
# Server
./az-tun-server --token myToken123 ...

# Client (AYNI token)
./az-tun-client --token myToken123 ...
```

---

### "second client rejected" Davranışı

**Sebep:** MVP'de aynı anda sadece tek client desteklenir.

```
az-tun-server 2026/04/03 12:00:05 auth rejected (session already claimed)
```

**Çözüm:** Mevcut client'ı kapat (`Ctrl+C`), yeni client'ı başlat.

---

### Tünel Çalışıyor Ama Veri Gitmiyor

**Kontrol Listesi:**

1. **Local servis çalışıyor mu?**
   ```bash
   curl http://127.0.0.1:8080  # Doğrudan erişim testi
   ```

2. **Client server'a bağlı mı?**
   - Client loglarında `connecting to server` ve auth başarılı mesajı var mı?

3. **Firewall açık mı?** (VPS senaryosunda)
   ```bash
   sudo ufw status
   # 7000 ve 9000 ALLOW olmalı
   ```

4. **Eşzamanlı bağlantı limiti:**
   - MVP'de her dış bağlantı için ayrı socket açılır.
   - Çok fazla bağlantı = çok fazla socket (resource tüketimi).

---

### Debug İpuçları

#### 1. Raw JSON Mesajlarını Görüntüle

Server kontrol port'una doğrudan bağlanarak JSON mesajlarını görebilirsin:

```bash
# Bir terminalde auth gönder
echo '{"type":"auth","token":"secret"}' | nc 127.0.0.1 7000

# Server loglarında auth sonucu görünür
```

#### 2. Public Port'a Direkt İstek

```bash
# Client bağlıyken
curl -v http://127.0.0.1:9000

# Beklenen: Local servisin cevabı
```

#### 3. Bağlantı Sayısını Kontrol Et

```bash
# Aktif TCP bağlantıları
netstat -an | grep 9000
ss -tnp | grep 9000
```

---

## Test Komutları

```bash
# Tüm testleri çalıştır
go test ./... -v

# Belirli bir paketi test et
go test ./internal/server -v

# Coverage ile test et
go test ./... -coverprofile=coverage.out
go tool cover -html=coverage.out
```

---

## Mimari Notlar

### Connection Lifecycle

```
Client Başlatma:
  dial(control) → auth → auth_ok → loop(new_conn)

Yeni Dış Bağlantı:
  public:Accept() → new_conn → client:open_stream → Relay başlat

Kontrol Bağlantısı Koparsa:
  ctx.Done() → session release → pending cleanup → tünel kapanır
```

### Log Anlamları

| Log | Anlam |
|-----|-------|
| `starting control listener on :7000` | Server control port dinlemeye başladı |
| `starting public listener on :9000` | Server public port dinlemeye başladı |
| `connecting to server 127.0.0.1:7000` | Client server'a bağlanıyor |
| `forwarding public traffic to local target 127.0.0.1:8080` | Client tüneli kurdu |
| `auth rejected` | Token yanlış veya session dolu |
| `unknown conn id` | Client'ın açtığı stream ID'si server'da bilinmiyor (timeout oldu) |

---

## Sınırlamalar (MVP)

| Sınırlama | Açıklama | Çözüm |
|-----------|----------|-------|
| Tek client | Aynı anda sadece 1 client | v2: Multi-tenant |
| TLS yok | Şifreleme yok | v2: TLS wrapper |
| Reconnect yok | Kopunca yeniden bağlanma yok | Client'ı tekrar başlat |
| Sabit port | Dinamik port tahsisi yok | v2: Port pool |
| Multiplex yok | Her bağlantı ayrı socket | v2: Stream multiplex |

---

*Son Güncelleme: 2026-04-03 | Versiyon: MVP*
