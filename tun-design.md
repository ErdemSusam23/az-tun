# tun — Draft Design Dokümantasyonu

> Bu döküman bir taslaktır. Amaç projenin ne yaptığını, nasıl çalıştığını ve MVP kapsamını netleştirmektir.

---

## Proje nedir?

`tun`, yerel makinedeki bir portu internet üzerinden erişilebilir hale getiren minimal bir TCP tünel aracıdır. ngrok'un çok basit bir Go klonudur.

Klasik kullanım senaryosu: localhost:8080'de çalışan bir backend'i, arkadaşına ya da webhook test için dışarıya açmak istiyorsun. Normalde router'da port forwarding ayarlamak gerekir ya da ngrok gibi bir servis kullanırsın. `tun` bunu kendi sunucun üzerinden yapar.

---

## Nasıl çalışır?

İki ayrı binary vardır:

**tun-server** — İnternete açık bir sunucuda çalışır (VPS, Fly.io vb.). İki port dinler: biri client'ların bağlanması için (kontrol kanalı), diğeri dışarıdan gelen kullanıcı trafiği için (public port).

**tun-client** — Yerel makinede çalışır. Server'a bağlanır, "benim için public port aç" der. O andan itibaren o porta gelen her bağlantıyı alır ve local servise iletir.

Trafik akışı şöyle:

```
Dışarıdaki kullanıcı
      │
      ▼
tun-server (public port, örn. :9000)
      │   TCP bağlantısı
      ▼
tun-client (senin bilgisayarın)
      │   
      ▼
local servis (örn. localhost:8080)
```

Client ile server arasındaki bağlantı kalıcıdır. Server yeni bir bağlantı geldiğinde bunu client'a haber verir, client da yeni bir TCP stream açarak trafiği iletir.

---

## Temel kavramlar

**Kontrol kanalı:** Client ile server arasındaki kalıcı TCP bağlantısı. Server bu kanal üzerinden client'a mesaj gönderir: "yeni bağlantı geldi, bir stream aç."

**Veri stream'i:** Her gelen kullanıcı bağlantısı için ayrı bir TCP bağlantısı. Client bu stream'i açar, bir ucu server'daki kullanıcıyla diğer ucu local servisle konuşur.

**io.Copy:** İki TCP bağlantısı arasındaki veri aktarımının tamamı `io.Copy` ile olur. Veriyi okuyup yazmanın en basit ve verimli yolu bu.

---

## Proje yapısı

```
tun/
├── cmd/
│   ├── server/
│   │   └── main.go        # tun-server binary
│   └── client/
│       └── main.go        # tun-client binary
├── internal/
│   ├── proto/
│   │   └── message.go     # kontrol kanalı mesaj formatı
│   ├── tunnel/
│   │   ├── server.go      # server mantığı
│   │   └── client.go      # client mantığı
│   └── forward/
│       └── forward.go     # iki bağlantı arasında veri kopyalama
├── go.mod
└── README.md
```

`proto` paketi küçük ama kritik. Client ile server JSON ya da basit bir binary protokol ile konuşur. İlk versiyonda JSON yeterli — `{"type": "new_conn", "id": "abc123"}` gibi.

---

## MVP kapsamı

MVP'de şu soruların cevabı "evet" olmalı:

- `tun-server` çalıştırılabiliyor ve iki portu dinliyor mu?
- `tun-client` server'a bağlanıp local bir portu tüneliyor mu?
- Dışarıdan gelen HTTP trafiği local servise ulaşıyor mu?
- Birden fazla eş zamanlı bağlantı çalışıyor mu?

MVP'ye dahil olan özellikler:

- Tek tünel (bir local port → bir public port)
- Token tabanlı basit auth (client bağlanırken token gönderir)
- Bağlantı istatistiği: kaç byte gitti/geldi, kaç aktif bağlantı var
- Temiz kapatma: client kesilince server public portu kapatır

MVP'ye dahil **olmayan** özellikler:

- HTTP/HTTPS subdomain yönlendirme (ngrok'taki `abc123.ngrok.io` tarzı)
- Birden fazla tünel aynı anda
- TLS şifreleme (client-server arası)
- Web dashboard
- Config dosyası

---

## Kullanım

```bash
# Sunucuda
tun-server --control-port 7000 --public-port 9000

# Yerel makinede
tun-client --server sunucu-ip:7000 --local 8080 --token mytoken

# Artık dışarıdan sunucu-ip:9000'e gelen trafik localhost:8080'e gidiyor
```

---

## Riskler ve belirsizlikler

**Backpressure:** Local servis yavaş veri okursa buffer dolabilir. `io.Copy` bunu kendisi yönetir ama ciddi yük altında test edilmeli.

**Client kopunca ne olur:** Server tarafında yarım kalan bağlantılar temizlenmeli. Context ile bağlı goroutine'lar iptal edilmeli.

**Tek public port yeterli mi:** MVP için evet. İleride birden fazla tünel için port pool ya da subdomain routing gerekir ama bu v2 konusu.

---

## Sonraki adımlar (v2 fikirleri)

- Birden fazla eş zamanlı tünel
- TLS (client-server arası şifreli kanal)
- HTTP subdomain routing
- Web UI: aktif tüneller, trafik istatistikleri
