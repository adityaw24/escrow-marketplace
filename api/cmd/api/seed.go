package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"escrow-marketplace/api/internal/auth"
)

// demoPassword is published in the README and on the login page.
const demoPassword = "demo-password-123"

// Demo accounts. The first three are the ones the README and login page name;
// the rest fill the marketplace so browsing, dashboards and the admin pages
// have something to show. Every account uses demoPassword.
var demoUsers = []struct{ key, email, name, role string }{
	{"buyer", "demo.buyer@example.com", "Demo Buyer", "buyer"},
	{"seller", "demo.seller@example.com", "Demo Seller", "seller"},
	{"admin", "demo.admin@example.com", "Demo Admin", "admin"},
	{"rina", "rina.kartika@example.com", "Rina Kartika", "seller"},
	{"bagus", "bagus.pratama@example.com", "Bagus Pratama", "seller"},
	{"sari", "sari.wulandari@example.com", "Sari Wulandari", "seller"},
	{"dimas", "dimas.saputra@example.com", "Dimas Saputra", "seller"},
	{"putri", "putri.maharani@example.com", "Putri Maharani", "seller"},
	{"andi", "andi.wijaya@example.com", "Andi Wijaya", "buyer"},
	{"maya", "maya.lestari@example.com", "Maya Lestari", "buyer"},
	{"fajar", "fajar.nugroho@example.com", "Fajar Nugroho", "buyer"},
}

type demoListing struct {
	key, seller, title, description, category string
	price                                     int64
	days                                      int32
	status                                    string // "" means active
}

var demoListings = []demoListing{
	// The demo seller's listings come first; their titles match the original seed.
	{"logo", "seller", "Desain logo profesional", "Logo modern untuk brand kamu, termasuk 3 revisi dan file vektor.", "design", 150000, 3, ""},
	{"compro", "seller", "Pembuatan website company profile", "Website company profile responsif dengan Next.js, siap dipasang di domain kamu.", "development", 1000000, 14, ""},
	{"seo", "seller", "Artikel SEO 1.000 kata", "Artikel blog orisinal yang dioptimasi SEO, termasuk riset kata kunci dan satu revisi.", "writing", 120000, 2, ""},
	{"landing", "seller", "Landing page untuk kampanye produk", "Satu halaman promosi dengan formulir pendaftaran, cepat dibuka di HP dan siap dipasang pixel iklan.", "development", 650000, 7, ""},

	{"brand", "rina", "Paket identitas brand lengkap", "Logo, palet warna, tipografi dan panduan brand 12 halaman dalam format PDF dan vektor.", "design", 1200000, 10, ""},
	{"feed", "rina", "Desain 9 konten feed Instagram", "Sembilan desain feed yang seragam untuk satu bulan, lengkap dengan file Canva yang bisa kamu ubah sendiri.", "design", 250000, 4, ""},
	{"menu", "rina", "Desain menu kafe dan restoran", "Menu cetak dua sisi dan versi digital untuk QR, dengan foto produk yang kamu kirim.", "design", 300000, 5, ""},

	{"api", "bagus", "REST API dengan Go dan PostgreSQL", "API lengkap dengan autentikasi, dokumentasi OpenAPI dan pengujian otomatis, siap dideploy.", "development", 3500000, 21, ""},
	{"bugfix", "bagus", "Perbaikan bug website Laravel atau Next.js", "Saya cari penyebab bug di website kamu dan memperbaikinya, termasuk penjelasan singkat apa yang berubah.", "development", 200000, 2, ""},
	{"shop", "bagus", "Toko online dengan pembayaran Xendit", "Katalog produk, keranjang, checkout dan pembayaran QRIS atau virtual account, dengan panel admin sederhana.", "development", 5000000, 30, ""},

	{"copy", "sari", "Copywriting halaman penjualan", "Naskah halaman penjualan yang menjual manfaat, bukan fitur, dengan dua versi judul untuk diuji.", "writing", 400000, 3, ""},
	{"translate", "sari", "Terjemahan Inggris ke Indonesia", "Terjemahan natural untuk dokumen, artikel atau aplikasi, hingga 2.000 kata per pesanan.", "writing", 180000, 2, ""},
	{"ebook", "sari", "Penulisan ebook 30 halaman", "Ebook untuk lead magnet atau dijual, dari kerangka, isi sampai tata letak siap unduh.", "writing", 1500000, 14, "paused"},

	{"promo", "dimas", "Video promosi produk 30 detik", "Video pendek untuk Reels dan TikTok dari footage yang kamu kirim, dengan musik bebas royalti dan teks.", "video", 450000, 5, ""},
	{"motion", "dimas", "Animasi logo 5 detik", "Animasi intro logo untuk video YouTube atau presentasi, dalam format MP4 dan GIF.", "video", 200000, 3, ""},
	{"edit", "dimas", "Editing video YouTube hingga 15 menit", "Potong, warna, subtitle dan thumbnail untuk satu video YouTube.", "video", 350000, 4, ""},

	{"ads", "putri", "Setup iklan Meta Ads", "Riset audiens, tiga materi iklan dan pengaturan kampanye pertama, termasuk laporan setelah tujuh hari.", "marketing", 750000, 7, ""},
	{"ig", "putri", "Kelola Instagram bisnis satu bulan", "Dua belas posting, caption, jadwal unggah dan balasan komentar selama satu bulan.", "marketing", 1800000, 30, ""},
	{"audit", "putri", "Audit SEO website", "Laporan masalah teknis, kata kunci yang bisa dikejar dan daftar perbaikan yang diurutkan menurut dampaknya.", "other", 500000, 5, ""},
}

