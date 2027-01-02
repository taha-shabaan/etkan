# دليل النشر المجاني الكامل (Zero-Credit-Card Stack)

هذا الدليل يوضح كيفية نشر **إتقان (Frontend + Backend + Postgres/pgvector + Redis + Storage)** مجاناً 100% **بدون أي بطاقة بنكية**.

---

## المعمارية المختارة

| المكوّن | المنصة المجانية | الدور |
|---|---|---|
| **Frontend** (`client/`) | **Vercel Hobby** | استضافة Next.js + البروكسي الموحّد `/api/v1/*` |
| **Backend** (`server/`) | **Render Free Web Service** | تشغيل `etkan-api` (Docker) + تشغيل Migrations تلقائياً |
| **Database & Storage** | **Supabase Free** | PostgreSQL 16 (`pgvector` + `btree_gist` + RLS) + S3 Storage (1 GB) |
| **Redis** | **Upstash Free** | WebSocket Pub/Sub والمحادثات الفورية + Rate Limit |

> **ملاحظة بدون Domain خاص:** يعمل التطبيق مباشرة على `https://<your-app>.vercel.app/?academy=<slug>` بمجرد إنشاء الأكاديمية من `/`. لاحقاً عند ربط Domain خاص بـ Vercel و`AUTH_COOKIE_DOMAIN`, يتحول تلقائياً إلى `{slug}.yourdomain.com`.

---

## الخطوة 1: إعداد قاعدة البيانات والتخزين على Supabase

1. أنشئ مشروعاً مجانياً على [Supabase](https://supabase.com).
2. من **Connect** (أعلى لوحة Supabase) اختر **Session pooler** (يدعم IPv4 مجاناً مع Render) وانسخ رابط الاتصال على الصيغة:
   ```text
   postgres://postgres.<PROJECT_REF>:<DB_PASSWORD>@aws-0-<REGION>.pooler.supabase.com:5432/postgres?sslmode=require
   ```
3. من **Storage -> S3 Connection** أنشئ مفتاح S3 (`Access Key ID` + `Secret Access Key`) وانسخ الـ `Endpoint` والـ `Region`.
4. من **Storage -> Buckets** أنشئ 4 Buckets خاصة (Private):
   - `etkan-media`
   - `etkan-documents`
   - `etkan-imports`
   - `etkan-exports`

*(تعمل الـ Migrations تلقائياً عند أول تشغيل للـ Backend لأن `AUTO_MIGRATE=true` مفعّلة في `render.yaml`، شاملةً Migration `016` لضبط صلاحية `SET LOCAL ROLE etkan_app`.)*

---

## الخطوة 2: إعداد Redis على Upstash

1. أنشئ قاعدة Redis مجانية على [Upstash](https://upstash.com) (يفضّل في نفس المنطقة الجغرافية الأوروبية/الأمريكية القريبة من Render وSupabase).
2. انسخ رابط الاتصال بصيغة **TLS (`rediss://...`)**:
   ```text
   rediss://default:<PASSWORD>@<ENDPOINT>.upstash.io:6379
   ```

---

## الخطوة 3: نشر الـ Backend على Render

1. سجّل دخولك إلى [Render](https://render.com) بحساب GitHub.
2. اختر **New -> Blueprint** وحدد هذا المستودع (`taha-shabaan/etkan`) — سيتعرف Render تلقائياً على ملف [render.yaml](file:///home/taha/contents/etkan/render.yaml).
3. أدخل متغيرات البيئة المطلوبة:
   - `DATABASE_URL`: رابط Supabase Session Pooler
   - `REDIS_URL`: رابط Upstash `rediss://...`
   - `AWS_S3_REGION`, `AWS_S3_ENDPOINT`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`: بيانات Supabase S3
   - `CORS_ORIGINS`: مؤقتاً `*` (وبعد إنشاء رابط Vercel ضع رابط Vercel بالضبط مثل `https://etkan-web.vercel.app`)
4. بعد نجاح النشر، انسخ رابط Render العام (مثل `https://etkan-api.onrender.com`) وانسخ قيمة **`TRUSTED_PROXY_SECRET`** من إعدادات البيئة في Render.

---

## الخطوة 4: نشر الـ Frontend على Vercel

1. سجّل دخولك إلى [Vercel](https://vercel.com) بحساب GitHub واضغط **Add New -> Project**.
2. اختر مستودع `etkan` وحدد:
   - **Root Directory:** `client`
   - **Framework Preset:** `Next.js`
3. أضف متغيرات البيئة التالية في Vercel (راجع [client/.env.example](file:///home/taha/contents/etkan/client/.env.example)):
   - `BACKEND_URL` = `https://etkan-api.onrender.com`
   - `PROXY_SHARED_SECRET` = *(نفس قيمة `TRUSTED_PROXY_SECRET` من Render)*
   - `NEXT_PUBLIC_WS_URL` = `https://etkan-api.onrender.com`
   - `APP_BASE_DOMAIN` = `etkan.com`
4. اضغط **Deploy**.
5. ارجع إلى Render وحدّث `CORS_ORIGINS` ليكون رابط Vercel النهائي (مثل `https://etkan-web.vercel.app`).

---

## الخطوة 5 (اختيارية): تقليل وقت استيقاظ Render Free

خطة Render Free تدخل وضع السكون بعد 15 دقيقة من الخمول. لتقليل تأخير الطلب الأول:
1. في مستودع GitHub افتح **Settings -> Secrets and variables -> Actions -> Variables**.
2. أضف متغيراً باسم `ETKAN_API_HEALTH_URL` وقيمته `https://etkan-api.onrender.com/health`.
3. سيعمل Workflow [keepalive.yml](file:///home/taha/contents/etkan/.github/workflows/keepalive.yml) تلقائياً كل 12 دقيقة (مع العلم أن خطة GitHub Actions مجانية للمستودعات العامة، أو 2000 دقيقة/شهر للخاصة — كما يمكنك استخدام cron-job.org المجاني بدلاً منه).
