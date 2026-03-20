# FANSSTOREVPN Go Version

Migrasi utama dari JavaScript ke Go:
- payment gateway AutoFT memakai `POST /transactions`
- header `Authorization: Bearer <token>`
- request body dikirim sebagai JSON object terstruktur, bukan string manual
- merchant dan token diarahkan ke konfigurasi AutoFT
- branding `FANSSTOREVPN`
- credit/pembuat dihapus

## Jalankan
1. Edit `config.json`
2. Isi `bot_token`, `data_qris`, `group_id`
3. Jalankan:

```bash
chmod +x start.sh
./start.sh
```

## Catatan
Versi Go ini mem-port alur inti bot:
- `/start`
- `/saldo`
- `/topup`
- penyimpanan saldo lokal
- pending deposit
- polling mutasi AutoFT
- auto validasi pembayaran berdasarkan nominal unik
