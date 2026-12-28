# DNSForge

<p align="center"><b>مدیر دسکتاپ چندموتوره‌ی تونل DNS</b><br>
Go + Wails v2 · اول ویندوز · فارسی + English<br>
همه موتورها در یک اپ: MasterDNS · StormDNS · CottenDNS/CottenMax · Soar
</p>

---

اپ دسکتاپی در همان سبک کلاینت‌های شناخته‌شده تونل DNS — ولی **کد کاملا خودمان** —
که تفاوت اصلی‌اش با بقیه، **اجرای هم‌زمان چند سرور تونل** است: قیف تستِ سه‌فازیِ
کم‌مصرف بهترین زوج سرور/ریزولور را پیدا می‌کند و **بالانسر تک‌پورت** ترافیک را بین
تونل‌های زنده پخش و در صورت قطعی خودکار جابه‌جا می‌کند.

> موتورها از سورس آپ‌استریم در کامیت پین‌شده بیلد و همراه اپ توزیع می‌شوند
> (`engines/lock.json`)؛ همه MIT / Apache-2.0 هستند. هیچ کد UI شخص ثالثی داخل نیست.

## وضعیت

**فاز ۰ — اسکلت کامل شد** ✅

| بخش | وضعیت |
|---|---|
| `core/` (Go خالص) | ✅ کامپایل + ۱۱ تست سبز — موتور TOML، رجیستری موتورها، CRUD پروفایل (قالب + تزریق دامنه/کلید/متد، override ی CottenMax)، تست قیفی، بالانسر SOCKS5 با failover هر اتصال، مانیتور auto-restart، ذخیره تنظیمات/نتایج |
| شل Wails | ✅ کامپایل (`go build ./...`) |
| فرانت (استاتیک، بدون build) | ✅ دوزبانه fa/en، RTL/LTR، داشبورد زنده، افزودن/ویرایش/حذف سرور، باینری موتورها، لاگ‌ها |
| موتورها | ✅ ۴ موتور با سورس وندور‌شده در commit پین‌شده (`engines/src`، `engines/lock.json`)، داخل `DNSForge.exe` embed و هنگام اجرا استخراج می‌شوند (Soar با `engines/soar-client`) |

## بیلد (ویندوز، هدف اول)

```
winget install GoLang.Go
go install github.com/wailsapp/wails/v2/cmd/wails@latest

wails dev
wails build -tags desktop,production
```

خروجی `build/bin/DNSForge.exe` تک‌فایل است. موتورها قبل از بیلد با
`scripts/build-engines.sh` ساخته و داخل همین فایل embed می‌شوند؛ هیچ فایلی کنار exe لازم نیست.

## باینری موتورها

```
scripts/build-engines.sh   # خروجی: engines/bundle/bin/
```

هر موتور از نسخه وندور‌شده‌ی کامیت پین‌شده در `engines/lock.json` ساخته و داخل برنامه embed می‌شود. جزئیات در [engines/README.md](engines/README.md).

## نقشه راه

- **فاز ۱** — پولیش قیف و بالانسر (نمودار تاخیر، روتینگ وزن‌دار)
- **فاز ۲** — کلیدهای UI برای StormDNS/CottenMax
- **فاز ۳** — سابسکریپشن، بکاپ/ری‌استور، امضای ویندوز، CI ماتریس ریلیز
- **فاز ۴** — TUN mode ویندوز (با elevation)

## لایسنس

[MIT](LICENSE) — لایسنس موتورهای شخص ثالث همراه برنامه و در ZIP منتشر می‌شود؛
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