// A demo order is told as the story of how it got to its status. Times are
// offsets from when the order was created, which is `age` before now.
type demoOrder struct {
	listing, buyer string
	age            time.Duration
	requirements   string
	steps          []demoStep
	messages       []demoMessage
	method         string // payment method shown for paid orders
}

type demoStep struct {
	action string
	after  time.Duration
	note   string
}

type demoMessage struct {
	from  string // "buyer" or "seller"
	after time.Duration
	body  string
}

const (
	hour = time.Hour
	day  = 24 * time.Hour
)

// Each path ends in one status. Background jobs cancel unpaid orders after 25
// hours and accept deliveries after 3 days, so open orders stay inside those windows.
var demoOrders = []demoOrder{
	// Completed, then paid out: the demo seller's withdrawable balance comes from these.
	{listing: "logo", buyer: "buyer", age: 34 * day, method: "QRIS",
		requirements: "Nama brand: Kopi Senja. Nuansa hangat, cokelat dan oranye, untuk kedai kopi kecil.",
		steps: []demoStep{{"pay", 20 * time.Minute, ""}, {"start", 2 * hour, ""},
			{"deliver", 2*day + 5*hour, "Tiga konsep logo terlampir dalam PNG dan SVG. Konsep kedua memakai cangkir dengan matahari terbenam."},
			{"accept", 2*day + 9*hour, ""}},
		messages: []demoMessage{
			{"buyer", 30 * time.Minute, "Halo, referensi logo yang saya suka sudah saya tulis di kebutuhan ya."},
			{"seller", 2 * hour, "Siap, saya mulai hari ini. Konsep pertama saya kirim lusa."},
			{"buyer", 2*day + 8*hour, "Konsep kedua pas sekali, terima kasih!"},
		}},
	{listing: "compro", buyer: "andi", age: 29 * day, method: "BANK_TRANSFER",
		requirements: "Website untuk konsultan pajak: beranda, layanan, tentang kami dan kontak WhatsApp.",
		steps: []demoStep{{"pay", 1 * hour, ""}, {"start", 5 * hour, ""},
			{"deliver", 11 * day, "Website sudah online di domain staging, tautan dan akses admin ada di pesan."},
			{"request_revision", 11*day + 6*hour, "Tolong tambahkan halaman FAQ dan ganti foto tim."},
			{"deliver", 12*day + 4*hour, "Halaman FAQ sudah ditambahkan dan foto tim sudah diganti."},
			{"accept", 12*day + 7*hour, ""}},
		messages: []demoMessage{
			{"seller", 6 * hour, "Boleh kirim logo dan teks profil perusahaannya?"},
			{"buyer", 8 * hour, "Sudah saya kirim lewat email ya, cek folder Drive yang saya bagikan."},
		}},
	{listing: "seo", buyer: "maya", age: 21 * day, method: "EWALLET",
		requirements: "Topik: tips merawat tanaman hias di apartemen. Kata kunci utama: tanaman indoor.",
		steps: []demoStep{{"pay", 10 * time.Minute, ""}, {"start", 1 * hour, ""},
			{"deliver", 1*day + 20*hour, "Artikel 1.050 kata beserta daftar kata kunci turunan."},
			{"auto_accept", 4*day + 20*hour, ""}}},
	{listing: "landing", buyer: "fajar", age: 16 * day, method: "QRIS",
		requirements: "Landing page pre-order sepatu lokal, ada hitung mundur dan formulir WhatsApp.",
		steps: []demoStep{{"pay", 15 * time.Minute, ""}, {"start", 3 * hour, ""},
			{"deliver", 5 * day, "Landing page selesai, sudah dipasang Meta Pixel sesuai ID yang dikirim."},
			{"accept", 5*day + 2*hour, ""}}},

	// Completed for the other sellers.
	{listing: "brand", buyer: "andi", age: 25 * day, method: "BANK_TRANSFER",
		requirements: "Identitas brand untuk kantor konsultan, kesan tepercaya dan modern.",
		steps: []demoStep{{"pay", 30 * time.Minute, ""}, {"start", 4 * hour, ""},
			{"deliver", 8 * day, "Panduan brand 12 halaman dan semua file logo terlampir."},
			{"accept", 8*day + 3*hour, ""}}},
	{listing: "api", buyer: "buyer", age: 40 * day, method: "BANK_TRANSFER",
		requirements: "API untuk aplikasi absensi karyawan: login, check-in dengan lokasi, dan rekap bulanan.",
		steps: []demoStep{{"pay", 40 * time.Minute, ""}, {"start", 6 * hour, ""},
			{"deliver", 18 * day, "Repositori, dokumentasi OpenAPI dan panduan deploy sudah saya bagikan."},
			{"accept", 19 * day, ""}},
		messages: []demoMessage{
			{"buyer", 1 * hour, "Database-nya pakai PostgreSQL yang sudah ada ya, nanti saya kirim aksesnya."},
			{"seller", 7 * hour, "Baik. Saya pakai migrasi supaya skemanya tercatat rapi."},
		}},
	{listing: "copy", buyer: "maya", age: 12 * day, method: "EWALLET",
		requirements: "Halaman penjualan kelas online merajut untuk pemula.",
		steps: []demoStep{{"pay", 5 * time.Minute, ""}, {"start", 2 * hour, ""},
			{"deliver", 2 * day, "Naskah lengkap dengan dua versi judul."}, {"accept", 2*day + 5*hour, ""}}},
	{listing: "promo", buyer: "fajar", age: 9 * day, method: "QRIS",
		requirements: "Video 30 detik untuk peluncuran sepatu, gaya energik.",
		steps: []demoStep{{"pay", 20 * time.Minute, ""}, {"start", 1 * hour, ""},
			{"deliver", 3 * day, "Video final 9:16 dan 1:1 sudah diunggah."}, {"accept", 3*day + 1*hour, ""}}},
	{listing: "ads", buyer: "andi", age: 14 * day, method: "BANK_TRANSFER",
		requirements: "Iklan untuk jasa konsultasi pajak, target pemilik UMKM di Jabodetabek.",
		steps: []demoStep{{"pay", 45 * time.Minute, ""}, {"start", 5 * hour, ""},
			{"deliver", 6 * day, "Kampanye sudah berjalan, laporan hari ke-7 terlampir."}, {"accept", 6*day + 8*hour, ""}}},

	// Delivered, waiting for the buyer (inside the 3-day auto-accept window).
	{listing: "compro", buyer: "buyer", age: 13 * day, method: "BANK_TRANSFER",
		requirements: "Company profile untuk studio arsitek, fokus ke portofolio proyek dengan galeri foto.",
		steps: []demoStep{{"pay", 30 * time.Minute, ""}, {"start", 3 * hour, ""},
			{"deliver", 13*day - 20*hour, "Website sudah siap di staging, galeri bisa diisi dari panel admin."}},
		messages: []demoMessage{
			{"seller", 13*day - 20*hour + 10*time.Minute, "Silakan dicek, kalau ada yang kurang pakai tombol minta revisi ya."},
		}},
	{listing: "feed", buyer: "maya", age: 5 * day, method: "QRIS",
		requirements: "Feed untuk toko tanaman hias, warna hijau muda dan krem.",
		steps: []demoStep{{"pay", 10 * time.Minute, ""}, {"start", 1 * hour, ""},
			{"deliver", 5*day - 30*hour, "Sembilan desain feed dan tautan Canva terlampir."}}},

	// In progress, one of them after a revision request.
	{listing: "logo", buyer: "andi", age: 4 * day, method: "EWALLET",
		requirements: "Logo untuk kantor konsultan pajak, gunakan warna biru tua.",
		steps: []demoStep{{"pay", 15 * time.Minute, ""}, {"start", 2 * hour, ""},
			{"deliver", 2 * day, "Dua konsep awal terlampir."},
			{"request_revision", 2*day + 6*hour, "Konsep pertama bagus, tapi hurufnya tolong dibuat lebih tegas."}},
		messages: []demoMessage{
			{"buyer", 2*day + 6*hour, "Revisinya tidak mendesak, minggu ini juga tidak apa-apa."},
			{"seller", 2*day + 9*hour, "Siap, saya kirim versi revisi besok siang."},
		}},
	{listing: "shop", buyer: "buyer", age: 6 * day, method: "BANK_TRANSFER",
		requirements: "Toko online untuk batik tulis, sekitar 40 produk, pembayaran QRIS dan virtual account.",
		steps:        []demoStep{{"pay", 1 * hour, ""}, {"start", 8 * hour, ""}},
		messages: []demoMessage{
			{"seller", 9 * hour, "Saya mulai dari katalog dan checkout. Foto produk bisa dikirim bertahap."},
			{"buyer", 1 * day, "Oke, foto 20 produk pertama sudah saya unggah ke Drive."},
		}},
	{listing: "edit", buyer: "fajar", age: 2 * day, method: "QRIS",
		requirements: "Video review sepatu 12 menit, tambahkan subtitle Indonesia.",
		steps:        []demoStep{{"pay", 5 * time.Minute, ""}, {"start", 3 * hour, ""}}},

	// Paid, waiting for the seller to start.
	{listing: "seo", buyer: "buyer", age: 5 * hour, method: "QRIS",
		requirements: "Topik: cara memilih laptop untuk mahasiswa. Kata kunci: laptop mahasiswa.",
		steps:        []demoStep{{"pay", 10 * time.Minute, ""}}},
	{listing: "menu", buyer: "andi", age: 9 * hour, method: "EWALLET",
		requirements: "Menu untuk kafe keluarga, 24 item makanan dan minuman.",
		steps:        []demoStep{{"pay", 30 * time.Minute, ""}}},

	// Waiting for payment (well inside the 25-hour window).
	{listing: "landing", buyer: "buyer", age: 40 * time.Minute,
		requirements: "Landing page webinar gratis dengan formulir pendaftaran."},
	{listing: "translate", buyer: "maya", age: 3 * hour,
		requirements: "Terjemahan syarat dan ketentuan aplikasi, sekitar 1.800 kata."},

	// Cancelled: once by the buyer, once by the system after the payment window.
	{listing: "motion", buyer: "fajar", age: 8 * day,
		requirements: "Animasi logo untuk channel YouTube.",
		steps:        []demoStep{{"cancel", 2 * hour, "Salah pilih paket, saya pesan ulang nanti."}}},
	{listing: "audit", buyer: "buyer", age: 10 * day,
		requirements: "Audit SEO untuk blog pribadi.",
		steps:        []demoStep{{"expire", 25 * hour, ""}}},
}

