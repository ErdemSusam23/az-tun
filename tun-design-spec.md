# tun - Design Specification

> Bu dokuman, `tun` projesinin MVP tasarimini netlestirmek icin hazirlanmistir. Odak, ogrenme amacli ama gercekten calisan, minimal bir TCP tunel araci tanimlamaktir.

---

## 1. Amac ve Kapsam

`tun`, yerel makinede calisan bir TCP servisini internete acik bir host uzerinden erisilebilir hale getiren minimal bir TCP tunel aracidir. Proje, kavramsal olarak ngrok benzeri bir yapiyi sadelestirir; ancak amaci tam ozellikli bir urun degil, anlasilir ve uygulanabilir bir MVP ortaya koymaktir.

Bu dokumanin kapsami MVP davranisini, sistem mimarisini, protokol kararlarini, hata semantigini ve test beklentilerini tanimlamaktir.

---

## 2. Problem Tanimi

Yerelde calisan bir servis bazen disaridan gecici olarak erisilebilir hale getirilmek istenir. Normalde bu ihtiyac router ayari, port forwarding, public IP yonetimi veya ucuncu parti bir tunel servisi gerektirir.

`tun`, bu problemi iki parcali bir mimari ile cozer:

- Internete acik bir hostta calisan `tun-server`
- Yerel makinede calisan `tun-client`

Bu sistem HTTP dahil herhangi bir TCP servisini tasiyabilir. Uygulama seviyesindeki protokolu parse etmez, yorumlamaz veya donusturmez; yalnizca iki uc arasindaki TCP akisina aracilik eder.

---

## 3. Sistem Mimarisi

Sistem iki binary'den olusur:

- `tun-server`
  - Internete acik bir hostta calisir.
  - Bir adet sabit control port dinler.
  - Bir adet sabit public port dinler.
  - Client oturumunu yonetir ve disaridan gelen baglantilari ilgili client veri stream'i ile esler.

- `tun-client`
  - Yerel makinede calisir.
  - `tun-server` uzerindeki control port'a kalici bir TCP baglantisi acar.
  - Server'dan gelen baglanti bildirimlerine gore ayri veri stream'leri acar.
  - Veriyi yereldeki hedef TCP servisine iletir.

Sistem iki farkli duzleme ayrilir:

- Kontrol duzlemi
  - JSON mesajlar kullanilir.
  - Auth, yeni baglanti bildirimi, stream esleme ve kapanis olaylari burada yonetilir.

- Veri duzlemi
  - Ham TCP byte akisi tasinir.
  - Veri `io.Copy` benzeri sade bir mekanizma ile iki yonlu iletilir.

Bu ayrim sayesinde kontrol mantigi ile veri tasima mantigi birbirinden temiz bicimde ayrilir.

---

## 4. Baglanti Modeli

MVP'de bir adet kalici kontrol baglantisi vardir. Bu baglanti `tun-client` tarafindan `tun-server` uzerindeki control port'a acilir ve oturumun ana yasam cizgisini olusturur.

Disaridan biri `tun-server` uzerindeki public port'a baglandiginda su akis izlenir:

1. `tun-server` yeni dis baglanti icin benzersiz bir `conn_id` uretir.
2. `tun-server`, kontrol kanali uzerinden `tun-client`'a `new_conn` mesaji yollar.
3. `tun-client`, bu `conn_id` icin `tun-server`'a ayri bir veri TCP baglantisi acar.
4. `tun-client`, veri baglantisi uzerinden ilk olarak `open_stream` mesaji gonderir.
5. `tun-server`, bu veri baglantisini bekleyen dis baglantiyla esler.
6. `open_stream` header'i okunduktan sonra ayni veri baglantisindaki kalan tum byte'lar ham TCP verisi olarak ele alinir.
7. Esleme tamamlaninca dis istemci ile yereldeki servis arasinda cift yonlu TCP aktarimi baslar.

Bu modelde her dis baglanti icin ayri bir veri stream'i acilir. Multiplex yapilmaz. Veri baglantisi, ilk `open_stream` header'inin ardindan ham TCP akisi gibi davranir. Bu secim MVP'yi daha sade, debug etmesi daha kolay ve ogrenme acisindan daha okunur hale getirir.

---

## 5. Protokol Tanimi

Kontrol protokolu JSON tabanlidir. JSON seciminin nedeni insan okunur olmasi ve debug surecini kolaylastirmasidir. Veri akisinda ise JSON kullanilmaz; ham TCP veri dogrudan tasinir.

### Mesaj Tipleri