// What each action does to an order.
var demoTransitions = map[string]struct {
	to, by string // by: buyer, seller or system
}{
	"pay":              {"paid", "system"},
	"start":            {"in_progress", "seller"},
	"deliver":          {"delivered", "seller"},
	"request_revision": {"in_progress", "buyer"},
	"accept":           {"completed", "buyer"},
	"auto_accept":      {"completed", "system"},
	"cancel":           {"cancelled", "buyer"},
	"expire":           {"cancelled", "system"},
}

// seedDemo creates the demo accounts (verified, with the published password),
// their listings, and a history of orders in every status with messages,
// payments, the matching ledger entries and a payout. Safe to run again:
// accounts are updated in place, missing listings are added, and the orders
// and payout are only added the first time. Existing orders are not touched.
func seedDemo() error {
	if os.Getenv("APP_ENV") == "production" {
		return errors.New("seed-demo refuses to run with APP_ENV=production")
	}
	url, err := databaseURL()
	if err != nil {
		return err
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	hash, err := auth.HashPassword(demoPassword)
	if err != nil {
		return err
	}
	feeBPS := int64(500)
	if v := os.Getenv("PLATFORM_FEE_BPS"); v != "" {
		if feeBPS, err = strconv.ParseInt(v, 10, 64); err != nil {
			return fmt.Errorf("PLATFORM_FEE_BPS: %w", err)
		}
	}

	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		users := map[string]string{}
		for _, u := range demoUsers {
			var id string
			err := tx.QueryRow(ctx, `
				INSERT INTO users (email, name, password_hash, role, email_verified_at)
				VALUES ($1, $2, $3, $4, now())
				ON CONFLICT (email) DO UPDATE
				SET name = EXCLUDED.name, password_hash = EXCLUDED.password_hash, role = EXCLUDED.role,
				    email_verified_at = coalesce(users.email_verified_at, now()), updated_at = now()
				RETURNING id`, u.email, u.name, hash, u.role).Scan(&id)
			if err != nil {
				return err
			}
			users[u.key] = id
		}

		listings := map[string]demoListingRow{}
		added := 0
		for _, l := range demoListings {
			row := demoListingRow{seller: users[l.seller], title: l.title, price: l.price, days: l.days}
			err := tx.QueryRow(ctx, `SELECT id FROM listings WHERE seller_id = $1 AND title = $2 LIMIT 1`,
				row.seller, l.title).Scan(&row.id)
			if errors.Is(err, pgx.ErrNoRows) {
				status := l.status
				if status == "" {
					status = "active"
				}
				err = tx.QueryRow(ctx, `
					INSERT INTO listings (seller_id, title, description, category, price, delivery_days, status, created_at, updated_at)
					VALUES ($1, $2, $3, $4, $5, $6, $7, now() - $8::interval, now() - $8::interval)
					RETURNING id`,
					row.seller, l.title, l.description, l.category, l.price, l.days, status,
					fmt.Sprintf("%d days", 45-added)).Scan(&row.id)
				added++
			}
			if err != nil {
				return fmt.Errorf("listing %q: %w", l.title, err)
			}
			listings[l.key] = row
		}

		// The first demo invoice marks that the orders were seeded before.
		// Orders people placed themselves are left as they are.
		var seeded bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM payments WHERE provider_ref = $1)`, demoInvoiceRef(0)).Scan(&seeded); err != nil {
			return err
		}
		if seeded {
			slog.Info("demo data ready; orders were seeded before", "password", demoPassword, "listings_added", added)
			return nil
		}

		now := time.Now()
		for i, o := range demoOrders {
			if err := seedOrder(ctx, tx, now, i, o, users, listings[o.listing], feeBPS); err != nil {
				return fmt.Errorf("order %d (%s): %w", i+1, o.listing, err)
			}
		}
		if err := seedPayout(ctx, tx, now, users["seller"]); err != nil {
			return fmt.Errorf("payout: %w", err)
		}
		slog.Info("demo data ready", "password", demoPassword, "listings_added", added, "orders", len(demoOrders))
		return nil
	})
}

// demoInvoiceRef is the made-up Xendit invoice ID of the nth demo order.
func demoInvoiceRef(n int) string { return fmt.Sprintf("demo-invoice-%03d", n+1) }

type demoListingRow struct {
	id, seller, title string
	price             int64
	days              int32
}

func seedOrder(ctx context.Context, tx pgx.Tx, now time.Time, n int, o demoOrder, users map[string]string, l demoListingRow, feeBPS int64) error {
	if l.id == "" {
		return errors.New("unknown listing")
	}
	buyer := users[o.buyer]
	created := now.Add(-o.age)
	at := func(d time.Duration) time.Time { return created.Add(d) }
	actor := func(by string) *string {
		switch by {
		case "buyer":
			return &buyer
		case "seller":
			return &l.seller
		}
		return nil // the system
	}

	var orderID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO orders (listing_id, buyer_id, seller_id, title, amount, platform_fee, delivery_days, requirements, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)
		RETURNING id`,
		l.id, buyer, l.seller, l.title, l.price, l.price*feeBPS/10_000, l.days, o.requirements, created).Scan(&orderID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO order_events (order_id, actor_id, action, to_status, created_at)
		VALUES ($1, $2, 'create', 'pending_payment', $3)`, orderID, buyer, created); err != nil {
		return err
	}

	status := "pending_payment"
	for _, s := range o.steps {
		t, ok := demoTransitions[s.action]
		if !ok {
			return fmt.Errorf("unknown action %q", s.action)
		}
		when := at(s.after)
		if when.After(now) {
			return fmt.Errorf("%s would happen in the future", s.action)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO order_events (order_id, actor_id, action, from_status, to_status, note, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			orderID, actor(t.by), s.action, status, t.to, s.note, when); err != nil {
			return err
		}
		// Each status sets its own timestamp, the same columns the API fills in.
		if _, err := tx.Exec(ctx, `
			UPDATE orders SET status = $2, updated_at = $3,
				paid_at      = CASE WHEN $2 = 'paid'      THEN $3 ELSE paid_at END,
				delivered_at = CASE WHEN $2 = 'delivered' THEN $3 ELSE delivered_at END,
				completed_at = CASE WHEN $2 = 'completed' THEN $3 ELSE completed_at END,
				cancelled_at = CASE WHEN $2 = 'cancelled' THEN $3 ELSE cancelled_at END
			WHERE id = $1`, orderID, t.to, when); err != nil {
			return err
		}

		switch s.action {
		case "pay":
			ref := demoInvoiceRef(n)
			if _, err := tx.Exec(ctx, `
				INSERT INTO payments (order_id, provider, provider_ref, amount, status, payment_method, expires_at, paid_at, created_at, updated_at)
				VALUES ($1, 'xendit', $2, $3, 'paid', $4, $5, $6, $7, $6)`,
				orderID, ref, l.price, o.method, created.Add(24*hour), when, created); err != nil {
				return err
			}
			if err := demoPost(ctx, tx, "payment_captured", &orderID, nil, when,
				demoLine{"platform:cash", "", l.price}, demoLine{"platform:escrow", "", -l.price}); err != nil {
				return err
			}
		case "accept", "auto_accept":
			fee := l.price * feeBPS / 10_000
			lines := []demoLine{{"platform:escrow", "", l.price}, {"seller:" + l.seller, l.seller, -(l.price - fee)}}
			if fee > 0 {
				lines = append(lines, demoLine{"platform:fees", "", -fee})
			}
			if err := demoPost(ctx, tx, "escrow_released", &orderID, nil, when, lines...); err != nil {
				return err
			}
		}
		status = t.to
	}

	for _, m := range o.messages {
		sender := buyer
		if m.from == "seller" {
			sender = l.seller
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO order_messages (order_id, sender_id, body, created_at) VALUES ($1, $2, $3, $4)`,
			orderID, sender, m.body, at(m.after)); err != nil {
			return err
		}
	}
	return nil
}

// seedPayout withdraws part of the demo seller's balance to a bank account, already settled.
func seedPayout(ctx context.Context, tx pgx.Tx, now time.Time, sellerID string) error {
	const amount = 800000
	requested := now.Add(-10 * day)
	var payoutID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO payouts (seller_id, amount, channel_code, account_number, account_holder_name, provider, provider_ref,
		                     status, estimated_arrival_at, created_at, updated_at)
		VALUES ($1, $2, 'ID_BCA', '1234567890', 'Demo Seller', 'xendit', 'demo-payout-001', 'succeeded', $3, $4, $3)
		RETURNING id`, sellerID, amount, requested.Add(2*hour), requested).Scan(&payoutID); err != nil {
		return err
	}
	if err := demoPost(ctx, tx, "payout_requested", nil, &payoutID, requested,
		demoLine{"seller:" + sellerID, sellerID, amount}, demoLine{"platform:payouts_in_transit", "", -amount}); err != nil {
		return err
	}
	return demoPost(ctx, tx, "payout_succeeded", nil, &payoutID, requested.Add(2*hour),
		demoLine{"platform:payouts_in_transit", "", amount}, demoLine{"platform:cash", "", -amount})
}

// demoLine is one side of a ledger transaction: positive debits, negative credits.
type demoLine struct {
	code, userID string // userID only for seller accounts
	amount       int64
}

// demoPost writes a balanced ledger transaction at a past time. It mirrors
// internal/ledger, which always stamps now(); the database trigger still
// refuses anything that does not balance.
func demoPost(ctx context.Context, tx pgx.Tx, kind string, orderID, payoutID *string, at time.Time, lines ...demoLine) error {
	var txID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO ledger_transactions (kind, order_id, payout_id, created_at) VALUES ($1, $2, $3, $4) RETURNING id`,
		kind, orderID, payoutID, at).Scan(&txID); err != nil {
		return err
	}
	for _, l := range lines {
		var accountID int64
		err := tx.QueryRow(ctx, `SELECT id FROM ledger_accounts WHERE code = $1`, l.code).Scan(&accountID)
		if errors.Is(err, pgx.ErrNoRows) {
			var userID *string
			if l.userID != "" {
				userID = &l.userID
			}
			err = tx.QueryRow(ctx, `INSERT INTO ledger_accounts (code, kind, user_id) VALUES ($1, 'liability', $2) RETURNING id`,
				l.code, userID).Scan(&accountID)
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO ledger_entries (transaction_id, account_id, amount) VALUES ($1, $2, $3)`,
			txID, accountID, l.amount); err != nil {
			return err
		}
	}
	return nil
}