- `auth`
  - Kanal: kontrol kanali
  - Gonderen: client
  - Amac: shared token ile kimlik dogrulama baslatmak
  - Ornek alanlar: `type`, `token`

- `auth_ok`
  - Kanal: kontrol kanali
  - Gonderen: server
  - Amac: auth basarili bilgisini client'a vermek

- `auth_error`
  - Kanal: kontrol kanali
  - Gonderen: server
  - Amac: auth basarisiz bilgisini client'a vermek
  - Beklenen davranis: mesaji takiben baglanti kapatilir

- `new_conn`
  - Kanal: kontrol kanali
  - Gonderen: server
  - Amac: yeni dis baglanti geldigi bilgisini client'a vermek
  - Ornek alanlar: `type`, `conn_id`

- `open_stream`
  - Kanal: veri baglantisi
  - Gonderen: client
  - Amac: acilan veri stream'inin hangi `conn_id` icin geldigini belirtmek
  - Ornek alanlar: `type`, `conn_id`
  - Not: Bu mesaj veri baglantisinda gonderilen ilk JSON header'dir; bu header okunduktan sonra ayni sokette ham TCP aktarimina gecilir

- `close_conn`
  - Kanal: kontrol kanali
  - Gonderen: server veya client
  - Amac: belirli bir `conn_id` icin akis kapanisini bildirmek
  - Not: MVP icin opsiyoneldir, ancak temizlik ve loglama icin faydalidir

- `ping` / `pong`
  - Kanal: kontrol kanali
  - Gonderen: server veya client
  - Amac: baglantinin canliligini sinamak
  - Not: ilk MVP icin zorunlu degildir

### Ornek JSON Mesajlari

```json
{"type":"auth","token":"mytoken"}
{"type":"auth_ok"}
{"type":"new_conn","conn_id":"c1"}
{"type":"open_stream","conn_id":"c1"}
{"type":"close_conn","conn_id":"c1"}
```

---

## 6. MVP Ozellikleri

MVP kapsaminda su ozellikler bulunur:

- Shared token tabanli basit auth
- Tek sabit control port
- Tek sabit public port
- Tek aktif client oturumu
- Tek mantiksal tunel hedefi
- Her dis baglanti icin ayri veri stream'i
- Genel amacli TCP aktarimi
- Birden fazla eszamanli baglantiyi destekleme
- Temel metin tabanli loglama
- Temiz kapanis ve baglanti temizligi

Buradaki "tek mantiksal tunel hedefi" su anlama gelir: MVP bir adet local target adresini bir adet public port ile esler. Ancak bu tek hedef uzerinden birden fazla eszamanli TCP baglantisi tasinabilir.

Bu kapsam, sistemin hem ogrenme amacina hizmet etmesini hem de gercekte calisan bir tunel mantigi sunmasini saglar.

---

## 7. MVP Disi Konular

Asagidaki konular bilerek MVP disinda birakilmistir:

- Dinamik public port tahsisi
- Client'in istedigi public portu talep etmesi
- Otomatik reconnect
- Session resume
- Tek baglanti uzerinden multiplex
- TLS sifreleme
- Web dashboard
- Config dosyasi
- Gelismis kullanici/rol yonetimi
- Birden fazla tuneli ayni anda yonetmeye yonelik urunlestirilmis arayuzler

Bu kararlar kapsam kaymasini engellemek ve sistemi gereksiz karmasikliktan uzak tutmak icindir.

---

## 8. Yasam Dongusu ve Hata Davranisi

MVP'de kontrol baglantisi oturumun merkezidir. `tun-client` ile `tun-server` arasindaki kontrol baglantisi saglikliysa tunel aktif sayilir. Bu baglanti koparsa ilgili oturum bitmis kabul edilir.

### Auth Davranisi

- Client baglandiginda ilk olarak `auth` mesaji yollar.
- Token dogruysa server `auth_ok` gonderir.
- Token yanlissa server `auth_error` gonderir ve oturumu sonlandirir.
- MVP ayni anda yalnizca tek aktif client oturumu destekler.
- Ikinci bir client baglanmaya calisirsa server yeni client baglantisini reddeder.

Auth tamamlanmadan client aktif oturum sahibi sayilmaz.

### Yeni Baglanti Davranisi

- Dis istemci public port'a baglanir.
- Server `conn_id` uretir ve `new_conn` yollar.
- Client belirli bir sure icinde ilgili veri stream'ini acmazsa server bekleyen dis baglantiyi kapatir.

Bu davranis, yarim kalan baglantilarin birikmesini engeller.

### Veri Akisi Kapanisi

- Dis istemci baglantisi kapanirsa ilgili veri stream'i de sonlandirilir.
- Yereldeki hedef servis baglantisi kapanirsa server tarafindaki eslenmis dis baglanti da sonlandirilir.
- `close_conn` varsa loglama ve koordinasyon icin kullanilabilir.

### Kontrol Baglantisi Kopmasi

Kontrol baglantisi koparsa:

- Server o oturuma ait tum aktif veri stream'lerini kapatir.
- Bekleyen ama henuz eslenmemis baglantilar temizlenir.
- Oturum sonlanmis kabul edilir.

Bu MVP'de otomatik toparlama veya aktif stream'leri hayatta tutma denemesi yoktur. Client yeniden baglanirsa bu yeni bir oturumdur.

### Public Port Davranisi

MVP'de public port sabittir ve server bu portu surekli dinler. Aktif bir client oturumu yoksa public port'a gelen baglantilar kabul edildikten hemen sonra kapatilir. Bu yapi, listener yasam dongusunu daha sade tutar ve tunnel unavailable durumunu netlestirir.

---

## 9. Calisma Ortami Varsayimlari

Proje iki asamali dogrulama modeliyle dusunulmustur:

- Asama 1: lokal gelistirme ve lokal test
- Asama 2: internete acik Linux host uzerinde dogrulama

`tun-server` mantiksal olarak internete acik bir hostta calisacak sekilde tasarlanir. Bu host tipik olarak bir VPS veya benzeri bir Linux makine olabilir. Ancak MVP'nin temel gelistirme sureci ucretli bir ortama bagimli degildir; ilk islevsel dogrulama lokal ortamda yapilabilir.

Bu nedenle dokuman, gelistirme icin "once lokal test, sonra deploy edilebilirlik" varsayimini benimser.

---

## 10. Test Stratejisi

Test stratejisi once lokal davranisin dogrulanmasina dayanir. Basit bir yerel TCP servis ayaga kaldirilir ve `tun-client` buna yonlendirilir. `tun-server` ayri portlarda calistirilir. Ardindan public port uzerinden baglanilarak verinin dogru sekilde tunden gecip gecmedigi gozlenir.

HTTP ile test yapmak uygundur, ancak test edilen sey HTTP farkindaligi degil, TCP aktariminin dogrulugudur.

### Fonksiyonel Testler

- Server control port ve public port uzerinde dinliyor mu?
- Client control port'a baglanip auth olabiliyor mu?
- Public port'a gelen baglanti icin `new_conn` olusuyor mu?
- Client veri stream'i acip `open_stream` ile eslesebiliyor mu?
- Public port'a gelen veri local TCP servise ulasiyor mu?
- Local servisten donen veri dis istemciye ulasiyor mu?
- Birden fazla eszamanli baglanti birlikte calisiyor mu?

### Hata Testleri

- Yanlis token auth denemesi reddediliyor mu?
- Client `new_conn` sonrasi veri stream'i acmazsa server bekleyen baglantiyi kapatiyor mu?
- Local servis kapaliysa baglanti temiz bicimde sonlaniyor mu?
- Dis istemci aktarim sirasinda koparsa ilgili stream temizleniyor mu?
- Kontrol baglantisi kapaninca aktif stream'ler sonlaniyor mu?

### Gozlemlenebilirlik

MVP'de ayrintili metrik sistemi zorunlu degildir. Ancak asagidaki olaylar loglanmalidir:

- Auth basarili veya basarisiz sonucu
- Yeni dis baglanti olusumu
- `conn_id` eslemesi
- Baglanti kapanislari
- Veri stream'i acma hatalari
- Kontrol baglantisi kopmasi

Bu loglar, ogrenme surecini desteklemek ve debug suresini kisaltmak icin yeterlidir.

---

## 11. Basari Kriterleri

MVP asagidaki kosullar saglandiginda basarili kabul edilir:

- `tun-server` beklenen portlarda ayaga kalkar
- `tun-client` server'a baglanir ve auth olur
- Public port'a gelen baglanti client'a bildirilebilir
- Client ilgili veri stream'ini acabilir
- Veri iki yonlu olarak aktarilir
- HTTP dahil genel TCP servisleri protokol farkindaligi olmadan tasinabilir
- Birden fazla eszamanli baglanti calisabilir
- Kopma durumlarinda baglantilar asili kalmadan temizlenir
- Temel loglar ile akis izlenebilir

Bu kriterler saglandiginda proje, ogrenme odakli ama calisan bir TCP tunel MVP'si olarak kabul edilir.
